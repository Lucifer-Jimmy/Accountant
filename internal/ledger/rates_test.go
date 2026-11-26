package ledger_test

// The month's rate lifecycle: a month with no stored rate carries last month's
// for reading, still asks the page to fetch its own, and stops carrying once
// its own rate is stored.

import (
	"context"
	"testing"

	"accountant/internal/fx"
	"accountant/internal/ledger"
)

func TestCarriedRateIsStillFetched(t *testing.T) {
	service, st := newService(t, nil)
	ctx := context.Background()
	account := createAccount(t, service, ledger.AccountInput{
		Name: "美股账户", AccountType: "fund", Currency: "USD",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	rates := fx.NewService(st, nil, nil)
	if err := rates.SetRate(ctx, "2026-09", "USD", "7.1000"); err != nil {
		t.Fatalf("SetRate: %v", err)
	}
	saveMonth(t, service, ledger.MonthInputView{Period: "2026-09", Rows: []ledger.RowInput{
		{AccountID: account.ID, Balance: "1000.00", NetContribution: "0"},
	}})

	view, err := service.Month(ctx, "2026-10")
	if err != nil {
		t.Fatalf("Month: %v", err)
	}
	if len(view.Rates) != 1 || !view.Rates[0].Carried || view.Rates[0].Rate != "7.1000" {
		t.Fatalf("rates = %+v, want the carried 7.1000", view.Rates)
	}
	if len(view.UnfetchedRates) != 1 || view.UnfetchedRates[0] != "USD" {
		t.Fatalf("unfetched = %v, want [USD]: the page must fetch this month's rate", view.UnfetchedRates)
	}
	if len(view.MissingRates) != 0 {
		t.Fatalf("missing = %v, want none: the carried rate keeps the month readable", view.MissingRates)
	}

	// Once this month's own rate is stored, nothing is carried and nothing is
	// fetched.
	if err := rates.SetRate(ctx, "2026-10", "USD", "7.2000"); err != nil {
		t.Fatalf("SetRate: %v", err)
	}
	view, err = service.Month(ctx, "2026-10")
	if err != nil {
		t.Fatalf("Month: %v", err)
	}
	if len(view.Rates) != 1 || view.Rates[0].Carried || view.Rates[0].Rate != "7.2000" {
		t.Fatalf("rates = %+v, want the stored 7.2000", view.Rates)
	}
	if len(view.UnfetchedRates) != 0 {
		t.Fatalf("unfetched = %v, want none", view.UnfetchedRates)
	}
}
