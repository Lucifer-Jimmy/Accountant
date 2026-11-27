package fx_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"accountant/internal/fx"
	"accountant/internal/ledger"
	"accountant/internal/store"
)

var quietLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// fakeProvider stands in for Frankfurter: every currency it knows answers with
// the given rate and the period's 30th as the ECB day.
type fakeProvider struct {
	rates map[string]string
	calls [][]string
}

func (f *fakeProvider) Rates(_ context.Context, period fx.Period, currencies []string) []fx.Result {
	f.calls = append(f.calls, append([]string(nil), currencies...))
	results := make([]fx.Result, 0, len(currencies))
	for _, currency := range currencies {
		rate, ok := f.rates[currency]
		if !ok {
			results = append(results, fx.Result{Currency: currency, Err: errors.New("没有这个汇率")})
			continue
		}
		results = append(results, fx.Result{
			Currency:  currency,
			Rate:      rate,
			RateDate:  period + "-30",
			FetchedAt: period + "-30 10:00:00",
		})
	}
	return results
}

// newServices opens a real store and wires the rates and the monthly records to
// it, so the tests cover the queries and the round trip as well.
func newServices(t *testing.T) (*fx.Service, *ledger.Service, *fakeProvider) {
	t.Helper()
	paths := store.NewPaths(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), paths, quietLogger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	provider := &fakeProvider{rates: map[string]string{}}
	return fx.NewService(st, provider, nil), ledger.NewService(st, nil), provider
}

func openAccount(t *testing.T, monthly *ledger.Service, name, accountType, currency string) {
	t.Helper()
	if _, err := monthly.CreateAccount(context.Background(), ledger.AccountInput{
		Name: name, AccountType: accountType, Currency: currency,
		OpeningKind: "existing", StartPeriod: "2026-10",
	}); err != nil {
		t.Fatalf("CreateAccount(%s): %v", name, err)
	}
}

// Refetch replaces the ECB rates and keeps the ones the user typed, reporting
// the kept ones as skipped.
func TestRefetchKeepsManualRates(t *testing.T) {
	service, monthly, provider := newServices(t)
	ctx := context.Background()
	openAccount(t, monthly, "美股账户", "fund", "USD")
	openAccount(t, monthly, "港股账户", "stock", "HKD")

	if err := service.SetRate(ctx, "2026-10", "USD", "7.0000"); err != nil {
		t.Fatalf("SetRate: %v", err)
	}
	provider.rates["HKD"] = "0.9100"
	if fetched, err := service.Fetch(ctx, "2026-10", []string{"HKD"}); err != nil || len(fetched.Saved) != 1 {
		t.Fatalf("Fetch = %+v, %v", fetched, err)
	}

	provider.rates["USD"] = "7.2000"
	provider.rates["HKD"] = "0.9200"
	result, err := service.Refetch(ctx, "2026-10", false)
	if err != nil {
		t.Fatalf("Refetch: %v", err)
	}
	if len(result.Skipped) != 1 || result.Skipped[0] != "USD" {
		t.Fatalf("skipped = %v, want [USD]", result.Skipped)
	}
	rows, err := service.Rates(ctx, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	byCurrency := make(map[string]fx.RateRow, len(rows))
	for _, row := range rows {
		byCurrency[row.Currency] = row
	}
	if usd := byCurrency["USD"]; usd.Rate != "7.0000" || usd.Source != fx.SourceManual {
		t.Errorf("USD = %+v, want the hand-typed 7.0000", usd)
	}
	if hkd := byCurrency["HKD"]; hkd.Rate != "0.9200" || hkd.Source != fx.SourceFrankfurter {
		t.Errorf("HKD = %+v, want the refetched 0.9200", hkd)
	}
}

// Fetch only fills what is missing; a saved rate never changes by itself.
func TestFetchLeavesSavedRatesAlone(t *testing.T) {
	service, monthly, provider := newServices(t)
	ctx := context.Background()
	openAccount(t, monthly, "美股账户", "fund", "USD")
	if err := service.SetRate(ctx, "2026-10", "USD", "7.0000"); err != nil {
		t.Fatalf("SetRate: %v", err)
	}
	provider.rates["USD"] = "7.2000"

	fetched, err := service.Fetch(ctx, "2026-10", []string{"USD"})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(fetched.Saved) != 0 || len(provider.calls) != 0 {
		t.Fatalf("Fetch saved %v and called %v, want neither", fetched.Saved, provider.calls)
	}
	rows, err := service.Rates(ctx, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Rate != "7.0000" {
		t.Fatalf("stored rate = %s, want the typed 7.0000", rows[0].Rate)
	}
}

// A refetch asked to overwrite replaces the hand-typed rate too, which is how
// the page lets the user hand a month back to the ECB rates.
func TestRefetchOverwritesManualWhenAsked(t *testing.T) {
	service, monthly, provider := newServices(t)
	ctx := context.Background()
	openAccount(t, monthly, "美股账户", "fund", "USD")
	if err := service.SetRate(ctx, "2026-10", "USD", "7.0000"); err != nil {
		t.Fatalf("SetRate: %v", err)
	}
	provider.rates["USD"] = "6.6602"

	result, err := service.Refetch(ctx, "2026-10", true)
	if err != nil {
		t.Fatalf("Refetch: %v", err)
	}
	if len(result.Skipped) != 0 || len(result.Saved) != 1 {
		t.Fatalf("result = %+v, want the manual rate replaced", result)
	}
	rows, err := service.Rates(ctx, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].Rate != "6.6602" || rows[0].Source != fx.SourceFrankfurter {
		t.Fatalf("stored rate = %+v, want the fetched 6.6602", rows[0])
	}
}
