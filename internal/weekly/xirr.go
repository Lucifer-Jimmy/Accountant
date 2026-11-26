package weekly

import (
	"math"
	"time"
)

// Flow is one dated cash flow in hundredths of CNY: money paid in is negative,
// money received is positive.
type Flow struct {
	Date   time.Time
	Amount int64
}

// The bracket a solved annual rate must stay inside: from just above −100 % to
// +100000 % a year, and the same +100000 % as the outward guard, in basis points.
const (
	minRate   = -0.999999
	maxRate   = 1000.0
	maxXirrBP = 10_000_000
)

// XIRR solves Σ amountᵢ / (1 + r)^(daysᵢ / 365) = 0 for the annual rate r and
// returns it in basis points.
//
// It reports false when the flows cannot produce a rate: no money in one
// direction, everything on one date, no change of sign, or a root outside
// −100 % to +100000 % a year. Floats are used inside the solver only; every
// amount and the result stay integer.
func XIRR(flows []Flow) (int64, bool) {
	dated := make([]Flow, 0, len(flows))
	var hasIn, hasOut bool
	first, last := time.Time{}, time.Time{}
	for _, flow := range flows {
		if flow.Amount == 0 {
			continue
		}
		if flow.Amount < 0 {
			hasOut = true
		} else {
			hasIn = true
		}
		if first.IsZero() || flow.Date.Before(first) {
			first = flow.Date
		}
		if last.IsZero() || flow.Date.After(last) {
			last = flow.Date
		}
		dated = append(dated, flow)
	}
	if !hasIn || !hasOut || last.Equal(first) {
		return 0, false
	}

	npv := func(rate float64) float64 {
		sum := 0.0
		for _, flow := range dated {
			years := flow.Date.Sub(first).Hours() / 24 / 365
			sum += float64(flow.Amount) / math.Pow(1+rate, years)
		}
		return sum
	}

	// Bracket the root between −100 % and a high rate, doubling until the sign
	// changes or the ceiling is reached.
	low, high := minRate, 1.0
	lowValue, highValue := npv(low), npv(high)
	for lowValue*highValue > 0 {
		if high >= maxRate {
			return 0, false
		}
		high = math.Min(high*2, maxRate)
		highValue = npv(high)
	}

	// Bisection: 200 steps or a rate interval of 1e-12, whichever comes first.
	for step := 0; step < 200 && high-low > 1e-12; step++ {
		middle := (low + high) / 2
		middleValue := npv(middle)
		if lowValue*middleValue <= 0 {
			high = middle
		} else {
			low = middle
			lowValue = middleValue
		}
	}
	rate := (low + high) / 2
	basisPoints := int64(math.Round(rate * 10_000))
	if basisPoints < -maxXirrBP || basisPoints > maxXirrBP {
		return 0, false
	}
	return basisPoints, true
}
