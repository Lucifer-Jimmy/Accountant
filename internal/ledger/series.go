package ledger

import (
	"context"
	"fmt"
	"sort"

	"accountant/internal/fx"
	"accountant/internal/store/sqlcdb"
)

// MonthSeries is one recorded month, built the same way as the monthly page.
type MonthSeries struct {
	Period     fx.Period         `json:"period"`
	Rows       []Row             `json:"rows"`
	Figures    Figures           `json:"figures"`
	Categories []CategoryBalance `json:"categories"` // CNY balance by group; liabilities negative
	Currencies []CurrencyBalance `json:"currencies"`
	Complete   bool              `json:"complete"`
	HasEarlier bool              `json:"hasEarlier"` // a month before this one is recorded
}

// CurrencyBalance is one currency's CNY value in a month, for the structure
// charts.
type CurrencyBalance struct {
	Currency   string `json:"currency"`
	BalanceCNY int64  `json:"balanceCny"`
}

// CategoryDelta is one category's CNY change from the previous recorded month.
type CategoryDelta struct {
	Category  string `json:"category"`
	ChangeCNY int64  `json:"changeCny"`
}

// CategoryBalance is one category's CNY balance in a month. Liabilities are negative.
type CategoryBalance struct {
	Category   string `json:"category"`
	BalanceCNY int64  `json:"balanceCny"`
}

// Series returns every recorded month, oldest first, each built by buildMonth
// as the monthly page is, so every view of a month shows the same numbers.
//
// A month without any record is left out rather than filled in; the caller
// decides how to show the gap.
func (s *Service) Series(ctx context.Context) ([]MonthSeries, error) {
	periods, err := s.recordedPeriods(ctx)
	if err != nil {
		return nil, err
	}
	series := make([]MonthSeries, 0, len(periods))
	for index, month := range periods {
		view, err := s.buildMonth(ctx, month)
		if err != nil {
			return nil, err
		}
		series = append(series, MonthSeries{
			Period:     view.Period,
			Rows:       view.Rows,
			Figures:    view.Figures,
			Categories: groupBalances(view.Rows),
			Currencies: currencyBalances(view.Rows),
			Complete:   view.Complete,
			HasEarlier: index > 0,
		})
	}
	return series, nil
}

// recordedPeriods lists the months that have any balance, oldest first.
func (s *Service) recordedPeriods(ctx context.Context) ([]fx.Period, error) {
	rows, err := s.st.Queries().ListBalancesFromPeriod(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("无法读取余额：%w", err)
	}
	seen := make(map[string]bool, len(rows))
	periods := make([]string, 0, len(rows))
	for _, row := range rows {
		if !seen[row.Period] {
			seen[row.Period] = true
			periods = append(periods, row.Period)
		}
	}
	sort.Strings(periods)
	return periods, nil
}

func groupRates(rows []sqlcdb.FxRate) map[string]map[string]string {
	byPeriod := make(map[string]map[string]string)
	for _, rate := range rows {
		if byPeriod[rate.Period] == nil {
			byPeriod[rate.Period] = map[string]string{}
		}
		byPeriod[rate.Period][rate.Currency] = rate.Rate
	}
	return byPeriod
}

func groupBalances(rows []Row) []CategoryBalance {
	totals := make(map[string]int64)
	for _, row := range rows {
		totals[string(row.Account.AccountType.Category())] += row.NetWorthCNY
	}
	order := Categories()
	list := make([]CategoryBalance, 0, len(order))
	for _, category := range order {
		balance, ok := totals[string(category)]
		if !ok {
			continue
		}
		list = append(list, CategoryBalance{Category: string(category), BalanceCNY: balance})
	}
	return list
}

func currencyBalances(rows []Row) []CurrencyBalance {
	totals := make(map[string]int64)
	for _, row := range rows {
		totals[row.Account.Currency] += row.NetWorthCNY
	}
	currencies := make([]string, 0, len(totals))
	for currency := range totals {
		currencies = append(currencies, currency)
	}
	sort.Strings(currencies)
	list := make([]CurrencyBalance, 0, len(currencies))
	for _, currency := range currencies {
		list = append(list, CurrencyBalance{Currency: currency, BalanceCNY: totals[currency]})
	}
	return list
}
