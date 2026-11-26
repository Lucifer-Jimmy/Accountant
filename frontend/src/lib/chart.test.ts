import { describe, expect, it } from "vitest"

import {
  barAxis,
  barAxisTick,
  compactCNY,
  niceAxis,
  paddedDomain,
  wanSigned,
  wanTick,
} from "@/lib/chart"

describe("barAxis", () => {
  it("starts below the smallest bar at round values, so a small monthly change shows", () => {
    // A house and a car worth about 2.75 million yuan that lose 7,500 a month:
    // from zero the twelve bars would all look alike.
    const values = Array.from({ length: 12 }, (_, month) => 279_000_000 - month * 750_000)
    const axis = barAxis(values)
    expect(axis.ticks).toEqual([265_000_000, 270_000_000, 275_000_000, 280_000_000])
    expect(axis.domain).toEqual([265_000_000, 280_000_000])
    const height = (value: number) => (value - axis.domain[0]) / (axis.domain[1] - axis.domain[0])
    const lowest = height(Math.min(...values))
    const highest = height(Math.max(...values))
    expect(lowest).toBeGreaterThan(0.15)
    expect(highest).toBeLessThan(0.97)
    expect(highest - lowest).toBeGreaterThan(0.5)
  })

  it("keeps zero as the floor when the spread is already wide", () => {
    const axis = barAxis([100_000, 2_000_000, 5_000_000])
    expect(axis.ticks).toEqual([0, 2_000_000, 4_000_000, 6_000_000])
  })

  it("reads a year without change from zero", () => {
    const axis = barAxis([1_000_000, 1_000_000, 1_000_000])
    expect(axis.domain[0]).toBe(0)
    expect(axis.domain[1]).toBeGreaterThan(1_000_000)
  })

  it("marks two to five evenly spaced ticks that cover every bar", () => {
    for (const values of [
      [1, 2, 3],
      [12_345, 67_890],
      [999_999_999, 1_000_000_001],
      [5, 5_000_000_000],
      [3_443, 3_500, 3_390],
    ]) {
      const { domain, ticks } = barAxis(values)
      expect(ticks.length).toBeGreaterThanOrEqual(2)
      expect(ticks.length).toBeLessThanOrEqual(5)
      expect(ticks[0]).toBe(domain[0])
      expect(ticks.at(-1)).toBe(domain[1])
      const step = ticks[1] - ticks[0]
      ticks.forEach((tick, index) => expect(tick).toBeCloseTo(ticks[0] + index * step))
      expect(Math.min(...values)).toBeGreaterThan(domain[0])
      expect(Math.max(...values)).toBeLessThan(domain[1])
    }
  })

  it("has an answer for no bars and for zeros", () => {
    expect(barAxis([])).toEqual({ domain: [0, 1], ticks: [0, 1] })
    expect(barAxis([0, 0])).toEqual({ domain: [0, 1], ticks: [0, 1] })
  })
})

describe("barAxisTick", () => {
  it("writes 万 with the decimals the step needs", () => {
    const format = barAxisTick({
      domain: [267_500_000, 277_500_000],
      ticks: [267_500_000, 270_000_000, 272_500_000, 275_000_000, 277_500_000],
    })
    expect(format(267_500_000)).toBe("267.5万")
    expect(format(270_000_000)).toBe("270万")
  })

  it("never writes two ticks alike when the step is small", () => {
    const axis = barAxis([259_500_000, 259_600_000, 259_800_000])
    const labels = axis.ticks.map(barAxisTick(axis))
    expect(new Set(labels).size).toBe(labels.length)
  })

  it("writes an axis under 1 万 in yuan, and zero as 0", () => {
    const format = barAxisTick({ domain: [0, 600_000], ticks: [0, 200_000, 400_000, 600_000] })
    expect(format(400_000)).toBe("4,000")
    expect(format(0)).toBe("0")
    expect(barAxisTick({ domain: [0, 3_000_000], ticks: [0, 1_000_000] })(0)).toBe("0")
  })

  it("writes 亿 from 10,000 万, as the app writes big sums", () => {
    const format = barAxisTick({
      domain: [0, 30_000_000_000],
      ticks: [0, 10_000_000_000, 20_000_000_000, 30_000_000_000],
    })
    expect([0, 10_000_000_000, 20_000_000_000, 30_000_000_000].map(format)).toEqual([
      "0",
      "1亿",
      "2亿",
      "3亿",
    ])
    // An axis that tops out under 100 million yuan keeps "万" ticks, however fine its steps.
    const fine = barAxisTick({
      domain: [5_000_000_000, 5_500_000_000],
      ticks: [5_000_000_000, 5_250_000_000, 5_500_000_000],
    })
    expect(fine(5_250_000_000)).toBe("5250万")
    const aboveYuan = barAxisTick({
      domain: [9_500_000_000, 10_500_000_000],
      ticks: [9_500_000_000, 10_000_000_000, 10_500_000_000],
    })
    expect(aboveYuan(10_500_000_000)).toBe("1.05亿")
  })
})

describe("niceAxis", () => {
  it("marks round values instead of wherever the data lands", () => {
    // The seed data's net worth line: Recharts' own ticks land on unround values
    // such as 445.03 and 478.94 million.
    const axis = niceAxis([44_503_000_000, 47_894_000_000])
    expect(axis.ticks).toEqual([44_000_000_000, 46_000_000_000, 48_000_000_000, 50_000_000_000])
    const format = barAxisTick(axis)
    expect(axis.ticks.map(format)).toEqual(["4.4亿", "4.6亿", "4.8亿", "5亿"])
  })

  it("keeps a line that moves a little inside an axis that is not flat", () => {
    const axis = niceAxis([22_240_000, 22_250_000, 22_430_000])
    expect(axis.domain[0]).toBeLessThan(22_240_000)
    expect(axis.domain[1]).toBeGreaterThan(22_430_000)
    expect(axis.ticks.length).toBeLessThanOrEqual(5)
  })

  it("gives a flat series a band around its value", () => {
    const axis = niceAxis([1_000_000, 1_000_000])
    expect(axis.domain[0]).toBeLessThan(1_000_000)
    expect(axis.domain[1]).toBeGreaterThan(1_000_000)
  })

  it("has an answer for an empty series", () => {
    expect(niceAxis([])).toEqual({ domain: [0, 1], ticks: [0, 1] })
  })
})

describe("paddedDomain", () => {
  it("fits a line instead of starting at zero", () => {
    // Net worth that moves by under 1%: from zero it would be a flat line at the
    // top of the chart, so the axis follows the data.
    const [min, max] = paddedDomain([22_240_000, 22_250_000, 22_430_000])
    expect(min).toBeLessThan(22_240_000)
    expect(min).toBeGreaterThan(22_000_000)
    expect(max).toBeGreaterThan(22_430_000)
    expect(max).toBeLessThan(22_600_000)
  })

  it("keeps zero when bars need a baseline", () => {
    const [min, max] = paddedDomain([500_000, 1_200_000], { includeZero: true })
    expect(min).toBeLessThanOrEqual(0)
    expect(max).toBeGreaterThan(1_200_000)
  })

  it("keeps a zero series above the bottom of the axis", () => {
    // The ledger's outflow line sits at zero while the others climb: the axis
    // must not let it ride the frame.
    const [min] = paddedDomain([0, 0, 84_000, 250_464], { includeZero: true, margin: 0.1 })
    expect(min).toBeLessThan(0)
  })

  it("gives a flat series a band around its value", () => {
    const [min, max] = paddedDomain([1_000_000, 1_000_000])
    expect(min).toBeLessThan(1_000_000)
    expect(max).toBeGreaterThan(1_000_000)
  })

  it("has an answer for an empty series", () => {
    expect(paddedDomain([])).toEqual([0, 1])
  })
})

describe("wanTick", () => {
  it("writes large amounts in 万", () => {
    expect(wanTick(22_425_443)).toBe("22.4万")
    expect(wanTick(120_000)).toBe("1,200")
  })

  it("keeps small amounts in yuan", () => {
    expect(wanTick(5_000)).toBe("50")
  })
})

describe("wanSigned", () => {
  it("marks the sign", () => {
    expect(wanSigned(12_000)).toBe("+120元")
    expect(wanSigned(-1_200_000)).toBe("-1.20万")
    expect(wanSigned(-120_000)).toBe("-1200元")
  })
})

describe("compactCNY", () => {
  it("keeps small amounts in yuan", () => {
    expect(compactCNY(860_000)).toBe("¥8,600")
  })

  it("writes 万 with at most two decimals and no trailing zeros", () => {
    expect(compactCNY(5_512_000)).toBe("¥5.51万")
    expect(compactCNY(551_200_000)).toBe("¥551.2万")
    expect(compactCNY(260_000_000)).toBe("¥260万")
    expect(compactCNY(9_548_000_000)).toBe("¥9,548万")
  })

  it("writes 亿 from 10,000 万", () => {
    expect(compactCNY(26_000_000_000)).toBe("¥2.6亿")
    expect(compactCNY(37_982_991_360)).toBe("¥3.8亿")
  })

  it("marks a negative amount", () => {
    expect(compactCNY(-34_800_000)).toBe("-¥34.8万")
  })
})
