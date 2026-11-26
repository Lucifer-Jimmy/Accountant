package fx

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// localTimeLayout is the timestamp format stored in fx_rates.fetched_at; it
// matches the other local timestamps in the database.
const localTimeLayout = "2006-01-02 15:04:05"

// dateLayout is the format of a rate date from Frankfurter and of fx_rates.rate_date.
const dateLayout = "2006-01-02"

// validateRateDate checks the date Frankfurter reports: it must be a real date
// and not after the requested one. requestDate is LatestDate or "YYYY-MM-DD".
func validateRateDate(reported, requestDate string) (string, error) {
	if reported == "" {
		return "", fmt.Errorf("汇率响应中没有日期")
	}
	date, err := time.Parse(dateLayout, reported)
	if err != nil {
		return "", fmt.Errorf("汇率响应的日期 %q 无法识别", reported)
	}
	if requestDate != LatestDate {
		requested, err := time.Parse(dateLayout, requestDate)
		if err != nil {
			return "", fmt.Errorf("请求日期 %q 无法识别", requestDate)
		}
		if date.After(requested) {
			return "", fmt.Errorf("汇率响应的日期 %s 晚于请求的 %s", reported, requestDate)
		}
	}
	return reported, nil
}

// jsonNumber returns the decimal string of a JSON number. Rates are decoded
// with json.Number, never float64, so 0.00036857 keeps every digit.
func jsonNumber(raw json.RawMessage) (string, bool) {
	var number json.Number
	if err := json.Unmarshal(raw, &number); err != nil {
		return "", false
	}
	return number.String(), true
}

// validateRate accepts a positive decimal written without an exponent, which
// is how Frankfurter writes rates: 6.6713, 0.042137, 0.00036857.
func validateRate(rate string) error {
	d, err := decimal.NewFromString(rate)
	if err != nil {
		return fmt.Errorf("汇率 %q 不是有效的数字", rate)
	}
	if !d.IsPositive() {
		return fmt.Errorf("汇率 %q 必须大于 0", rate)
	}
	return nil
}

// nowTime is the clock; replaced in tests so a period's status is stable.
var nowTime = time.Now

// nowMonth returns the current month as "YYYY-MM".
func nowMonth() string { return nowTime().Format(periodLayout) }

// nullString turns an optional string into a database value.
func nullString(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}
