// Package report computes the reference metrics and chart data from the
// monthly series.
//
// The arithmetic is pure functions over ledger data, tested without a
// database. The Wails service (service.go) only loads the series and hands it
// over.
package report

import (
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"accountant/internal/ledger"
)

// maxBp bounds a ratio that would otherwise overflow when scaled to basis
// points: a ratio above 1000 (100,000 %) is a data error, not a metric.
const maxBp = 1000 * 10_000

// precision is the decimal precision for fractional powers and roots.
const precision = 24

// ErrNotEnoughData reports a metric that needs a month or history it lacks.
var ErrNotEnoughData = errors.New("数据不足")

// ratioBp converts a numerator and denominator into basis points, rounding
// half away from zero. A non-positive denominator yields ErrNotEnoughData.
func ratioBp(numerator, denominator int64) (int64, error) {
	if denominator <= 0 {
		return 0, fmt.Errorf("%w：分母为 0", ErrNotEnoughData)
	}
	value := decimal.New(numerator, 0).
		Mul(decimal.NewFromInt(10_000)).
		Div(decimal.New(denominator, 0)).
		Round(0)
	if value.Abs().GreaterThan(decimal.NewFromInt(maxBp)) {
		return 0, fmt.Errorf("%w：比例超出合理范围", ErrNotEnoughData)
	}
	return value.IntPart(), nil
}

// MonthlyReturn is one account's return for one month by Modified Dietz:
// (V1 − V0 − C) / (V0 + C/2), where C is the net contribution in CNY.
// Cash-management accounts use their reported earnings over the average
// balance instead, because their contribution is unknown.
//
// It returns basis points, so gains and losses compare without floating point.
// A month whose denominator is not positive has no meaningful return and is
// reported as ErrNotEnoughData; the caller leaves it out of the chain.
func MonthlyReturn(row ledger.Row) (int64, error) {
	accountType := row.Account.AccountType
	if !accountType.IsInvestment() && !accountType.TakesEarnings() {
		return 0, fmt.Errorf("%w：账户不计算收益率", ErrNotEnoughData)
	}
	if !row.HasPrev {
		return 0, fmt.Errorf("%w：账户还没有上月余额", ErrNotEnoughData)
	}
	opening := row.PrevNetWorthCNY
	closing := row.BalanceCNY
	if accountType.TakesEarnings() {
		average := (opening + closing) / 2
		return ratioBp(row.EarningsCNY, average)
	}
	contribution := row.NetContributionCNY
	// (closing − opening − C) / (opening + C/2), in basis points.
	weighted := opening + contribution/2
	gain := closing - opening - contribution
	return ratioBp(gain, weighted)
}

// ChainMonthly compounds monthly returns, given in basis points, into one
// period return: ∏(1 + r) − 1.
func ChainMonthly(returns []int64) (int64, error) {
	if len(returns) == 0 {
		return 0, ErrNotEnoughData
	}
	one := decimal.NewFromInt(10_000)
	factor := decimal.NewFromInt(1)
	for _, returnBp := range returns {
		factor = factor.Mul(one.Add(decimal.NewFromInt(returnBp)).Div(one))
	}
	return factor.Sub(decimal.NewFromInt(1)).Mul(one).Round(0).IntPart(), nil
}

// Annualize turns a chain of compound returns over months into a yearly rate:
// (1 + r)^(12/months) − 1. Fewer than twelve months are extrapolated, and the
// result says how many months it is based on.
func Annualize(chainBp int64, months int) (int64, error) {
	if months <= 0 {
		return 0, ErrNotEnoughData
	}
	one := decimal.NewFromInt(10_000)
	growth := one.Add(decimal.NewFromInt(chainBp)).Div(one)
	if !growth.IsPositive() {
		return 0, fmt.Errorf("%w：累计收益小于 −100%%", ErrNotEnoughData)
	}
	logarithm, err := growth.Ln(precision)
	if err != nil {
		return 0, err
	}
	exponent := decimal.NewFromInt(12).Div(decimal.NewFromInt(int64(months)))
	factor, err := logarithm.Mul(exponent).ExpHullAbrham(precision)
	if err != nil {
		return 0, err
	}
	return factor.Sub(decimal.NewFromInt(1)).Mul(one).Round(0).IntPart(), nil
}
