package weekly_test

import (
	"testing"

	"accountant/internal/weekly"
)

// yuan turns a yuan amount into the hundredths every stored amount uses.
func yuan(amount int64) int64 { return amount * 100 }

// Closing: net_inflow = inflow − outflow and
// closing = opening + net_inflow + gain.
func TestClosing(t *testing.T) {
	tests := []struct {
		name      string
		opening   int64
		inflow    int64
		outflow   int64
		gain      int64
		wantClose int64
		wantNet   int64
	}{
		{
			name:    "docs worked example: 10,000 plus 2,000 in and 120 gained",
			opening: yuan(10_000), inflow: yuan(2_000), outflow: 0, gain: yuan(120),
			wantClose: yuan(12_120), wantNet: yuan(2_000),
		},
		{
			name:    "money taken out",
			opening: yuan(10_000), inflow: 0, outflow: yuan(500), gain: -yuan(300),
			wantClose: yuan(9_200), wantNet: -yuan(500),
		},
		{
			name:    "in and out the same week nets out",
			opening: yuan(1_000), inflow: yuan(800), outflow: yuan(800), gain: 0,
			wantClose: yuan(1_000), wantNet: 0,
		},
		{
			name:    "an empty week carries the balance",
			opening: yuan(5_000), inflow: 0, outflow: 0, gain: 0,
			wantClose: yuan(5_000), wantNet: 0,
		},
		{
			name:    "cents do not drift",
			opening: 100_001, inflow: 2, outflow: 1, gain: 3,
			wantClose: 100_005, wantNet: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			closing, netInflow := weekly.Closing(tt.opening, tt.inflow, tt.outflow, tt.gain)
			if closing != tt.wantClose {
				t.Fatalf("Closing() = %d, want %d", closing, tt.wantClose)
			}
			if netInflow != tt.wantNet {
				t.Fatalf("net inflow = %d, want %d", netInflow, tt.wantNet)
			}
		})
	}
}

// WeeklyReturn is gain / (opening + net_inflow/2) in basis points, 0 when the
// denominator is not positive.
func TestWeeklyReturn(t *testing.T) {
	tests := []struct {
		name      string
		opening   int64
		netInflow int64
		gain      int64
		want      int64
	}{
		{
			// 120 / 11,000 = 1.0909 %, rounded half away from zero.
			name:    "docs worked example: 120 over 10,000 + 2,000/2 is 1.09 %",
			opening: yuan(10_000), netInflow: yuan(2_000), gain: yuan(120),
			want: 109,
		},
		{
			// Without the half weight it would read 120 / 10,000 = 1.20 %.
			name:    "without the half weight it would read 1.20 %",
			opening: yuan(10_000), netInflow: 0, gain: yuan(120),
			want: 120,
		},
		{
			name:    "a week with no money at work has no rate",
			opening: 0, netInflow: 0, gain: yuan(50),
			want: 0,
		},
		{
			name:    "a negative base is not a rate",
			opening: -yuan(100), netInflow: 0, gain: yuan(10),
			want: 0,
		},
		{
			// 10 / 500 = 2.00 %: only half the 1,000 was at work.
			name:    "zero opening with an inflow counts half the inflow",
			opening: 0, netInflow: yuan(1_000), gain: yuan(10),
			want: 200,
		},
		{
			name:    "a loss is negative",
			opening: yuan(10_000), netInflow: 0, gain: -yuan(250),
			want: -250,
		},
		{
			// 90 / (10,000 − 1,000) = 1.00 %.
			name:    "an outflow lowers the base",
			opening: yuan(10_000), netInflow: -yuan(2_000), gain: yuan(90),
			want: 100,
		},
		{
			// 1 / 300,000 yuan = 0.000033 bp, which rounds to nothing.
			name:    "rounding is half away from zero",
			opening: yuan(3_000), netInflow: 0, gain: 1,
			want: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := weekly.WeeklyReturn(tt.opening, tt.netInflow, tt.gain); got != tt.want {
				t.Fatalf("WeeklyReturn(%d, %d, %d) = %d, want %d",
					tt.opening, tt.netInflow, tt.gain, got, tt.want)
			}
		})
	}
}

// PeriodReturn is the range's Modified Dietz: gain / (opening + net_inflow / 2).
func TestPeriodReturn(t *testing.T) {
	tests := []struct {
		name      string
		opening   int64
		closing   int64
		netInflow int64
		want      int64
		wantOK    bool
	}{
		// (12,120 − 10,000 − 2,000) / (10,000 + 1,000) = 1.09 %.
		{name: "docs example with an inflow", opening: yuan(10_000), closing: yuan(12_120), netInflow: yuan(2_000), want: 109, wantOK: true},
		{name: "no flow reduces to gain over opening", opening: yuan(10_000), closing: yuan(10_120), netInflow: 0, want: 120, wantOK: true},
		// 90 / (10,000 − 1,000) = 1.00 %.
		{name: "an outflow lowers the base", opening: yuan(10_000), closing: yuan(8_090), netInflow: -yuan(2_000), want: 100, wantOK: true},
		{name: "a loss is negative", opening: yuan(10_000), closing: yuan(9_000), netInflow: 0, want: -1000, wantOK: true},
		{name: "no money at work", opening: 0, closing: 0, netInflow: 0, want: 0, wantOK: false},
		{name: "a negative base is not a rate", opening: -yuan(100), closing: -yuan(90), netInflow: 0, want: 0, wantOK: false},
		// 1 cent over 200 yuan is 0.5 bp, which rounds half away from zero.
		{name: "rounding is half away from zero", opening: yuan(200), closing: yuan(200) + 1, netInflow: 0, want: 1, wantOK: true},
		// A ratio past 1000 times the money at work is a data error.
		{name: "a wild ratio is refused", opening: 100, closing: 10_000_100, netInflow: 0, want: 0, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := weekly.PeriodReturn(tt.opening, tt.closing, tt.netInflow)
			if ok != tt.wantOK || got != tt.want {
				t.Fatalf("PeriodReturn(%d, %d, %d) = %d (ok=%v), want %d (ok=%v)",
					tt.opening, tt.closing, tt.netInflow, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
