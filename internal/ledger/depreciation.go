package ledger

import (
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"accountant/internal/fx"
)

// Depreciation describes a fixed asset's value rule.
//
// Values are computed in closed form from a base (BaseValue, BasePeriod), so
// no rounding error accumulates, and depreciation starts in the month after
// the base period.
type Depreciation struct {
	Method         DepreciationMethod `json:"method"`
	BaseValue      int64              `json:"baseValue"` // hundredths of the account's currency
	BasePeriod     fx.Period          `json:"basePeriod"`
	RateBp         int64              `json:"rateBp"` // annual rate in basis points, 15 % = 1500
	PurchasePeriod fx.Period          `json:"purchasePeriod"`
}

// ErrDepreciation reports a rule that cannot produce a value.
var ErrDepreciation = errors.New("折旧参数不正确")

// precision is the decimal precision of the declining-balance fractional
// power, enough that rounding to the cent is exact.
const precision = 28

// oneHundredPercent is 100 % in basis points.
const oneHundredPercent int64 = 10_000

// ValueAt returns the asset's automatic value in a period.
//
// With k months since the base period:
//
//	straight_line:    max(0, base − round(base × rate × k / 12))
//	declining_balance: round(base × (1 − rate)^(k / 12))
//
// The purchase month is the base period, so its value is the price itself.
func (d Depreciation) ValueAt(period fx.Period) (int64, error) {
	if !d.Method.Valid() {
		return 0, fmt.Errorf("%w：未知的折旧方式 %q", ErrDepreciation, d.Method)
	}
	if d.RateBp < 0 || d.RateBp > oneHundredPercent {
		return 0, fmt.Errorf("%w：年折旧率应在 0–100%% 之间", ErrDepreciation)
	}
	k, err := fx.MonthsBetween(d.BasePeriod, period)
	if err != nil {
		return 0, err
	}
	if k < 0 {
		// The asset is not owned yet.
		return 0, nil
	}
	base := decimal.New(d.BaseValue, 0)
	rate := decimal.New(d.RateBp, -4) // basis points → fraction
	switch d.Method {
	case DepreciationStraightLine:
		loss := base.Mul(rate).Mul(decimal.NewFromInt(int64(k))).Div(decimal.NewFromInt(12))
		value := base.Sub(loss.Round(0))
		if value.IsNegative() {
			return 0, nil
		}
		return value.IntPart(), nil
	case DepreciationDecliningBalance:
		if k == 0 {
			return d.BaseValue, nil
		}
		// (1 − rate)^(k/12) through a logarithm: decimal has no fractional pow.
		exponent := decimal.NewFromInt(int64(k)).Div(decimal.NewFromInt(12))
		kept := decimal.New(oneHundredPercent, -4).Sub(rate) // 1 − rate
		logKept, err := kept.Ln(precision)
		if err != nil {
			return 0, fmt.Errorf("%w：%v", ErrDepreciation, err)
		}
		factor, err := logKept.Mul(exponent).ExpHullAbrham(precision)
		if err != nil {
			return 0, fmt.Errorf("%w：%v", ErrDepreciation, err)
		}
		return base.Mul(factor).Round(0).IntPart(), nil
	default:
		return 0, fmt.Errorf("%w：未知的折旧方式 %q", ErrDepreciation, d.Method)
	}
}

// DefaultMethod returns the default method and annual rate for a fixed-asset
// type, or none for jewellery and collectibles, which do not depreciate.
func DefaultMethod(accountType AccountType) (DepreciationMethod, int64) {
	switch accountType {
	case TypeVehicle:
		return DepreciationDecliningBalance, 1500
	case TypeProperty, TypeParkingSpace:
		return DepreciationStraightLine, 200
	case TypeFixedAssetOther:
		return DepreciationStraightLine, 2000
	default:
		return "", 0
	}
}
