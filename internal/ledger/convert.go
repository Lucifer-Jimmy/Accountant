package ledger

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"accountant/internal/fx"
	"accountant/internal/store/sqlcdb"
)

// timeNow is replaced in tests, so period checks do not depend on today.
var timeNow = time.Now

// maskedAccountNo is the only accepted account-number form.
var maskedAccountNo = regexp.MustCompile(`^([0-9A-Za-z]{4})?\*{4}[0-9A-Za-z]{4}$`)

// currencyPattern is an ISO 4217 code.
var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// maxNameRunes bounds an account name; the form message uses the same limit.
const maxNameRunes = 40

func utf8Len(s string) int { return utf8.RuneCountInString(s) }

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

func nullString(value string) sql.NullString {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: trimmed, Valid: true}
}

func nullInt(value int64) sql.NullInt64 {
	return sql.NullInt64{Int64: value, Valid: true}
}

// accountFromRow turns a stored row into the type that crosses to the frontend.
func accountFromRow(row sqlcdb.Account) Account {
	account := Account{
		ID:              row.ID,
		Name:            row.Name,
		AccountType:     AccountType(row.AccountType),
		Currency:        row.Currency,
		OpeningKind:     OpeningKind(row.OpeningKind),
		StartPeriod:     row.StartPeriod,
		EndPeriod:       row.EndPeriod.String,
		BucketID:        row.BucketID.Int64,
		Institution:     row.Institution.String,
		AccountNoMasked: row.AccountNoMasked.String,
		Note:            row.Note.String,
	}
	if row.DefaultContribution.Valid {
		account.HasDefaultContribution = true
		account.DefaultContribution = row.DefaultContribution.Int64
	}
	if row.AnnualRateBp.Valid {
		account.HasAnnualRate = true
		account.AnnualRateBp = row.AnnualRateBp.Int64
	}
	if row.PurchasePrice.Valid {
		account.HasPurchasePrice = true
		account.PurchasePrice = row.PurchasePrice.Int64
	}
	account.PurchasePeriod = row.PurchasePeriod.String
	if row.BaseValue.Valid && row.BasePeriod.Valid && row.DepreciationMethod.Valid {
		account.HasDepreciation = true
		account.Depreciation = Depreciation{
			Method:         DepreciationMethod(row.DepreciationMethod.String),
			BaseValue:      row.BaseValue.Int64,
			BasePeriod:     row.BasePeriod.String,
			RateBp:         row.DepreciationRateBp.Int64,
			PurchasePeriod: row.PurchasePeriod.String,
		}
	}
	return account
}

// balanceOf unpacks a stored snapshot into the row's recorded amounts.
func balanceOf(snapshot sqlcdb.MonthlyBalance) (balance int64, source BalanceSource, netContribution int64, hasNetContribution bool, earnings int64, hasEarnings bool, disposal int64, note string) {
	balance = snapshot.Balance
	source = BalanceSource(snapshot.BalanceSource)
	if snapshot.NetContribution.Valid {
		netContribution, hasNetContribution = snapshot.NetContribution.Int64, true
	}
	if snapshot.Earnings.Valid {
		earnings, hasEarnings = snapshot.Earnings.Int64, true
	}
	if snapshot.DisposalPrice.Valid {
		disposal = snapshot.DisposalPrice.Int64
	}
	note = snapshot.Note.String
	return
}

// asOfOf returns the day the user read a balance off their app.
func asOfOf(snapshot sqlcdb.MonthlyBalance) string {
	return snapshot.AsOf.String
}

// rateMap turns stored rates into the currency → rate map the derivation needs.
func rateMap(rows []sqlcdb.FxRate) map[string]string {
	rates := make(map[string]string, len(rows))
	for _, row := range rows {
		rates[row.Currency] = row.Rate
	}
	return rates
}

// periodOf checks that period is a "YYYY-MM" month that has already started
// and returns it unchanged.
func periodOf(period fx.Period) (fx.Period, error) {
	ahead, err := fx.MonthsBetween(currentPeriod(), period)
	if err != nil {
		return "", err
	}
	if ahead > 0 {
		return "", ErrPeriodInFuture
	}
	return period, nil
}
