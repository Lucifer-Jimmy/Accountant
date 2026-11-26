package ledger

import (
	"testing"
	"time"
)

// The default rules: after 1 / 3 / 5 years a vehicle keeps 85 / 61 / 44 %, a
// property 98 / 94 / 90 % and a durable 80 / 40 / 0 %.
func TestDepreciationDefaults(t *testing.T) {
	tests := []struct {
		name   string
		class  AccountType
		base   int64
		months int
		want   int64
	}{
		{"vehicle after 0 months", TypeVehicle, 15000000, 0, 15000000},
		{"vehicle after 1 month", TypeVehicle, 15000000, 1, 14798221},
		{"vehicle after 1 year", TypeVehicle, 15000000, 12, 12750000},
		{"vehicle after 3 years", TypeVehicle, 15000000, 36, 9211875},
		{"vehicle after 5 years", TypeVehicle, 15000000, 60, 6655580},
		{"property after 1 year", TypeProperty, 100000000, 12, 98000000},
		{"property after 3 years", TypeProperty, 100000000, 36, 94000000},
		{"property after 5 years", TypeProperty, 100000000, 60, 90000000},
		{"durable after 1 year", TypeFixedAssetOther, 1000000, 12, 800000},
		{"durable after 3 years", TypeFixedAssetOther, 1000000, 36, 400000},
		{"durable after 5 years", TypeFixedAssetOther, 1000000, 60, 0},
		{"straight line never goes below zero", TypeFixedAssetOther, 1000000, 120, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			method, rateBp := DefaultMethod(tt.class)
			d := Depreciation{
				Method:     method,
				BaseValue:  tt.base,
				BasePeriod: "2026-01",
				RateBp:     rateBp,
			}
			period := monthsLater(t, "2026-01", tt.months)
			got, err := d.ValueAt(period)
			if err != nil {
				t.Fatalf("ValueAt(%s) returned %v", period, err)
			}
			if got != tt.want {
				t.Fatalf("ValueAt(%s) = %d, want %d", period, got, tt.want)
			}
		})
	}
}

func monthsLater(t *testing.T, period string, months int) string {
	t.Helper()
	start, err := time.Parse("2006-01", period)
	if err != nil {
		t.Fatal(err)
	}
	return start.AddDate(0, months, 0).Format("2006-01")
}

func TestDepreciationBeforePurchase(t *testing.T) {
	d := Depreciation{Method: DepreciationStraightLine, BaseValue: 1000000, BasePeriod: "2026-03", RateBp: 2000}
	got, err := d.ValueAt("2026-02")
	if err != nil {
		t.Fatalf("ValueAt returned %v", err)
	}
	if got != 0 {
		t.Fatalf("value before the purchase month = %d, want 0", got)
	}
}

// Re-basing after a revaluation: the value is computed from the new base and
// the new base period, and earlier months never change.
func TestDepreciationRebased(t *testing.T) {
	original := Depreciation{Method: DepreciationStraightLine, BaseValue: 100000000, BasePeriod: "2026-01", RateBp: 200}
	before, err := original.ValueAt("2026-03")
	if err != nil {
		t.Fatal(err)
	}
	// An appraisal in March sets 1,200,000.00: the new base is March.
	rebased := Depreciation{Method: DepreciationStraightLine, BaseValue: 120000000, BasePeriod: "2026-03", RateBp: 200}
	atRebase, err := rebased.ValueAt("2026-03")
	if err != nil {
		t.Fatal(err)
	}
	if atRebase != 120000000 {
		t.Fatalf("value in the revaluation month = %d, want the new base 120000000", atRebase)
	}
	// A year later it has lost 2 % of the new base.
	after, err := rebased.ValueAt("2027-03")
	if err != nil {
		t.Fatal(err)
	}
	if after != 117600000 {
		t.Fatalf("value a year after re-basing = %d, want 117600000", after)
	}
	// The original rule still gives the old March value: history is untouched.
	again, err := original.ValueAt("2026-03")
	if err != nil {
		t.Fatal(err)
	}
	if again != before {
		t.Fatalf("original value changed from %d to %d", before, again)
	}
}

func TestDepreciationInvalidRate(t *testing.T) {
	d := Depreciation{Method: DepreciationDecliningBalance, BaseValue: 1000000, BasePeriod: "2026-01", RateBp: 10001}
	if _, err := d.ValueAt("2026-01"); err == nil {
		t.Fatal("a rate above 100 % must be an error")
	}
}
