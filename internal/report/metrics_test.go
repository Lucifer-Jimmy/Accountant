package report

import (
	"testing"

	"accountant/internal/ledger"
)

func yuan(cents int64) int64 { return cents * 100 }

func TestMonthlyReturnModifiedDietz(t *testing.T) {
	tests := []struct {
		name         string
		opening      int64
		closing      int64
		contribution int64
		wantBp       int64
		wantErr      bool
	}{
		// (56,200 − 50,000 − 5,000) / (50,000 + 2,500) = 1,200 / 52,500 ≈ 2.29 %.
		{"worked example", yuan(50000), yuan(56200), yuan(5000), 229, false},
		// No contribution: a plain 10 % gain.
		{"no contribution", yuan(10000), yuan(11000), 0, 1000, false},
		// A contribution at the end of the month earns nothing, so the return
		// reflects the money that was at work all month.
		{"contribution and loss", yuan(10000), yuan(9500), 0, -500, false},
		// (10,500 − 10,000 − 1,000) / (10,000 + 500) = −500 / 10,500 ≈ −4.76 %.
		{"loss with contribution", yuan(10000), yuan(10500), yuan(1000), -476, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := ledger.Row{
				Account:            ledger.Account{AccountType: ledger.TypeFund, Currency: "CNY"},
				HasPrev:            true,
				PrevBalance:        tt.opening,
				PrevNetWorthCNY:    tt.opening,
				Balance:            tt.closing,
				BalanceCNY:         tt.closing,
				HasNetContribution: true,
				NetContribution:    tt.contribution,
				NetContributionCNY: tt.contribution,
			}
			got, err := MonthlyReturn(row)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("MonthlyReturn() = %d, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("MonthlyReturn() returned %v", err)
			}
			if got != tt.wantBp {
				t.Fatalf("MonthlyReturn() = %d bp, want %d bp", got, tt.wantBp)
			}
		})
	}
}

func TestMonthlyReturnCashManagement(t *testing.T) {
	// Earnings over the average balance: 20 / 100,015 ≈ 0.02 % = 2 bp.
	row := ledger.Row{
		Account:         ledger.Account{AccountType: ledger.TypeMoneyMarket, Currency: "CNY"},
		HasPrev:         true,
		PrevBalance:     yuan(100000),
		PrevNetWorthCNY: yuan(100000),
		Balance:         yuan(100030),
		BalanceCNY:      yuan(100030),
		HasEarnings:     true,
		Earnings:        yuan(20),
		EarningsCNY:     yuan(20),
	}
	got, err := MonthlyReturn(row)
	if err != nil {
		t.Fatalf("MonthlyReturn() returned %v", err)
	}
	if got != 2 {
		t.Fatalf("MonthlyReturn() = %d bp, want 2 bp", got)
	}
}

func TestMonthlyReturnRejectsNonInvestment(t *testing.T) {
	row := ledger.Row{
		Account:     ledger.Account{AccountType: ledger.TypeBankCurrent},
		HasPrev:     true,
		PrevBalance: yuan(100),
		Balance:     yuan(110),
	}
	if _, err := MonthlyReturn(row); err == nil {
		t.Fatal("a cash account has no investment return")
	}
}

func TestChainAndAnnualize(t *testing.T) {
	// Two months of +1 % each compound to 2.01 %.
	chain, err := ChainMonthly([]int64{100, 100})
	if err != nil {
		t.Fatalf("ChainMonthly returned %v", err)
	}
	if chain != 201 {
		t.Fatalf("chain = %d bp, want 201 bp", chain)
	}
	// A year of +1 % a month is about +12.6825 %.
	year := make([]int64, 12)
	for i := range year {
		year[i] = 100
	}
	chainYear, err := ChainMonthly(year)
	if err != nil {
		t.Fatalf("ChainMonthly returned %v", err)
	}
	if chainYear < 1268 || chainYear > 1269 {
		t.Fatalf("chain over a year = %d bp, want ≈ 1268 bp", chainYear)
	}
	annual, err := Annualize(chainYear, 12)
	if err != nil {
		t.Fatalf("Annualize returned %v", err)
	}
	if annual != chainYear {
		t.Fatalf("annualizing twelve months changed the figure: %d → %d", chainYear, annual)
	}
	// Six months of 1 % extrapolate to the same yearly rate.
	chainHalf, err := ChainMonthly(year[:6])
	if err != nil {
		t.Fatalf("ChainMonthly returned %v", err)
	}
	annualHalf, err := Annualize(chainHalf, 6)
	if err != nil {
		t.Fatalf("Annualize returned %v", err)
	}
	if annualHalf < 1260 || annualHalf > 1275 {
		t.Fatalf("extrapolated annual = %d bp, want ≈ 1268 bp", annualHalf)
	}
}

// A worked balance sheet: 300,000 assets, 5,000 owed, 240,000 invested. Income
// is not recorded, so only the balance-sheet ratios are measured here.
func TestComputeMetricsWorkedExample(t *testing.T) {
	month := ledger.MonthSeries{
		Period:  "2026-10",
		Figures: ledger.Figures{NetWorthCNY: yuan(295000), FinancialNetWorthCNY: yuan(295000), NetWorthChangeCNY: yuan(1000), SavingsCNY: yuan(9000), Complete: true},
		Rows: []ledger.Row{
			{Account: ledger.Account{AccountType: ledger.TypeBankCurrent}, NetWorthCNY: yuan(40000)},
			{Account: ledger.Account{AccountType: ledger.TypeMoneyMarket}, NetWorthCNY: yuan(20000)},
			{Account: ledger.Account{AccountType: ledger.TypeFund}, NetWorthCNY: yuan(240000)},
			{Account: ledger.Account{AccountType: ledger.TypeCreditCard}, NetWorthCNY: -yuan(5000)},
		},
	}
	metrics, err := ComputeMetrics([]ledger.MonthSeries{month}, 0)
	if err != nil {
		t.Fatalf("ComputeMetrics returned %v", err)
	}
	if metrics.TotalAssetsCNY != yuan(300000) {
		t.Errorf("total assets = %d, want %d", metrics.TotalAssetsCNY, yuan(300000))
	}
	if metrics.TotalLiabilitiesCNY != yuan(5000) {
		t.Errorf("total liabilities = %d, want %d", metrics.TotalLiabilitiesCNY, yuan(5000))
	}
	// 5,000 / 300,000 = 1.67 %.
	if metrics.DebtToAssetBp != 167 {
		t.Errorf("debt-to-asset = %d bp, want 167 bp", metrics.DebtToAssetBp)
	}
	// 240,000 / 295,000 = 81.36 %.
	if metrics.InvestmentRatioBp != 8136 {
		t.Errorf("investment ratio = %d bp, want 8136 bp", metrics.InvestmentRatioBp)
	}
	if metrics.SavingsCNY != yuan(9000) {
		t.Errorf("savings = %d, want %d", metrics.SavingsCNY, yuan(9000))
	}
}

// A debt typed as a negative amount turns the liability total negative; the
// note then asks for the sign to be checked instead of reporting no assets.
func TestDebtToAssetNote(t *testing.T) {
	tests := []struct {
		name string
		rows []ledger.Row
		want string
	}{
		{
			name: "negative debt",
			rows: []ledger.Row{
				{Account: ledger.Account{AccountType: ledger.TypeBankCurrent}, NetWorthCNY: yuan(40000)},
				{Account: ledger.Account{AccountType: ledger.TypeCreditCard}, NetWorthCNY: yuan(5000)},
			},
			want: "负债是负数，检查正负号",
		},
		{
			name: "no assets",
			rows: []ledger.Row{
				{Account: ledger.Account{AccountType: ledger.TypeCreditCard}, NetWorthCNY: -yuan(5000)},
			},
			want: "还没有资产记录",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			month := ledger.MonthSeries{Period: "2026-10", Rows: test.rows}
			metrics, err := ComputeMetrics([]ledger.MonthSeries{month}, 0)
			if err != nil {
				t.Fatalf("ComputeMetrics returned %v", err)
			}
			item := debtToAssetItem(metrics)
			if item.HasValue || item.Note != test.want {
				t.Errorf("debt-to-asset = %+v, want no value and note %q", item, test.want)
			}
		})
	}
}
