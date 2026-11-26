package report

import (
	"context"

	"accountant/internal/fx"
	"accountant/internal/ledger"
)

// TrendPoint is one month on the trends page.
type TrendPoint struct {
	Period fx.Period `json:"period"`
	// SavingsCNY is the part of the month's change in net worth that was not a
	// gain, a depreciation, a revaluation, an exchange-rate effect or a new
	// account. Income is not recorded, so there is no spending figure.
	SavingsCNY int64 `json:"savingsCny"`
	Complete   bool  `json:"complete"`
	// ChangeByCategory is this month's net worth change per category; a
	// negative change is a decrease.
	ChangeByCategory []CategoryChange         `json:"changeByCategory"`
	Categories       []ledger.CategoryBalance `json:"categories"`
}

// CategoryChange is one category's change in a month, in CNY.
type CategoryChange struct {
	Category  string `json:"category"`
	ChangeCNY int64  `json:"changeCny"`
}

// Health is the reference-metrics page: every metric that balances alone can
// measure, next to its reference value.
//
// Income is not recorded, so metrics that need it (savings rate, emergency
// cover) are not offered. There is no score: the page shows a fact and a
// reference line and leaves the judgement to the user.
type Health struct {
	Period  fx.Period    `json:"period"`
	Metrics Metrics      `json:"metrics"`
	Items   []HealthItem `json:"items"`
}

// HealthItem is one line of the reference-metrics table.
type HealthItem struct {
	Key      string `json:"key"`
	ValueBp  int64  `json:"valueBp"`  // the measured value, when it is a ratio
	ValueCNY int64  `json:"valueCny"` // the measured value, when it is an amount
	HasValue bool   `json:"hasValue"`
	TargetBp int64  `json:"targetBp"` // the reference value; 0 when there is none
	Note     string `json:"note"`     // why there is no value, or what is out of line
}

// Trend returns the monthly savings and category changes for the trends page.
func (s *Service) Trend(ctx context.Context) ([]TrendPoint, error) {
	series, err := s.ledger.Series(ctx)
	if err != nil {
		return nil, err
	}
	points := make([]TrendPoint, 0, len(series))
	previousGroups := map[string]int64{}
	for _, month := range series {
		point := TrendPoint{
			Period:     month.Period,
			SavingsCNY: month.Figures.SavingsCNY,
			Complete:   month.Complete,
		}
		groups := map[string]int64{}
		for _, category := range month.Categories {
			groups[category.Category] = category.BalanceCNY
		}
		// Display order (liquid, investment, fixed asset, receivable, liability),
		// never alphabetical, so the trends page matches the account grouping.
		names := make([]string, 0, len(groups))
		for _, category := range ledger.Categories() {
			if _, ok := groups[string(category)]; ok {
				names = append(names, string(category))
			}
		}
		for _, name := range names {
			if previous, ok := previousGroups[name]; ok && month.HasEarlier {
				point.ChangeByCategory = append(point.ChangeByCategory, CategoryChange{
					Category:  name,
					ChangeCNY: groups[name] - previous,
				})
			}
		}
		point.Categories = month.Categories
		previousGroups = groups
		points = append(points, point)
	}
	return points, nil
}

// Health returns the metrics compared with their reference values.
func (s *Service) Health(ctx context.Context, period string) (Health, error) {
	metrics, err := s.Metrics(ctx, period)
	if err != nil {
		return Health{}, err
	}
	return Health{Period: metrics.Period, Metrics: metrics, Items: healthItems(metrics)}, nil
}

// healthItems lists the metrics the allocation page compares with a
// reference value.
func healthItems(metrics Metrics) []HealthItem {
	items := []HealthItem{
		debtToAssetItem(metrics),
		investmentRatioItem(metrics),
		returnItem(metrics),
	}
	return items
}

// The reference values the health items compare with, in basis points.
const (
	debtToAssetTargetBp     = 5000 // at most
	investmentRatioTargetBp = 5000 // at least
	returnTargetBp          = 300  // at least
)

func debtToAssetItem(m Metrics) HealthItem {
	item := HealthItem{Key: "debt_to_asset", ValueBp: m.DebtToAssetBp, HasValue: m.DebtToAssetBp >= 0, TargetBp: debtToAssetTargetBp}
	if !item.HasValue {
		item.Note = "还没有资产记录"
		if m.TotalAssetsCNY > 0 && m.TotalLiabilitiesCNY < 0 {
			// Debts are entered as positive amounts owed, so a negative total
			// is usually a sign typed the wrong way round.
			item.Note = "负债是负数，检查正负号"
		}
		return item
	}
	if m.DebtToAssetBp > debtToAssetTargetBp {
		item.Note = "偏高，还债通常比继续投资更划算"
	}
	return item
}

func investmentRatioItem(m Metrics) HealthItem {
	item := HealthItem{Key: "investment_ratio", ValueBp: m.InvestmentRatioBp, HasValue: m.InvestmentRatioBp >= 0, TargetBp: investmentRatioTargetBp}
	if !item.HasValue {
		item.Note = "净资产不为正"
		return item
	}
	if m.InvestmentRatioBp < investmentRatioTargetBp {
		item.Note = "偏低"
	}
	return item
}

// returnItem is the annualised return of the last twelve months, flagged when
// it is below the reference.
func returnItem(m Metrics) HealthItem {
	item := HealthItem{Key: "return", HasValue: m.HasAnnualReturn, TargetBp: returnTargetBp}
	if !item.HasValue {
		item.Note = "投资账户还没有两个月的记录"
		return item
	}
	item.ValueBp = m.ReturnAnnualBp
	if item.ValueBp < item.TargetBp {
		item.Note = "偏低"
	}
	return item
}

// MonthOptions returns the recorded periods, so the frontend can offer a month
// picker without inventing months.
func (s *Service) MonthOptions(ctx context.Context) ([]string, error) {
	series, err := s.ledger.Series(ctx)
	if err != nil {
		return nil, err
	}
	periods := make([]string, len(series))
	for i, month := range series {
		periods[i] = month.Period
	}
	return periods, nil
}
