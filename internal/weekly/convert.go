package weekly

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
)

// This file holds the small helpers the service shares: form normalisation and
// the nullable-column constructors.

// currencyPattern is an ISO 4217 code.
var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// normalizeCurrency checks an ISO 4217 code and writes it in capitals.
func normalizeCurrency(raw string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if code == "" {
		return "CNY", nil
	}
	if !currencyPattern.MatchString(code) {
		return "", errors.New("币种应为三个字母的代码，例如 CNY、USD、HKD")
	}
	return code, nil
}

// nullString stores a trimmed non-empty string, or NULL.
func nullString(value string) sql.NullString {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: trimmed, Valid: true}
}

// nullInt stores an amount that is always present but may be nullable in a
// column written by a seed.
func nullInt(value int64) sql.NullInt64 {
	return sql.NullInt64{Int64: value, Valid: true}
}
