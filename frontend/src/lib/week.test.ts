import { describe, expect, it } from "vitest"

import {
  currentWeek,
  formatWeek,
  mondayOf,
  shiftWeek,
  weekNumber,
  weekOf,
  weekRangeLabel,
  weekRangeShort,
  weeksBetween,
  weeksInYear,
  weeksLabel,
} from "@/lib/week"

/**
 * The ISO week rules, pinned at the year boundary, where a hand-written rule
 * usually breaks; Go owns every figure, these helpers only pick and label a week.
 */
describe("weekOf", () => {
  it.each([
    ["2026-11-09", "2026-W46"],
    ["2026-11-15", "2026-W46"],
    ["2026-11-16", "2026-W47"],
    ["2026-12-31", "2026-W53"],
    ["2027-01-03", "2026-W53"],
    ["2027-01-04", "2027-W01"],
    ["2026-01-01", "2026-W01"],
  ])("puts %s in ISO week %s", (date, week) => {
    const [year, month, day] = date.split("-").map(Number)
    expect(weekOf(new Date(year, month - 1, day, 12))).toBe(week)
  })

  it("gives a valid key for today", () => {
    expect(currentWeek()).toMatch(/^\d{4}-W\d{2}$/)
  })
})

describe("mondayOf", () => {
  it.each([
    ["2026-W46", 2026, 10, 9],
    ["2026-W53", 2026, 11, 28],
    ["2027-W01", 2027, 0, 4],
  ])("starts %s on Monday %d-%d-%d", (week, year, month, day) => {
    const monday = mondayOf(week)
    expect(monday.getFullYear()).toBe(year)
    expect(monday.getMonth()).toBe(month)
    expect(monday.getDate()).toBe(day)
    expect(monday.getDay()).toBe(1)
  })
})

describe("weeksInYear", () => {
  it.each([
    [2025, 52],
    [2026, 53],
    [2027, 52],
    [2028, 52],
    [2020, 53],
  ])("counts %d's ISO weeks as %d", (year, weeks) => {
    expect(weeksInYear(year)).toBe(weeks)
  })
})

describe("shiftWeek", () => {
  it("crosses into the next ISO year", () => {
    expect(shiftWeek("2026-W53", 1)).toBe("2027-W01")
  })

  it("crosses back into the 53rd week", () => {
    expect(shiftWeek("2027-W01", -1)).toBe("2026-W53")
  })

  it("moves by a whole range", () => {
    expect(shiftWeek("2026-W46", -11)).toBe("2026-W35")
  })
})

describe("weeksBetween", () => {
  it("counts both ends", () => {
    expect(weeksBetween("2026-W37", "2026-W48")).toBe(12)
    expect(weeksBetween("2026-W46", "2026-W46")).toBe(1)
  })

  it("crosses the ISO year boundary", () => {
    expect(weeksBetween("2026-W53", "2027-W02")).toBe(3)
  })

  it("returns 0 for a week it cannot read", () => {
    expect(weeksBetween("bad", "2026-W48")).toBe(0)
    expect(weeksBetween("2026-W48", "bad")).toBe(0)
  })
})

describe("labels", () => {
  it("writes the range of a week", () => {
    expect(weekRangeLabel("2026-W46")).toBe("11月9日 – 11月15日")
  })

  it("writes a week the way the page does, with the year only outside the current one", () => {
    const now = new Date(2026, 10, 23, 12)
    expect(formatWeek("2026-W46", now)).toBe("第 46 周")
    expect(formatWeek("2027-W01", now)).toBe("2027年第 1 周")
    expect(formatWeek("not a week", now)).toBe("not a week")
  })

  it("writes a week's dates for a narrow control", () => {
    expect(weekRangeShort("2026-W47")).toBe("11/16–11/22")
  })

  it("writes a run of weeks with the days it covers", () => {
    const now = new Date(2026, 10, 23, 12)
    expect(weeksLabel("2026-W36", "2026-W47", now)).toBe("第 36 周到第 47 周（8月31日 – 11月22日）")
    expect(weeksLabel("2025-W50", "2026-W03", now)).toBe(
      "2025年第 50 周到第 3 周（2025年12月8日 – 1月18日）",
    )
    expect(weeksLabel("2026-W47", "2026-W47", now)).toBe("第 47 周（11月16日 – 11月22日）")
  })

  it("reads the year and number back", () => {
    expect(weekNumber("2026-W46")).toBe(46)
  })
})
