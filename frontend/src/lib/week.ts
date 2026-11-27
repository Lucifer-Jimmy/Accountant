/**
 * ISO week helpers. Weeks run Monday to Sunday and are written "YYYY-Www"; the
 * arithmetic here only picks and labels a week, while Go owns every figure and
 * every rule about which weeks a range covers.
 */

import { formatDayOf } from "./dates"

/** The current ISO week, from the clock. */
export function currentWeek(): string {
  return weekOf(new Date())
}

/** The ISO week a moment falls in, following the same rule as Go's WeekOf. */
export function weekOf(date: Date): string {
  // Shift to the Thursday of the date's ISO week: the year of that Thursday is
  // the ISO year, and the week number is how many Thursdays it is into the year.
  const target = new Date(Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()))
  const day = target.getUTCDay() || 7
  target.setUTCDate(target.getUTCDate() + 4 - day)
  const yearStart = new Date(Date.UTC(target.getUTCFullYear(), 0, 1))
  const week = Math.ceil(((target.getTime() - yearStart.getTime()) / 86_400_000 + 1) / 7)
  return `${target.getUTCFullYear()}-W${String(week).padStart(2, "0")}`
}

/** The Monday that starts a week, in local time. */
export function mondayOf(week: string): Date {
  const match = /^(\d{4})-W(\d{2})$/.exec(week)
  if (!match) {
    return new Date()
  }
  const year = Number(match[1])
  const number = Number(match[2])
  // January the 4th is always in week 1, so week 1's Monday is a day before the
  // 4th plus the weekday offset; every other week follows by whole weeks.
  const january4 = new Date(year, 0, 4)
  const weekday = january4.getDay() || 7
  const monday = new Date(year, 0, 4 - (weekday - 1) + (number - 1) * 7)
  return monday
}

/** The date range of a week, written "11月9日 – 11月15日". */
export function weekRangeLabel(week: string): string {
  const monday = mondayOf(week)
  const sunday = new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + 6)
  return `${monthDay(monday)} – ${monthDay(sunday)}`
}

function monthDay(date: Date): string {
  return `${date.getMonth() + 1}月${date.getDate()}日`
}

/**
 * formatWeek writes a week key as the pages show it: "第 47 周" in the current
 * ISO year and "2025年第 47 周" in any other, by the dates' year rule; Go's
 * weekly.Label keeps the full form for its own messages. The year is the ISO
 * year, not always the calendar year of the week's days.
 */
export function formatWeek(week: string, now: Date = new Date()): string {
  const match = /^(\d{4})-W(\d{2})$/.exec(week)
  if (!match) {
    return week
  }
  const label = `第 ${Number(match[2])} 周`
  return Number(match[1]) === weekYear(weekOf(now)) ? label : `${match[1]}年${label}`
}

/** weekRangeShort is a week's dates for a narrow control: "11/16–11/22". */
export function weekRangeShort(week: string): string {
  const monday = mondayOf(week)
  const sunday = new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + 6)
  return `${monday.getMonth() + 1}/${monday.getDate()}–${sunday.getMonth() + 1}/${sunday.getDate()}`
}

/**
 * weeksLabel writes a run of weeks with the days it covers, from the first
 * week's Monday to the last week's Sunday: "第 36 周到第 47 周（8月31日 – 11月22日）".
 */
export function weeksLabel(from: string, to: string, now: Date = new Date()): string {
  const monday = mondayOf(from)
  const lastMonday = mondayOf(to)
  const sunday = new Date(lastMonday.getFullYear(), lastMonday.getMonth(), lastMonday.getDate() + 6)
  const weeks =
    from === to ? formatWeek(from, now) : `${formatWeek(from, now)}到${formatWeek(to, now)}`
  return `${weeks}（${formatDayOf(monday, now)} – ${formatDayOf(sunday, now)}）`
}

/** Week numbers a year has: 52, or 53 when the year starts on a Thursday. */
export function weeksInYear(year: number): number {
  const january1 = new Date(year, 0, 1).getDay() || 7
  // A common year has 53 ISO weeks when January the 1st is a Thursday, a leap
  // year when it is a Wednesday or a Thursday.
  const leap = (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0
  if (january1 === 4 || (leap && january1 === 3)) {
    return 53
  }
  return 52
}

/** Shifts a week by a number of weeks, crossing the year boundary. */
export function shiftWeek(week: string, weeks: number): string {
  const monday = mondayOf(week)
  const moved = new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + weeks * 7)
  return weekOf(moved)
}

/**
 * weeksBetween counts the weeks from `from` through `to`, both included: a run
 * of one week is 1. It returns 0 when either key cannot be read.
 */
export function weeksBetween(from: string, to: string): number {
  if (!/^\d{4}-W\d{2}$/.test(from) || !/^\d{4}-W\d{2}$/.test(to)) {
    return 0
  }
  const start = mondayOf(from)
  const end = mondayOf(to)
  return Math.round((end.getTime() - start.getTime()) / (7 * 86_400_000)) + 1
}

/** The year of a week key, which is its ISO year. */
export function weekYear(week: string): number {
  return Number(week.slice(0, 4))
}

/** The week number of a week key. */
export function weekNumber(week: string): number {
  return Number(week.slice(6, 8))
}
