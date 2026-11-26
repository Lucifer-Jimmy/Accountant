package weekly_test

import (
	"math"
	"testing"
	"time"

	"accountant/internal/weekly"
)

// day shifts a base date by whole days.
func day(base time.Time, n int) time.Time { return base.AddDate(0, 0, n) }

func TestXIRR(t *testing.T) {
	base := time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		flows  []weekly.Flow
		want   int64
		wantOK bool
	}{
		// 11,000 / 10,000 − 1 over exactly one year.
		{name: "one year of 10 %", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(10_000)},
			{Date: day(base, 365), Amount: yuan(11_000)},
		}, want: 1000, wantOK: true},
		// 1.1^(365/730) − 1 = 4.88 %.
		{name: "two years halve the rate", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(10_000)},
			{Date: day(base, 730), Amount: yuan(11_000)},
		}, want: 488, wantOK: true},
		{name: "a loss is negative", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(10_000)},
			{Date: day(base, 365), Amount: yuan(9_000)},
		}, want: -1000, wantOK: true},
		{name: "one flow cannot have a rate", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(10_000)},
		}, want: 0, wantOK: false},
		{name: "all outflows have no rate", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(1_000)},
			{Date: day(base, 30), Amount: -yuan(1_000)},
		}, want: 0, wantOK: false},
		{name: "flows on one date cancel", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(1_000)},
			{Date: day(base, 0), Amount: yuan(1_000)},
		}, want: 0, wantOK: false},
		// A 50,000 % year is inside the documented window and must be reported.
		{name: "a huge but representable root", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -1},
			{Date: day(base, 365), Amount: 501},
		}, want: 5_000_000, wantOK: true},
		// A root past +100000 % is a data error, not an answer.
		{name: "an absurd root is refused", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -1},
			{Date: day(base, 365), Amount: 3_000_000_000},
		}, want: 0, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := weekly.XIRR(tt.flows)
			if ok != tt.wantOK {
				t.Fatalf("XIRR ok = %v, want %v (rate %d)", ok, tt.wantOK, got)
			}
			if ok && (got < tt.want-2 || got > tt.want+2) {
				t.Fatalf("XIRR = %d bp, want %d ± 2", got, tt.want)
			}
		})
	}
}

// A flow whose solution is known by construction, with dates out of order.
func TestXIRRMultipleFlows(t *testing.T) {
	base := time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC)
	// At 10 % a year: 10,000 for 400 days and 5,000 for 300 days.
	final := 10_000*math.Pow(1.10, 400.0/365) + 5_000*math.Pow(1.10, 300.0/365)
	flows := []weekly.Flow{
		{Date: day(base, 400), Amount: int64(math.Round(final * 100))},
		{Date: day(base, 100), Amount: -yuan(5_000)},
		{Date: day(base, 0), Amount: -yuan(10_000)},
	}
	got, ok := weekly.XIRR(flows)
	if !ok || got < 995 || got > 1005 {
		t.Fatalf("XIRR = %d (ok=%v), want 1000 ± 5", got, ok)
	}
}
