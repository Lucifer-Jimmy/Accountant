package ledger_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"accountant/internal/fx"
	"accountant/internal/ledger"
	"accountant/internal/store"
)

var quietLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// yuan turns a yuan amount into the hundredths every stored amount uses.
func yuan(amount int64) int64 { return amount * 100 }

// newService opens a real store in a temporary folder, so the tests cover the
// queries, the transactions and the derivation together.
func newService(t *testing.T, notify func(period string)) (*ledger.Service, *store.Store) {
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
	service := ledger.NewService(st, func(period string) {
		if notify != nil {
			notify(period)
		}
	})
	return service, st
}

func createAccount(t *testing.T, service *ledger.Service, in ledger.AccountInput) ledger.Account {
	t.Helper()
	account, err := service.CreateAccount(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateAccount(%q) returned %v", in.Name, err)
	}
	return account
}

// A full two-month flow on the real database: accounts in two currencies, a
// fixed asset that depreciates by itself, and the derived figures.
func TestMonthFlowEndToEnd(t *testing.T) {
	notifications := 0
	service, st := newService(t, func(string) { notifications++ })
	ctx := context.Background()

	card := createAccount(t, service, ledger.AccountInput{
		Name: "招商银行储蓄卡", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	etf := createAccount(t, service, ledger.AccountInput{
		Name: "沪深300ETF", AccountType: "fund", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	usd := createAccount(t, service, ledger.AccountInput{
		Name: "美股账户", AccountType: "fund", Currency: "USD",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	car := createAccount(t, service, ledger.AccountInput{
		Name: "车", AccountType: "vehicle", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
		PurchasePrice: "150000.00", PurchasePeriod: "2026-09",
	})
	credit := createAccount(t, service, ledger.AccountInput{
		Name: "信用卡", AccountType: "credit_card", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})

	rates := fx.NewService(st, nil, nil)
	for period, rate := range map[string]string{"2026-09": "7.1000", "2026-10": "7.2000"} {
		if err := rates.SetRate(ctx, period, "USD", rate); err != nil {
			t.Fatalf("SetRate(%s): %v", period, err)
		}
	}

	// The first month only records the starting point.
	saveMonth(t, service, ledger.MonthInputView{
		Period: "2026-09",
		Rows: []ledger.RowInput{
			{AccountID: card.ID, Balance: "20000.00"},
			{AccountID: etf.ID, Balance: "50000.00", NetContribution: "0"},
			{AccountID: usd.ID, Balance: "10000.00", NetContribution: "0"},
			// The car is a fixed asset: its value comes from the purchase price.
			{AccountID: car.ID, Balance: "150000.00"},
			{AccountID: credit.ID, Balance: "0"},
		},
	})
	september, err := service.Month(ctx, "2026-09")
	if err != nil {
		t.Fatalf("Month(2026-09): %v", err)
	}
	if !september.Complete {
		t.Fatalf("September is incomplete: %d accounts and %d currencies missing",
			september.MissingCount, len(september.MissingRates))
	}
	// 20,000 + 50,000 + 71,000 + 150,000 + 0 credit = 291,000.
	if september.Figures.NetWorthCNY != 29100000 {
		t.Errorf("September net worth = %d, want 29100000", september.Figures.NetWorthCNY)
	}

	// Skipping a month is refused.
	if _, err := service.Month(ctx, "2027-01"); err == nil {
		t.Error("Month() accepted a skipped month")
	}

	october := saveAndLoad(t, service, ledger.MonthInputView{
		Period: "2026-10",
		Rows: []ledger.RowInput{
			{AccountID: card.ID, Balance: "26800.00"},
			{AccountID: etf.ID, Balance: "56200.00", NetContribution: "5000.00"},
			{AccountID: usd.ID, Balance: "10000.00", NetContribution: "0"},
			// A balance equal to the automatic value is not a revaluation.
			{AccountID: car.ID, Balance: ""},
		},
	})

	// The car depreciated without any input: 150,000 → 147,982.21.
	var carRow ledger.Row
	for _, row := range october.Rows {
		if row.Account.ID == car.ID {
			carRow = row
		}
	}
	if carRow.Balance != 14798221 {
		t.Errorf("car value = %d, want 14798221", carRow.Balance)
	}
	if carRow.BalanceSource != ledger.BalanceSourceDepreciation {
		t.Errorf("car source = %q, want depreciation", carRow.BalanceSource)
	}
	if october.Figures.DepreciationCNY != 201779 {
		t.Errorf("depreciation = %d, want 201779", october.Figures.DepreciationCNY)
	}
	if october.Figures.GainCNY != 120000 {
		t.Errorf("investment gain = %d, want 120000 (6,200 change − 5,000 contribution)", october.Figures.GainCNY)
	}
	// The USD account is unchanged at a higher rate: the CNY gain is FX, not
	// investment gain.
	if october.Figures.FxEffectCNY != 100000 {
		t.Errorf("FX effect = %d, want 100000 (10,000 USD × 0.1)", october.Figures.FxEffectCNY)
	}
	if october.Figures.FinancialNetWorthCNY != october.Figures.NetWorthCNY-carRow.BalanceCNY {
		t.Errorf("financial net worth = %d does not exclude the car", october.Figures.FinancialNetWorthCNY)
	}
	if notifications == 0 {
		t.Error("no ledger:changed notification was sent")
	}

	// An earlier month can still be opened for correction.
	if _, err := service.Month(ctx, "2026-09"); err != nil {
		t.Errorf("correcting an earlier month failed: %v", err)
	}

	overview, err := service.Overview(ctx, "2026-10")
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if len(overview.Points) != 2 {
		t.Fatalf("trend has %d points, want 2", len(overview.Points))
	}
	if overview.Points[1].NetWorthCNY != october.Figures.NetWorthCNY {
		t.Errorf("trend's last point = %d, want %d", overview.Points[1].NetWorthCNY, october.Figures.NetWorthCNY)
	}
}

// A fixed asset set by hand becomes the new base, and the months after it
// follow the new base.
func TestRevaluationRebasesFixedAsset(t *testing.T) {
	service, _ := newService(t, nil)
	house := createAccount(t, service, ledger.AccountInput{
		Name: "自住房", AccountType: "property", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
		PurchasePrice: "1000000.00", PurchasePeriod: "2026-09",
	})

	saveMonth(t, service, ledger.MonthInputView{
		Period: "2026-09",
		Rows:   []ledger.RowInput{{AccountID: house.ID, Balance: ""}},
	})
	// An appraisal in October sets 1,200,000.00.
	october := saveAndLoad(t, service, ledger.MonthInputView{
		Period: "2026-10",
		Rows:   []ledger.RowInput{{AccountID: house.ID, Balance: "1200000.00"}},
	})
	// 1,200,000 set − 998,333.33 automatic: in the appraisal month the rule
	// still runs on the old base, and the difference is the revaluation.
	if october.Figures.RevaluationCNY != 20166667 {
		t.Errorf("revaluation = %d, want 20166667", october.Figures.RevaluationCNY)
	}
	var row ledger.Row
	for _, candidate := range october.Rows {
		if candidate.Account.ID == house.ID {
			row = candidate
		}
	}
	if row.Balance != 120000000 {
		t.Errorf("house value = %d, want the appraised 120000000", row.Balance)
	}
	if row.BalanceSource != ledger.BalanceSourceRevaluation {
		t.Errorf("house source = %q, want revaluation", row.BalanceSource)
	}

	// November depreciates from the new base: 1,200,000 − 2,000 (2 % a year).
	november := saveAndLoad(t, service, ledger.MonthInputView{
		Period: "2026-11",
		Rows:   []ledger.RowInput{{AccountID: house.ID, Balance: ""}},
	})
	for _, candidate := range november.Rows {
		if candidate.Account.ID == house.ID && candidate.Balance != 119800000 {
			t.Errorf("November value = %d, want 119800000", candidate.Balance)
		}
	}
}

func saveMonth(t *testing.T, service *ledger.Service, in ledger.MonthInputView) {
	t.Helper()
	if _, err := service.SaveMonth(context.Background(), in); err != nil {
		t.Fatalf("SaveMonth(%s) returned %v", in.Period, err)
	}
}

// The monthly page opens a month before anything is saved in it: open a month,
// save it, then open and save the next. Opening the month after the last
// recorded one must not be refused as a skipped month.
func TestNextMonthOpensBeforeItIsSaved(t *testing.T) {
	service, _ := newService(t, nil)
	ctx := context.Background()
	card := createAccount(t, service, ledger.AccountInput{
		Name: "借记卡", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	for _, month := range []struct{ period, balance string }{
		{"2026-09", "100.00"},
		{"2026-10", "250.00"},
	} {
		if _, err := service.Month(ctx, month.period); err != nil {
			t.Fatalf("Month(%s) before it is saved: %v", month.period, err)
		}
		saveMonth(t, service, ledger.MonthInputView{
			Period: month.period,
			Rows:   []ledger.RowInput{{AccountID: card.ID, Balance: month.balance}},
		})
	}
	october, err := service.Month(ctx, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	if len(october.Rows) != 1 || october.Rows[0].Balance != 25000 || october.Rows[0].PrevBalance != 10000 {
		t.Errorf("October reopened as %+v, want 250.00 after 100.00", october.Rows)
	}
}

// HasBalance tells a saved balance from an empty one, which the amount alone
// cannot: a card paid off to 0.00 is recorded, a month not yet entered is not,
// and a fixed asset shows its automatic value either way. The monthly page
// relies on it for the "上次记录" (last recorded) hint.
func TestMonthTellsSavedBalancesFromEmptyOnes(t *testing.T) {
	service, _ := newService(t, nil)
	ctx := context.Background()
	card := createAccount(t, service, ledger.AccountInput{
		Name: "借记卡", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	house := createAccount(t, service, ledger.AccountInput{
		Name: "自住房", AccountType: "property", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
		PurchasePrice: "1000000.00", PurchasePeriod: "2026-09",
	})
	saveMonth(t, service, ledger.MonthInputView{
		Period: "2026-09",
		Rows: []ledger.RowInput{
			{AccountID: card.ID, Balance: "0.00"},
			{AccountID: house.ID, Balance: ""},
		},
	})

	rowsOf := func(period string) map[int64]ledger.Row {
		t.Helper()
		view, err := service.Month(ctx, period)
		if err != nil {
			t.Fatalf("Month(%s): %v", period, err)
		}
		rows := map[int64]ledger.Row{}
		for _, row := range view.Rows {
			rows[row.Account.ID] = row
		}
		return rows
	}

	september := rowsOf("2026-09")
	if row := september[card.ID]; !row.HasBalance || row.Balance != 0 {
		t.Errorf("September card = HasBalance %v, balance %d; want a saved 0.00", row.HasBalance, row.Balance)
	}
	if row := september[house.ID]; !row.HasBalance {
		t.Errorf("September house HasBalance = false, want true: its automatic value was saved")
	}

	october := rowsOf("2026-10")
	if row := october[card.ID]; row.HasBalance || !row.HasPrev || row.PrevBalance != 0 {
		t.Errorf("October card = HasBalance %v, HasPrev %v, prev %d; want nothing saved after a saved 0.00",
			row.HasBalance, row.HasPrev, row.PrevBalance)
	}
	if row := october[house.ID]; row.HasBalance || row.Balance == 0 {
		t.Errorf("October house = HasBalance %v, balance %d; want the unsaved automatic value", row.HasBalance, row.Balance)
	}
}

// Once months are recorded, a month opens and saves only if it is recorded or
// comes right after the last or right before the first; anything else would
// leave a gap.
func TestMonthsStayContinuous(t *testing.T) {
	service, _ := newService(t, nil)
	ctx := context.Background()
	card := createAccount(t, service, ledger.AccountInput{
		Name: "借记卡", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-01",
	})
	input := func(period string) ledger.MonthInputView {
		return ledger.MonthInputView{
			Period: period,
			Rows:   []ledger.RowInput{{AccountID: card.ID, Balance: "100.00"}},
		}
	}
	saveMonth(t, service, input("2026-04"))
	saveMonth(t, service, input("2026-05"))

	for _, c := range []struct {
		period string
		opens  bool
	}{
		{"2026-02", false}, // would leave 2026-03 empty
		{"2026-03", true},  // right before the first recorded month
		{"2026-04", true},  // recorded
		{"2026-05", true},  // recorded
		{"2026-06", true},  // right after the last recorded month
		{"2026-07", false}, // would leave 2026-06 empty
	} {
		_, err := service.Month(ctx, c.period)
		if c.opens && err != nil {
			t.Errorf("Month(%s) = %v, want it to open", c.period, err)
		}
		if !c.opens {
			if !errors.Is(err, ledger.ErrMonthSkipped) {
				t.Errorf("Month(%s) = %v, want ErrMonthSkipped", c.period, err)
			}
			if _, err := service.SaveMonth(ctx, input(c.period)); !errors.Is(err, ledger.ErrMonthSkipped) {
				t.Errorf("SaveMonth(%s) = %v, want ErrMonthSkipped", c.period, err)
			}
		}
	}
	// The months on either side can be saved, which widens the range.
	saveMonth(t, service, input("2026-03"))
	saveMonth(t, service, input("2026-06"))
}

// A month that has not started cannot be opened, even in an empty database.
func TestFutureMonthIsRefused(t *testing.T) {
	service, _ := newService(t, nil)
	future := monthsFromNow(1)
	if _, err := service.Month(context.Background(), future); !errors.Is(err, ledger.ErrPeriodInFuture) {
		t.Errorf("Month(%s) = %v, want ErrPeriodInFuture", future, err)
	}
}

// The monthly page opens on the month to record: the one after the last
// recorded month, but never later than the current month.
func TestPeriodToRecord(t *testing.T) {
	service, _ := newService(t, nil)
	ctx := context.Background()
	check := func(when, want string) {
		t.Helper()
		if got, err := service.PeriodToRecord(ctx); err != nil || got != want {
			t.Errorf("%s: PeriodToRecord = %q, %v; want %q", when, got, err, want)
		}
	}
	check("empty database", monthsFromNow(0))

	card := createAccount(t, service, ledger.AccountInput{
		Name: "借记卡", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: monthsFromNow(-3),
	})
	save := func(period string) {
		saveMonth(t, service, ledger.MonthInputView{
			Period: period,
			Rows:   []ledger.RowInput{{AccountID: card.ID, Balance: "100.00"}},
		})
	}
	save(monthsFromNow(-3))
	check("three months ago recorded", monthsFromNow(-2))
	save(monthsFromNow(-2))
	save(monthsFromNow(-1))
	save(monthsFromNow(0))
	check("the current month recorded", monthsFromNow(0))
}

// monthsFromNow returns the period n months after the current one.
func monthsFromNow(n int) string {
	now := time.Now()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	return first.AddDate(0, n, 0).Format("2006-01")
}

func saveAndLoad(t *testing.T, service *ledger.Service, in ledger.MonthInputView) ledger.MonthView {
	t.Helper()
	view, err := service.SaveMonth(context.Background(), in)
	if err != nil {
		t.Fatalf("SaveMonth(%s) returned %v", in.Period, err)
	}
	return view
}

// The account detail page reads one account's history: balances, the change
// between months and the gain separated from contributions.
func TestAccountDetail(t *testing.T) {
	service, _ := newService(t, nil)
	ctx := context.Background()
	etf := createAccount(t, service, ledger.AccountInput{
		Name: "ETF", AccountType: "fund", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})

	saveMonth(t, service, ledger.MonthInputView{
		Period: "2026-09",
		Rows:   []ledger.RowInput{{AccountID: etf.ID, Balance: "50000.00", NetContribution: "0"}},
	})
	saveMonth(t, service, ledger.MonthInputView{
		Period: "2026-10",
		Rows:   []ledger.RowInput{{AccountID: etf.ID, Balance: "56200.00", NetContribution: "5000.00"}},
	})

	detail, err := service.AccountDetail(ctx, etf.ID)
	if err != nil {
		t.Fatalf("AccountDetail returned %v", err)
	}
	if len(detail.Months) != 2 {
		t.Fatalf("history has %d months, want 2", len(detail.Months))
	}
	if detail.Months[1].Change != yuan(6200) {
		t.Errorf("October change = %d, want %d", detail.Months[1].Change, yuan(6200))
	}
	// 6,200 change − 5,000 contribution = 1,200 of gain.
	if detail.Months[1].GainCNY != yuan(1200) {
		t.Errorf("October gain = %d, want %d", detail.Months[1].GainCNY, yuan(1200))
	}
	if detail.TotalContributionCNY != yuan(5000) {
		t.Errorf("total contribution = %d, want %d", detail.TotalContributionCNY, yuan(5000))
	}
	if detail.TotalGainCNY != yuan(1200) {
		t.Errorf("total gain = %d, want %d", detail.TotalGainCNY, yuan(1200))
	}
	if detail.CurrentCNY != yuan(56200) {
		t.Errorf("current balance = %d, want %d", detail.CurrentCNY, yuan(56200))
	}
	if !detail.HasChange || detail.ChangeCNY != yuan(6200) {
		t.Errorf("change = %d (has=%v), want %d", detail.ChangeCNY, detail.HasChange, yuan(6200))
	}
	if len(detail.Trend) != 2 || !detail.Trend[1].HasRate {
		t.Errorf("trend = %+v, want two points with rates", detail.Trend)
	}
}

// An account that was never recorded has an empty history, not an error.
func TestAccountDetailWithoutBalances(t *testing.T) {
	service, _ := newService(t, nil)
	account := createAccount(t, service, ledger.AccountInput{
		Name: "新账户", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-11",
	})
	detail, err := service.AccountDetail(context.Background(), account.ID)
	if err != nil {
		t.Fatalf("AccountDetail returned %v", err)
	}
	if len(detail.Months) != 0 {
		t.Errorf("history has %d months, want 0", len(detail.Months))
	}
}
