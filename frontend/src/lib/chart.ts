/**
 * Chart helpers: series config and axes. Recharts starts a numeric axis at
 * zero, which flattens a net worth line of 2.24 million that moves by 20,000,
 * so money axes here fit the data with a margin; a stacked area that must
 * include zero asks for it.
 */

import type { ChartConfig } from "@/components/ui/chart"

/**
 * chartConfig gives each series its label and colour. A colour already written
 * as a CSS variable stays one: ChartStyle emits `--color-<key>: var(--chart-N)`
 * and both themes resolve it.
 */
export function chartConfig(series: { key: string; label: string; color: string }[]): ChartConfig {
  return Object.fromEntries(
    series.map((entry) => [entry.key, { label: entry.label, color: entry.color }]),
  )
}

/** A padded [min, max] domain around the data, so a line never sits on the frame. */
export function paddedDomain(
  values: number[],
  { includeZero = false, margin = 0.12 }: { includeZero?: boolean; margin?: number } = {},
): [number, number] {
  const finite = values.filter((value) => Number.isFinite(value))
  if (finite.length === 0) {
    return [0, 1]
  }
  let min = Math.min(...finite)
  let max = Math.max(...finite)
  if (includeZero) {
    min = Math.min(min, 0)
    max = Math.max(max, 0)
  }
  const span = max - min
  if (span === 0) {
    const padding = Math.max(Math.abs(max) * 0.1, 1)
    return [min - padding, max + padding]
  }
  const padding = span * margin
  return [min - padding, max + padding]
}

/** A value axis: the range it spans and the round values it marks. */
export interface ValueAxis {
  domain: [number, number]
  ticks: number[]
}

/** The round steps between two ticks, within each power of ten. */
const NICE_STEPS = [1, 2, 2.5, 5]
/** At most this many intervals, so a short chart's ticks stay apart. */
const MAX_INTERVALS = 4

/**
 * niceAxis is a value axis of round ticks for a line or an area. Recharts splits
 * the range into equal parts, landing ticks on values like 478.94 million or
 * printing two alike; this rounds the axis out, with the data just inside.
 */
export function niceAxis(values: number[], { margin = 0.04 }: { margin?: number } = {}): ValueAxis {
  const finite = values.filter((value) => Number.isFinite(value))
  if (finite.length === 0) {
    return { domain: [0, 1], ticks: [0, 1] }
  }
  const min = Math.min(...finite)
  const max = Math.max(...finite)
  const spread = max - min
  const band = spread === 0 ? Math.max(Math.abs(max) * 0.05, 100) : spread * margin
  return niceAxisBetween(min - band, max + band, 0)
}

/**
 * barAxis fits the value axis of bars that must show how months differ, which
 * bars from zero hide. It starts low enough that the smallest bar stands about a
 * fifth of the chart high and ends just above the largest, on round ticks the
 * chart must show, or the heights would read as shares of the total. Zero stays
 * the floor when the floor would come close to it anyway, or when nothing changed.
 */
export function barAxis(values: number[]): ValueAxis {
  const finite = values.filter((value) => Number.isFinite(value))
  const max = Math.max(0, ...finite)
  if (max <= 0) {
    return { domain: [0, 1], ticks: [0, 1] }
  }
  const min = Math.max(0, Math.min(...finite))
  const spread = max - min
  const low = spread === 0 ? 0 : Math.max(min - spread * 0.3, 0)
  const high = max + (spread === 0 ? max : spread) * 0.08
  return niceAxisBetween(low, high, 0)
}

/** niceAxisBetween rounds [low, high] out to whole steps and marks each one, or 0 as the floor. */
function niceAxisBetween(low: number, high: number, floor: number): ValueAxis {
  let step = niceStep((high - low) / MAX_INTERVALS)
  // Rounding both ends out can add an interval or two; a coarser step then
  // brings the count back down. Ten tries reach a step larger than the range.
  for (let attempt = 0; attempt < 10; attempt++) {
    const base = Math.floor(low / step) * step
    const top = Math.ceil(high / step) * step
    const intervals = Math.round((top - base) / step)
    if (intervals <= MAX_INTERVALS) {
      const ticks = Array.from({ length: intervals + 1 }, (_, index) => base + index * step)
      return { domain: [base, top], ticks }
    }
    step = niceStep(step * 1.01)
  }
  return { domain: [floor, high], ticks: [floor, high] }
}

/**
 * barAxisTick formats the ticks of a niceAxis or a barAxis: in "万" with as many
 * decimals as the step needs, so no two ticks read alike; in "亿" from 100
 * million, as big sums appear elsewhere; or in yuan for an axis under 10,000.
 */
export function barAxisTick({ domain, ticks }: ValueAxis): (value: number) => string {
  const step = ticks.length > 1 ? ticks[1] - ticks[0] : domain[1] - domain[0]
  // Amounts are hundredths of a yuan: 100 million yuan is 10¹⁰ of them, 10,000 is 10⁶.
  if (domain[1] >= 10_000_000_000) {
    const digits = decimalsOf(step / 10_000_000_000)
    return (value) =>
      value === 0 ? "0" : `${trimZeros((value / 10_000_000_000).toFixed(digits))}亿`
  }
  if (domain[1] < 1_000_000) {
    const digits = decimalsOf(step / 100)
    return (value) =>
      (value / 100).toLocaleString("zh-CN", {
        minimumFractionDigits: 0,
        maximumFractionDigits: digits,
      })
  }
  const digits = decimalsOf(step / 1_000_000)
  return (value) => (value === 0 ? "0" : `${trimZeros((value / 1_000_000).toFixed(digits))}万`)
}

/** niceStep is the smallest round step at least `at`: 1, 2, 2.5 or 5 times a power of ten. */
function niceStep(at: number): number {
  const power = 10 ** Math.floor(Math.log10(at))
  return (NICE_STEPS.find((step) => step * power >= at) ?? 10) * power
}

/** decimalsOf is how many decimals write a step exactly: 5 → 0, 2.5 → 1, 0.25 → 2. */
function decimalsOf(step: number): number {
  for (let digits = 0; digits < 4; digits++) {
    const scaled = step * 10 ** digits
    if (Math.abs(scaled - Math.round(scaled)) < 1e-6) {
      return digits
    }
  }
  return 4
}

/** Formats hundredths of a yuan as a compact axis tick: 22,425,443 → "22.4万". */
export function wanTick(value: number): string {
  const yuan = value / 100
  if (Math.abs(yuan) >= 10000) {
    const wan = yuan / 10000
    return `${wan >= 100 ? wan.toFixed(0) : wan.toFixed(1)}万`
  }
  return `${Math.round(yuan).toLocaleString("zh-CN")}`
}

/** Formats a signed hundredths amount as a tooltip value: "+1.20万". */
export function wanSigned(value: number): string {
  const wan = value / 100 / 10000
  const text = Math.abs(wan) >= 1 ? `${wan.toFixed(2)}万` : `${Math.round(value / 100)}元`
  return value > 0 ? `+${text}` : text
}

/**
 * Formats hundredths of a yuan short enough to sit beside a name on a chart:
 * "¥8,600", "¥55.12万", "¥9,548万", "¥2.6亿". Trailing zeros are dropped.
 */
export function compactCNY(value: number): string {
  const sign = value < 0 ? "-" : ""
  const yuan = Math.abs(value) / 100
  if (Math.round(yuan / 10000) >= 10000) {
    return `${sign}¥${trimZeros((yuan / 100000000).toFixed(2))}亿`
  }
  if (yuan >= 10000) {
    const wan = yuan / 10000
    if (wan >= 1000) {
      return `${sign}¥${Math.round(wan).toLocaleString("zh-CN")}万`
    }
    return `${sign}¥${trimZeros(wan.toFixed(wan >= 100 ? 1 : 2))}万`
  }
  return `${sign}¥${Math.round(yuan).toLocaleString("zh-CN")}`
}

/** trimZeros drops the zeros after a decimal point: "2.60" → "2.6", "260.0" → "260". */
function trimZeros(text: string): string {
  return text.includes(".") ? text.replace(/\.?0+$/, "") : text
}
