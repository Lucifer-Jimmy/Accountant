package report

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"

	"accountant/internal/fx"
	"accountant/internal/ledger"
)

// Metrics is one month's metrics, in CNY unless the name says otherwise.
// Ratios are basis points; a ratio that could not be computed carries -1, so
// the page can explain it.
//
// Income is not recorded, so every metric is measured from balances alone.
// There is no liquidity ratio: with only a card bill and a mortgage paid from
// income, it would decide nothing.
type Metrics struct {
	Period fx.Period `json:"period"`

	// Net worth.
	NetWorthCNY          int64 `json:"netWorthCny"`
	FinancialNetWorthCNY int64 `json:"financialNetWorthCny"`
	NetWorthChangeCNY    int64 `json:"netWorthChangeCny"`    // month on month
	NetWorthChangeYoYCNY int64 `json:"netWorthChangeYoyCny"` // year on year; 0 when a year of history is missing
	HasYoY               bool  `json:"hasYoy"`

	// Savings: the part of the change in net worth that is not a gain, a
	// depreciation, a revaluation, an exchange-rate effect or a new account.
	SavingsCNY int64 `json:"savingsCny"`

	// Balance-sheet ratios.
	TotalAssetsCNY      int64 `json:"totalAssetsCny"`
	TotalLiabilitiesCNY int64 `json:"totalLiabilitiesCny"`
	InvestmentCNY       int64 `json:"investmentCny"`

	DebtToAssetBp     int64 `json:"debtToAssetBp"`     // total liabilities / total assets; reference ≤ 5000
	InvestmentRatioBp int64 `json:"investmentRatioBp"` // investment assets / net worth; reference ≥ 5000

	// Returns.
	ReturnChainBp   int64 `json:"returnChainBp"`
	ReturnAnnualBp  int64 `json:"returnAnnualBp"`
	HasAnnualReturn bool  `json:"hasAnnualReturn"`
	ReturnMonths    int   `json:"returnMonths"`
}

// MetricResult carries one metric with the reason it is missing, if it is.
type MetricResult struct {
	Value int64  `json:"value"`
	Note  string `json:"note"`
}

// Service is the frontend's entry point for the report pages.
type Service struct {
	ledger *ledger.Service
}

// NewService wires the report to the ledger, which owns the monthly series and
// the derivation every metric builds on.
func NewService(monthly *ledger.Service) *Service {
	return &Service{ledger: monthly}
}

// Metrics returns the metrics of one period.
func (s *Service) Metrics(ctx context.Context, period string) (Metrics, error) {
	series, err := s.ledger.Series(ctx)
	if err != nil {
		return Metrics{}, err
	}
	target, err := findSeries(series, period)
	if err != nil {
		return Metrics{}, err
	}
	return ComputeMetrics(series, target)
}

// ComputeMetrics is the pure part of Metrics: it takes the whole series and
// the index of the month to report, so the arithmetic is tested without a
// database.
func ComputeMetrics(series []ledger.MonthSeries, index int) (Metrics, error) {
	if index < 0 || index >= len(series) {
		return Metrics{}, fmt.Errorf("%w：没有这个月份", ErrNotEnoughData)
	}
	month := series[index]
	metrics := Metrics{
		Period:               month.Period,
		NetWorthCNY:          month.Figures.NetWorthCNY,
		FinancialNetWorthCNY: month.Figures.FinancialNetWorthCNY,
		NetWorthChangeCNY:    month.Figures.NetWorthChangeCNY,
		SavingsCNY:           month.Figures.SavingsCNY,
	}

	for _, row := range month.Rows {
		accountType := row.Account.AccountType
		// Liabilities enter with a negative sign in the row's net worth, so
		// their magnitude is what a ratio needs.
		if accountType.IsLiability() {
			metrics.TotalLiabilitiesCNY -= row.NetWorthCNY
			continue
		}
		metrics.TotalAssetsCNY += row.NetWorthCNY
		if accountType.IsInvestment() {
			metrics.InvestmentCNY += row.NetWorthCNY
		}
	}

	if value, err := ratioBp(metrics.TotalLiabilitiesCNY, metrics.TotalAssetsCNY); err == nil {
		metrics.DebtToAssetBp = value
	} else {
		metrics.DebtToAssetBp = -1
	}
	if value, err := ratioBp(metrics.InvestmentCNY, metrics.NetWorthCNY); err == nil {
		metrics.InvestmentRatioBp = value
	} else {
		metrics.InvestmentRatioBp = -1
	}

	// Year on year needs the month twelve places earlier.
	if index >= 12 {
		metrics.NetWorthChangeYoYCNY = metrics.NetWorthCNY - series[index-12].Figures.NetWorthCNY
		metrics.HasYoY = true
	}

	// Investment return: the chain of the last twelve months' monthly returns
	// of the investment and cash-management accounts.
	monthlyReturns := trailingReturns(series, index, 12)
	if chain, err := ChainMonthly(monthlyReturns); err == nil && len(monthlyReturns) > 0 {
		metrics.ReturnChainBp = chain
		metrics.ReturnMonths = len(monthlyReturns)
		if annual, err := Annualize(chain, len(monthlyReturns)); err == nil {
			metrics.ReturnAnnualBp = annual
			metrics.HasAnnualReturn = true
		}
	}
	return metrics, nil
}

// trailingReturns collects the monthly returns of up to count months before
// and including index, skipping the months a return cannot be computed.
func trailingReturns(series []ledger.MonthSeries, index, count int) []int64 {
	start := index - count + 1
	if start < 0 {
		start = 0
	}
	returns := make([]int64, 0, index-start+1)
	for i := start; i <= index; i++ {
		portfolio, err := portfolioReturn(series[i].Rows)
		if err != nil {
			continue
		}
		returns = append(returns, portfolio)
	}
	return returns
}

// portfolioReturn aggregates one month's account returns, weighting each by its
// opening value: a money-weighted portfolio return.
func portfolioReturn(rows []ledger.Row) (int64, error) {
	weighted := decimal.NewFromInt(0)
	weights := int64(0)
	for _, row := range rows {
		accountType := row.Account.AccountType
		if !accountType.IsInvestment() && !accountType.TakesEarnings() {
			continue
		}
		weight := row.PrevNetWorthCNY
		if accountType.TakesEarnings() {
			weight = (row.PrevNetWorthCNY + row.BalanceCNY) / 2
		}
		if weight <= 0 {
			continue
		}
		monthly, err := MonthlyReturn(row)
		if err != nil {
			continue
		}
		contribution := row.NetContributionCNY
		if accountType.TakesEarnings() {
			contribution = 0
		}
		// Weight by the average capital at work, so a large deposit does not
		// drown a small account's return.
		weighted = weighted.Add(
			decimal.NewFromInt(monthly).Mul(decimal.NewFromInt(weight + contribution/2)),
		)
		weights += weight + contribution/2
	}
	if weights <= 0 {
		return 0, ErrNotEnoughData
	}
	return weighted.Div(decimal.NewFromInt(weights)).Round(0).IntPart(), nil
}

// findSeries returns the index of a period in the series.
func findSeries(series []ledger.MonthSeries, period string) (int, error) {
	for i, month := range series {
		if month.Period == period {
			return i, nil
		}
	}
	return 0, fmt.Errorf("%w：%s 还没有记录", ErrNotEnoughData, period)
}
