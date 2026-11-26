/**
 * Day and time labels, by one rule for every page: a date in the current year
 * drops its year. A month keeps its year (formatPeriod), as a month picker always
 * shows it; `now` is a parameter so the tests can pin the current year.
 */

/** formatDay writes "2026-11-30" as "11月30日", or "2026年11月30日" outside the current year. */
export function formatDay(value: string, now: Date = new Date()): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(value)
  if (!match) {
    return value
  }
  return dayLabel(Number(match[1]), Number(match[2]), Number(match[3]), now)
}

/** formatDayOf writes a local date by the same rule as formatDay. */
export function formatDayOf(date: Date, now: Date = new Date()): string {
  return dayLabel(date.getFullYear(), date.getMonth() + 1, date.getDate(), now)
}

/** currentPeriod writes a moment's month as the app's period key: "2026-11". */
export function currentPeriod(now: Date = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`
}

/**
 * formatDateTime writes "2026-11-23 11:48:49" as "11月23日 11:48": the backup
 * list and its confirmations need the minute, never the second.
 */
export function formatDateTime(value: string, now: Date = new Date()): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2})/.exec(value)
  if (!match) {
    return value
  }
  const day = dayLabel(Number(match[1]), Number(match[2]), Number(match[3]), now)
  return `${day} ${match[4]}:${match[5]}`
}

function dayLabel(year: number, month: number, day: number, now: Date): string {
  const label = `${month}月${day}日`
  return year === now.getFullYear() ? label : `${year}年${label}`
}
