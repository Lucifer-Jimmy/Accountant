package ledger

import (
	"testing"
)

func cents(yuan int64) int64 { return yuan * 100 }

// A worked example: a debit card 20,000 → 26,800, a credit card 3,000 → 4,000
// owed, an ETF 50,000 → 56,200 with a 5,000 contribution, and a car
// 150,000 → 147,982.21 automatic.
//
//	ΔNW = 9,982.21  Gain = 1,200  Dep = 2,017.79
//	Savings = 10,800: ΔNW + Dep − Gain, the rest of the bridge
func TestDeriveWorkedExample(t *testing.T) {
	car := Account{ID: 4, Name: "车", AccountType: TypeVehicle, Currency: "CNY",
		OpeningKind: OpeningKindExisting, StartPeriod: "2026-09"}
	in := MonthInput{
		Period:     "2026-10",
		PrevPeriod: "2026-09",
		Rows: []Row{
			{
				Account:       Account{ID: 1, Name: "借记卡", AccountType: TypeBankCurrent, Currency: "CNY", OpeningKind: OpeningKindExisting, StartPeriod: "2026-09"},
				HasPrev:       true,
				PrevBalance:   cents(20000),
				Balance:       cents(26800),
				BalanceSource: BalanceSourceManual,
			},
			{
				Account:       Account{ID: 2, Name: "信用卡", AccountType: TypeCreditCard, Currency: "CNY", OpeningKind: OpeningKindExisting, StartPeriod: "2026-09"},
				HasPrev:       true,
				PrevBalance:   cents(3000),
				Balance:       cents(4000),
				BalanceSource: BalanceSourceManual,
			},
			{
				Account:            Account{ID: 3, Name: "沪深300ETF", AccountType: TypeFund, Currency: "CNY", OpeningKind: OpeningKindExisting, StartPeriod: "2026-09"},
				HasPrev:            true,
				PrevBalance:        cents(50000),
				Balance:            cents(56200),
				BalanceSource:      BalanceSourceManual,
				HasNetContribution: true,
				NetContribution:    cents(5000),
			},
			{
				Account:        car,
				HasPrev:        true,
				PrevBalance:    cents(150000),
				Balance:        14798221,
				BalanceSource:  BalanceSourceDepreciation,
				AutomaticValue: 14798221,
			},
		},
		Rates:     map[string]string{},
		PrevRates: map[string]string{},
	}
	figures, err := Derive(in)
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	if figures.PrevNetWorthCNY != cents(217000) {
		t.Errorf("previous net worth = %d, want %d", figures.PrevNetWorthCNY, cents(217000))
	}
	if figures.NetWorthCNY != 22698221 {
		t.Errorf("net worth = %d, want 22698221", figures.NetWorthCNY)
	}
	if figures.NetWorthChangeCNY != 998221 {
		t.Errorf("ΔNW = %d, want 998221", figures.NetWorthChangeCNY)
	}
	if figures.GainCNY != cents(1200) {
		t.Errorf("Gain = %d, want %d", figures.GainCNY, cents(1200))
	}
	if figures.DepreciationCNY != 201779 {
		t.Errorf("Depreciation = %d, want 201779", figures.DepreciationCNY)
	}
	if figures.SavingsCNY != cents(10800) {
		t.Errorf("Savings = %d, want %d: ΔNW minus the gain, plus the depreciation", figures.SavingsCNY, cents(10800))
	}
	if figures.FinancialNetWorthCNY != figures.NetWorthCNY-14798221 {
		t.Errorf("financial net worth = %d", figures.FinancialNetWorthCNY)
	}
	// The bridge must balance to the cent.
	bridge := figures.SavingsCNY + figures.GainCNY - figures.DepreciationCNY +
		figures.RevaluationCNY + figures.FxEffectCNY + figures.NewlyTrackedCNY
	if bridge != figures.NetWorthChangeCNY {
		t.Errorf("bridge = %d, ΔNW = %d", bridge, figures.NetWorthChangeCNY)
	}
}

// An HKD account whose rate moves: the change at this month's rate is flow,
// and the rest of the CNY change is the FX effect, which as a residual also
// absorbs rounding.
func TestDeriveForeignCurrency(t *testing.T) {
	in := MonthInput{
		Period:     "2026-10",
		PrevPeriod: "2026-09",
		Rows: []Row{{
			Account:            Account{ID: 1, Name: "港股账户", AccountType: TypeFund, Currency: "HKD", OpeningKind: OpeningKindExisting, StartPeriod: "2026-09"},
			HasPrev:            true,
			PrevBalance:        10000000, // 100,000.00 HKD
			Balance:            10000000,
			HasNetContribution: true,
			NetContribution:    0,
		}},
		Rates: map[string]string{"HKD": "0.9300"}, PrevRates: map[string]string{"HKD": "0.9000"},
	}
	figures, err := Derive(in)
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	// 100,000 HKD × 0.93 = 93,000 CNY; last month 90,000 CNY; no flow.
	if figures.FxEffectCNY != cents(3000) {
		t.Errorf("FxEffect = %d, want %d", figures.FxEffectCNY, cents(3000))
	}
	if figures.GainCNY != 0 {
		t.Errorf("Gain = %d, want 0 (FX effect is not a gain)", figures.GainCNY)
	}
	if figures.NetWorthChangeCNY != cents(3000) {
		t.Errorf("ΔNW = %d, want %d", figures.NetWorthChangeCNY, cents(3000))
	}
	if figures.SavingsCNY != 0 {
		t.Errorf("Savings = %d, want 0: a pure FX move is not saving", figures.SavingsCNY)
	}
}

// A cash-management account's earnings count as a gain, and the rest of the
// change is cash flow.
func TestDeriveCashManagementEarnings(t *testing.T) {
	in := MonthInput{
		Period:     "2026-10",
		PrevPeriod: "2026-09",
		Rows: []Row{{
			Account:     Account{ID: 1, Name: "余额宝", AccountType: TypeMoneyMarket, Currency: "CNY", OpeningKind: OpeningKindExisting, StartPeriod: "2026-09"},
			HasPrev:     true,
			PrevBalance: cents(100000),
			Balance:     cents(100030),
			HasEarnings: true,
			Earnings:    cents(20),
		}},
		Rates:     map[string]string{},
		PrevRates: map[string]string{},
	}
	figures, err := Derive(in)
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	if figures.GainCNY != cents(20) {
		t.Errorf("Gain = %d, want %d", figures.GainCNY, cents(20))
	}
	// ΔNW = 30; Savings = 30 − 20 = 10. The other 10 is a transfer the cash
	// flow does not record, so it stays in savings.
	if figures.SavingsCNY != cents(10) {
		t.Errorf("Savings = %d, want %d", figures.SavingsCNY, cents(10))
	}
}

// A restricted account: the change minus the money moved in is contribution
// income, from payroll contributions and interest.
func TestDeriveRestrictedAccountIncome(t *testing.T) {
	in := MonthInput{
		Period:     "2026-10",
		PrevPeriod: "2026-09",
		Rows: []Row{{
			Account:            Account{ID: 1, Name: "公积金", AccountType: TypeHousingFund, Currency: "CNY", OpeningKind: OpeningKindExisting, StartPeriod: "2026-09"},
			HasPrev:            true,
			PrevBalance:        cents(50000),
			Balance:            cents(52000),
			HasNetContribution: true,
			NetContribution:    cents(1500), // paid in from the user's other accounts
		}},
		Rates:     map[string]string{},
		PrevRates: map[string]string{},
	}
	figures, err := Derive(in)
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	// 2,000 change − 1,500 moved in = 500 payroll contribution + interest.
	if figures.ContributionIncomeCNY != cents(500) {
		t.Errorf("RestrictedIncome = %d, want %d", figures.ContributionIncomeCNY, cents(500))
	}
	if figures.SavingsCNY != cents(2000) {
		t.Errorf("Savings = %d, want %d", figures.SavingsCNY, cents(2000))
	}
	// A restricted account's change is a flow the bridge cannot explain, so it
	// stays in savings.
	bridge := figures.SavingsCNY + figures.GainCNY - figures.DepreciationCNY +
		figures.RevaluationCNY + figures.FxEffectCNY + figures.NewlyTrackedCNY
	if bridge != figures.NetWorthChangeCNY {
		t.Errorf("bridge = %d, ΔNW = %d", bridge, figures.NetWorthChangeCNY)
	}
}

// An account that already existed counts as newly tracked in its first month.
func TestDeriveNewlyTrackedExisting(t *testing.T) {
	in := MonthInput{
		Period: "2026-10",
		Rows: []Row{{
			Account: Account{ID: 1, Name: "旧存折", AccountType: TypeBankCurrent, Currency: "CNY", OpeningKind: OpeningKindExisting, StartPeriod: "2026-10"},
			Balance: cents(5000),
			HasPrev: false,
		}},
		Rates:     map[string]string{},
		PrevRates: map[string]string{},
	}
	figures, err := Derive(in)
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	if figures.NewlyTrackedCNY != cents(5000) {
		t.Errorf("NewlyTracked = %d, want %d", figures.NewlyTrackedCNY, cents(5000))
	}
	if figures.SavingsCNY != 0 {
		t.Errorf("Savings = %d, want 0: a newly tracked account is not saving", figures.SavingsCNY)
	}
	if figures.NetWorthChangeCNY != figures.NewlyTrackedCNY {
		t.Errorf("bridge does not balance")
	}
}

// A funded account is treated as if last month's balance were 0, so the money
// moved into it is not a gain.
func TestDeriveNewlyFundedInvestment(t *testing.T) {
	in := MonthInput{
		Period: "2026-10",
		Rows: []Row{{
			Account:            Account{ID: 1, Name: "新 ETF", AccountType: TypeFund, Currency: "CNY", OpeningKind: OpeningKindFunded, StartPeriod: "2026-10"},
			Balance:            cents(20000),
			HasNetContribution: true,
			NetContribution:    cents(20000),
		}},
		Rates:     map[string]string{},
		PrevRates: map[string]string{},
	}
	figures, err := Derive(in)
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	if figures.NewlyTrackedCNY != 0 {
		t.Errorf("NewlyTracked = %d, want 0", figures.NewlyTrackedCNY)
	}
	if figures.GainCNY != 0 {
		t.Errorf("Gain = %d, want 0: funded money is not a gain", figures.GainCNY)
	}
	if figures.SavingsCNY != cents(20000) {
		t.Errorf("Savings = %d, want %d", figures.SavingsCNY, cents(20000))
	}
}

// Selling a fixed asset: the value drops to 0 in the sale month, and the sale
// price is a transfer to cash, not savings.
func TestDeriveDisposal(t *testing.T) {
	in := MonthInput{
		Period:     "2026-10",
		PrevPeriod: "2026-09",
		Rows: []Row{
			{
				Account:        Account{ID: 1, Name: "车", AccountType: TypeVehicle, Currency: "CNY", OpeningKind: OpeningKindExisting, StartPeriod: "2026-09"},
				HasPrev:        true,
				PrevBalance:    cents(100000),
				Balance:        0,
				BalanceSource:  BalanceSourceDisposal,
				AutomaticValue: cents(98000),
				DisposalPrice:  cents(95000),
			},
			{
				Account:     Account{ID: 2, Name: "借记卡", AccountType: TypeBankCurrent, Currency: "CNY", OpeningKind: OpeningKindExisting, StartPeriod: "2026-09"},
				HasPrev:     true,
				PrevBalance: cents(10000),
				Balance:     cents(105000),
			},
		},
		Rates:     map[string]string{},
		PrevRates: map[string]string{},
	}
	figures, err := Derive(in)
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	// The car leaves at its last recorded value and 95,000 arrives as cash, so
	// net worth falls by the 5,000 sale loss, which revaluation explains. The
	// 95,000 itself is a transfer, not savings, and neither is the car's exit.
	if figures.NetWorthChangeCNY != cents(-5000) {
		t.Errorf("ΔNW = %d, want %d (sale loss)", figures.NetWorthChangeCNY, cents(-5000))
	}
	if figures.RevaluationCNY != cents(-3000) {
		t.Errorf("Revaluation = %d, want %d (95,000 sale − 98,000 automatic)", figures.RevaluationCNY, cents(-3000))
	}
	if figures.DepreciationCNY != cents(2000) {
		t.Errorf("Depreciation = %d, want %d", figures.DepreciationCNY, cents(2000))
	}
	if figures.SavingsCNY != 0 {
		t.Errorf("Savings = %d, want 0: the car's exit and the 95,000 cash entry are transfers that cancel out", figures.SavingsCNY)
	}
}

func TestDeriveMissingRate(t *testing.T) {
	in := MonthInput{
		Period: "2026-10",
		Rows: []Row{{
			Account: Account{ID: 1, Name: "US", AccountType: TypeBankCurrent, Currency: "USD", OpeningKind: OpeningKindExisting, StartPeriod: "2026-10"},
			Balance: cents(100),
		}},
		Rates:     map[string]string{},
		PrevRates: map[string]string{},
	}
	// A missing rate marks the month incomplete instead of failing it: the
	// page still shows the other accounts and asks for the rate.
	figures, err := Derive(in)
	if err != nil {
		t.Fatalf("Derive returned %v", err)
	}
	if figures.Complete {
		t.Error("a month with a missing rate must not be complete")
	}
	if figures.NetWorthCNY != 0 {
		t.Errorf("net worth = %d, want 0 while the rate is missing", figures.NetWorthCNY)
	}
}
