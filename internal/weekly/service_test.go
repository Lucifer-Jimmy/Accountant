package weekly_test

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"accountant/internal/ledger"
	"accountant/internal/store"
	"accountant/internal/store/sqlcdb"
	"accountant/internal/weekly"
)

var quietLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// newServices opens a real store in a temporary folder and wires both the
// monthly and the weekly service to it, so a test can prove the ledger neither
// reads nor writes a monthly figure.
func newServices(t *testing.T) (*weekly.Service, *ledger.Service, *store.Store) {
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
	notify := func(string) {}
	monthly := ledger.NewService(st, notify)
	ledgerService := weekly.NewService(st, func() {})
	return ledgerService, monthly, st
}

// createMonthlyAccount adds a monthly account through the real ledger service.
func createMonthlyAccount(t *testing.T, service *ledger.Service, in ledger.AccountInput) ledger.Account {
	t.Helper()
	account, err := service.CreateAccount(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateAccount(%q) returned %v", in.Name, err)
	}
	return account
}

// recordMonth saves one month's balance through the real monthly path.
func recordMonth(t *testing.T, service *ledger.Service, period string, rows []ledger.RowInput) {
	t.Helper()
	if _, err := service.SaveMonth(context.Background(), ledger.MonthInputView{Period: period, Rows: rows}); err != nil {
		t.Fatalf("SaveMonth(%s) returned %v", period, err)
	}
}

// balancedRow is one monthly account's balance for a SaveMonth call.
func balancedRow(accountID, balance int64) ledger.RowInput {
	return ledger.RowInput{AccountID: accountID, Balance: moneyString(balance)}
}

// moneyString writes hundredths as the plain decimal string the form sends.
func moneyString(cents int64) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

// fxRateParams builds one stored rate for a test.
func fxRateParams(period, currency, rate string) sqlcdb.UpsertFxRateParams {
	return sqlcdb.UpsertFxRateParams{
		Period:    period,
		Currency:  currency,
		Rate:      rate,
		Source:    "manual",
		RateDate:  sql.NullString{},
		FetchedAt: sql.NullString{},
	}
}

// The whole weekly flow on the real database: seed two ledger accounts, record
// two weeks each, and read the report. Every figure is pinned to a hand
// calculation.
func TestLedgerFlowEndToEnd(t *testing.T) {
	service, monthly, st := newServices(t)
	ctx := context.Background()

	// A monthly fund with an October balance of 10,000 and a money-market
	// account with 5,000: both can be seeded.
	fund := createMonthlyAccount(t, monthly, ledger.AccountInput{
		Name: "沪深300", AccountType: "fund", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	cash := createMonthlyAccount(t, monthly, ledger.AccountInput{
		Name: "货币基金", AccountType: "money_market", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	card := createMonthlyAccount(t, monthly, ledger.AccountInput{
		Name: "工资卡", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	recordMonth(t, monthly, "2026-09", []ledger.RowInput{
		balancedRow(fund.ID, 9_500_00), balancedRow(cash.ID, 4_900_00), balancedRow(card.ID, 1_000_00),
	})
	recordMonth(t, monthly, "2026-10", []ledger.RowInput{
		balancedRow(fund.ID, 10_000_00), balancedRow(cash.ID, 5_000_00), balancedRow(card.ID, 1_000_00),
	})

	// The candidates are the two investment accounts, not the debit card.
	candidates, err := service.SyncCandidates(ctx)
	if err != nil {
		t.Fatalf("SyncCandidates returned %v", err)
	}
	if len(candidates) != 2 {
		t.Fatalf("SyncCandidates returned %d accounts, want 2", len(candidates))
	}
	if candidates[0].Name != "沪深300" || candidates[1].Name != "货币基金" {
		t.Fatalf("candidates = %v, want 沪深300 then 货币基金", candidates)
	}
	if !candidates[0].HasBalance || candidates[0].Balance != 10_000_00 {
		t.Fatalf("沪深300 candidate = %+v, want the October balance", candidates[0])
	}
	if candidates[0].BalancePeriod != "2026-10" {
		t.Fatalf("balance period = %s, want 2026-10", candidates[0].BalancePeriod)
	}

	// The debit card is refused, and the refusal leaves nothing behind.
	if _, err := service.SeedFromAccounts(ctx, []int64{card.ID}); err == nil {
		t.Fatal("seeding a debit card must fail")
	} else if !strings.Contains(err.Error(), "投资理财或货币基金") {
		t.Fatalf("error = %q, want a Chinese explanation", err)
	}
	if accounts, err := service.LedgerAccounts(ctx); err != nil || len(accounts) != 0 {
		t.Fatalf("after a refused seed there are %d ledger accounts, want none (%v)", len(accounts), err)
	}

	seeded, err := service.SeedFromAccounts(ctx, []int64{fund.ID, cash.ID})
	if err != nil {
		t.Fatalf("SeedFromAccounts returned %v", err)
	}
	if len(seeded) != 2 {
		t.Fatalf("seeded %d accounts, want 2", len(seeded))
	}
	if seeded[0].OpeningAmount != 10_000_00 || seeded[0].OpeningDate != "2026-10-31" {
		t.Fatalf("seeded fund = %+v, want 10,000 at 2026-10-31", seeded[0])
	}
	if seeded[0].OpeningWeek != "2026-W44" {
		t.Fatalf("the opening week of 2026-10-31 = %s, want 2026-W44", seeded[0].OpeningWeek)
	}
	if seeded[0].LedgerType != weekly.LedgerTypeSteady {
		t.Fatalf("a fund seeds as %s, want steady", seeded[0].LedgerType)
	}
	if seeded[1].LedgerType != weekly.LedgerTypeLiquid {
		t.Fatalf("a money-market account seeds as %s, want liquid", seeded[1].LedgerType)
	}
	if !seeded[0].HasSource || seeded[0].SourceAccount != fund.ID {
		t.Fatalf("seeded fund does not remember its source account: %+v", seeded[0])
	}

	// The same monthly account cannot be seeded twice.
	if _, err := service.SeedFromAccounts(ctx, []int64{fund.ID}); err == nil {
		t.Fatal("seeding the same account again must fail")
	} else if !strings.Contains(err.Error(), "已经同步过") {
		t.Fatalf("error = %q, want 已经同步过", err)
	}

	// The seeded accounts open in W44, so the chain starts there.
	fundLedger, cashLedger := seeded[0], seeded[1]
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: fundLedger.ID,
		Week:            "2026-W44",
		Inflow:          "2000.00",
		Gain:            "100.00",
	}); err != nil {
		t.Fatalf("SaveEntry(fund, W44) returned %v", err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: cashLedger.ID,
		Week:            "2026-W44",
		Outflow:         "800.00",
		Gain:            "0.00",
	}); err != nil {
		t.Fatalf("SaveEntry(cash, W44) returned %v", err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: fundLedger.ID,
		Week:            "2026-W45",
		Inflow:          "1000.00",
		Outflow:         "1000.00",
		Gain:            "80.00",
	}); err != nil {
		t.Fatalf("SaveEntry(fund, W45) returned %v", err)
	}

	// An entry with nothing in it deletes the week instead of storing zeros.
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: cashLedger.ID,
		Week:            "2026-W45",
	}); err != nil {
		t.Fatalf("SaveEntry(cash, W45, empty) returned %v", err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: cashLedger.ID,
		Week:            "2026-W45",
		Gain:            "0.00",
		Note:            "检查过一次",
	}); err != nil {
		t.Fatalf("SaveEntry(cash, W45, note only) returned %v", err)
	}

	report, err := service.Report(ctx, "2026-W45", weekly.RangeAll)
	if err != nil {
		t.Fatalf("Report returned %v", err)
	}
	if report.RangeFrom != "2026-W44" || report.RangeTo != "2026-W45" {
		t.Fatalf("range = %s..%s, want 2026-W44..2026-W45", report.RangeFrom, report.RangeTo)
	}
	if !report.HasAny {
		t.Fatal("HasAny = false, want true")
	}
	if len(report.Accounts) != 2 {
		t.Fatalf("%d accounts in the report, want 2", len(report.Accounts))
	}

	// Fund: opened 10,000 (fundLedger). W44 closes at 12,100; W45 adds 1,000 and
	// takes 1,000 out again, so 12,100 + 80 = 12,180.
	fundReport := report.Accounts[0]
	if fundReport.Row.Closing != 12_180_00 {
		t.Fatalf("fund W45 closing = %d, want 1,218,000", fundReport.Row.Closing)
	}
	// W44: 100 / (10,000 + 1,000) = 0.91 %; W45: 80 / (12,100 + 0) = 0.66 %.
	if fundReport.Curve[0].Closing != 12_100_00 {
		t.Fatalf("fund W44 closing = %d, want 1,210,000", fundReport.Curve[0].Closing)
	}
	if fundReport.Row.Gain != 80_00 {
		t.Fatalf("fund W45 gain = %d, want 8,000", fundReport.Row.Gain)
	}

	// Cash: opened 5,000 (cashLedger). W44 closes at 4,200, W45 stays at 4,200.
	cashReport := report.Accounts[1]
	if cashReport.Row.Closing != 4_200_00 {
		t.Fatalf("cash W45 closing = %d, want 420,000", cashReport.Row.Closing)
	}
	// 0 / (5,000 − 400) is 0; the empty-note week has no gain either.
	if cashReport.Period.Gain != 0 {
		t.Fatalf("cash period gain = %d, want 0", cashReport.Period.Gain)
	}

	totals := report.Totals
	if totals.Opening != 15_000_00 {
		t.Fatalf("total opening = %d, want 1,500,000", totals.Opening)
	}
	if totals.Closing != 16_380_00 {
		t.Fatalf("total closing = %d, want 1,638,000", totals.Closing)
	}
	if totals.Inflow != 3_000_00 || totals.Outflow != 1_800_00 || totals.NetInflow != 1_200_00 {
		t.Fatalf("total flows = %d/%d/%d, want 300,000/180,000/120,000",
			totals.Inflow, totals.Outflow, totals.NetInflow)
	}
	if totals.Gain != 180_00 {
		t.Fatalf("total gain = %d, want 18,000", totals.Gain)
	}
	// (16,380 − 15,000 − 1,200) / (15,000 + 600) = 115 bp.
	if !report.Returns.HasMoneyWeighted || report.Returns.MoneyWeightedBp != 115 {
		t.Fatalf("page return = %d bp (ok=%v), want 115",
			report.Returns.MoneyWeightedBp, report.Returns.HasMoneyWeighted)
	}
	// The closing flows open on 2026-10-31, less than a year before W45.
	if report.Returns.HasXirr || !strings.Contains(report.Returns.XirrNote, "满 1 年") {
		t.Fatalf("XIRR = %d (ok=%v, note=%q), want withheld with a 满 1 年 note",
			report.Returns.XirrBp, report.Returns.HasXirr, report.Returns.XirrNote)
	}
	if totals.Weeks != 2 {
		t.Fatalf("total weeks = %d, want 2", totals.Weeks)
	}

	// The combined curve is in CNY: 12,100 + 4,200 = 16,300 in W44.
	if len(report.Curve.Points) != 2 {
		t.Fatalf("curve has %d points, want 2", len(report.Curve.Points))
	}
	if got := report.Curve.Points[0]; got.Closing != 16_300_00 || got.CumulativeIn != 2_000_00 || got.CumulativeOut != 800_00 {
		t.Fatalf("W44 curve point = %+v, want closing 1,630,000 in 200,000 out 80,000", got)
	}
	if got := report.Curve.Points[1]; got.Closing != 16_380_00 || got.CumulativeNet != 1_200_00 {
		t.Fatalf("W45 curve point = %+v, want closing 1,638,000 net 120,000", got)
	}
	if !report.Curve.HasCny {
		t.Fatal("a CNY-only ledger has a CNY curve")
	}

	// The bars: one per period week, the fund's gains only.
	if len(report.Bars) != 2 {
		t.Fatalf("%d bars, want 2", len(report.Bars))
	}
	if report.Bars[0].Week != "2026-W44" || report.Bars[0].Gain != 100_00 {
		t.Fatalf("W44 bar = %+v, want a gain of 10,000", report.Bars[0])
	}
	if report.Bars[1].Gain != 80_00 {
		t.Fatalf("W45 bar = %+v, want a gain of 8,000", report.Bars[1])
	}
	if !report.Bars[1].HasCny {
		t.Fatal("a CNY bar is always convertible")
	}

	// The report never writes a monthly table: the two months recorded above
	// are exactly what the monthly side had before the ledger was used.
	rows, err := st.Queries().ListBalancesFromPeriod(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 6 {
		t.Fatalf("monthly_balances holds %d rows, want the 6 recorded before the ledger was used", len(rows))
	}
	if got := ledgerBalanceOf(t, st, fund.ID, "2026-10"); got != 10_000_00 {
		t.Fatalf("the fund's monthly balance = %d, want it untouched", got)
	}
	if got := ledgerBalanceOf(t, st, card.ID, "2026-10"); got != 1_000_00 {
		t.Fatalf("the debit card's monthly balance = %d, want it untouched", got)
	}
}

// ledgerBalanceOf reads one monthly balance straight from the database.
func ledgerBalanceOf(t *testing.T, st *store.Store, accountID int64, period string) int64 {
	t.Helper()
	var balance int64
	err := st.DB().QueryRowContext(context.Background(),
		"SELECT balance FROM monthly_balances WHERE account_id = ? AND period = ?",
		accountID, period).Scan(&balance)
	if err != nil {
		t.Fatalf("reading monthly_balances: %v", err)
	}
	return balance
}

// A foreign account is valued at the nearest month-end rate, and a week with no
// rate is reported as unconvertible rather than silently added.
func TestReportConvertsForeignAccounts(t *testing.T) {
	service, monthly, st := newServices(t)
	ctx := context.Background()

	foreign := createMonthlyAccount(t, monthly, ledger.AccountInput{
		Name: "美股账户", AccountType: "stock", Currency: "USD",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	recordMonth(t, monthly, "2026-09", []ledger.RowInput{balancedRow(foreign.ID, 1_000_00)})
	if err := st.Queries().UpsertFxRate(ctx, fxRateParams("2026-09", "USD", "7.10")); err != nil {
		t.Fatal(err)
	}
	if err := st.Queries().UpsertFxRate(ctx, fxRateParams("2026-10", "USD", "7.10")); err != nil {
		t.Fatal(err)
	}
	seeded, err := service.SeedFromAccounts(ctx, []int64{foreign.ID})
	if err != nil {
		t.Fatalf("SeedFromAccounts returned %v", err)
	}
	if seeded[0].Currency != "USD" || seeded[0].OpeningAmount != 1_000_00 {
		t.Fatalf("seeded foreign account = %+v, want 1,000 USD", seeded[0])
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: seeded[0].ID,
		Week:            "2026-W44",
		Gain:            "10.00",
	}); err != nil {
		t.Fatalf("SaveEntry returned %v", err)
	}

	report, err := service.Report(ctx, "2026-W44", weekly.RangeAll)
	if err != nil {
		t.Fatalf("Report returned %v", err)
	}
	account := report.Accounts[0]
	if account.Row.Closing != 1_010_00 {
		t.Fatalf("USD closing = %d, want 101,000", account.Row.Closing)
	}
	// 1,010 USD at 7.10 is 7,171.00 CNY.
	if !account.HasClosingCny || account.ClosingCNY != 717_100 {
		t.Fatalf("USD closing in CNY = %d (has=%v), want 717,100", account.ClosingCNY, account.HasClosingCny)
	}
	if account.Rate != "7.10" || !account.HasRate {
		t.Fatalf("rate = %q (has=%v), want 7.10", account.Rate, account.HasRate)
	}
	// The bar is converted too: 10 USD is 71.00 CNY. The account opens at the end
	// of September, so the report covers W40 to W44 and the bar sits at the end.
	lastBar := report.Bars[len(report.Bars)-1]
	if lastBar.Week != "2026-W44" || lastBar.Gain != 71_00 {
		t.Fatalf("last bar = %+v, want 7,100 hundredths of CNY in W44", lastBar)
	}
	// The account's own curve stays in USD: 1,000 at the opening and 1,010 after
	// the week's gain, never multiplied by the rate.
	curve := report.Accounts[0].Curve
	lastPoint := curve[len(curve)-1]
	if lastPoint.Closing != 1_010_00 {
		t.Fatalf("the account's own curve = %d, want 101,000 USD", lastPoint.Closing)
	}
	// The page's period figures are in CNY: opening 1,000 USD at 7.10 is 7,100,
	// closing 1,010 is 7,171, the gain 10 USD is 71.
	totals := report.Totals
	if totals.Opening != 710_000 || totals.Closing != 717_100 || totals.Gain != 7_100 {
		t.Fatalf("totals = opening %d closing %d gain %d, want 710,000 / 717,100 / 7,100",
			totals.Opening, totals.Closing, totals.Gain)
	}
	if totals.Weeks != 1 {
		t.Fatalf("total weeks = %d, want 1", totals.Weeks)
	}
	// 10 USD on 1,000 USD is 1 %: (7,171 − 7,100 − 0) / 7,100 = 100 bp.
	if !report.Returns.HasMoneyWeighted || report.Returns.MoneyWeightedBp != 100 {
		t.Fatalf("page return = %d bp (ok=%v), want 100",
			report.Returns.MoneyWeightedBp, report.Returns.HasMoneyWeighted)
	}
	if last := report.Curve.Points[len(report.Curve.Points)-1]; last.Closing != totals.Closing {
		t.Fatalf("curve end = %d, totals closing = %d, want equal", last.Closing, totals.Closing)
	}
}

// The page's range return pools the accounts: three accounts each gaining 1 % a
// week make one 12-week return, not a 36-week one. 1.01^12 − 1 = 1268 bp.
func TestPageReturnPoolsTheAccounts(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	ids := make([]int64, 0, 3)
	for _, name := range []string{"沪深300（周记）", "债券基金（周记）", "货币基金（周记）"} {
		account, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
			Name:          name,
			LedgerType:    "growth",
			Currency:      "CNY",
			OpeningAmount: "10000.00",
			OpeningDate:   "2026-07-01",
		})
		if err != nil {
			t.Fatalf("SaveLedgerAccount(%s): %v", name, err)
		}
		ids = append(ids, account.ID)
	}

	balance := int64(10_000_00)
	for index := 0; index < 12; index++ {
		week := fmt.Sprintf("2026-W%02d", 28+index)
		gain := balance / 100 // 1 % of the opening
		for _, id := range ids {
			if _, err := service.SaveEntry(ctx, weekly.EntryInput{
				LedgerAccountID: id,
				Week:            week,
				Gain:            fmt.Sprintf("%d.%02d", gain/100, gain%100),
			}); err != nil {
				t.Fatalf("SaveEntry(%s): %v", week, err)
			}
		}
		balance += gain
	}

	report, err := service.Report(ctx, "2026-W39", weekly.RangeAll)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	totals := report.Totals
	if totals.Weeks != 12 {
		t.Fatalf("weeks = %d, want 12", totals.Weeks)
	}
	// No flows inside the range, so the page return is the compounded gain over
	// the opening: 12 weeks of 1 % is 12.68 %.
	if !report.Returns.HasMoneyWeighted || report.Returns.MoneyWeightedBp != 1268 {
		t.Fatalf("page return = %d bp (ok=%v), want 1268",
			report.Returns.MoneyWeightedBp, report.Returns.HasMoneyWeighted)
	}
	// The history starts on 2026-07-01, eleven weeks before the report week.
	if report.Returns.HasXirr {
		t.Fatal("an eleven-week history must not show an annualised figure")
	}
	// The first recorded week's bar carries the three accounts' 1 % gains,
	// 3 × 100.00, while the week's return is 100 bp, not 300.
	firstWeekBar := int64(0)
	for _, bar := range report.Bars {
		if bar.Week == "2026-W28" {
			firstWeekBar = bar.Gain
		}
	}
	if want := int64(3 * 10_000_00 / 100); firstWeekBar != want {
		t.Fatalf("W28 bar = %d, want %d", firstWeekBar, want)
	}
}

// An account whose rates are incomplete leaves the page whole and is named,
// instead of contributing half-converted amounts to the figures.
func TestAccountWithoutRateIsExcluded(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	foreign, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name:          "美股（周记）",
		LedgerType:    "growth",
		Currency:      "USD",
		OpeningAmount: "1000.00",
		OpeningDate:   "2026-10-01",
	})
	if err != nil {
		t.Fatalf("SaveLedgerAccount: %v", err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: foreign.ID,
		Week:            "2026-W44",
		Gain:            "10.00",
	}); err != nil {
		t.Fatalf("SaveEntry: %v", err)
	}

	report, err := service.Report(ctx, "2026-W44", weekly.RangeAll)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if report.Returns.HasMoneyWeighted || report.Returns.HasXirr {
		t.Fatal("an excluded account must not leave return figures behind")
	}
	if len(report.ExcludedAccounts) != 1 || report.ExcludedAccounts[0] != "美股（周记）" {
		t.Fatalf("excluded = %v, want 美股（周记）", report.ExcludedAccounts)
	}
	if report.Totals.Closing != 0 || report.Totals.Gain != 0 || report.Totals.Weeks != 0 {
		t.Fatalf("totals = %+v, want zeros without the excluded account", report.Totals)
	}
	if !strings.Contains(report.TotalNote, "汇率") {
		t.Fatalf("total note = %q, want the missing-rate warning", report.TotalNote)
	}
}

// The week arithmetic the report relies on is exercised through the service:
// the current week comes from the clock the service holds.
func TestCurrentWeek(t *testing.T) {
	service, _, _ := newServices(t)
	week := service.CurrentWeek()
	if !weekly.ValidWeek(week) {
		t.Fatalf("CurrentWeek() = %q, want an ISO week", week)
	}
	monday, err := weekly.MondayOf(week)
	if err != nil {
		t.Fatal(err)
	}
	if monday.Weekday() != time.Monday {
		t.Fatalf("%s starts on %s, want a Monday", week, monday.Weekday())
	}
}

// A mid-range account puts its opening into the range's flows, not into V0.
func TestMidRangeAccountEntersAsAFlow(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	early, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "早的", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2026-07-06",
	})
	if err != nil {
		t.Fatal(err)
	}
	late, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "晚的", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2026-09-21",
	})
	if err != nil {
		t.Fatal(err)
	}
	// W28 is twelve weeks before W39; only the early account exists at its start.
	for _, in := range []weekly.EntryInput{
		{LedgerAccountID: early.ID, Week: "2026-W39", Gain: "100.00"},
		{LedgerAccountID: late.ID, Week: "2026-W39", Gain: "50.00"},
	} {
		if _, err := service.SaveEntry(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	report, err := service.Report(ctx, "2026-W39", weekly.RangeLast12Weeks)
	if err != nil {
		t.Fatal(err)
	}
	// V0 10,000, F 10,000 (the late opening at its start week), V1 20,150:
	// 150 / 15,000 = 1.00 %. Counting the late opening in V0 would read 0.75 %.
	if report.Totals.Opening != yuan(10_000) || report.Totals.Inflow != yuan(10_000) {
		t.Fatalf("totals opening/inflow = %d/%d, want 1,000,000/1,000,000",
			report.Totals.Opening, report.Totals.Inflow)
	}
	if report.Totals.Closing != yuan(20_150) {
		t.Fatalf("totals closing = %d, want 2,015,000", report.Totals.Closing)
	}
	if !report.Returns.HasMoneyWeighted || report.Returns.MoneyWeightedBp != 100 {
		t.Fatalf("page return = %d bp (ok=%v), want 100",
			report.Returns.MoneyWeightedBp, report.Returns.HasMoneyWeighted)
	}
}

// A year or more of history unlocks the annualised figure, and it does not
// change with the range.
func TestXirrAppearsAfterOneYearAndIgnoresTheRange(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	account, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "一年", LedgerType: "growth", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2025-09-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: account.ID, Week: "2026-W40", Gain: "1000.00",
	}); err != nil {
		t.Fatal(err)
	}
	all, err := service.Report(ctx, "2026-W40", weekly.RangeAll)
	if err != nil {
		t.Fatal(err)
	}
	if !all.Returns.HasXirr {
		t.Fatalf("XIRR withheld (%q), want a figure after one year", all.Returns.XirrNote)
	}
	// 1.1^(365/398) − 1 = 9.1347 %, so 913 bp: every flow sits on noon UTC, the
	// same basis MondayOf and LastDay use.
	if all.Returns.XirrBp != 913 {
		t.Fatalf("XIRR = %d bp, want 913", all.Returns.XirrBp)
	}
	if all.Returns.XirrFrom != "2025-09-01" {
		t.Fatalf("XIRR from = %q, want 2025-09-01", all.Returns.XirrFrom)
	}
	ytd, err := service.Report(ctx, "2026-W40", weekly.RangeThisYear)
	if err != nil {
		t.Fatal(err)
	}
	if ytd.Returns.XirrBp != all.Returns.XirrBp || ytd.Returns.HasXirr != all.Returns.HasXirr {
		t.Fatalf("XIRR moved with the range: %d vs %d", ytd.Returns.XirrBp, all.Returns.XirrBp)
	}
}

// An account that opens after the report week is not part of the page figures.
func TestFutureAccountIsNotCounted(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	now, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "现在", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2026-09-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "将来", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "5000.00", OpeningDate: "2027-06-01",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: now.ID, Week: "2026-W44", Gain: "100.00",
	}); err != nil {
		t.Fatal(err)
	}
	report, err := service.Report(ctx, "2026-W44", weekly.RangeAll)
	if err != nil {
		t.Fatal(err)
	}
	if report.Totals.Opening != yuan(10_000) || report.Totals.Closing != yuan(10_100) {
		t.Fatalf("totals = %+v, want only the started account", report.Totals)
	}
}

// The curve accrues each week's flows at that week's rate, so its end point
// carries the same figures as the nine cells even when the rate moves.
func TestCurveEndMatchesTotalsAcrossRates(t *testing.T) {
	service, _, st := newServices(t)
	ctx := context.Background()
	if err := st.Queries().UpsertFxRate(ctx, fxRateParams("2026-09", "USD", "7.00")); err != nil {
		t.Fatal(err)
	}
	if err := st.Queries().UpsertFxRate(ctx, fxRateParams("2026-10", "USD", "8.00")); err != nil {
		t.Fatal(err)
	}
	account, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "美股（汇率变动）", LedgerType: "growth", Currency: "USD",
		OpeningAmount: "1000.00", OpeningDate: "2026-09-30",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: account.ID, Week: "2026-W40", Inflow: "100.00",
	}); err != nil {
		t.Fatal(err)
	}
	report, err := service.Report(ctx, "2026-W44", weekly.RangeAll)
	if err != nil {
		t.Fatal(err)
	}
	// Opening 1,000 USD at 7.00, 100 USD in during September at 7.00, closing
	// 1,100 USD at 8.00: the figures include the rate movement by design.
	totals := report.Totals
	if totals.Opening != 700_000 || totals.Inflow != 70_000 || totals.Closing != 880_000 {
		t.Fatalf("totals = opening %d inflow %d closing %d, want 700,000 / 70,000 / 880,000",
			totals.Opening, totals.Inflow, totals.Closing)
	}
	last := report.Curve.Points[len(report.Curve.Points)-1]
	if last.CumulativeIn != totals.Inflow || last.CumulativeNet != totals.NetInflow || last.Closing != totals.Closing {
		t.Fatalf("curve end = %+v, totals = %+v, want the same figures", last, totals)
	}
}

// 今年 starts at ISO week 1 of the report week's own ISO year, even when that
// week's Monday falls in December.
func TestThisYearStartsAtTheReportWeeksIsoYear(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	account, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "年初", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2025-09-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: account.ID, Week: "2025-W50", Gain: "10.00",
	}); err != nil {
		t.Fatal(err)
	}
	// 2026-W01 begins on Monday 2025-12-29, so the ISO year is not the Monday's.
	report, err := service.Report(ctx, "2026-W01", weekly.RangeThisYear)
	if err != nil {
		t.Fatal(err)
	}
	if report.RangeFrom != "2026-W01" || report.RangeTo != "2026-W01" {
		t.Fatalf("range = %s..%s, want 2026-W01..2026-W01", report.RangeFrom, report.RangeTo)
	}
	if report.Totals.Opening != yuan(10_010) {
		t.Fatalf("opening = %d, want 10,010 (the close of 2025-W53)", report.Totals.Opening)
	}
}

// The annualised figure appears at 365 days of history, not at 364.
func TestXirrShowsAt365DaysNot364(t *testing.T) {
	report := func(t *testing.T, openingDate string) weekly.Report {
		t.Helper()
		service, _, _ := newServices(t)
		ctx := context.Background()
		account, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
			Name: "边界", LedgerType: "growth", Currency: "CNY",
			OpeningAmount: "10000.00", OpeningDate: openingDate,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.SaveEntry(ctx, weekly.EntryInput{
			LedgerAccountID: account.ID, Week: "2026-W40", Gain: "1000.00",
		}); err != nil {
			t.Fatal(err)
		}
		result, err := service.Report(ctx, "2026-W40", weekly.RangeAll)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	// 2026-W40 closes on Sunday 2026-10-04.
	if result := report(t, "2025-10-05"); result.Returns.HasXirr {
		t.Fatalf("364 days showed an annualised figure (%d bp)", result.Returns.XirrBp)
	}
	if result := report(t, "2025-10-04"); !result.Returns.HasXirr {
		t.Fatalf("365 days withheld the annualised figure (%q)", result.Returns.XirrNote)
	}
}

// An archived account keeps its entries but leaves the page figures.
func TestArchivedAccountIsLeftOut(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	kept, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "保留", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2026-09-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "归档", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "5000.00", OpeningDate: "2026-09-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []weekly.EntryInput{
		{LedgerAccountID: kept.ID, Week: "2026-W44", Gain: "100.00"},
		{LedgerAccountID: archived.ID, Week: "2026-W44", Gain: "50.00"},
	} {
		if _, err := service.SaveEntry(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.SetLedgerArchived(ctx, archived.ID, true); err != nil {
		t.Fatal(err)
	}
	report, err := service.Report(ctx, "2026-W44", weekly.RangeAll)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Accounts) != 1 || report.Accounts[0].Account.ID != kept.ID {
		t.Fatalf("accounts = %+v, want only the kept one", report.Accounts)
	}
	if report.Totals.Opening != yuan(10_000) || report.Totals.Closing != yuan(10_100) {
		t.Fatalf("totals = %+v, want only the kept account", report.Totals)
	}
	if err := service.SetLedgerArchived(ctx, archived.ID, false); err != nil {
		t.Fatal(err)
	}
	restored, err := service.Report(ctx, "2026-W44", weekly.RangeAll)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.Accounts) != 2 {
		t.Fatalf("accounts after restore = %d, want 2", len(restored.Accounts))
	}
}
