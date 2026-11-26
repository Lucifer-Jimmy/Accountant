package export

import (
	"accountant/internal/ledger"
	"accountant/internal/weekly"
)

// The Chinese labels below mirror the UI's (frontend/src/lib/labels.ts). They
// live here because an export is a document: a spreadsheet full of
// `bank_current` and `fixed_asset` is unreadable without the app open.

// accountTypeLabel is the Chinese name of an account type.
func accountTypeLabel(accountType ledger.AccountType) string {
	if label, ok := accountTypeLabels[accountType]; ok {
		return label
	}
	return string(accountType)
}

var accountTypeLabels = map[ledger.AccountType]string{
	ledger.TypeBankCurrent: "银行活期",
	ledger.TypeAlipay:      "支付宝",
	ledger.TypeWechat:      "微信",
	ledger.TypeMoneyMarket: "货币基金",
	ledger.TypeLiquidOther: "其他流动资金",

	ledger.TypeBankWealth:      "银行理财",
	ledger.TypeTimeDeposit:     "定期存款",
	ledger.TypeFund:            "基金",
	ledger.TypeStock:           "股票",
	ledger.TypePensionAccount:  "个人养老金账户",
	ledger.TypeInsurance:       "保险",
	ledger.TypeInvestmentOther: "其他投资",

	ledger.TypeProperty:        "房产",
	ledger.TypeVehicle:         "汽车",
	ledger.TypeParkingSpace:    "车位",
	ledger.TypeJewelry:         "金银珠宝",
	ledger.TypeCollectible:     "收藏品",
	ledger.TypeFixedAssetOther: "其他固定资产",

	ledger.TypeLentOut:         "借给他人的钱",
	ledger.TypeHousingFund:     "公积金",
	ledger.TypeReceivableOther: "其他应收款",

	ledger.TypeCreditCard:     "信用卡",
	ledger.TypeHuabei:         "花呗",
	ledger.TypeBaitiao:        "京东白条",
	ledger.TypePersonalLoan:   "个人借款",
	ledger.TypeMortgage:       "房屋贷款",
	ledger.TypeCarLoan:        "汽车贷款",
	ledger.TypeLiabilityOther: "其他负债",
}

// categoryLabel is the Chinese name of a category.
func categoryLabel(category ledger.Category) string {
	if label, ok := categoryLabels[category]; ok {
		return label
	}
	return string(category)
}

var categoryLabels = map[ledger.Category]string{
	ledger.CategoryLiquid:     "流动资金",
	ledger.CategoryInvestment: "投资理财",
	ledger.CategoryFixedAsset: "固定资产",
	ledger.CategoryReceivable: "应收款",
	ledger.CategoryLiability:  "负债",
}

// ledgerTypeLabel is the Chinese name of a ledger type.
func ledgerTypeLabel(ledgerType weekly.LedgerType) string {
	if label, ok := ledgerTypeLabels[ledgerType]; ok {
		return label
	}
	return string(ledgerType)
}

var ledgerTypeLabels = map[weekly.LedgerType]string{
	weekly.LedgerTypeLiquid: "活期",
	weekly.LedgerTypeSteady: "稳健",
	weekly.LedgerTypeGrowth: "成长",
}
