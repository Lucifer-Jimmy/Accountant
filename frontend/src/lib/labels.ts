/**
 * The one place enum values become Chinese labels; code, database values and the
 * Go API stay English. Accounts have a category (five, derived in Go) and a
 * stored account type (28); colours are defined once here so no chart can give
 * a type a second hue.
 */

export const CATEGORY_ORDER = [
  "liquid",
  "investment",
  "fixed_asset",
  "receivable",
  "liability",
] as const

export type Category = (typeof CATEGORY_ORDER)[number]

export const CATEGORY_LABELS: Record<Category, string> = {
  liquid: "流动资金",
  investment: "投资理财",
  fixed_asset: "固定资产",
  receivable: "应收款",
  liability: "负债",
}

/** The four asset categories, which the asset total and the structure charts use. */
export const ASSET_CATEGORIES: Category[] = ["liquid", "investment", "fixed_asset", "receivable"]

export function categoryLabel(value: string): string {
  return CATEGORY_LABELS[value as Category] ?? value
}

/**
 * What each category holds, in the account types' own words. The monthly page
 * shows it for a step with no account, so the user knows what belongs there.
 */
export const CATEGORY_EXAMPLES: Record<Category, string> = {
  liquid: "银行活期、支付宝和微信里的余额、货币基金",
  investment: "银行理财、定期存款、基金、股票、个人养老金和保险",
  fixed_asset: "房子、车、车位、金银珠宝和收藏品",
  receivable: "借给别人的钱和公积金",
  liability: "信用卡、花呗、白条和各种贷款",
}

/**
 * Each category owns one chart hue and each type is a step of it, in one table so
 * a type and a category never land on the same colour by accident.
 */
interface TypeColor {
  /** The category's own colour. */
  category: string
  /** Per-type steps of that hue, keyed by account type. */
  types: Record<string, string>
}

export const CATEGORY_COLORS: Record<Category, TypeColor> = {
  liquid: {
    category: "var(--chart-5)",
    types: {
      bank_current: "color-mix(in oklch, var(--chart-5) 100%, white)",
      alipay: "color-mix(in oklch, var(--chart-5) 82%, white)",
      wechat: "color-mix(in oklch, var(--chart-5) 64%, white)",
      money_market: "color-mix(in oklch, var(--chart-5) 46%, white)",
      liquid_other: "color-mix(in oklch, var(--chart-5) 28%, white)",
    },
  },
  investment: {
    category: "var(--chart-3)",
    types: {
      bank_wealth: "color-mix(in oklch, var(--chart-3) 100%, white)",
      time_deposit: "color-mix(in oklch, var(--chart-3) 86%, white)",
      fund: "color-mix(in oklch, var(--chart-3) 72%, white)",
      stock: "color-mix(in oklch, var(--chart-3) 58%, white)",
      pension_account: "color-mix(in oklch, var(--chart-3) 44%, white)",
      insurance: "color-mix(in oklch, var(--chart-3) 30%, white)",
      investment_other: "color-mix(in oklch, var(--chart-3) 16%, white)",
    },
  },
  fixed_asset: {
    category: "var(--chart-6)",
    types: {
      property: "color-mix(in oklch, var(--chart-6) 100%, white)",
      vehicle: "color-mix(in oklch, var(--chart-6) 80%, white)",
      parking_space: "color-mix(in oklch, var(--chart-6) 60%, white)",
      jewelry: "color-mix(in oklch, var(--chart-6) 40%, white)",
      collectible: "color-mix(in oklch, var(--chart-6) 20%, white)",
      fixed_asset_other: "color-mix(in oklch, var(--chart-6) 10%, white)",
    },
  },
  receivable: {
    category: "var(--chart-2)",
    types: {
      lent_out: "color-mix(in oklch, var(--chart-2) 100%, white)",
      housing_fund: "color-mix(in oklch, var(--chart-2) 70%, white)",
      receivable_other: "color-mix(in oklch, var(--chart-2) 40%, white)",
    },
  },
  liability: {
    category: "var(--chart-4)",
    types: {
      credit_card: "color-mix(in oklch, var(--chart-4) 100%, white)",
      huabei: "color-mix(in oklch, var(--chart-4) 86%, white)",
      baitiao: "color-mix(in oklch, var(--chart-4) 72%, white)",
      personal_loan: "color-mix(in oklch, var(--chart-4) 58%, white)",
      mortgage: "color-mix(in oklch, var(--chart-4) 44%, white)",
      car_loan: "color-mix(in oklch, var(--chart-4) 30%, white)",
      liability_other: "color-mix(in oklch, var(--chart-4) 16%, white)",
    },
  },
}

/** colorForCategory returns the one colour a category is drawn in. */
export function colorForCategory(value: string): string {
  const entry = CATEGORY_COLORS[value as Category]
  return entry?.category ?? "var(--muted-foreground)"
}

/** The stored account types (subcategories), grouped by category as the form lists them. */
export const ACCOUNT_TYPES_BY_CATEGORY: Record<Category, string[]> = {
  liquid: ["bank_current", "alipay", "wechat", "money_market", "liquid_other"],
  investment: [
    "bank_wealth",
    "time_deposit",
    "fund",
    "stock",
    "pension_account",
    "insurance",
    "investment_other",
  ],
  fixed_asset: [
    "property",
    "vehicle",
    "parking_space",
    "jewelry",
    "collectible",
    "fixed_asset_other",
  ],
  receivable: ["lent_out", "housing_fund", "receivable_other"],
  liability: [
    "credit_card",
    "huabei",
    "baitiao",
    "personal_loan",
    "mortgage",
    "car_loan",
    "liability_other",
  ],
}

const ACCOUNT_TYPE_LABELS: Record<string, string> = {
  bank_current: "银行活期",
  alipay: "支付宝",
  wechat: "微信",
  money_market: "货币基金",
  liquid_other: "其他",
  bank_wealth: "银行理财",
  time_deposit: "定期存款/大额存单",
  fund: "基金",
  stock: "股票",
  pension_account: "个人养老金账户",
  insurance: "保险",
  investment_other: "其他",
  property: "房产",
  vehicle: "汽车",
  parking_space: "车位",
  jewelry: "金银珠宝",
  collectible: "收藏品",
  fixed_asset_other: "其他",
  lent_out: "借给他人的钱",
  housing_fund: "公积金",
  receivable_other: "其他",
  credit_card: "信用卡",
  huabei: "花呗",
  baitiao: "京东白条",
  personal_loan: "个人借款",
  mortgage: "房屋贷款",
  car_loan: "汽车贷款",
  liability_other: "其他",
}

export function accountTypeLabel(value: string): string {
  return ACCOUNT_TYPE_LABELS[value] ?? value
}

/** CATEGORY_OF maps a type to its category, mirroring ledger.AccountType.Category(). */
export const CATEGORY_OF: Record<string, Category> = Object.fromEntries(
  CATEGORY_ORDER.flatMap((category) =>
    ACCOUNT_TYPES_BY_CATEGORY[category].map((accountType) => [accountType, category]),
  ),
)

export function categoryOfType(value: string): Category | undefined {
  return CATEGORY_OF[value]
}

/** The currencies the app offers by name; any ISO code is still accepted. */
export const CURRENCIES = [
  "CNY",
  "USD",
  "HKD",
  "EUR",
  "JPY",
  "GBP",
  "SGD",
  "AUD",
  "CAD",
  "TWD",
  "MOP",
] as const

export const CURRENCY_LABELS: Record<string, string> = {
  CNY: "人民币 CNY",
  USD: "美元 USD",
  HKD: "港币 HKD",
  EUR: "欧元 EUR",
  JPY: "日元 JPY",
  GBP: "英镑 GBP",
  SGD: "新加坡元 SGD",
  AUD: "澳元 AUD",
  CAD: "加元 CAD",
  TWD: "新台币 TWD",
  MOP: "澳门元 MOP",
}

export function currencyLabel(value: string): string {
  return CURRENCY_LABELS[value] ?? value
}

/**
 * currencyName is the Chinese name alone ("人民币" for CNY), short enough to sit
 * beside a donut slice; every label above is the name, a space and the code.
 */
export function currencyName(value: string): string {
  return CURRENCY_LABELS[value]?.split(" ")[0] ?? value
}

const VALUE_SOURCE_LABELS: Record<string, string> = {
  manual: "手动填写",
  depreciation: "自动折旧",
  revaluation: "重估",
  disposal: "已处置",
}

export function valueSourceLabel(value: string): string {
  return VALUE_SOURCE_LABELS[value] ?? value
}

const OPENING_KIND_LABELS: Record<string, string> = {
  existing: "原有账户",
  funded: "本月新开/买入",
}

export function openingKindLabel(value: string): string {
  return OPENING_KIND_LABELS[value] ?? value
}

const METHOD_LABELS: Record<string, string> = {
  straight_line: "直线法",
  declining_balance: "余额递减法",
}

export function depreciationMethodLabel(value: string): string {
  return METHOD_LABELS[value] ?? value
}

const SOURCE_LABELS: Record<string, string> = {
  frankfurter: "Frankfurter",
  manual: "手动",
}

export function rateSourceLabel(value: string): string {
  return SOURCE_LABELS[value] ?? value
}

/** Whether the type is one of the fixed-asset types. */
export function isFixedAssetType(value: string): boolean {
  return categoryOfType(value) === "fixed_asset"
}

/** Whether the type is a liability. */
export function isLiabilityType(value: string): boolean {
  return categoryOfType(value) === "liability"
}

/** Whether the type takes a net contribution: the seven investment types and housing_fund. */
export function takesNetContribution(value: string): boolean {
  return (
    value === "housing_fund" ||
    (categoryOfType(value) === "investment" && value !== "pension_account")
  )
}

/** Whether the type takes monthly earnings. */
export function takesEarnings(value: string): boolean {
  return value === "money_market"
}

/**
 * Whether the type has a gain of its own: the investment types except the
 * pension account, whose growth counts as contribution income, plus money-market
 * accounts, whose monthly earnings are typed in. It mirrors the gain cases of
 * flows() in internal/ledger/derive.go; every other type's gain is always 0.
 */
export function takesGain(value: string): boolean {
  return (
    value === "money_market" ||
    (categoryOfType(value) === "investment" && value !== "pension_account")
  )
}

/** The three allocation buckets the schema seeds. */
export const BUCKETS = [
  { id: 1, name: "稳定" },
  { id: 2, name: "抗险" },
  { id: 3, name: "成长" },
] as const

/** bucketName is a bucket's name, or "" for no bucket. */
export function bucketName(id: number): string {
  return BUCKETS.find((bucket) => bucket.id === id)?.name ?? ""
}

/**
 * Whether the account form offers a bucket for this type: liquid and investment
 * accounts, never fixed assets, receivables or liabilities.
 */
export function canTakeBucket(value: string): boolean {
  const category = categoryOfType(value)
  return category === "liquid" || category === "investment"
}

/** The default bucket an account form pre-selects for a type. */
export function defaultBucketFor(value: string): number {
  const category = categoryOfType(value)
  if (category === "liquid") {
    return 1
  }
  if (category === "investment") {
    return 2
  }
  return 0
}

/** The investment ledger's own three types, unrelated to buckets. */
export const LEDGER_TYPES = ["liquid", "steady", "growth"] as const

export type LedgerType = (typeof LEDGER_TYPES)[number]

export const LEDGER_TYPE_LABELS: Record<LedgerType, string> = {
  liquid: "活期",
  steady: "稳健",
  growth: "成长",
}

export function ledgerTypeLabel(value: string): string {
  return LEDGER_TYPE_LABELS[value as LedgerType] ?? value
}

export function colorForLedgerType(value: string): string {
  switch (value) {
    case "liquid":
      return "var(--chart-5)"
    case "steady":
      return "var(--chart-3)"
    case "growth":
      return "var(--chart-6)"
    default:
      return "var(--muted-foreground)"
  }
}
