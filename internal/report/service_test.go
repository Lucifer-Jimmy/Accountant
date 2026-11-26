package report_test

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"

	"accountant/internal/fx"
	"accountant/internal/ledger"
	"accountant/internal/report"
	"accountant/internal/store"
)

var quietLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// newReport opens a real database and wires the ledger and report services, so
// the test covers queries, derivation and metrics together.
func newReport(t *testing.T) (*ledger.Service, *report.Service, *store.Store) {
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
	monthly := ledger.NewService(st, nil)
	return monthly, report.NewService(monthly), st
}

func createAccount(t *testing.T, service *ledger.Service, in ledger.AccountInput) ledger.Account {
	t.Helper()
	account, err := service.CreateAccount(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateAccount(%q): %v", in.Name, err)
	}
	return account
}

// Two months with a savings account, an ETF and a loan: the metrics, trend,
// structure and health pages all read the same series.
func TestReportEndToEnd(t *testing.T) {
	monthly, reports, _ := newReport(t)
	ctx := context.Background()

	cash := createAccount(t, monthly, ledger.AccountInput{
		Name: "储蓄卡", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	etf := createAccount(t, monthly, ledger.AccountInput{
		Name: "ETF", AccountType: "fund", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	loan := createAccount(t, monthly, ledger.AccountInput{
		Name: "房贷", AccountType: "liability_other", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})

	for _, month := range []struct {
		period    string
		cash, etf string
		loan      string
	}{
		{"2026-09", "50000.00", "100000.00", "300000.00"},
		{"2026-10", "56000.00", "106000.00", "298000.00"},
	} {
		if _, err := monthly.SaveMonth(ctx, ledger.MonthInputView{
			Period: month.period,
			Rows: []ledger.RowInput{
				{AccountID: cash.ID, Balance: month.cash},
				{AccountID: etf.ID, Balance: month.etf, NetContribution: "5000.00"},
				{AccountID: loan.ID, Balance: month.loan},
			},
		}); err != nil {
			t.Fatalf("SaveMonth(%s): %v", month.period, err)
		}
	}

	metrics, err := reports.Metrics(ctx, "2026-10")
	if err != nil {
		t.Fatalf("Metrics: %v", err)
	}
	// October: 56,000 cash + 106,000 ETF − 298,000 loan = −136,000.
	if metrics.NetWorthCNY != -13600000 {
		t.Errorf("net worth = %d, want -13600000", metrics.NetWorthCNY)
	}
	if metrics.TotalLiabilitiesCNY != 29800000 {
		t.Errorf("liabilities = %d, want 29800000", metrics.TotalLiabilitiesCNY)
	}

	trend, err := reports.Trend(ctx)
	if err != nil {
		t.Fatalf("Trend: %v", err)
	}
	if len(trend) != 2 {
		t.Fatalf("trend has %d points, want 2", len(trend))
	}
	if trend[1].SavingsCNY != metrics.SavingsCNY {
		t.Errorf("trend savings %d does not match metrics %d", trend[1].SavingsCNY, metrics.SavingsCNY)
	}

	health, err := reports.Health(ctx, "2026-10")
	if err != nil {
		t.Fatalf("Health: %v", err)
	}
	// The table lists exactly debt to assets, the investment share and the
	// return.
	keys := make([]string, len(health.Items))
	for i, item := range health.Items {
		keys[i] = item.Key
	}
	if want := []string{"debt_to_asset", "investment_ratio", "return"}; !slices.Equal(keys, want) {
		t.Fatalf("health items = %v, want %v", keys, want)
	}
	// 298,000 owed against 162,000 of assets: the page shows a value and a
	// reference line, not a score.
	if health.Items[0].ValueBp != 18395 {
		t.Errorf("debt-to-asset = %+v, want 18395 bp", health.Items[0])
	}
	if !health.Items[2].HasValue {
		t.Errorf("return = %+v, want a value: the ETF has two months of history", health.Items[2])
	}

	months, err := reports.MonthOptions(ctx)
	if err != nil {
		t.Fatalf("MonthOptions: %v", err)
	}
	if len(months) != 2 || months[0] != "2026-09" || months[1] != "2026-10" {
		t.Errorf("MonthOptions = %v, want [2026-09 2026-10]", months)
	}
}

// A foreign account's return and balance are converted at the month's rate,
// and the report never uses floating point.
func TestReportForeignCurrency(t *testing.T) {
	monthly, reports, st := newReport(t)
	ctx := context.Background()
	usd := createAccount(t, monthly, ledger.AccountInput{
		Name: "美股", AccountType: "fund", Currency: "USD",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	rates := fx.NewService(st, nil, nil)
	for period, rate := range map[string]string{"2026-09": "7.0000", "2026-10": "7.2000"} {
		if err := rates.SetRate(ctx, period, "USD", rate); err != nil {
			t.Fatalf("SetRate(%s): %v", period, err)
		}
	}
	for _, month := range []struct{ period, balance string }{
		{"2026-09", "10000.00"},
		{"2026-10", "10000.00"},
	} {
		if _, err := monthly.SaveMonth(ctx, ledger.MonthInputView{
			Period: month.period,
			Rows:   []ledger.RowInput{{AccountID: usd.ID, Balance: month.balance, NetContribution: "0"}},
		}); err != nil {
			t.Fatalf("SaveMonth(%s): %v", month.period, err)
		}
	}
	metrics, err := reports.Metrics(ctx, "2026-10")
	if err != nil {
		t.Fatalf("Metrics: %v", err)
	}
	// 10,000 USD at 7.2 = 72,000 CNY; net worth moved only by the rate.
	if metrics.NetWorthCNY != 7200000 {
		t.Errorf("net worth = %d, want 7200000", metrics.NetWorthCNY)
	}
	if metrics.SavingsCNY != 0 {
		t.Errorf("savings = %d, want 0: a pure FX move is not saving", metrics.SavingsCNY)
	}
}
