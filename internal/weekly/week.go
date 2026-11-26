// Package weekly owns the weekly investment ledger: ISO-week arithmetic, the
// chain from a week's opening balance to its closing one, the weekly return,
// the range's money-weighted return and the annualised XIRR.
//
// It is deliberately independent of package ledger. Neither side reads the
// other; the same money appears in both and the two may differ. Nothing here
// writes a monthly table.
//
// The arithmetic lives in pure functions (week.go, derive.go) so it is tested
// without a database. The Wails-facing service (service.go) only validates
// input, runs queries and emits events.
package weekly

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// Week is an ISO 8601 week key, Monday to Sunday, written "YYYY-Www" as in
// "2026-W46". The year is the ISO week-numbering year, so "2026-W53" may hold
// days of January 2027 and "2027-W01" may start in December 2026;
// time.Time.ISOWeek is the one authority on that boundary.
type Week = string

// weekPattern is the stored form: four digits, "-W", then week 01 to 53. The
// schema's CHECK constraint uses the same expression.
var weekPattern = regexp.MustCompile(`^(\d{4})-W(0[1-9]|[1-4][0-9]|5[0-3])$`)

// ErrWeek reports a string that is not an ISO week key.
var ErrWeek = errors.New("周格式不正确，应为 2026-W46 这样的形式")

// weekTitle is the format of WeekOf and MondayOf: "2026-W46" from an ISO date.
var weekTitle = "%04d-W%02d"

// WeekOf returns the ISO week a moment falls in. A Thursday afternoon in
// January can belong to the previous year's last week, and a Monday at the end
// of December to the next year's first: both are returned as ISOWeek says.
func WeekOf(t time.Time) Week {
	year, week := t.ISOWeek()
	return fmt.Sprintf(weekTitle, year, week)
}

// ParseWeek checks a week key and returns it unchanged. It accepts only the
// canonical spelling, so "2026-W5" and "2026-W46 " are rejected rather than
// silently repaired: the key is a primary-key part and a typo has to surface.
func ParseWeek(week string) (Week, error) {
	match := weekPattern.FindStringSubmatch(week)
	if match == nil {
		return "", ErrWeek
	}
	number, err := strconv.Atoi(match[2])
	if err != nil {
		return "", ErrWeek
	}
	if number < 1 || number > WeeksInYear(yearOf(match[1])) {
		return "", fmt.Errorf("%s 不存在：%d 年没有第 %d 周", week, yearOf(match[1]), number)
	}
	return week, nil
}

// ValidWeek reports whether week is an ISO week key that exists.
func ValidWeek(week string) bool {
	_, err := ParseWeek(week)
	return err == nil
}

// yearOf reads the four-digit year of a pattern match.
func yearOf(digits string) int {
	year, _ := strconv.Atoi(digits)
	return year
}

// WeeksInYear returns how many ISO weeks a year has: 52 or 53. A year has 53
// weeks when it starts on a Thursday, or on a Wednesday in a leap year.
//
// It reads December 28, which always belongs to its year's last ISO week.
// December 31 does not: in 2025 it already falls in the next year's week 1.
func WeeksInYear(year int) int {
	_, weeks := time.Date(year, time.December, 28, 12, 0, 0, 0, time.UTC).ISOWeek()
	return weeks
}

// MondayOf returns the Monday (at noon UTC) that starts a week. Noon keeps the
// date away from a daylight-saving shift, so adding days never changes the day.
func MondayOf(week Week) (time.Time, error) {
	parsed, err := ParseWeek(week)
	if err != nil {
		return time.Time{}, err
	}
	year := yearOf(parsed[0:4])
	number, _ := strconv.Atoi(parsed[6:8])
	// January the 4th is always in week 1, and the Monday of that week is the
	// Monday of week 1 (ISO 8601). Week 1's Monday is therefore a day before the
	// 4th plus the weekday offset, and every other week follows by weeks.
	january4 := time.Date(year, time.January, 4, 12, 0, 0, 0, time.UTC)
	weekday := int(january4.Weekday())
	if weekday == 0 {
		weekday = 7 // Sunday is the seventh day of an ISO week
	}
	firstMonday := january4.AddDate(0, 0, 1-weekday)
	return firstMonday.AddDate(0, 0, (number-1)*7), nil
}

// LastDay works out the Sunday that closes a week.
func LastDay(week Week) (time.Time, error) {
	monday, err := MondayOf(week)
	if err != nil {
		return time.Time{}, err
	}
	return monday.AddDate(0, 0, 6), nil
}

// NextWeek returns the week after week, crossing the year boundary when the
// year's last week is full: 2026-W53 → 2027-W01.
func NextWeek(week Week) (Week, error) {
	monday, err := MondayOf(week)
	if err != nil {
		return "", err
	}
	return WeekOf(monday.AddDate(0, 0, 7)), nil
}

// PrevWeek returns the week before week, crossing the year boundary the other
// way: 2027-W01 → 2026-W53.
func PrevWeek(week Week) (Week, error) {
	monday, err := MondayOf(week)
	if err != nil {
		return "", err
	}
	return WeekOf(monday.AddDate(0, 0, -7)), nil
}

// WeeksBetween counts the weeks from from to to: 0 for the same week, 1 for
// the next one, and negative numbers when to is earlier. The result is weeks,
// not days, so a leap day never skews it.
func WeeksBetween(from, to Week) (int, error) {
	fromMonday, err := MondayOf(from)
	if err != nil {
		return 0, err
	}
	toMonday, err := MondayOf(to)
	if err != nil {
		return 0, err
	}
	days := int(toMonday.Sub(fromMonday).Hours() / 24)
	return days / 7, nil
}

// WeekRange lists every week from from to to, both included, oldest first. It
// returns nil when from is after to.
func WeekRange(from, to Week) ([]Week, error) {
	count, err := WeeksBetween(from, to)
	if err != nil {
		return nil, err
	}
	if count < 0 {
		return nil, nil
	}
	monday, err := MondayOf(from)
	if err != nil {
		return nil, err
	}
	weeks := make([]Week, 0, count+1)
	for index := 0; index <= count; index++ {
		weeks = append(weeks, WeekOf(monday.AddDate(0, 0, index*7)))
	}
	return weeks, nil
}

// MaxWeek returns the later of two weeks; an empty one loses.
func MaxWeek(a, b Week) Week {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if a >= b {
		return a
	}
	return b
}

// MinWeek returns the earlier of two weeks; an empty one loses.
func MinWeek(a, b Week) Week {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	if a <= b {
		return a
	}
	return b
}

// Label writes a week the way the page shows it: "2026-W46" → "2026年第46周".
// The year is the ISO year, which is not always the calendar year of the days
// in the week: 2026-W53 is labelled 2026 even though most of it is 2027.
func Label(week Week) string {
	parsed, err := ParseWeek(week)
	if err != nil {
		return week
	}
	number, _ := strconv.Atoi(parsed[6:8])
	return fmt.Sprintf("%s年第%d周", parsed[0:4], number)
}

// ShortLabel writes a week compactly for a chart axis: "2026-W46" → "W46".
func ShortLabel(week Week) string {
	parsed, err := ParseWeek(week)
	if err != nil {
		return week
	}
	return "W" + parsed[6:8]
}
