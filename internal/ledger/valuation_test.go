package ledger_test

// Jewellery and collectibles do not depreciate: their value is the user's own
// figure, carried forward unchanged until re-valued. Saving a month that holds
// one must not demand a depreciation rule, which these types never have.

import (
	"context"
	"testing"

	"accountant/internal/ledger"
)

func TestJewelleryCarriesForward(t *testing.T) {
	service, _ := newService(t, nil)
	ctx := context.Background()
	gold := createAccount(t, service, ledger.AccountInput{
		Name: "金条", AccountType: "jewelry", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
		PurchasePrice: "50000.00", PurchasePeriod: "2026-09",
	})

	// The first month records the user's valuation.
	saveMonth(t, service, ledger.MonthInputView{Period: "2026-09", Rows: []ledger.RowInput{
		{AccountID: gold.ID, Balance: "50000.00"},
	}})
	// The next month is saved without the row: the value carries forward, so the
	// month is not blocked and nothing moves.
	saveMonth(t, service, ledger.MonthInputView{Period: "2026-10"})
	view, err := service.Month(ctx, "2026-10")
	if err != nil {
		t.Fatalf("Month: %v", err)
	}
	if view.MissingCount != 0 {
		t.Fatalf("missing = %d, want 0: the carried value fills the month", view.MissingCount)
	}
	var row ledger.Row
	for _, candidate := range view.Rows {
		if candidate.Account.ID == gold.ID {
			row = candidate
		}
	}
	if row.Balance != yuan(50000) || row.BalanceSource != ledger.BalanceSourceManual {
		t.Fatalf("carried row = %d (%s), want 5,000,000 hundredths, manual", row.Balance, row.BalanceSource)
	}
	if row.DepreciationCNY != 0 || row.RevaluationCNY != 0 {
		t.Fatalf("depreciation %d revaluation %d, want 0 and 0", row.DepreciationCNY, row.RevaluationCNY)
	}

	// A new valuation is the whole change, as revaluation.
	saveMonth(t, service, ledger.MonthInputView{Period: "2026-11", Rows: []ledger.RowInput{
		{AccountID: gold.ID, Balance: "55000.00"},
	}})
	view, err = service.Month(ctx, "2026-11")
	if err != nil {
		t.Fatalf("Month: %v", err)
	}
	for _, candidate := range view.Rows {
		if candidate.Account.ID != gold.ID {
			continue
		}
		if candidate.Balance != yuan(55000) || candidate.BalanceSource != ledger.BalanceSourceRevaluation {
			t.Fatalf("re-valued row = %d (%s), want 5,500,000 hundredths, revaluation", candidate.Balance, candidate.BalanceSource)
		}
		if candidate.DepreciationCNY != 0 || candidate.RevaluationCNY != yuan(5000) {
			t.Fatalf("depreciation %d revaluation %d, want 0 and 500,000", candidate.DepreciationCNY, candidate.RevaluationCNY)
		}
	}
}
