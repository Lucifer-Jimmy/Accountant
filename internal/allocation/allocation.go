// Package allocation answers "what should the mix be, and how far off is it".
//
// The user keeps several allocation plans and makes one active. Each plan sets
// the target ratio of the three buckets; the current ratio comes from the
// month's balances, with short-term debt (credit cards, Huabei, Baitiao) taken
// off the stable bucket. The page shows each bucket's money gap to its target
// and how much money has to move in total.
package allocation

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/shopspring/decimal"

	"accountant/internal/ledger"
	"accountant/internal/store"
	"accountant/internal/store/sqlcdb"
)

// ErrNotFound reports a plan that does not exist.
var ErrNotFound = errors.New("没有找到")

// stableBucketID is the seeded stable bucket; short-term debt comes off it.
const stableBucketID int64 = 1

// Bucket is one place money can sit.
type Bucket struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Target is one bucket's share of a plan, in basis points.
type Target struct {
	BucketID int64 `json:"bucketId"`
	RatioBp  int64 `json:"ratioBp"`
}

// Plan is one set of target ratios. Exactly one plan is active.
type Plan struct {
	ID              int64    `json:"id"`
	Name            string   `json:"name"`
	IsActive        bool     `json:"isActive"`
	RebalanceBandBp int64    `json:"rebalanceBandBp"` // drift above which selling is recommended; 0 = the default
	Targets         []Target `json:"targets"`
}

// Position is one bucket's place in the allocation: what it holds now, what the
// active plan wants, and the money between the two.
type Position struct {
	BucketID      int64  `json:"bucketId"`
	Name          string `json:"name"`
	CurrentCNY    int64  `json:"currentCny"`    // after short-term liabilities, taken off the stable bucket
	TargetRatioBp int64  `json:"targetRatioBp"` // the plan's share of the base
	TargetCNY     int64  `json:"targetCny"`
	GapCNY        int64  `json:"gapCny"`  // current − target: positive is over, negative is missing
	DriftBp       int64  `json:"driftBp"` // current ratio − target ratio, in basis points
}

// Current is one month read against the active plan.
type Current struct {
	Period      string     `json:"period"`
	Plan        Plan       `json:"plan"`
	Buckets     []Bucket   `json:"buckets"`
	BaseCNY     int64      `json:"baseCny"` // financial assets less short-term liabilities
	MoveCNY     int64      `json:"moveCny"` // money that has to move to reach the plan
	Positions   []Position `json:"positions"`
	DriftBp     int64      `json:"driftBp"` // Σ |drift| / 2
	BandBp      int64      `json:"bandBp"`  // above this, selling is recommended
	SuggestSell bool       `json:"suggestSell"`
	Note        string     `json:"note"`
}

// Service manages plans and computes the allocation.
type Service struct {
	st     *store.Store
	ledger *ledger.Service
}

// NewService wires the service to the store and the monthly records.
func NewService(st *store.Store, monthly *ledger.Service) *Service {
	return &Service{st: st, ledger: monthly}
}

// Buckets returns the three buckets in their seeded order.
func (s *Service) Buckets(ctx context.Context) ([]Bucket, error) {
	rows, err := s.st.Queries().ListBuckets(ctx)
	if err != nil {
		return nil, fmt.Errorf("无法读取配置桶：%w", err)
	}
	buckets := make([]Bucket, len(rows))
	for i, row := range rows {
		buckets[i] = Bucket{ID: row.ID, Name: row.Name, Color: row.Color.String}
	}
	return buckets, nil
}

// Plans returns every plan with its targets, in creation order.
func (s *Service) Plans(ctx context.Context) ([]Plan, error) {
	rows, err := s.st.Queries().ListAllocationPlans(ctx)
	if err != nil {
		return nil, fmt.Errorf("无法读取方案：%w", err)
	}
	targets, err := s.st.Queries().ListAllocationTargets(ctx)
	if err != nil {
		return nil, fmt.Errorf("无法读取目标比例：%w", err)
	}
	byPlan := map[int64][]Target{}
	for _, target := range targets {
		byPlan[target.AllocationPlanID] = append(byPlan[target.AllocationPlanID],
			Target{BucketID: target.BucketID, RatioBp: target.RatioBp})
	}
	plans := make([]Plan, len(rows))
	for i, row := range rows {
		plans[i] = Plan{
			ID:              row.ID,
			Name:            row.Name,
			IsActive:        row.IsActive == 1,
			RebalanceBandBp: row.RebalanceBandBp,
			Targets:         byPlan[row.ID],
		}
		if plans[i].Targets == nil {
			plans[i].Targets = []Target{}
		}
	}
	return plans, nil
}

// PlanInput is the form the allocation page submits.
type PlanInput struct {
	ID     int64    `json:"id"` // 0 = create
	Name   string   `json:"name"`
	Ratios []Target `json:"ratios"`
}

// SavePlan creates a plan, or renames one and replaces its ratios. The ratios
// must add up to 100 %: a plan that leaves money unplaced would make the drift
// figure meaningless.
func (s *Service) SavePlan(ctx context.Context, in PlanInput) (Plan, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return Plan{}, errors.New("请输入方案名称")
	}
	ratios, err := normalizeRatios(in.Ratios)
	if err != nil {
		return Plan{}, err
	}
	buckets, err := s.Buckets(ctx)
	if err != nil {
		return Plan{}, err
	}
	known := make(map[int64]bool, len(buckets))
	for _, bucket := range buckets {
		known[bucket.ID] = true
	}
	for _, ratio := range ratios {
		if !known[ratio.BucketID] {
			return Plan{}, fmt.Errorf("没有找到配置桶 %d", ratio.BucketID)
		}
	}

	var planID int64
	err = s.st.WithTx(ctx, func(q *sqlcdb.Queries) error {
		if in.ID == 0 {
			created, err := q.CreateAllocationPlan(ctx, name)
			if err != nil {
				return planNameError(err, name)
			}
			planID = created.ID
		} else {
			existing, err := q.GetAllocationPlan(ctx, in.ID)
			if err != nil {
				return fmt.Errorf("无法读取方案：%w", err)
			}
			if err := q.RenameAllocationPlan(ctx, sqlcdb.RenameAllocationPlanParams{Name: name, ID: existing.ID}); err != nil {
				return planNameError(err, name)
			}
			if err := q.DeleteAllocationTargets(ctx, existing.ID); err != nil {
				return fmt.Errorf("无法保存目标比例：%w", err)
			}
			planID = existing.ID
		}
		for _, ratio := range ratios {
			if err := q.UpsertAllocationTarget(ctx, sqlcdb.UpsertAllocationTargetParams{
				AllocationPlanID: planID,
				BucketID:         ratio.BucketID,
				RatioBp:          ratio.RatioBp,
			}); err != nil {
				return fmt.Errorf("无法保存目标比例：%w", err)
			}
		}
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	return s.planByID(ctx, planID)
}

// SetActive makes one plan the active one.
func (s *Service) SetActive(ctx context.Context, id int64) error {
	if _, err := s.planByID(ctx, id); err != nil {
		return err
	}
	return s.st.WithTx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.DeactivateAllocationPlans(ctx); err != nil {
			return fmt.Errorf("无法切换方案：%w", err)
		}
		if err := q.ActivateAllocationPlan(ctx, id); err != nil {
			return fmt.Errorf("无法切换方案：%w", err)
		}
		return nil
	})
}

// DeletePlan removes a plan. The active plan and the last remaining plan stay:
// the page always needs one plan to read the month against.
func (s *Service) DeletePlan(ctx context.Context, id int64) error {
	plans, err := s.Plans(ctx)
	if err != nil {
		return err
	}
	var target *Plan
	for i := range plans {
		if plans[i].ID == id {
			target = &plans[i]
		}
	}
	if target == nil {
		return fmt.Errorf("%w：方案 %d", ErrNotFound, id)
	}
	if len(plans) <= 1 {
		return errors.New("至少要保留一套方案")
	}
	if target.IsActive {
		return errors.New("不能删除正在使用的方案，请先切换到别的方案")
	}
	return s.st.WithTx(ctx, func(q *sqlcdb.Queries) error {
		if err := q.DeleteAllocationPlan(ctx, id); err != nil {
			return fmt.Errorf("无法删除方案：%w", err)
		}
		return nil
	})
}

// Report reads one month against the active plan.
func (s *Service) Report(ctx context.Context, period string) (Current, error) {
	plans, err := s.Plans(ctx)
	if err != nil {
		return Current{}, err
	}
	var plan Plan
	for _, candidate := range plans {
		if candidate.IsActive {
			plan = candidate
		}
	}
	if plan.ID == 0 {
		return Current{}, errors.New("还没有生效的配置方案")
	}
	buckets, err := s.Buckets(ctx)
	if err != nil {
		return Current{}, err
	}
	series, err := s.ledger.Series(ctx)
	if err != nil {
		return Current{}, err
	}
	month, err := monthOf(series, period)
	if err != nil {
		return Current{}, err
	}

	current := map[int64]int64{}
	deduction := int64(0)
	for _, row := range month.Rows {
		accountType := row.Account.AccountType
		if accountType.IsShortTermLiability() {
			// BalanceCNY is negative for a liability; the debt comes off cash.
			deduction -= row.BalanceCNY
		}
		if row.Account.BucketID > 0 && !accountType.IsLiability() {
			current[row.Account.BucketID] += row.NetWorthCNY
		}
	}
	// Credit-card debt is repaid from cash, so it comes off the stable bucket.
	// Long-term debt (a mortgage, a car loan, a personal loan) stays outside the
	// allocation base entirely.
	current[stableBucketID] -= deduction
	var base int64
	for _, amount := range current {
		base += amount
	}

	report := Current{
		Period:  month.Period,
		Plan:    plan,
		Buckets: buckets,
		BaseCNY: base,
		BandBp:  bandOf(plan),
	}
	report.Positions = positionsFor(plan, buckets, current, base)
	if base <= 0 {
		report.Note = "还没有可用于配置的资产"
		return report, nil
	}
	for _, position := range report.Positions {
		drift := position.DriftBp
		if drift < 0 {
			drift = -drift
		}
		report.DriftBp += drift
		if position.GapCNY > 0 {
			report.MoveCNY += position.GapCNY
		}
	}
	report.DriftBp /= 2
	report.SuggestSell = report.DriftBp > report.BandBp
	return report, nil
}

// positionsFor computes each bucket's current amount, the target the plan gives
// it and the money between them. A positive gap is money over the target, a
// negative one is money missing.
func positionsFor(plan Plan, buckets []Bucket, current map[int64]int64, base int64) []Position {
	names := make(map[int64]string, len(buckets))
	for _, bucket := range buckets {
		names[bucket.ID] = bucket.Name
	}
	targets := map[int64]int64{}
	for _, target := range plan.Targets {
		targets[target.BucketID] = target.RatioBp
	}
	ids := make([]int64, 0, len(targets))
	for id := range targets {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	positions := make([]Position, len(ids))
	for i, id := range ids {
		targetCNY := shareTarget(targets[id], base)
		positions[i] = Position{
			BucketID:      id,
			Name:          names[id],
			CurrentCNY:    current[id],
			TargetRatioBp: targets[id],
			TargetCNY:     targetCNY,
			GapCNY:        current[id] - targetCNY,
			DriftBp:       ratioBp(current[id], base) - targets[id],
		}
	}
	return positions
}

// shareTarget is a ratio's part of an amount, rounded half away from zero, so
// the targets add up to the whole as closely as whole cents allow.
func shareTarget(ratioBp, amount int64) int64 {
	return decimal.New(ratioBp, 0).
		Mul(decimal.New(amount, 0)).
		Div(decimal.NewFromInt(10_000)).
		Round(0).
		IntPart()
}

// bandOf is the plan's drift band, defaulting to 5 percentage points.
func bandOf(plan Plan) int64 {
	if plan.RebalanceBandBp > 0 {
		return plan.RebalanceBandBp
	}
	return defaultBandBp
}

const defaultBandBp int64 = 500

// ratioBp is a part of a whole in basis points, rounded half away from zero so
// the page agrees with internal/report; a non-positive whole is 0.
func ratioBp(part, whole int64) int64 {
	if whole <= 0 {
		return 0
	}
	return decimal.New(part, 0).
		Mul(decimal.NewFromInt(10_000)).
		Div(decimal.New(whole, 0)).
		Round(0).
		IntPart()
}

// normalizeRatios sorts a plan's ratios by bucket and checks that they add up
// to 100 %.
func normalizeRatios(in []Target) ([]Target, error) {
	if len(in) == 0 {
		return nil, errors.New("请填写每一类资产的目标比例")
	}
	sorted := make([]Target, len(in))
	copy(sorted, in)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].BucketID < sorted[j].BucketID })
	var sum int64
	for _, ratio := range sorted {
		if ratio.RatioBp < 0 || ratio.RatioBp > 10000 {
			return nil, errors.New("目标比例应在 0–100% 之间")
		}
		sum += ratio.RatioBp
	}
	if sum != 10000 {
		return nil, fmt.Errorf("三类比例合计必须是 100%%，现在是 %.2f%%", float64(sum)/100)
	}
	return sorted, nil
}

// planNameError turns a unique-name violation into a message in Chinese.
func planNameError(err error, name string) error {
	if strings.Contains(err.Error(), "UNIQUE") {
		return fmt.Errorf("已经有叫「%s」的方案了", name)
	}
	return fmt.Errorf("无法保存方案：%w", err)
}

func (s *Service) planByID(ctx context.Context, id int64) (Plan, error) {
	plans, err := s.Plans(ctx)
	if err != nil {
		return Plan{}, err
	}
	for _, plan := range plans {
		if plan.ID == id {
			return plan, nil
		}
	}
	return Plan{}, fmt.Errorf("%w：方案 %d", ErrNotFound, id)
}

// monthOf finds one month in the series.
func monthOf(series []ledger.MonthSeries, period string) (ledger.MonthSeries, error) {
	for _, month := range series {
		if month.Period == period {
			return month, nil
		}
	}
	return ledger.MonthSeries{}, fmt.Errorf("还没有%s的记录", period)
}
