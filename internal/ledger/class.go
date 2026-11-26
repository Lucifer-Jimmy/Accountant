// Package ledger owns accounts, month-end records, fixed-asset depreciation
// and the derived figures of a month.
//
// Calculations are pure functions in their own files, so they are tested
// without a database. The Wails-facing service (service.go) only validates
// input, runs queries in a transaction and emits events.
package ledger

// AccountType is an account's subcategory, stored in accounts.account_type. It
// is the one thing the user picks, and it decides whether a balance change is
// an investment gain, a depreciation, a transfer or nothing.
type AccountType string

// The 28 account types, in the order the account form lists them.
const (
	// Liquid.
	TypeBankCurrent AccountType = "bank_current"
	TypeAlipay      AccountType = "alipay"
	TypeWechat      AccountType = "wechat"
	TypeMoneyMarket AccountType = "money_market"
	TypeLiquidOther AccountType = "liquid_other"

	// Investment.
	TypeBankWealth      AccountType = "bank_wealth"
	TypeTimeDeposit     AccountType = "time_deposit" // includes large-denomination certificates of deposit
	TypeFund            AccountType = "fund"
	TypeStock           AccountType = "stock"
	TypePensionAccount  AccountType = "pension_account"
	TypeInsurance       AccountType = "insurance"
	TypeInvestmentOther AccountType = "investment_other"

	// Fixed asset.
	TypeProperty        AccountType = "property"
	TypeVehicle         AccountType = "vehicle"
	TypeParkingSpace    AccountType = "parking_space"
	TypeJewelry         AccountType = "jewelry" // includes gold and silver
	TypeCollectible     AccountType = "collectible"
	TypeFixedAssetOther AccountType = "fixed_asset_other"

	// Receivable.
	TypeLentOut         AccountType = "lent_out"
	TypeHousingFund     AccountType = "housing_fund"
	TypeReceivableOther AccountType = "receivable_other"

	// Liability.
	TypeCreditCard     AccountType = "credit_card"
	TypeHuabei         AccountType = "huabei"
	TypeBaitiao        AccountType = "baitiao"
	TypePersonalLoan   AccountType = "personal_loan"
	TypeMortgage       AccountType = "mortgage"
	TypeCarLoan        AccountType = "car_loan"
	TypeLiabilityOther AccountType = "liability_other"
)

// Category is the top-level group of an account type. It is derived from the
// type and never stored, so changing the grouping needs no data change.
type Category string

// The five categories, in the order pages and charts show them.
const (
	CategoryLiquid     Category = "liquid"
	CategoryInvestment Category = "investment"
	CategoryFixedAsset Category = "fixed_asset"
	CategoryReceivable Category = "receivable"
	CategoryLiability  Category = "liability"
)

// Categories lists every category in display order.
func Categories() []Category {
	return []Category{
		CategoryLiquid,
		CategoryInvestment,
		CategoryFixedAsset,
		CategoryReceivable,
		CategoryLiability,
	}
}

// AccountTypes lists every account type in the order the account form shows it:
// grouped by category, assets first and liabilities last.
func AccountTypes() []AccountType {
	return []AccountType{
		TypeBankCurrent, TypeAlipay, TypeWechat, TypeMoneyMarket, TypeLiquidOther,
		TypeBankWealth, TypeTimeDeposit, TypeFund, TypeStock, TypePensionAccount,
		TypeInsurance, TypeInvestmentOther,
		TypeProperty, TypeVehicle, TypeParkingSpace, TypeJewelry, TypeCollectible,
		TypeFixedAssetOther,
		TypeLentOut, TypeHousingFund, TypeReceivableOther,
		TypeCreditCard, TypeHuabei, TypeBaitiao, TypePersonalLoan, TypeMortgage,
		TypeCarLoan, TypeLiabilityOther,
	}
}

// Category returns the category an account type belongs to, or "" when the
// type is unknown.
func (t AccountType) Category() Category {
	switch t {
	case TypeBankCurrent, TypeAlipay, TypeWechat, TypeMoneyMarket, TypeLiquidOther:
		return CategoryLiquid
	case TypeBankWealth, TypeTimeDeposit, TypeFund, TypeStock, TypePensionAccount,
		TypeInsurance, TypeInvestmentOther:
		return CategoryInvestment
	case TypeProperty, TypeVehicle, TypeParkingSpace, TypeJewelry, TypeCollectible,
		TypeFixedAssetOther:
		return CategoryFixedAsset
	case TypeLentOut, TypeHousingFund, TypeReceivableOther:
		return CategoryReceivable
	case TypeCreditCard, TypeHuabei, TypeBaitiao, TypePersonalLoan, TypeMortgage,
		TypeCarLoan, TypeLiabilityOther:
		return CategoryLiability
	default:
		return ""
	}
}

// IsLiability reports whether the balance is money owed. Liabilities are
// recorded as positive amounts and enter every total with a negative sign.
func (t AccountType) IsLiability() bool {
	return t.Category() == CategoryLiability
}

// IsShortTermLiability reports whether the debt is due within a month: a
// credit card, Huabei or Baitiao balance. Only these come off the stable
// bucket of the allocation base; other liabilities leave it alone.
func (t AccountType) IsShortTermLiability() bool {
	switch t {
	case TypeCreditCard, TypeHuabei, TypeBaitiao:
		return true
	default:
		return false
	}
}

// IsFixedAsset reports whether the type belongs to the fixed-asset category.
func (t AccountType) IsFixedAsset() bool {
	return t.Category() == CategoryFixedAsset
}

// IsInvestment reports whether the type is an investment, whose change splits
// into net contribution and gain unless it is the pension account.
func (t AccountType) IsInvestment() bool {
	return t.Category() == CategoryInvestment
}

// TakesEarnings reports whether the type takes a monthly earnings figure. Only
// money-market accounts do: everyday payments come out of them, so their net
// contribution is unknown, but their app shows the month's earnings.
func (t AccountType) TakesEarnings() bool {
	return t == TypeMoneyMarket
}

// IsCashFlowOnly reports whether the type's whole change is cash flow, with no
// gain of its own; a liability's change counts as a principal transfer.
func (t AccountType) IsCashFlowOnly() bool {
	c := t.Category()
	return c == CategoryLiquid || c == CategoryReceivable || c == CategoryLiability
}

// HasContributionIncome reports whether the type's growth beyond its net
// contribution shows as estimated income: payroll contributions and interest
// in the provident fund and the pension account. It feeds no total.
func (t AccountType) HasContributionIncome() bool {
	return t == TypePensionAccount || t == TypeHousingFund
}

// TakesNetContribution reports whether the type takes a monthly net
// contribution: every investment type but the pension account, and the
// provident fund.
func (t AccountType) TakesNetContribution() bool {
	return (t.IsInvestment() && t != TypePensionAccount) || t == TypeHousingFund
}

// IsDepreciable reports whether the type's value falls automatically each
// month. Jewellery and collectibles do not: their value is whatever the user
// last entered.
func (t AccountType) IsDepreciable() bool {
	switch t {
	case TypeProperty, TypeVehicle, TypeParkingSpace, TypeFixedAssetOther:
		return true
	default:
		return false
	}
}

// Valid reports whether t is one of the 28 account types.
func (t AccountType) Valid() bool {
	return t.Category() != ""
}

// Valid reports whether c is one of the five categories.
func (c Category) Valid() bool {
	for _, known := range Categories() {
		if c == known {
			return true
		}
	}
	return false
}

// OpeningKind tells an account that existed before tracking began from one
// opened or bought with tracked money.
type OpeningKind string

// The opening kinds.
const (
	OpeningKindExisting OpeningKind = "existing"
	OpeningKindFunded   OpeningKind = "funded"
)

// DepreciationMethod names one of the two fixed-asset depreciation methods.
type DepreciationMethod string

// The depreciation methods.
const (
	DepreciationStraightLine     DepreciationMethod = "straight_line"
	DepreciationDecliningBalance DepreciationMethod = "declining_balance"
)

// BalanceSource says where a snapshot's balance came from.
type BalanceSource string

// The balance sources.
const (
	BalanceSourceManual       BalanceSource = "manual"
	BalanceSourceDepreciation BalanceSource = "depreciation"
	BalanceSourceRevaluation  BalanceSource = "revaluation"
	BalanceSourceDisposal     BalanceSource = "disposal"
)

// Valid reports whether k is one of the two opening kinds.
func (k OpeningKind) Valid() bool {
	return k == OpeningKindExisting || k == OpeningKindFunded
}

// Valid reports whether m is one of the two depreciation methods.
func (m DepreciationMethod) Valid() bool {
	return m == DepreciationStraightLine || m == DepreciationDecliningBalance
}

// Valid reports whether v is one of the four balance sources.
func (v BalanceSource) Valid() bool {
	switch v {
	case BalanceSourceManual, BalanceSourceDepreciation, BalanceSourceRevaluation, BalanceSourceDisposal:
		return true
	default:
		return false
	}
}
