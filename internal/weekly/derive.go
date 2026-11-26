package weekly

// Derivation turns a ledger account plus its entries into the figures the page
// shows. It is a pure function over stored rows, so the chain from one week's
// closing to the next week's opening is tested without a database.
//
// Only what the user typed is stored: inflow, outflow and gain. Opening,
// closing, the weekly return and the period figures are computed here and
// never written back.

// Entry is what the user typed for one ledger account in one week, in
// hundredths of the account's currency.
type Entry struct {
	LedgerAccountID int64  `json:"ledgerAccountId"`
	Week            Week   `json:"week"`
	Inflow          int64  `json:"inflow"`
	Outflow         int64  `json:"outflow"`
	Gain            int64  `json:"gain"`
	Note            string `json:"note"`
}

// WeekRow is one week of one ledger account, opening through return.
type WeekRow struct {
	Week       Week   `json:"week"`
	Label      string `json:"label"`
	Opening    int64  `json:"opening"`
	Inflow     int64  `json:"inflow"`
	Outflow    int64  `json:"outflow"`
	NetInflow  int64  `json:"netInflow"`
	Gain       int64  `json:"gain"`
	Closing    int64  `json:"closing"`
	ReturnBp   int64  `json:"returnBp"`
	HasEntry   bool   `json:"hasEntry"` // false on a week nobody filled in
	EntryNote  string `json:"entryNote"`
	IsReported bool   `json:"isReported"` // the week the page is showing
}

// Point is one week on the cumulative gain curve.
type Point struct {
	Week           Week   `json:"week"`
	Label          string `json:"label"`
	ShortLabel     string `json:"shortLabel"`
	CumulativeIn   int64  `json:"cumulativeIn"`   // money in
	CumulativeOut  int64  `json:"cumulativeOut"`  // money out
	Closing        int64  `json:"closing"`        // balance
	CumulativeNet  int64  `json:"cumulativeNet"`  // net contribution
	CumulativeGain int64  `json:"cumulativeGain"` // balance − opening − net contribution
	HasCny         bool   `json:"hasCny"`         // the values are in CNY
}

// Totals are a group of weeks (one account over a period, or every account)
// added up. Amounts are in hundredths of one currency, or of CNY when the group
// mixes currencies and a rate was found for each.
type Totals struct {
	Weeks     int   `json:"weeks"`     // weeks that carry an entry
	Opening   int64 `json:"opening"`   // opening balance
	Inflow    int64 `json:"inflow"`    // cumulative inflow
	Outflow   int64 `json:"outflow"`   // cumulative outflow
	NetInflow int64 `json:"netInflow"` // inflow − outflow
	Gain      int64 `json:"gain"`      // cumulative gain
	Closing   int64 `json:"closing"`   // closing balance
}

// Derivation is one ledger account worked out for a period and a report week.
type Derivation struct {
	// Rows holds the report week, the week before it and every week of the
	// period, oldest first. Weeks without an entry carry no flow and no gain,
	// and still move the chain.
	Rows []WeekRow `json:"rows"`
	// PeriodRows holds the weeks of the period only.
	PeriodRows []WeekRow `json:"periodRows"`
	// Curve is the period's rows with their four cumulative series.
	Curve []Point `json:"curve"`
	// Period is the account's totals over the period.
	Period Totals `json:"period"`
	// LatestClosing is the newest closing balance up to and including the report
	// week, which is the balance the account shows in the account row.
	LatestClosing int64 `json:"latestClosing"`
	HasLatest     bool  `json:"hasLatest"`
}

// Derive works out the chain for one ledger account.
//
// The account's opening amount is the opening of its first week; from then on
// every week opens at the previous week's close. Weeks without an entry are not
// skipped: a week nobody filled in has no flow and no gain, so the balance
// carries forward and the return for that week is 0. That keeps the chain
// honest — a skipped week must not turn into an invisible loss.
//
// startWeek is the account's opening date expressed as a week; when it is known
// and earlier than the first entry, the chain begins there. from is the first
// week of the period and to is the report week. The period opens at the close
// of the week before from, so its opening is a real balance; when the period
// starts at the account's own first week it is that week's opening instead.
// Entries after to are ignored.
func Derive(opening int64, entries []Entry, startWeek, from, to Week) (Derivation, error) {
	if _, err := ParseWeek(to); err != nil {
		return Derivation{}, err
	}
	if _, err := ParseWeek(from); err != nil {
		return Derivation{}, err
	}
	first := ""
	if ValidWeek(startWeek) {
		first = startWeek
	}
	for _, entry := range entries {
		if ValidWeek(entry.Week) {
			first = MinWeek(first, entry.Week)
		}
	}
	// Nothing recorded and no opening date: the chain is the report's own period,
	// with the opening amount carried flat through it.
	//
	// A start week after the report week happens only when the account opens in
	// the future, and then the chain is the opening amount alone in the report
	// week. Both cases keep the page from showing an empty table.
	if first == "" || first > to {
		first = from
	}
	if first > to {
		first = to
	}
	weeks, err := WeekRange(first, to)
	if err != nil {
		return Derivation{}, err
	}

	byWeek := make(map[Week]Entry, len(entries))
	for _, entry := range entries {
		byWeek[entry.Week] = entry
	}

	derivation := Derivation{
		Rows:       make([]WeekRow, 0, len(weeks)),
		PeriodRows: []WeekRow{},
		Curve:      []Point{},
	}
	balance := opening
	closings := make(map[Week]int64, len(weeks))
	// The curve accumulates from the start of the period, not from the start of
	// the account: the net contribution counts only money moved inside the period.
	cumulativeIn, cumulativeOut := int64(0), int64(0)

	for _, week := range weeks {
		row := WeekRow{
			Week:       week,
			Label:      Label(week),
			Opening:    balance,
			IsReported: week == to,
		}
		if entry, ok := byWeek[week]; ok {
			row.Inflow = entry.Inflow
			row.Outflow = entry.Outflow
			row.Gain = entry.Gain
			row.HasEntry = true
			row.EntryNote = entry.Note
		}
		row.Closing, row.NetInflow = Closing(row.Opening, row.Inflow, row.Outflow, row.Gain)
		row.ReturnBp = WeeklyReturn(row.Opening, row.NetInflow, row.Gain)
		derivation.Rows = append(derivation.Rows, row)
		balance = row.Closing
		closings[week] = row.Closing
		if row.HasEntry {
			derivation.LatestClosing = row.Closing
			derivation.HasLatest = true
		}

		if week < from {
			continue
		}
		derivation.PeriodRows = append(derivation.PeriodRows, row)
		cumulativeIn += row.Inflow
		cumulativeOut += row.Outflow
		derivation.Curve = append(derivation.Curve, Point{
			Week:           week,
			Label:          Label(week),
			ShortLabel:     ShortLabel(week),
			CumulativeIn:   cumulativeIn,
			CumulativeOut:  cumulativeOut,
			Closing:        row.Closing,
			CumulativeNet:  cumulativeIn - cumulativeOut,
			CumulativeGain: row.Closing - opening - (cumulativeIn - cumulativeOut),
		})
		if row.HasEntry {
			derivation.Period.Weeks++
		}
		derivation.Period.Inflow += row.Inflow
		derivation.Period.Outflow += row.Outflow
		derivation.Period.Gain += row.Gain
	}

	// The period opens at the close of the week before its first week, or at the
	// account's own opening amount when that week is before tracking started.
	derivation.Period.Opening = opening
	derivation.Period.Closing = opening
	if before, err := PrevWeek(from); err == nil {
		if closing, ok := closings[before]; ok {
			derivation.Period.Opening = closing
			derivation.Period.Closing = closing
		}
	}
	if len(derivation.PeriodRows) > 0 {
		derivation.Period.Opening = derivation.PeriodRows[0].Opening
		derivation.Period.Closing = derivation.PeriodRows[len(derivation.PeriodRows)-1].Closing
	}
	derivation.Period.NetInflow = derivation.Period.Inflow - derivation.Period.Outflow
	return derivation, nil
}

// Row returns the chain's row for one week; the second result is false when the
// week is not in the chain.
func (d Derivation) Row(week Week) (WeekRow, bool) {
	for _, row := range d.Rows {
		if row.Week == week {
			return row, true
		}
	}
	return WeekRow{Week: week, Label: Label(week)}, false
}

// LatestEntry returns the newest row that carries an entry, which is the week
// the account's balance is last known for.
func (d Derivation) LatestEntry() (WeekRow, bool) {
	for index := len(d.Rows) - 1; index >= 0; index-- {
		if d.Rows[index].HasEntry {
			return d.Rows[index], true
		}
	}
	return WeekRow{}, false
}
