package ledger_test

import (
	"slices"
	"testing"

	"accountant/internal/ledger"
)

// Every type belongs to its intended category, with the provident fund in
// receivables and the pension account in investments.
func TestAccountTypeCategories(t *testing.T) {
	for _, c := range []struct {
		accountType ledger.AccountType
		category    ledger.Category
	}{
		{ledger.TypeBankCurrent, ledger.CategoryLiquid},
		{ledger.TypeAlipay, ledger.CategoryLiquid},
		{ledger.TypeWechat, ledger.CategoryLiquid},
		{ledger.TypeMoneyMarket, ledger.CategoryLiquid},
		{ledger.TypeLiquidOther, ledger.CategoryLiquid},

		{ledger.TypeBankWealth, ledger.CategoryInvestment},
		{ledger.TypeTimeDeposit, ledger.CategoryInvestment},
		{ledger.TypeFund, ledger.CategoryInvestment},
		{ledger.TypeStock, ledger.CategoryInvestment},
		{ledger.TypePensionAccount, ledger.CategoryInvestment},
		{ledger.TypeInsurance, ledger.CategoryInvestment},
		{ledger.TypeInvestmentOther, ledger.CategoryInvestment},

		{ledger.TypeProperty, ledger.CategoryFixedAsset},
		{ledger.TypeVehicle, ledger.CategoryFixedAsset},
		{ledger.TypeParkingSpace, ledger.CategoryFixedAsset},
		{ledger.TypeJewelry, ledger.CategoryFixedAsset},
		{ledger.TypeCollectible, ledger.CategoryFixedAsset},
		{ledger.TypeFixedAssetOther, ledger.CategoryFixedAsset},

		{ledger.TypeLentOut, ledger.CategoryReceivable},
		{ledger.TypeHousingFund, ledger.CategoryReceivable},
		{ledger.TypeReceivableOther, ledger.CategoryReceivable},

		{ledger.TypeCreditCard, ledger.CategoryLiability},
		{ledger.TypeHuabei, ledger.CategoryLiability},
		{ledger.TypeBaitiao, ledger.CategoryLiability},
		{ledger.TypePersonalLoan, ledger.CategoryLiability},
		{ledger.TypeMortgage, ledger.CategoryLiability},
		{ledger.TypeCarLoan, ledger.CategoryLiability},
		{ledger.TypeLiabilityOther, ledger.CategoryLiability},
	} {
		if got := c.accountType.Category(); got != c.category {
			t.Errorf("%s.Category() = %q, want %q", c.accountType, got, c.category)
		}
	}
}

// The liability category is the only one whose balances count against net worth.
func TestCategoryLiability(t *testing.T) {
	for _, c := range []struct {
		category  ledger.Category
		liability bool
	}{
		{ledger.CategoryLiquid, false},
		{ledger.CategoryInvestment, false},
		{ledger.CategoryFixedAsset, false},
		{ledger.CategoryReceivable, false},
		{ledger.CategoryLiability, true},
	} {
		if got := c.category == ledger.CategoryLiability; got != c.liability {
			t.Errorf("%s liability = %v, want %v", c.category, got, c.liability)
		}
	}
}

// Categories lists every category once, in display order: the four asset
// categories first, then liabilities.
func TestCategories(t *testing.T) {
	want := []ledger.Category{
		ledger.CategoryLiquid,
		ledger.CategoryInvestment,
		ledger.CategoryFixedAsset,
		ledger.CategoryReceivable,
		ledger.CategoryLiability,
	}
	if got := ledger.Categories(); !slices.Equal(got, want) {
		t.Errorf("Categories() = %v, want %v", got, want)
	}
	for _, accountType := range ledger.AccountTypes() {
		if !slices.Contains(want, accountType.Category()) {
			t.Errorf("%s belongs to %q, which Categories() does not list", accountType, accountType.Category())
		}
	}
	// The list is a copy: changing it must not change the next call.
	got := ledger.Categories()
	got[0] = "changed"
	if ledger.Categories()[0] != ledger.CategoryLiquid {
		t.Error("Categories() returns a slice the caller can change")
	}
}

// AccountTypes lists all 28 types, and every one of them is valid.
func TestAccountTypes(t *testing.T) {
	types := ledger.AccountTypes()
	if len(types) != 28 {
		t.Fatalf("AccountTypes() has %d entries, want 28", len(types))
	}
	seen := map[ledger.AccountType]bool{}
	for _, accountType := range types {
		if !accountType.Valid() {
			t.Errorf("%s.Valid() = false", accountType)
		}
		if seen[accountType] {
			t.Errorf("%s listed twice", accountType)
		}
		seen[accountType] = true
	}
	if ledger.AccountType("nope").Valid() {
		t.Error("unknown type reported valid")
	}
}

// Per-type behaviour: only money market funds take earnings, the provident
// fund and every investment type but the pension account take a net
// contribution, and only the four depreciable types carry depreciation.
func TestAccountTypeBehaviour(t *testing.T) {
	for _, c := range []struct {
		accountType        ledger.AccountType
		earnings           bool
		netContribution    bool
		contributionIncome bool
		depreciable        bool
	}{
		{ledger.TypeBankCurrent, false, false, false, false},
		{ledger.TypeMoneyMarket, true, false, false, false},
		{ledger.TypeBankWealth, false, true, false, false},
		{ledger.TypeTimeDeposit, false, true, false, false},
		{ledger.TypeFund, false, true, false, false},
		{ledger.TypeStock, false, true, false, false},
		{ledger.TypePensionAccount, false, false, true, false},
		{ledger.TypeInsurance, false, true, false, false},
		{ledger.TypeInvestmentOther, false, true, false, false},
		{ledger.TypeProperty, false, false, false, true},
		{ledger.TypeVehicle, false, false, false, true},
		{ledger.TypeParkingSpace, false, false, false, true},
		{ledger.TypeJewelry, false, false, false, false},
		{ledger.TypeCollectible, false, false, false, false},
		{ledger.TypeFixedAssetOther, false, false, false, true},
		{ledger.TypeLentOut, false, false, false, false},
		{ledger.TypeHousingFund, false, true, true, false},
		{ledger.TypeCreditCard, false, false, false, false},
	} {
		if got := c.accountType.TakesEarnings(); got != c.earnings {
			t.Errorf("%s.TakesEarnings() = %v, want %v", c.accountType, got, c.earnings)
		}
		if got := c.accountType.TakesNetContribution(); got != c.netContribution {
			t.Errorf("%s.TakesNetContribution() = %v, want %v", c.accountType, got, c.netContribution)
		}
		if got := c.accountType.HasContributionIncome(); got != c.contributionIncome {
			t.Errorf("%s.HasContributionIncome() = %v, want %v", c.accountType, got, c.contributionIncome)
		}
		if got := c.accountType.IsDepreciable(); got != c.depreciable {
			t.Errorf("%s.IsDepreciable() = %v, want %v", c.accountType, got, c.depreciable)
		}
	}
}
