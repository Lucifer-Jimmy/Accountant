package weekly_test

import (
	"testing"

	"accountant/internal/weekly"
)

// Derive chains one account's weeks: each week opens at the previous week's
// close, a week nobody filled in carries the balance forward, and the period
// figures cover only the requested weeks.
func TestDerive(t *testing.T) {
	entries := []weekly.Entry{
		{Week: "2026-W44", Inflow: yuan(1_000), Gain: yuan(10)},
		// W45 is missing on purpose: a skipped week must carry the balance.
		{Week: "2026-W46", Outflow: yuan(200), Gain: yuan(12)},
	}
	derivation, err := weekly.Derive(yuan(10_000), entries, "2026-W43", "2026-W46", "2026-W46")
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}

	// Four weeks: W43 (from the opening date), W44, the empty W45 and W46.
	if len(derivation.Rows) != 4 {
		t.Fatalf("derivation has %d rows, want 4", len(derivation.Rows))
	}
	want := []struct {
		week    weekly.Week
		opening int64
		inflow  int64
		outflow int64
		gain    int64
		closing int64
		hasRow  bool
	}{
		{week: "2026-W43", opening: yuan(10_000), closing: yuan(10_000)},
		{week: "2026-W44", opening: yuan(10_000), inflow: yuan(1_000), gain: yuan(10), closing: yuan(11_010), hasRow: true},
		{week: "2026-W45", opening: yuan(11_010), closing: yuan(11_010)},
		{week: "2026-W46", opening: yuan(11_010), outflow: yuan(200), gain: yuan(12), closing: yuan(10_822), hasRow: true},
	}
	for index, tt := range want {
		row := derivation.Rows[index]
		if row.Week != tt.week || row.Opening != tt.opening || row.Inflow != tt.inflow ||
			row.Outflow != tt.outflow || row.Gain != tt.gain || row.Closing != tt.closing ||
			row.HasEntry != tt.hasRow {
			t.Fatalf("row %d = %+v, want week %s opening %d inflow %d outflow %d gain %d closing %d hasEntry %v",
				index, row, tt.week, tt.opening, tt.inflow, tt.outflow, tt.gain, tt.closing, tt.hasRow)
		}
	}

	// The weekly returns: W44 has 10 over 10000 + 500 = 10500, so 10 bp;
	// W46 has 12 over 11010 − 100 = 10910, so 11 bp.
	if got := derivation.Rows[1].ReturnBp; got != 10 {
		t.Fatalf("W44 return = %d bp, want 10", got)
	}
	if got := derivation.Rows[2].ReturnBp; got != 0 {
		t.Fatalf("the empty week's return = %d bp, want 0", got)
	}
	if got := derivation.Rows[3].ReturnBp; got != 11 {
		t.Fatalf("W46 return = %d bp, want 11", got)
	}
}

// The period figures open at the close of the week before the period, count the
// money moved inside it and chain only the weeks that carry an entry.
func TestDerivePeriodFigures(t *testing.T) {
	entries := []weekly.Entry{
		{Week: "2026-W40", Inflow: yuan(1_000), Gain: yuan(100)},
		{Week: "2026-W41", Gain: yuan(50)},
		{Week: "2026-W42", Gain: -yuan(30)},
		{Week: "2026-W43", Gain: yuan(20)},
		{Week: "2026-W44", Gain: yuan(10)},
	}
	// The account opens in W39 with 10,000.
	derivation, err := weekly.Derive(yuan(10_000), entries, "2026-W39", "2026-W41", "2026-W44")
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}

	period := derivation.Period
	if period.Opening != yuan(11_100) {
		t.Fatalf("period opening = %d, want %d (W40's close)", period.Opening, yuan(11_100))
	}
	if period.Inflow != 0 || period.Outflow != 0 || period.NetInflow != 0 {
		t.Fatalf("flows = %d/%d/%d, want none inside the period",
			period.Inflow, period.Outflow, period.NetInflow)
	}
	if period.Gain != yuan(50) {
		t.Fatalf("period gain = %d, want %d", period.Gain, yuan(50))
	}
	if period.Closing != yuan(11_150) {
		t.Fatalf("period closing = %d, want %d", period.Closing, yuan(11_150))
	}
	if period.Weeks != 4 {
		t.Fatalf("period weeks = %d, want 4", period.Weeks)
	}
	// W41: 50 / 11100 = 0.45 %; W42: −30 / 11150 = −0.27 %;
	// W43: 20 / 11120 = 0.18 %; W44: 10 / 11140 = 0.09 %.
	wantReturns := []int64{45, -27, 18, 9}
	for index, row := range derivation.PeriodRows {
		if row.ReturnBp != wantReturns[index] {
			t.Fatalf("%s return = %d bp, want %d", row.Week, row.ReturnBp, wantReturns[index])
		}
	}
}

// The curve's series are cumulative over the period, and the balance minus the
// opening amount and the net contribution is the cumulative gain.
func TestDeriveCurve(t *testing.T) {
	entries := []weekly.Entry{
		{Week: "2026-W44", Inflow: yuan(1_000), Gain: yuan(100)},
		{Week: "2026-W45", Outflow: yuan(400), Gain: -yuan(50)},
	}
	derivation, err := weekly.Derive(yuan(10_000), entries, "2026-W44", "2026-W44", "2026-W45")
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	if len(derivation.Curve) != 2 {
		t.Fatalf("curve has %d points, want 2", len(derivation.Curve))
	}
	first, second := derivation.Curve[0], derivation.Curve[1]
	if first.CumulativeIn != yuan(1_000) || first.CumulativeOut != 0 || first.CumulativeNet != yuan(1_000) {
		t.Fatalf("W44 inflow series = %+v", first)
	}
	if first.Closing != yuan(11_100) || first.CumulativeGain != yuan(100) {
		t.Fatalf("W44 closes at %d with a gain of %d, want %d and %d",
			first.Closing, first.CumulativeGain, yuan(11_100), yuan(100))
	}
	if second.CumulativeIn != yuan(1_000) || second.CumulativeOut != yuan(400) {
		t.Fatalf("W45 cumulative flows = %d/%d", second.CumulativeIn, second.CumulativeOut)
	}
	if second.CumulativeNet != yuan(600) {
		t.Fatalf("W45 net inflow = %d, want %d", second.CumulativeNet, yuan(600))
	}
	// 10,650 − 10,000 − 600 = 50.
	if second.Closing != yuan(10_650) || second.CumulativeGain != yuan(50) {
		t.Fatalf("W45 closes at %d with a gain of %d, want %d and %d",
			second.Closing, second.CumulativeGain, yuan(10_650), yuan(50))
	}
	if second.ShortLabel != "W45" || second.Label != "2026年第45周" {
		t.Fatalf("W45 labels = %q/%q", second.Label, second.ShortLabel)
	}
}

// An account with no entries still reports its opening amount, so the page has a
// starting balance the moment an account is created.
func TestDeriveWithoutEntries(t *testing.T) {
	derivation, err := weekly.Derive(yuan(8_000), nil, "", "2026-W44", "2026-W46")
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	if len(derivation.Rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(derivation.Rows))
	}
	for _, row := range derivation.Rows {
		if row.Opening != yuan(8_000) || row.Closing != yuan(8_000) || row.ReturnBp != 0 {
			t.Fatalf("%s = %+v, want a flat 8,000", row.Week, row)
		}
	}
	if derivation.HasLatest {
		t.Fatal("a week nobody filled in is not a latest entry")
	}
	if derivation.Period.Weeks != 0 {
		t.Fatalf("period = %+v, want no weeks", derivation.Period)
	}
	if derivation.Period.Opening != yuan(8_000) || derivation.Period.Closing != yuan(8_000) {
		t.Fatalf("period opens at %d and closes at %d, want 8,000 both",
			derivation.Period.Opening, derivation.Period.Closing)
	}
}
