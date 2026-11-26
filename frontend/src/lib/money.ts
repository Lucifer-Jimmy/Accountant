/**
 * Money display and parsing. Go stores and computes every amount as int64
 * hundredths; the frontend only formats them and turns typed text into the
 * decimal string Go parses, never adding, subtracting or converting money.
 */

const cny = new Intl.NumberFormat("zh-CN", {
  style: "currency",
  currency: "CNY",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

const plain = new Intl.NumberFormat("zh-CN", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

const cnyWhole = new Intl.NumberFormat("zh-CN", {
  style: "currency",
  currency: "CNY",
  minimumFractionDigits: 0,
  maximumFractionDigits: 0,
})

/** Formats hundredths of a yuan as "￥1,234.56". */
export function formatCNY(cents: number): string {
  return cny.format(cents / 100)
}

/**
 * Formats hundredths of a yuan rounded to whole yuan, "￥129,141", for amounts
 * read as a guide, such as the allocation table; only the display rounds.
 */
export function formatCNYWhole(cents: number): string {
  return cnyWhole.format(cents / 100)
}

/** Formats hundredths in the account's own currency, with its ISO code. */
export function formatMoney(cents: number, currency: string): string {
  if (currency === "CNY" || !currency) {
    return formatCNY(cents)
  }
  return `${plain.format(cents / 100)} ${currency}`
}

/**
 * Formats hundredths with the unit after the number, as a sentence says it:
 * "34.43 元", "1,234.56 USD". The monthly page's pale balance hints use it, since
 * a currency sign in front reads like a figure already typed in.
 */
export function formatMoneyUnit(cents: number, currency: string): string {
  const unit = currency === "CNY" || !currency ? "元" : currency
  return `${plain.format(cents / 100)} ${unit}`
}

/** Formats a signed CNY change with an explicit plus sign. */
export function formatSignedCNY(cents: number): string {
  const text = formatCNY(Math.abs(cents))
  if (cents > 0) {
    return `+${text}`
  }
  if (cents < 0) {
    return `-${text}`
  }
  return text
}

/** Formats a period as Chinese text: "2026-11" → "2026年11月". */
export function formatPeriod(period: string): string {
  const [year, month] = period.split("-")
  if (!year || !month) {
    return period
  }
  return `${year}年${Number(month)}月`
}

/** Turns hundredths into the plain decimal string an input shows. */
export function centsToInput(cents: number): string {
  return (cents / 100).toFixed(2)
}

/**
 * Maps full-width digits and punctuation, as a Chinese input method types
 * them, to their ASCII forms and leaves everything else alone. Money fields
 * run it on every keystroke, so a half-typed "-" or "." stays in the field.
 */
export function toHalfWidth(raw: string): string {
  return raw
    .replace(/[０-９]/g, (ch) => String.fromCharCode(ch.charCodeAt(0) - 0xfee0))
    .replace(/[．。]/g, ".")
    .replace(/[－]/g, "-")
    .replace(/[＋]/g, "+")
}

/**
 * Normalizes a typed amount into the form Go parses: digits with at most two
 * decimals, an optional sign, no thousands separators or currency signs.
 * Returns "" for input that holds no amount. Money fields run it when the user
 * leaves the field, and forms run it again before saving.
 */
export function normalizeAmount(raw: string): string {
  const text = toHalfWidth(raw.trim()).replace(/[,，¥￥\s]/g, "")
  if (text === "" || text === "-" || text === "+" || text === ".") {
    return ""
  }
  return text
}

/**
 * Formats a ratio in basis points as a percentage: 3000 → "30.00%". decimals
 * defaults to 2; the allocation page passes 0 or 1 for target ratios and drift.
 */
export function formatBPPercent(bp: number, decimals = 2): string {
  return `${(bp / 100).toFixed(decimals)}%`
}
