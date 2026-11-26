package fx

import (
	"fmt"
	"time"
)

// Period is a calendar month, written "YYYY-MM".
//
// The fx package only needs to turn a month into a Frankfurter request date,
// so Period stays a string; ledger parses it where it needs arithmetic.
type Period = string

// periodLayout is the one accepted spelling of a period.
const periodLayout = "2006-01"

// LatestDate is the Frankfurter date segment for the current month, whose rate
// is provisional.
const LatestDate = "latest"

// RequestDate returns the {date} segment for a period. A month that has ended
// asks for its last calendar day: Frankfurter answers with the rate of the
// last working day on or before it. The current month asks for latest.
//
// now is passed in so the result is testable; a period after the current month
// is an error, because Frankfurter answers 404 for future dates.
func RequestDate(period Period, now time.Time) (string, error) {
	start, err := parsePeriod(period)
	if err != nil {
		return "", err
	}
	current := startOfMonth(now)
	switch {
	case start.After(current):
		return "", fmt.Errorf("月份 %s 在未来，无法获取汇率", period)
	case start.Equal(current):
		return LatestDate, nil
	default:
		// The last day of the month: day 0 of the following month.
		return start.AddDate(0, 1, -1).Format("2006-01-02"), nil
	}
}

// IsProvisional reports whether a rate was fetched during its month and the
// month is still running. Once the month ends, the same rate is merely early;
// see NeedsMonthEnd.
func IsProvisional(period Period, fetchedAt string, now time.Time) bool {
	end, fetched, ok := rateTimes(period, fetchedAt)
	return ok && fetched.Before(end) && now.Before(end)
}

// NeedsMonthEnd reports whether a rate was fetched before its month ended and
// the month has ended since, so the page offers to replace it with the
// month-end rate.
func NeedsMonthEnd(period Period, fetchedAt string, now time.Time) bool {
	end, fetched, ok := rateTimes(period, fetchedAt)
	return ok && fetched.Before(end) && !now.Before(end)
}

// rateTimes returns the month's end and the time the rate was fetched; ok is
// false when either cannot be read.
func rateTimes(period Period, fetchedAt string) (end, fetched time.Time, ok bool) {
	start, err := parsePeriod(period)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	fetched, err = time.ParseInLocation(localTimeLayout, fetchedAt, time.Local)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	return start.AddDate(0, 1, 0), fetched, true
}

// NextPeriod returns the month after period, in the same "YYYY-MM" form.
func NextPeriod(period Period) (Period, error) {
	start, err := parsePeriod(period)
	if err != nil {
		return "", err
	}
	return start.AddDate(0, 1, 0).Format(periodLayout), nil
}

// PrevPeriod returns the month before period, in the same "YYYY-MM" form.
func PrevPeriod(period Period) (Period, error) {
	start, err := parsePeriod(period)
	if err != nil {
		return "", err
	}
	return start.AddDate(0, -1, 0).Format(periodLayout), nil
}

// ComparePeriods orders two periods: negative when a is earlier than b.
func ComparePeriods(a, b Period) (int, error) {
	sa, err := parsePeriod(a)
	if err != nil {
		return 0, err
	}
	sb, err := parsePeriod(b)
	if err != nil {
		return 0, err
	}
	return sa.Compare(sb), nil
}

// MonthsBetween returns the number of whole months from one period to another:
// positive when to is later, negative when it is earlier, 0 for the same month.
func MonthsBetween(from, to Period) (int, error) {
	mFrom, err := parsePeriod(from)
	if err != nil {
		return 0, err
	}
	mTo, err := parsePeriod(to)
	if err != nil {
		return 0, err
	}
	return (mTo.Year()-mFrom.Year())*12 + int(mTo.Month()) - int(mFrom.Month()), nil
}

func parsePeriod(period string) (time.Time, error) {
	t, err := time.ParseInLocation(periodLayout, period, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("月份格式不正确：应为 YYYY-MM，实际是 %q", period)
	}
	return t, nil
}

func startOfMonth(t time.Time) time.Time {
	y, m, _ := t.Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, t.Location())
}
