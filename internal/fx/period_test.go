package fx

import (
	"testing"
	"time"
)

func date(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 12, 0, 0, 0, time.Local)
}

func TestRequestDate(t *testing.T) {
	now := date(2026, time.November, 9)
	tests := []struct {
		name    string
		period  Period
		want    string
		wantErr bool
	}{
		{"month that has ended asks for its last day", "2026-10", "2026-10-31", false},
		{"current month asks for latest", "2026-11", LatestDate, false},
		{"future month is refused", "2026-12", "", true},
		{"far past month", "2019-02", "2019-02-28", false},
		{"leap February", "2024-02", "2024-02-29", false},
		{"bad format", "2026/10", "", true},
		{"empty", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RequestDate(tt.period, now)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("RequestDate(%q) = %q, want an error", tt.period, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("RequestDate(%q) returned %v", tt.period, err)
			}
			if got != tt.want {
				t.Fatalf("RequestDate(%q) = %q, want %q", tt.period, got, tt.want)
			}
		})
	}
}

func TestIsProvisional(t *testing.T) {
	now := date(2026, time.November, 9)
	// Fetched during a month that is still running: provisional.
	if !IsProvisional("2026-11", "2026-11-05 10:00:00", now) {
		t.Error("a rate fetched during the running month is provisional")
	}
	// A past month's early rate is no longer provisional; it needs the
	// month-end rate instead.
	if IsProvisional("2026-10", "2026-10-20 10:00:00", now) {
		t.Error("a past month's rate is no longer provisional")
	}
	if !NeedsMonthEnd("2026-10", "2026-10-20 10:00:00", now) {
		t.Error("a past month's early rate needs the month-end rate")
	}
	// Fetched after the month ended: this is the month-end rate.
	if IsProvisional("2026-10", "2026-11-02 09:00:00", now) || NeedsMonthEnd("2026-10", "2026-11-02 09:00:00", now) {
		t.Error("a rate fetched after the month ended gets neither label")
	}
	// A manual rate carries no fetch time.
	if IsProvisional("2026-10", "", now) || NeedsMonthEnd("2026-10", "", now) {
		t.Error("a rate without a fetch time gets neither label")
	}
}

func TestNextPrevPeriod(t *testing.T) {
	if got, err := NextPeriod("2026-12"); err != nil || got != "2027-01" {
		t.Fatalf("NextPeriod(2026-12) = %q, %v", got, err)
	}
	if got, err := PrevPeriod("2026-01"); err != nil || got != "2025-12" {
		t.Fatalf("PrevPeriod(2026-01) = %q, %v", got, err)
	}
}

func TestComparePeriods(t *testing.T) {
	if c, err := ComparePeriods("2026-09", "2026-10"); err != nil || c >= 0 {
		t.Fatalf("ComparePeriods(2026-09, 2026-10) = %d, %v", c, err)
	}
	if c, err := ComparePeriods("2026-10", "2026-10"); err != nil || c != 0 {
		t.Fatalf("ComparePeriods(same) = %d, %v", c, err)
	}
	if c, err := ComparePeriods("2026-11", "2026-10"); err != nil || c <= 0 {
		t.Fatalf("ComparePeriods(2026-11, 2026-10) = %d, %v", c, err)
	}
}
