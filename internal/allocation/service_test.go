package allocation_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"

	"accountant/internal/allocation"
	"accountant/internal/ledger"
	"accountant/internal/store"
)

var quietLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// newAllocation opens a real database and wires the ledger and allocation
// services, so the test covers queries, derivation and the algorithm together.
func newAllocation(t *testing.T) (*ledger.Service, *allocation.Service) {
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
	return monthly, allocation.NewService(st, monthly)
}

func createAccount(t *testing.T, service *ledger.Service, in ledger.AccountInput) ledger.Account {
	t.Helper()
	account, err := service.CreateAccount(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateAccount(%q): %v", in.Name, err)
	}
	return account
}

func saveMonth(t *testing.T, service *ledger.Service, period string, rows []ledger.RowInput) {
	t.Helper()
	if _, err := service.SaveMonth(context.Background(), ledger.MonthInputView{Period: period, Rows: rows}); err != nil {
		t.Fatalf("SaveMonth(%s): %v", period, err)
	}
}

func cents(yuan int64) int64 { return yuan * 100 }

// The shipped plans are 稳健 40/40/20, 平衡 30/40/30 and 积极 20/30/50, with 积极
// active. Reading a month against it gives the current mix, each bucket's money
// gap and the total drift.
func TestReportReadsTheMonthAgainstTheActivePlan(t *testing.T) {
	monthly, alloc := newAllocation(t)
	cash := createAccount(t, monthly, ledger.AccountInput{Name: "活期", AccountType: "bank_current", Currency: "CNY", StartPeriod: "2026-10"})
	bond := createAccount(t, monthly, ledger.AccountInput{Name: "黄金", AccountType: "fund", Currency: "CNY", StartPeriod: "2026-10"})
	stock := createAccount(t, monthly, ledger.AccountInput{Name: "ETF", AccountType: "fund", Currency: "CNY", StartPeriod: "2026-10", BucketID: 3})
	saveMonth(t, monthly, "2026-10", []ledger.RowInput{
		{AccountID: cash.ID, Balance: "3000.00"},
		{AccountID: bond.ID, Balance: "1000.00"},
		{AccountID: stock.ID, Balance: "1000.00"},
	})

	report, err := alloc.Report(context.Background(), "2026-10")
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if report.Plan.Name != "积极" {
		t.Errorf("active plan = %q, want 积极", report.Plan.Name)
	}
	if report.BaseCNY != cents(5000) {
		t.Errorf("base = %d, want %d", report.BaseCNY, cents(5000))
	}
	// 60 / 20 / 20 against 20 / 30 / 50: drift (40 + 10 + 30) / 2 = 40 points.
	if report.DriftBp != 4000 {
		t.Errorf("drift = %d, want 4000", report.DriftBp)
	}
	if !report.SuggestSell {
		t.Error("40 points of drift should recommend selling")
	}
	// Targets are 1,000 / 1,500 / 2,500 of the 5,000 base; against them the
	// buckets hold 2,000 too much, 500 too little and 1,500 too little.
	for i, want := range []struct{ target, gap int64 }{
		{cents(1000), cents(2000)},
		{cents(1500), cents(-500)},
		{cents(2500), cents(-1500)},
	} {
		got := report.Positions[i]
		if got.TargetCNY != want.target || got.GapCNY != want.gap {
			t.Errorf("bucket %d = target %d gap %d, want %d / %d", got.BucketID, got.TargetCNY, got.GapCNY, want.target, want.gap)
		}
	}
	if stable := report.Positions[0]; stable.CurrentCNY != cents(3000) || stable.DriftBp != 4000 {
		t.Errorf("stable = %+v", stable)
	}
	// The money to move is what the over-allocated bucket gives up, and it equals
	// what the short buckets need together.
	if report.MoveCNY != cents(2000) {
		t.Errorf("move = %d, want %d", report.MoveCNY, cents(2000))
	}
}

// Credit-card debt is taken off the stable bucket, because it has to be repaid
// out of cash.
func TestCreditCardDebtComesOffStable(t *testing.T) {
	monthly, alloc := newAllocation(t)
	cash := createAccount(t, monthly, ledger.AccountInput{Name: "活期", AccountType: "bank_current", Currency: "CNY", StartPeriod: "2026-10"})
	card := createAccount(t, monthly, ledger.AccountInput{Name: "信用卡", AccountType: "credit_card", Currency: "CNY", StartPeriod: "2026-10"})
	saveMonth(t, monthly, "2026-10", []ledger.RowInput{
		{AccountID: cash.ID, Balance: "1000.00"},
		{AccountID: card.ID, Balance: "200.00"},
	})

	report, err := alloc.Report(context.Background(), "2026-10")
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if report.BaseCNY != cents(800) {
		t.Errorf("base = %d, want %d", report.BaseCNY, cents(800))
	}
	if stable := report.Positions[0]; stable.CurrentCNY != cents(800) {
		t.Errorf("stable = %d, want %d", stable.CurrentCNY, cents(800))
	}
}

// A plan whose ratios do not add up to 100 % is refused.
func TestSavePlanRequiresFullRatios(t *testing.T) {
	_, alloc := newAllocation(t)
	ctx := context.Background()
	if _, err := alloc.SavePlan(ctx, allocation.PlanInput{
		Name: "半套",
		Ratios: []allocation.Target{
			{BucketID: 1, RatioBp: 4000},
			{BucketID: 2, RatioBp: 4000},
		},
	}); err == nil {
		t.Fatal("a plan totalling 80 % was accepted")
	}
	plan, err := alloc.SavePlan(ctx, allocation.PlanInput{
		Name: "自定义",
		Ratios: []allocation.Target{
			{BucketID: 1, RatioBp: 2500},
			{BucketID: 2, RatioBp: 3500},
			{BucketID: 3, RatioBp: 4000},
		},
	})
	if err != nil {
		t.Fatalf("SavePlan: %v", err)
	}
	if plan.ID == 0 || len(plan.Targets) != 3 {
		t.Errorf("saved plan = %+v", plan)
	}
}

// Switching the active plan changes what the drift is measured against, the
// active plan cannot be deleted, and deleting a missing plan is an error.
func TestSetActiveAndDeletePlan(t *testing.T) {
	monthly, alloc := newAllocation(t)
	ctx := context.Background()
	cash := createAccount(t, monthly, ledger.AccountInput{Name: "活期", AccountType: "bank_current", Currency: "CNY", StartPeriod: "2026-10"})
	saveMonth(t, monthly, "2026-10", []ledger.RowInput{{AccountID: cash.ID, Balance: "1000.00"}})

	plans, err := alloc.Plans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 3 {
		t.Fatalf("default plans = %d, want 3", len(plans))
	}
	if err := alloc.SetActive(ctx, plans[0].ID); err != nil {
		t.Fatalf("SetActive: %v", err)
	}
	report, err := alloc.Report(ctx, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	if report.Plan.Name != "稳健" || report.DriftBp != 6000 {
		t.Errorf("稳健 report = %q drift %d, want drift 6000", report.Plan.Name, report.DriftBp)
	}
	if err := alloc.DeletePlan(ctx, plans[0].ID); err == nil {
		t.Error("deleted the active plan")
	}
	if err := alloc.DeletePlan(ctx, plans[1].ID); err != nil {
		t.Errorf("DeletePlan of an inactive plan: %v", err)
	}
	if err := alloc.DeletePlan(ctx, plans[1].ID); !errors.Is(err, allocation.ErrNotFound) {
		t.Errorf("DeletePlan of a deleted plan = %v, want ErrNotFound", err)
	}
}

// The page sends a plan in the same camelCase as every other form.
func TestPlanInputFieldNames(t *testing.T) {
	data, err := json.Marshal(allocation.PlanInput{
		ID:     3,
		Name:   "自定",
		Ratios: []allocation.Target{{BucketID: 1, RatioBp: 10000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":3,"name":"自定","ratios":[{"bucketId":1,"ratioBp":10000}]}`
	if string(data) != want {
		t.Errorf("PlanInput JSON = %s, want %s", data, want)
	}
}

// Only short-term debt comes off the stable bucket: a mortgage or a personal
// loan is long-term and stays outside the allocation base.
func TestLongTermDebtStaysOutOfTheBase(t *testing.T) {
	monthly, alloc := newAllocation(t)
	cash := createAccount(t, monthly, ledger.AccountInput{Name: "活期", AccountType: "bank_current", Currency: "CNY", StartPeriod: "2026-10"})
	mortgage := createAccount(t, monthly, ledger.AccountInput{Name: "房贷", AccountType: "mortgage", Currency: "CNY", StartPeriod: "2026-10"})
	loan := createAccount(t, monthly, ledger.AccountInput{Name: "借款", AccountType: "personal_loan", Currency: "CNY", StartPeriod: "2026-10"})
	carLoan := createAccount(t, monthly, ledger.AccountInput{Name: "车贷", AccountType: "car_loan", Currency: "CNY", StartPeriod: "2026-10"})
	saveMonth(t, monthly, "2026-10", []ledger.RowInput{
		{AccountID: cash.ID, Balance: "1000.00"},
		{AccountID: mortgage.ID, Balance: "50000.00"},
		{AccountID: loan.ID, Balance: "2000.00"},
		{AccountID: carLoan.ID, Balance: "1000.00"},
	})

	report, err := alloc.Report(context.Background(), "2026-10")
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if report.BaseCNY != cents(1000) {
		t.Errorf("base = %d, want %d: long-term debt must not come off it", report.BaseCNY, cents(1000))
	}
	if stable := report.Positions[0]; stable.CurrentCNY != cents(1000) {
		t.Errorf("stable = %d, want %d", stable.CurrentCNY, cents(1000))
	}
}

// The worked example:
// cash 130,000, a defensive fund 80,000, equity 90,000 and a 5,000 credit card.
// Base 295,000; Stable 125,000 (42.37 %), Defensive 80,000 (27.12 %), Growth
// 90,000 (30.51 %).
func TestWorkedExample(t *testing.T) {
	monthly, alloc := newAllocation(t)
	ctx := context.Background()
	cash := createAccount(t, monthly, ledger.AccountInput{Name: "活期", AccountType: "bank_current", Currency: "CNY", StartPeriod: "2026-10", BucketID: 1})
	bonds := createAccount(t, monthly, ledger.AccountInput{Name: "债基", AccountType: "fund", Currency: "CNY", StartPeriod: "2026-10", BucketID: 2})
	equity := createAccount(t, monthly, ledger.AccountInput{Name: "股基", AccountType: "fund", Currency: "CNY", StartPeriod: "2026-10", BucketID: 3})
	card := createAccount(t, monthly, ledger.AccountInput{Name: "信用卡", AccountType: "credit_card", Currency: "CNY", StartPeriod: "2026-10"})
	saveMonth(t, monthly, "2026-10", []ledger.RowInput{
		{AccountID: cash.ID, Balance: "130000.00"},
		{AccountID: bonds.ID, Balance: "80000.00"},
		{AccountID: equity.ID, Balance: "90000.00"},
		{AccountID: card.ID, Balance: "5000.00"},
	})

	report, err := alloc.Report(ctx, "2026-10")
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if report.BaseCNY != cents(125000+80000+90000) {
		t.Fatalf("base = %d, want %d", report.BaseCNY, cents(295000))
	}
	// 积极 (20 / 30 / 50) is the active plan.
	want := []struct {
		current, target, drift int64
	}{
		{cents(125000), cents(59000), 2237},
		{cents(80000), cents(88500), -288},
		{cents(90000), cents(147500), -1949},
	}
	for i, bucket := range want {
		got := report.Positions[i]
		if got.CurrentCNY != bucket.current || got.TargetCNY != bucket.target || got.DriftBp != bucket.drift {
			t.Errorf("bucket %d = current %d target %d drift %d, want %d / %d / %d",
				got.BucketID, got.CurrentCNY, got.TargetCNY, got.DriftBp, bucket.current, bucket.target, bucket.drift)
		}
	}
	// (22.37 + 2.88 + 19.49) / 2 = 22.37 points, above the 5-point band.
	if report.DriftBp != 2237 || !report.SuggestSell {
		t.Errorf("drift = %d suggestSell = %v, want 2237 and true", report.DriftBp, report.SuggestSell)
	}

	// 稳健 (40 / 40 / 20): drift (2.37 + 12.88 + 10.51) / 2 = 12.88, still a sale.
	if err := alloc.SetActive(ctx, 1); err != nil {
		t.Fatal(err)
	}
	report, err = alloc.Report(ctx, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	if report.DriftBp != 1288 || !report.SuggestSell {
		t.Errorf("稳健 drift = %d suggestSell = %v, want 1288 and true", report.DriftBp, report.SuggestSell)
	}
	if report.Positions[0].TargetCNY != cents(118000) {
		t.Errorf("稳健 stable target = %d, want %d", report.Positions[0].TargetCNY, cents(118000))
	}

	// A custom 40 / 30 / 30 plan: (2.37 + 2.88 + 0.51) / 2 = 2.88 points, so no
	// sale; next month's savings do the work.
	custom, err := alloc.SavePlan(ctx, allocation.PlanInput{
		Name: "40/30/30",
		Ratios: []allocation.Target{
			{BucketID: 1, RatioBp: 4000},
			{BucketID: 2, RatioBp: 3000},
			{BucketID: 3, RatioBp: 3000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := alloc.SetActive(ctx, custom.ID); err != nil {
		t.Fatal(err)
	}
	report, err = alloc.Report(ctx, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	if report.DriftBp != 288 || report.SuggestSell {
		t.Errorf("40/30/30 drift = %d suggestSell = %v, want 288 and false", report.DriftBp, report.SuggestSell)
	}
	if report.Positions[2].TargetCNY != cents(88500) {
		t.Errorf("growth target = %d, want %d", report.Positions[2].TargetCNY, cents(88500))
	}
}

// A share is rounded to the nearest basis point, not truncated, as
// internal/report does: one cent of seven is 1428.57 bp, which is 1429.
func TestShareRoundsToNearestBasisPoint(t *testing.T) {
	monthly, alloc := newAllocation(t)
	cash := createAccount(t, monthly, ledger.AccountInput{Name: "活期", AccountType: "bank_current", Currency: "CNY", StartPeriod: "2026-10", BucketID: 1})
	bonds := createAccount(t, monthly, ledger.AccountInput{Name: "债基", AccountType: "fund", Currency: "CNY", StartPeriod: "2026-10", BucketID: 2})
	saveMonth(t, monthly, "2026-10", []ledger.RowInput{
		{AccountID: cash.ID, Balance: "0.01"},
		{AccountID: bonds.ID, Balance: "0.06"},
	})

	report, err := alloc.Report(context.Background(), "2026-10")
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	// 1429 - 2000 under 积极.
	if got := report.Positions[0].DriftBp; got != -571 {
		t.Errorf("stable drift = %d bp, want -571", got)
	}
}
