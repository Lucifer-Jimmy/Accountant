import { describe, expect, it } from "vitest"

import {
  formatBPPercent,
  formatCNY,
  formatCNYWhole,
  formatMoneyUnit,
  formatPeriod,
  formatSignedCNY,
  normalizeAmount,
  toHalfWidth,
} from "./money"

describe("formatCNY", () => {
  it("formats hundredths as yuan with a currency sign", () => {
    expect(formatCNY(123456)).toContain("1,234.56")
    expect(formatCNY(0)).toContain("0.00")
    expect(formatCNY(-5)).toContain("0.05")
  })
})

describe("formatCNYWhole", () => {
  it("rounds to whole yuan for display", () => {
    expect(formatCNYWhole(12914147)).toContain("129,141")
    expect(formatCNYWhole(12914147)).not.toContain(".")
    expect(formatCNYWhole(150)).toContain("2")
  })
})

describe("formatMoneyUnit", () => {
  it("writes yuan after the number, as the balance field's hint reads", () => {
    expect(formatMoneyUnit(3443, "CNY")).toBe("34.43 元")
    expect(formatMoneyUnit(123456789, "CNY")).toBe("1,234,567.89 元")
    expect(formatMoneyUnit(0, "")).toBe("0.00 元")
  })

  it("writes a foreign currency's code after the number", () => {
    expect(formatMoneyUnit(123456, "USD")).toBe("1,234.56 USD")
  })

  it("keeps the sign of an amount owed", () => {
    expect(formatMoneyUnit(-5000, "CNY")).toBe("-50.00 元")
  })
})

describe("formatSignedCNY", () => {
  it("marks a positive change with a plus sign", () => {
    expect(formatSignedCNY(100)).toMatch(/^\+/)
  })

  it("keeps the minus sign of a negative change", () => {
    expect(formatSignedCNY(-100)).toMatch(/^-/)
  })

  it("leaves zero unsigned", () => {
    expect(formatSignedCNY(0)).not.toMatch(/^[+-]/)
  })
})

describe("formatBPPercent", () => {
  it("formats basis points as a percentage", () => {
    expect(formatBPPercent(7200)).toBe("72.00%")
    expect(formatBPPercent(3000)).toBe("30.00%")
    expect(formatBPPercent(0)).toBe("0.00%")
  })
})

describe("formatPeriod", () => {
  it("writes the period in Chinese", () => {
    expect(formatPeriod("2026-11")).toBe("2026年11月")
    expect(formatPeriod("2026-01")).toBe("2026年1月")
  })

  it("passes an unrecognized value through", () => {
    expect(formatPeriod("bad")).toBe("bad")
  })
})

describe("normalizeAmount", () => {
  it("strips currency signs, grouping and spaces", () => {
    expect(normalizeAmount(" ¥1,234.50 ")).toBe("1234.50")
  })

  it("maps full-width digits and punctuation", () => {
    expect(normalizeAmount("１２３４．５")).toBe("1234.5")
    expect(normalizeAmount("12。5")).toBe("12.5")
  })

  it("returns an empty string for input holding no amount", () => {
    expect(normalizeAmount("")).toBe("")
    expect(normalizeAmount("-")).toBe("")
    expect(normalizeAmount(".")).toBe("")
  })
})

describe("toHalfWidth", () => {
  // What a money field shows after each key: the field is controlled, so every
  // keystroke passes through toHalfWidth before it appears.
  const type = (keys: string) => [...keys].reduce((shown, key) => toHalfWidth(shown + key), "")

  it("keeps a leading minus sign or decimal point while typing", () => {
    expect(type("-500")).toBe("-500")
    expect(type(".5")).toBe(".5")
    expect(type("-.35")).toBe("-.35")
  })

  it("maps full-width digits and punctuation as they are typed", () => {
    expect(type("－５００")).toBe("-500")
    expect(type("１２３４．５")).toBe("1234.5")
    expect(type("12。5")).toBe("12.5")
  })

  it("gives normalizeAmount what it needs when the field is left", () => {
    expect(normalizeAmount(type("－５００"))).toBe("-500")
    expect(normalizeAmount(type("¥1,234.50"))).toBe("1234.50")
    expect(normalizeAmount(type("-"))).toBe("")
  })
})
