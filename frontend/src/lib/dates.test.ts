import { describe, expect, it } from "vitest"

import { currentPeriod, formatDateTime, formatDay, formatDayOf } from "@/lib/dates"

const now = new Date(2026, 10, 23, 12)

describe("formatDay", () => {
  it("leaves the year out inside the current year", () => {
    expect(formatDay("2026-11-30", now)).toBe("11月30日")
    expect(formatDay("2026-01-05", now)).toBe("1月5日")
  })

  it("keeps the year of any other year", () => {
    expect(formatDay("2025-12-31", now)).toBe("2025年12月31日")
  })

  it("passes an unrecognized value through", () => {
    expect(formatDay("", now)).toBe("")
    expect(formatDay("bad", now)).toBe("bad")
  })
})

describe("formatDayOf", () => {
  it("follows the same year rule for a date", () => {
    expect(formatDayOf(new Date(2026, 7, 31), now)).toBe("8月31日")
    expect(formatDayOf(new Date(2027, 0, 3), now)).toBe("2027年1月3日")
  })
})

describe("formatDateTime", () => {
  it("drops the seconds and the current year", () => {
    expect(formatDateTime("2026-11-23 11:48:49", now)).toBe("11月23日 11:48")
  })

  it("keeps another year", () => {
    expect(formatDateTime("2025-02-01 08:05:00", now)).toBe("2025年2月1日 08:05")
  })

  it("passes an unrecognized value through", () => {
    expect(formatDateTime("bad", now)).toBe("bad")
  })
})

describe("currentPeriod", () => {
  it("writes the month in local time", () => {
    expect(currentPeriod(new Date(2026, 0, 9))).toBe("2026-01")
    expect(currentPeriod(new Date(2026, 10, 30))).toBe("2026-11")
    expect(currentPeriod(new Date(2026, 11, 31))).toBe("2026-12")
  })
})
