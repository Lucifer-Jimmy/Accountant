package ledger

import (
	"context"

	"accountant/internal/fx"
)

// Overview is the overview page: the net worth trend and this month's change.
type Overview struct {
	Current    MonthSummary      `json:"current"`    // the requested month's headline
	Points     []TrendPoint      `json:"points"`     // one point per recorded month
	Categories []CategoryBalance `json:"categories"` // this month's balance by group, for the composition bar
	Changes    []CategoryDelta   `json:"changes"`    // this month − last recorded month, per category
	Rows       []Row             `json:"rows"`       // this month's accounts, for the per-account change list
}

// TrendPoint is one month on the net worth trend.
type TrendPoint struct {
	Period               fx.Period         `json:"period"`
	NetWorthCNY          int64             `json:"netWorthCny"`
	FinancialNetWorthCNY int64             `json:"financialNetWorthCny"`
	NetWorthChangeCNY    int64             `json:"netWorthChangeCny"`
	SavingsCNY           int64             `json:"savingsCny"`
	Complete             bool              `json:"complete"`
	Categories           []CategoryBalance `json:"categories"`
}

// MonthSummary is the headline of one month.
type MonthSummary struct {
	Period     fx.Period `json:"period"`
	Figures    Figures   `json:"figures"`
	HasFigures bool      `json:"hasFigures"`
	// UpdateDate is the latest day ("YYYY-MM-DD") on which any of the month's
	// balances was read off its app; the page shows it under the headline.
	UpdateDate string `json:"updateDate"`
	HasUpdate  bool   `json:"hasUpdate"`
}

// Overview returns the trend over every recorded month and the headline
// figures of period. It reads the same series as the report pages, so every
// view of a month shows the same numbers.
func (s *Service) Overview(ctx context.Context, period string) (Overview, error) {
	p, err := periodOf(period)
	if err != nil {
		return Overview{}, err
	}
	series, err := s.Series(ctx)
	if err != nil {
		return Overview{}, err
	}
	overview := Overview{Points: []TrendPoint{}, Categories: []CategoryBalance{}, Changes: []CategoryDelta{}, Rows: []Row{}}
	for index, month := range series {
		overview.Points = append(overview.Points, TrendPoint{
			Period:               month.Period,
			NetWorthCNY:          month.Figures.NetWorthCNY,
			FinancialNetWorthCNY: month.Figures.FinancialNetWorthCNY,
			NetWorthChangeCNY:    month.Figures.NetWorthChangeCNY,
			SavingsCNY:           month.Figures.SavingsCNY,
			Complete:             month.Complete,
			Categories:           month.Categories,
		})
		if month.Period == p {
			update := latestAsOf(month.Rows)
			overview.Current = MonthSummary{
				Period:     month.Period,
				HasFigures: month.Complete,
				Figures:    month.Figures,
				UpdateDate: update,
				HasUpdate:  update != "",
			}
			overview.Categories = month.Categories
			overview.Changes = categoryDeltas(series, index)
			overview.Rows = month.Rows
		}
	}
	return overview, nil
}

// categoryDeltas compares the month at index with the previous recorded month,
// per category; the first recorded month, being the starting point, has none.
func categoryDeltas(series []MonthSeries, index int) []CategoryDelta {
	if index <= 0 {
		return []CategoryDelta{}
	}
	previous := map[string]int64{}
	for _, entry := range series[index-1].Categories {
		previous[entry.Category] = entry.BalanceCNY
	}
	changes := make([]CategoryDelta, 0, len(series[index].Categories))
	for _, entry := range series[index].Categories {
		change := entry.BalanceCNY - previous[entry.Category]
		if change == 0 {
			continue
		}
		changes = append(changes, CategoryDelta{Category: entry.Category, ChangeCNY: change})
	}
	return changes
}

// latestAsOf returns the newest "YYYY-MM-DD" among the month's balances; ISO
// dates order correctly as plain strings.
func latestAsOf(rows []Row) string {
	latest := ""
	for _, row := range rows {
		if row.AsOf > latest {
			latest = row.AsOf
		}
	}
	return latest
}
