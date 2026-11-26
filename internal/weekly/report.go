package weekly

import (
	"context"
	"errors"
	"time"
)

// The three ranges the period figures can cover.
const (
	// RangeThisYear is this ISO year's weeks up to the report week.
	RangeThisYear = "ytd"
	// RangeLast12Weeks is the report week and the eleven before it.
	RangeLast12Weeks = "12w"
	// RangeAll is every week from the earliest one recorded.
	RangeAll = "all"
)

// Ranges lists the ranges the page offers, in display order.
func Ranges() []string {
	return []string{RangeThisYear, RangeLast12Weeks, RangeAll}
}

// Report is the whole investment page for one week and one range: each
// account's figures for the week, the combined curve, the weekly bars and the
// period totals. Ratios are in basis points, amounts in hundredths.
type Report struct {
	Week      Week            `json:"week"`
	WeekLabel string          `json:"weekLabel"`
	Range     string          `json:"range"`
	RangeFrom Week            `json:"rangeFrom"`
	RangeTo   Week            `json:"rangeTo"`
	Accounts  []AccountReport `json:"accounts"`
	Totals    Totals          `json:"totals"`
	Returns   Returns         `json:"returns"`
	Curve     Curve           `json:"curve"`
	Bars      []GainBar       `json:"bars"`
	HasAny    bool            `json:"hasAny"`    // some account has a recorded week
	TotalNote string          `json:"totalNote"` // why the total is partial, if it is
	// ExcludedAccounts names the accounts left out of the figures because a
	// needed exchange rate is missing.
	ExcludedAccounts []string `json:"excludedAccounts"`
}

// Returns is the page's two return figures: the range's money-weighted return
// and the annualised return since the first money, both in basis points.
type Returns struct {
	// MoneyWeightedBp is Modified Dietz over the chosen range.
	MoneyWeightedBp  int64 `json:"moneyWeightedBp"`
	HasMoneyWeighted bool  `json:"hasMoneyWeighted"`
	// XirrBp is the annual rate that discounts every dated flow to zero; it is
	// withheld until the first money is at least a year back.
	XirrBp   int64  `json:"xirrBp"`
	HasXirr  bool   `json:"hasXirr"`
	XirrFrom string `json:"xirrFrom"` // the first flow's date, "YYYY-MM-DD"
	// XirrNote explains a missing annualised figure.
	XirrNote string `json:"xirrNote"`
}

// AccountReport is one ledger account: its figures for the report week, its own
// curve and its period totals, in its own currency.
type AccountReport struct {
	Account   Account `json:"account"`
	Row       WeekRow `json:"row"`    // the report week, opening through return
	Latest    WeekRow `json:"latest"` // the newest week that carries an entry
	HasLatest bool    `json:"hasLatest"`
	Curve     []Point `json:"curve"` // its own currency, never converted
	Period    Totals  `json:"period"`
	// Rate is CNY per one unit of the account's currency at the report week;
	// HasRate says whether one is stored. A CNY account always has 1.
	Rate    string `json:"rate"`
	HasRate bool   `json:"hasRate"`
	// ClosingCNY is the report week's closing in CNY. HasClosingCny is false for
	// a foreign account whose rate is still missing.
	ClosingCNY    int64 `json:"closingCny"`
	HasClosingCny bool  `json:"hasClosingCny"`
}

// Curve is the combined curve in CNY: one point per period week across every
// account, each week's flows converted at that week's rate. HasCny is false
// when an account had to be left out; the line then covers the others, and the
// page names them.
type Curve struct {
	Points []Point `json:"points"`
	HasCny bool    `json:"hasCny"`
	Note   string  `json:"note"`
}

// GainBar is one week's gain bar in CNY: red for a gain, green for a loss.
type GainBar struct {
	Week   Week   `json:"week"`
	Label  string `json:"label"`
	Short  string `json:"shortLabel"`
	Gain   int64  `json:"gain"`
	HasCny bool   `json:"hasCny"`
}

// Report works out the page for one week and one range.
//
// It reads only the ledger tables and writes nothing: every figure is derived
// on demand. A foreign account is valued at each week's nearest month-end rate,
// the same fallback the monthly page uses; an account with a missing rate is
// left out whole and named, so no figure mixes converted and native amounts.
func (s *Service) Report(ctx context.Context, week, rangeName string) (Report, error) {
	reportWeek, err := ParseWeek(week)
	if err != nil {
		return Report{}, err
	}
	if rangeName == "" {
		rangeName = RangeThisYear
	}
	if rangeName != RangeThisYear && rangeName != RangeLast12Weeks && rangeName != RangeAll {
		return Report{}, errors.New("周期应为今年、最近 12 周或全部")
	}
	accounts, err := s.LedgerAccounts(ctx)
	if err != nil {
		return Report{}, err
	}
	rangeFrom, err := s.rangeStart(ctx, rangeName, reportWeek, accounts)
	if err != nil {
		return Report{}, err
	}
	weeks, err := WeekRange(rangeFrom, reportWeek)
	if err != nil {
		return Report{}, err
	}
	builder := newReportBuilder(weeks)

	for _, account := range accounts {
		if account.Archived {
			// An archived account keeps its entries but leaves the page: it is
			// the ledger's own way of retiring an account without losing it.
			continue
		}
		entries, err := s.entriesOf(ctx, account.ID)
		if err != nil {
			return Report{}, err
		}
		derivation, err := Derive(account.OpeningAmount, entries, account.OpeningWeek, rangeFrom, reportWeek)
		if err != nil {
			return Report{}, err
		}
		row, _ := derivation.Row(reportWeek)
		latest, hasLatest := derivation.LatestEntry()
		one := AccountReport{
			Account:   account,
			Row:       row,
			Latest:    latest,
			HasLatest: hasLatest,
			Curve:     derivation.Curve,
			Period:    derivation.Period,
		}
		rate, hasRate, err := s.rateAt(ctx, account.Currency, reportWeek)
		if err != nil {
			return Report{}, err
		}
		one.Rate, one.HasRate = rate, hasRate
		if hasRate {
			if one.ClosingCNY, err = convertAmount(row.Closing, rate); err != nil {
				return Report{}, err
			}
			one.HasClosingCny = true
		}
		builder.accounts = append(builder.accounts, one)
		builder.hasAny = builder.hasAny || hasLatest
		if err := builder.addAccount(ctx, s, account, entries, derivation); err != nil {
			return Report{}, err
		}
	}

	totals, returns, note := builder.totals()
	return Report{
		Week:             reportWeek,
		WeekLabel:        Label(reportWeek),
		Range:            rangeName,
		RangeFrom:        rangeFrom,
		RangeTo:          reportWeek,
		Accounts:         builder.accounts,
		Totals:           totals,
		Returns:          returns,
		Curve:            builder.curve(),
		Bars:             builder.bars(),
		HasAny:           builder.hasAny,
		TotalNote:        note,
		ExcludedAccounts: builder.excluded,
	}, nil
}

// rangeStart works out the first week of a range: this ISO year's first week,
// the report week minus eleven, or the earliest week recorded.
func (s *Service) rangeStart(ctx context.Context, rangeName string, reportWeek Week, accounts []Account) (Week, error) {
	switch rangeName {
	case RangeLast12Weeks:
		monday, err := MondayOf(reportWeek)
		if err != nil {
			return "", err
		}
		return WeekOf(monday.AddDate(0, 0, -11*7)), nil
	case RangeAll:
		first := reportWeek
		weeks, err := s.RecordedWeeks(ctx)
		if err != nil {
			return "", err
		}
		for _, week := range weeks {
			first = MinWeek(first, week)
		}
		for _, account := range accounts {
			if account.OpeningWeek != "" {
				first = MinWeek(first, account.OpeningWeek)
			}
		}
		return first, nil
	default:
		// This year starts with ISO week 1 of the report week's own ISO year,
		// which is the week key's year and not always the calendar year of its
		// Monday: 2026-W01 begins on Monday 2025-12-29.
		return reportWeek[:4] + "-W01", nil
	}
}

// reportBuilder accumulates the page figures while the accounts are visited, so
// each week's rate is looked up once and an account that cannot be converted is
// dropped whole before anything is added.
type reportBuilder struct {
	weeks      []Week
	points     map[Week]Point // per-week converted totals; curve() accumulates
	gains      map[Week]GainBar
	entryWeeks map[Week]bool // weeks that carry an entry, for Totals.Weeks
	everyCny   bool
	hasAny     bool
	accounts   []AccountReport
	amounts    Totals
	excluded   []string
	flows      []Flow
	rates      map[string]string // currency + "@" + week → rate
	missing    map[string]bool
}

// newReportBuilder starts an empty accumulation over a period.
func newReportBuilder(weeks []Week) *reportBuilder {
	builder := &reportBuilder{
		weeks:      weeks,
		points:     make(map[Week]Point, len(weeks)),
		gains:      make(map[Week]GainBar, len(weeks)),
		entryWeeks: map[Week]bool{},
		everyCny:   true,
		rates:      map[string]string{},
		missing:    map[string]bool{},
	}
	for _, week := range weeks {
		builder.points[week] = Point{
			Week:       week,
			Label:      Label(week),
			ShortLabel: ShortLabel(week),
			HasCny:     true,
		}
		builder.gains[week] = GainBar{
			Week:   week,
			Label:  Label(week),
			Short:  ShortLabel(week),
			HasCny: true,
		}
	}
	return builder
}

// weekAmounts is one account's converted contribution to one week.
type weekAmounts struct {
	in      int64
	out     int64
	closing int64
}

// accountFigures is one account's contribution to the page, built locally so a
// missing rate can drop the whole account before anything is added.
type accountFigures struct {
	opening  int64 // money already invested at the range's start
	inflow   int64 // money added inside the range, a mid-range opening included
	outflow  int64
	closing  int64
	weeks    map[Week]weekAmounts
	barGains map[Week]int64
	flows    []Flow
}

// accountStart returns the account's first week: the earlier of its opening
// week and its first recorded week, or "" when it has neither.
func accountStart(account Account, entries []Entry) Week {
	first := ""
	if ValidWeek(account.OpeningWeek) {
		first = account.OpeningWeek
	}
	for _, entry := range entries {
		if !ValidWeek(entry.Week) {
			continue
		}
		if first == "" || entry.Week < first {
			first = entry.Week
		}
	}
	return first
}

// openingDate returns the day the account's first money arrived: its opening
// date when it has one, else the Monday of its first week. A stored date is
// moved to noon UTC, the basis MondayOf and LastDay use, so every flow in the
// XIRR solve shares one clock.
func openingDate(account Account, start Week) (time.Time, bool) {
	if account.OpeningDate != "" {
		if parsed, err := time.Parse(dateLayout, account.OpeningDate); err == nil {
			return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 12, 0, 0, 0, time.UTC), true
		}
	}
	if monday, err := MondayOf(start); err == nil {
		return monday, true
	}
	return time.Time{}, false
}

// addAccount adds one account's converted figures to the page.
//
// The account's money at the range's start is the range's opening (V0); an
// account that starts inside the range contributes its opening as a flow at its
// start week, so money added mid-range is weighted as half a range rather than
// as if it had been invested all along. An account that opens after the report
// week is not counted yet. Every week the account needs a rate for is looked up
// first: one missing rate leaves the account out whole and names it.
func (b *reportBuilder) addAccount(ctx context.Context, s *Service, account Account, entries []Entry, derivation Derivation) error {
	from := b.weeks[0]
	to := b.weeks[len(b.weeks)-1]
	start := accountStart(account, entries)
	if ValidWeek(start) && start > to {
		return nil
	}

	rates := make(map[Week]string, len(derivation.Rows))
	for _, row := range derivation.Rows {
		rate, ok, err := b.rateAt(ctx, s, account.Currency, row.Week)
		if err != nil {
			return err
		}
		if !ok {
			b.excluded = append(b.excluded, account.Name)
			b.everyCny = false
			return nil
		}
		rates[row.Week] = rate
	}

	figures := accountFigures{
		weeks:    make(map[Week]weekAmounts, len(b.weeks)),
		barGains: make(map[Week]int64),
	}
	if !ValidWeek(start) || start <= from {
		value, rate := account.OpeningAmount, rates[from]
		if ValidWeek(start) && start < from {
			if before, err := PrevWeek(from); err == nil {
				if row, ok := derivation.Row(before); ok {
					value, rate = row.Closing, rates[before]
				}
			}
		}
		converted, err := convertAmount(value, rate)
		if err != nil {
			return err
		}
		figures.opening = converted
	} else {
		converted, err := convertAmount(account.OpeningAmount, rates[start])
		if err != nil {
			return err
		}
		figures.inflow = converted
		weekly := figures.weeks[start]
		weekly.in += converted
		figures.weeks[start] = weekly
	}

	for _, row := range derivation.Rows {
		if row.Week < from {
			continue
		}
		rate := rates[row.Week]
		weekly := figures.weeks[row.Week]
		closing, err := convertAmount(row.Closing, rate)
		if err != nil {
			return err
		}
		weekly.closing = closing
		if row.HasEntry {
			inflow, err := convertAmount(row.Inflow, rate)
			if err != nil {
				return err
			}
			outflow, err := convertAmount(row.Outflow, rate)
			if err != nil {
				return err
			}
			gain, err := convertAmount(row.Gain, rate)
			if err != nil {
				return err
			}
			weekly.in += inflow
			weekly.out += outflow
			figures.inflow += inflow
			figures.outflow += outflow
			figures.barGains[row.Week] += gain
		}
		figures.weeks[row.Week] = weekly
	}

	closingRow, _ := derivation.Row(to)
	converted, err := convertAmount(closingRow.Closing, rates[to])
	if err != nil {
		return err
	}
	figures.closing = converted

	// The dated flows XIRR solves: the opening paid in, every week's net
	// contribution while it ran, and the closing value received at the end.
	if ValidWeek(start) {
		if date, ok := openingDate(account, start); ok {
			week := WeekOf(date)
			if _, known := rates[week]; !known {
				week = start
				if monday, err := MondayOf(start); err == nil {
					date = monday
				}
			}
			opening, err := convertAmount(account.OpeningAmount, rates[week])
			if err != nil {
				return err
			}
			figures.flows = append(figures.flows, Flow{Date: date, Amount: -opening})
		}
		for _, row := range derivation.Rows {
			if !row.HasEntry || row.NetInflow == 0 {
				continue
			}
			sunday, err := LastDay(row.Week)
			if err != nil {
				return err
			}
			net, err := convertAmount(row.NetInflow, rates[row.Week])
			if err != nil {
				return err
			}
			figures.flows = append(figures.flows, Flow{Date: sunday, Amount: -net})
		}
		if sunday, err := LastDay(to); err == nil {
			figures.flows = append(figures.flows, Flow{Date: sunday, Amount: figures.closing})
		}
	}

	// Everything converted: commit.
	b.amounts.Opening += figures.opening
	b.amounts.Inflow += figures.inflow
	b.amounts.Outflow += figures.outflow
	b.amounts.Closing += figures.closing
	for week, weekly := range figures.weeks {
		point := b.points[week]
		point.CumulativeIn += weekly.in
		point.CumulativeOut += weekly.out
		point.Closing += weekly.closing
		b.points[week] = point
	}
	for week, gain := range figures.barGains {
		bar := b.gains[week]
		bar.Gain += gain
		b.gains[week] = bar
		b.entryWeeks[week] = true
	}
	b.flows = append(b.flows, figures.flows...)
	return nil
}

// totals pools the committed figures into the page's period numbers and its two
// returns: the range's money-weighted return, and the annualised XIRR from the
// first money, which is withheld until the history spans 365 days.
func (b *reportBuilder) totals() (Totals, Returns, string) {
	totals := b.amounts
	totals.NetInflow = totals.Inflow - totals.Outflow
	totals.Gain = totals.Closing - totals.Opening - totals.NetInflow
	totals.Weeks = len(b.entryWeeks)

	returns := Returns{}
	returns.MoneyWeightedBp, returns.HasMoneyWeighted =
		PeriodReturn(totals.Opening, totals.Closing, totals.NetInflow)
	if len(b.flows) == 0 {
		returns.XirrNote = "还没有起点日期"
	} else {
		first, last := b.flows[0].Date, b.flows[0].Date
		for _, flow := range b.flows {
			if flow.Date.Before(first) {
				first = flow.Date
			}
			if flow.Date.After(last) {
				last = flow.Date
			}
		}
		returns.XirrFrom = first.Format(dateLayout)
		if last.Sub(first).Hours()/24 < 365 {
			returns.XirrNote = "满 1 年显示"
		} else if basisPoints, ok := XIRR(b.flows); ok {
			returns.XirrBp = basisPoints
			returns.HasXirr = true
		} else {
			returns.XirrNote = "这段现金流没有解"
		}
	}

	note := ""
	if len(b.excluded) > 0 {
		note = "有账户缺汇率，合计不含它"
	}
	return totals, returns, note
}

// rateAt looks the week's rate up, once per currency and week.
func (b *reportBuilder) rateAt(ctx context.Context, s *Service, currency string, week Week) (string, bool, error) {
	if currency == "CNY" || currency == "" {
		return "1", true, nil
	}
	key := currency + "@" + week
	if rate, ok := b.rates[key]; ok {
		return rate, true, nil
	}
	if b.missing[key] {
		return "", false, nil
	}
	rate, ok, err := s.rateAt(ctx, currency, week)
	if err != nil {
		return "", false, err
	}
	if !ok {
		b.missing[key] = true
		return "", false, nil
	}
	b.rates[key] = rate
	return rate, true, nil
}

// curve returns the combined line in week order, each week's flows accrued on
// top of the ones before it.
func (b *reportBuilder) curve() Curve {
	points := make([]Point, 0, len(b.weeks))
	var cumulativeIn, cumulativeOut int64
	for _, week := range b.weeks {
		weekly := b.points[week]
		cumulativeIn += weekly.CumulativeIn
		cumulativeOut += weekly.CumulativeOut
		points = append(points, Point{
			Week:           week,
			Label:          Label(week),
			ShortLabel:     ShortLabel(week),
			CumulativeIn:   cumulativeIn,
			CumulativeOut:  cumulativeOut,
			Closing:        weekly.Closing,
			CumulativeNet:  cumulativeIn - cumulativeOut,
			CumulativeGain: weekly.Closing - b.amounts.Opening - (cumulativeIn - cumulativeOut),
			HasCny:         b.everyCny,
		})
	}
	curve := Curve{Points: points, HasCny: b.everyCny}
	if !b.everyCny {
		curve.Note = "有账户缺汇率，这条线不含它"
	}
	return curve
}

// bars returns the weekly gains in week order.
func (b *reportBuilder) bars() []GainBar {
	list := make([]GainBar, 0, len(b.weeks))
	for _, week := range b.weeks {
		list = append(list, b.gains[week])
	}
	return list
}
