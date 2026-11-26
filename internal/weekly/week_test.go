package weekly_test

import (
	"testing"
	"time"

	"accountant/internal/weekly"
)

// The ISO week of a date is what time.Time.ISOWeek says; these cases pin the
// year boundary, which is where a hand-written rule usually breaks: 2026 has 53
// weeks and 2027 starts on a Friday, so the days around New Year belong to weeks
// of both years.
func TestWeekOf(t *testing.T) {
	tests := []struct {
		name string
		date string
		want weekly.Week
	}{
		{name: "November 9th starts week 46", date: "2026-11-09", want: "2026-W46"},
		{name: "the Sunday of that week", date: "2026-11-15", want: "2026-W46"},
		{name: "November 16th is the next week", date: "2026-11-16", want: "2026-W47"},
		{name: "New Year's Day in 2026-W53", date: "2026-12-31", want: "2026-W53"},
		{name: "January 3rd still belongs to 2026-W53", date: "2027-01-03", want: "2026-W53"},
		{name: "January 4th starts 2027-W01", date: "2027-01-04", want: "2027-W01"},
		{name: "January 3rd 2026 already belongs to 2026-W01", date: "2026-01-03", want: "2026-W01"},
		{name: "December 31st 2024 falls in 2025-W01", date: "2024-12-31", want: "2025-W01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date, err := time.Parse("2006-01-02", tt.date)
			if err != nil {
				t.Fatal(err)
			}
			if got := weekly.WeekOf(date); got != tt.want {
				t.Fatalf("WeekOf(%s) = %s, want %s", tt.date, got, tt.want)
			}
		})
	}
}

// A week key is accepted only in its canonical form and only when the year
// really has that week: 2025 has 52 weeks, 2026 has 53.
func TestParseWeek(t *testing.T) {
	tests := []struct {
		name    string
		week    string
		want    weekly.Week
		wantErr bool
	}{
		{name: "week 46", week: "2026-W46", want: "2026-W46"},
		{name: "week 53 of a 53-week year", week: "2026-W53", want: "2026-W53"},
		{name: "week 53 of a 52-week year", week: "2025-W53", wantErr: true},
		{name: "week 00", week: "2026-W00", wantErr: true},
		{name: "one digit", week: "2026-W5", wantErr: true},
		{name: "lowercase w", week: "2026-w46", wantErr: true},
		{name: "trailing space", week: "2026-W46 ", wantErr: true},
		{name: "a month", week: "2026-11", wantErr: true},
		{name: "empty", week: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := weekly.ParseWeek(tt.week)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseWeek(%q) = %q, want an error", tt.week, got)
				}
				if weekly.ValidWeek(tt.week) {
					t.Fatalf("ValidWeek(%q) = true, want false", tt.week)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseWeek(%q) returned %v", tt.week, err)
			}
			if got != tt.want {
				t.Fatalf("ParseWeek(%q) = %q, want %q", tt.week, got, tt.want)
			}
		})
	}
}

// Stepping a week crosses the year boundary in both directions.
func TestNextAndPrevWeek(t *testing.T) {
	tests := []struct {
		name string
		week weekly.Week
		next weekly.Week
		prev weekly.Week
	}{
		{name: "inside a year", week: "2026-W46", next: "2026-W47", prev: "2026-W45"},
		{name: "53 weeks in 2026", week: "2026-W53", next: "2027-W01", prev: "2026-W52"},
		{name: "back into 2026's 53rd week", week: "2027-W01", next: "2027-W02", prev: "2026-W53"},
		{name: "the last week of 2023, a 52-week year", week: "2023-W52", next: "2024-W01", prev: "2023-W51"},
		{name: "the end of 2027", week: "2027-W52", next: "2028-W01", prev: "2027-W51"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next, err := weekly.NextWeek(tt.week)
			if err != nil {
				t.Fatalf("NextWeek(%s) returned %v", tt.week, err)
			}
			if next != tt.next {
				t.Fatalf("NextWeek(%s) = %s, want %s", tt.week, next, tt.next)
			}
			prev, err := weekly.PrevWeek(tt.week)
			if err != nil {
				t.Fatalf("PrevWeek(%s) returned %v", tt.week, err)
			}
			if prev != tt.prev {
				t.Fatalf("PrevWeek(%s) = %s, want %s", tt.week, prev, tt.prev)
			}
		})
	}
}

// WeeksBetween counts whole weeks, and its sign follows the direction.
func TestWeeksBetween(t *testing.T) {
	tests := []struct {
		name string
		from weekly.Week
		to   weekly.Week
		want int
	}{
		{name: "same week", from: "2026-W46", to: "2026-W46", want: 0},
		{name: "one week", from: "2026-W46", to: "2026-W47", want: 1},
		{name: "twelve weeks, the 12-week range", from: "2026-W46", to: "2027-W05", want: 12},
		{name: "backwards", from: "2027-W05", to: "2026-W46", want: -12},
		{name: "across a 53-week year", from: "2026-W01", to: "2026-W53", want: 52},
		{name: "a whole ISO year", from: "2026-W01", to: "2027-W01", want: 53},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := weekly.WeeksBetween(tt.from, tt.to)
			if err != nil {
				t.Fatalf("WeeksBetween(%s, %s) returned %v", tt.from, tt.to, err)
			}
			if got != tt.want {
				t.Fatalf("WeeksBetween(%s, %s) = %d, want %d", tt.from, tt.to, got, tt.want)
			}
		})
	}
}

// WeekRange lists both ends and every week between them.
func TestWeekRange(t *testing.T) {
	weeks, err := weekly.WeekRange("2026-W52", "2027-W02")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-W52", "2026-W53", "2027-W01", "2027-W02"}
	if len(weeks) != len(want) {
		t.Fatalf("WeekRange returned %v, want %v", weeks, want)
	}
	for index, week := range want {
		if weeks[index] != week {
			t.Fatalf("WeekRange[%d] = %s, want %s", index, weeks[index], week)
		}
	}
	empty, err := weekly.WeekRange("2027-W02", "2027-W01")
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("a reversed range returned %v, want nothing", empty)
	}
}

// The label is the ISO year plus the week number, as the page words it.
func TestLabel(t *testing.T) {
	tests := []struct {
		name string
		week weekly.Week
		want string
	}{
		{name: "a normal week", week: "2026-W46", want: "2026年第46周"},
		{name: "the 53rd week", week: "2026-W53", want: "2026年第53周"},
		{name: "a single-digit week loses its zero", week: "2027-W01", want: "2027年第1周"},
		{name: "an invalid week is echoed", week: "not a week", want: "not a week"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := weekly.Label(tt.week); got != tt.want {
				t.Fatalf("Label(%s) = %s, want %s", tt.week, got, tt.want)
			}
		})
	}
	if got := weekly.ShortLabel("2026-W46"); got != "W46" {
		t.Fatalf("ShortLabel(2026-W46) = %s, want W46", got)
	}
}

// MondayOf returns the Monday that starts the week, and LastDay the Sunday that
// ends it — including across the year boundary.
func TestMondayAndLastDay(t *testing.T) {
	tests := []struct {
		week   weekly.Week
		monday string
		sunday string
	}{
		{week: "2026-W46", monday: "2026-11-09", sunday: "2026-11-15"},
		{week: "2026-W53", monday: "2026-12-28", sunday: "2027-01-03"},
		{week: "2027-W01", monday: "2027-01-04", sunday: "2027-01-10"},
	}
	for _, tt := range tests {
		t.Run(tt.week, func(t *testing.T) {
			monday, err := weekly.MondayOf(tt.week)
			if err != nil {
				t.Fatal(err)
			}
			if got := monday.Format("2006-01-02"); got != tt.monday {
				t.Fatalf("MondayOf(%s) = %s, want %s", tt.week, got, tt.monday)
			}
			if got := monday.Weekday(); got != time.Monday {
				t.Fatalf("MondayOf(%s) falls on %s", tt.week, got)
			}
			sunday, err := weekly.LastDay(tt.week)
			if err != nil {
				t.Fatal(err)
			}
			if got := sunday.Format("2006-01-02"); got != tt.sunday {
				t.Fatalf("LastDay(%s) = %s, want %s", tt.week, got, tt.sunday)
			}
		})
	}
}

// WeeksInYear counts the ISO weeks of a year: 2025 has 52 and 2026 has 53.
// 2025 guards the December 31 trap: that day already belongs to 2026-W01.
func TestWeeksInYear(t *testing.T) {
	for year, want := range map[int]int{2020: 53, 2024: 52, 2025: 52, 2026: 53} {
		if got := weekly.WeeksInYear(year); got != want {
			t.Errorf("WeeksInYear(%d) = %d, want %d", year, got, want)
		}
	}
	for _, valid := range []string{"2025-W40", "2025-W52", "2026-W53"} {
		if _, err := weekly.ParseWeek(valid); err != nil {
			t.Errorf("ParseWeek(%s) returned %v", valid, err)
		}
	}
	if _, err := weekly.ParseWeek("2025-W53"); err == nil {
		t.Error("2025-W53 does not exist")
	}
}
