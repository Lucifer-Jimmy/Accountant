package ledger_test

import (
	"context"
	"strings"
	"testing"

	"accountant/internal/ledger"
)

// A type can change only within assets or within liabilities, and never to or
// from a fixed-asset type: anything else would flip the sign of the account's
// history or leave depreciation rows on an account that has no depreciation.
func TestClassChangeRules(t *testing.T) {
	service, _ := newService(t, nil)
	ctx := context.Background()
	for _, c := range []struct {
		from, to string
		allowed  bool
	}{
		{"bank_current", "fund", true},         // within assets
		{"fund", "stock", true},                // within assets
		{"credit_card", "mortgage", true},      // within liabilities
		{"property", "vehicle", true},          // within fixed assets
		{"bank_current", "bank_current", true}, // unchanged
		{"bank_current", "credit_card", false}, // asset becomes a liability
		{"fund", "mortgage", false},            // asset becomes a liability
		{"credit_card", "bank_current", false}, // liability becomes an asset
		{"bank_current", "property", false},    // into a fixed-asset type
		{"property", "bank_current", false},    // out of a fixed-asset type
	} {
		account := createAccount(t, service, ledger.AccountInput{
			Name: "账户-" + c.from + "-" + c.to, AccountType: c.from, Currency: "CNY",
			OpeningKind: "existing", StartPeriod: "2026-09",
			PurchasePrice: "1000.00", PurchasePeriod: "2026-09",
		})
		_, err := service.UpdateAccount(ctx, ledger.AccountInput{
			ID: account.ID, Name: account.Name, AccountType: c.to, Currency: "CNY",
			OpeningKind: "existing", StartPeriod: "2026-09",
			PurchasePrice: "1000.00", PurchasePeriod: "2026-09",
		})
		if c.allowed && err != nil {
			t.Errorf("%s → %s was refused: %v", c.from, c.to, err)
		}
		if !c.allowed && (err == nil || !strings.Contains(err.Error(), "类型")) {
			t.Errorf("%s → %s = %v, want a refusal about the type", c.from, c.to, err)
		}
	}
}
