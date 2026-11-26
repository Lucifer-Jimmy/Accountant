// Package money converts between amounts typed by the user and int64 cents.
//
// Every amount is stored and computed as int64 cents; floating point is never
// used for money. The frontend sends amounts as strings; Parse turns them into
// cents.
package money

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/shopspring/decimal"
)

// MaxAbsCents bounds a single parsed amount to ±10 trillion yuan. It is far
// below the int64 limit, so adding up many amounts cannot overflow.
const MaxAbsCents int64 = 1_000_000_000_000_000

// Errors returned by Parse. Their text is shown to the user, so it is Chinese.
var (
	ErrEmpty     = errors.New("请输入金额")
	ErrFormat    = errors.New("金额格式不正确，请输入数字，例如 1234.56")
	ErrPrecision = errors.New("金额最多保留两位小数")
	ErrRange     = errors.New("金额超出允许范围")
)

// amountPattern accepts an optional sign and plain digits with an optional
// decimal point. It rejects exponents such as "1e5", which decimal would accept.
var amountPattern = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)$`)

var maxAbs = decimal.NewFromInt(MaxAbsCents)

// Parse converts a user-entered amount into cents.
//
// It accepts what people type: "1234.5", "¥1,234.50", full-width digits
// ("１２３４．５") and the Chinese full stop as a decimal point ("12。5"). A
// sign is allowed; callers decide whether a negative amount makes sense.
// Trailing zeros beyond two decimals are fine ("1.230"), but any other third
// decimal is an error, because silently rounding money would hide a typo.
func Parse(s string) (int64, error) {
	s = normalize(s)
	if s == "" {
		return 0, ErrEmpty
	}
	if !amountPattern.MatchString(s) {
		return 0, ErrFormat
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return 0, ErrFormat
	}
	cents := d.Shift(2)
	if !cents.IsInteger() {
		return 0, ErrPrecision
	}
	if cents.Abs().GreaterThan(maxAbs) {
		return 0, ErrRange
	}
	return cents.IntPart(), nil
}

// Format renders cents as a plain decimal with two places: 123450 → "1234.50",
// -5 → "-0.05". It is the inverse of Parse, for input fields and exports.
// On-screen display (currency sign, digit grouping) is done by the frontend.
func Format(cents int64) string {
	return decimal.New(cents, -2).StringFixed(2)
}

// ErrRate reports an exchange rate that is not a positive decimal string.
var ErrRate = errors.New("汇率格式不正确")

// Convert multiplies an amount in the account's currency by a rate — CNY per
// one unit of that currency — and rounds half away from zero to the cent. The
// whole conversion runs in decimal; only the result is rounded.
func Convert(cents int64, rate string) (int64, error) {
	r, err := decimal.NewFromString(rate)
	if err != nil || !r.IsPositive() {
		return 0, fmt.Errorf("%w：%q", ErrRate, rate)
	}
	converted := decimal.New(cents, -2).Mul(r).Shift(2).Round(0)
	if converted.Abs().GreaterThan(maxAbs) {
		return 0, ErrRange
	}
	return converted.IntPart(), nil
}

// normalize trims the input, maps full-width characters to ASCII, and drops
// currency signs, thousands separators and spaces.
func normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r >= '０' && r <= '９':
			b.WriteRune('0' + (r - '０'))
		case r == '．' || r == '。':
			b.WriteRune('.')
		case r == '－':
			b.WriteRune('-')
		case r == '＋':
			b.WriteRune('+')
		case r == ',' || r == '，' || r == '¥' || r == '￥' || r == ' ' || r == '　':
			// Thousands separators, currency signs and spaces carry no value.
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
