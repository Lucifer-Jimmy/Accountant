package weekly

import (
	"github.com/shopspring/decimal"
)

// The ledger works in basis points for every ratio and in hundredths of the
// account's currency for every amount, as the monthly side does. No float is
// used below.

// oneBP is 10000 basis points, one whole unit.
const oneBP int64 = 10_000

// maxRatioBP bounds a weekly return that would otherwise be a data error: a
// week cannot gain or lose more than 1000 times the money at work.
const maxRatioBP = 1000 * oneBP

// Closing works out the week's figures from the opening balance and what
// happened during the week:
//
//	net_inflow = inflow − outflow
//	closing    = opening + net_inflow + gain
//
// All four arguments are in hundredths of the account's currency. opening may
// be negative (an account opened with borrowed money), and every amount may be
// negative; nothing is clamped, because a closing balance the user cannot
// reconcile with the app would be worse than an odd-looking number.
func Closing(opening, inflow, outflow, gain int64) (closing, netInflow int64) {
	netInflow = inflow - outflow
	return opening + netInflow + gain, netInflow
}

// WeeklyReturn is the week's return in basis points, cash-weighted like the
// monthly Modified Dietz:
//
//	r = gain / (opening + net_inflow / 2)
//
// Half the net inflow sits in the denominator, so money that arrived mid-week
// is counted as if half of it had been invested all week; with no flow the
// formula reduces to gain / opening. The result is 0 when the denominator is
// not positive: an account with no money at work has no rate to report, and a
// rate over a zero or negative base would be meaningless.
//
// The rounding is half away from zero, as everywhere else in the app.
func WeeklyReturn(opening, netInflow, gain int64) int64 {
	// The money at work, doubled so an odd net inflow is not lost to integer
	// division: twice_weight = 2 × (opening + net_inflow/2) = 2 × opening + net_inflow.
	twiceWeight := 2*opening + netInflow
	if twiceWeight <= 0 {
		return 0
	}
	// gain / (twice_weight / 2) × 10000 = gain × 20000 / twice_weight
	value := decimal.New(gain, 0).
		Mul(decimal.NewFromInt(2 * oneBP)).
		Div(decimal.NewFromInt(twiceWeight)).
		Round(0)
	if value.Abs().GreaterThan(decimal.NewFromInt(maxRatioBP)) {
		return 0
	}
	return value.IntPart()
}

// PeriodReturn is a range's money-weighted return, Modified Dietz over the
// whole range: (closing − opening − net_inflow) / (opening + net_inflow/2), in
// basis points. Half the net inflow sits in the denominator, so money added
// mid-range is counted as if half of it had been invested throughout.
//
// It reports false when no money was at work, so the page shows no figure
// rather than 0.00 %, and when the ratio is a data error.
func PeriodReturn(opening, closing, netInflow int64) (int64, bool) {
	// The money at work, doubled so an odd net inflow is not lost to integer
	// division: twice_weight = 2 × (opening + net_inflow/2).
	twiceWeight := 2*opening + netInflow
	if twiceWeight <= 0 {
		return 0, false
	}
	gain := closing - opening - netInflow
	value := decimal.New(gain, 0).
		Mul(decimal.NewFromInt(2 * oneBP)).
		Div(decimal.NewFromInt(twiceWeight)).
		Round(0)
	if value.Abs().GreaterThan(decimal.NewFromInt(maxRatioBP)) {
		return 0, false
	}
	return value.IntPart(), true
}
