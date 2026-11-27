package fx

import (
	"context"
	"errors"
	"fmt"

	"accountant/internal/store"
	"accountant/internal/store/sqlcdb"
)

// SourceFrankfurter and SourceManual are the fx_rates.source values.
const (
	SourceFrankfurter = "frankfurter"
	SourceManual      = "manual"
)

// Service is the frontend's entry point for exchange rates. Wails binds its
// exported methods; errors are in Chinese.
type Service struct {
	st       *store.Store
	provider Provider
	notify   func(period Period)
	now      func() string // "YYYY-MM"
}

// NewService wires the service to the store and a provider.
func NewService(st *store.Store, provider Provider, notify func(period Period)) *Service {
	if notify == nil {
		notify = func(Period) {}
	}
	return &Service{st: st, provider: provider, notify: notify, now: func() string { return nowMonth() }}
}

// RateRow is one rate as the frontend shows it.
type RateRow struct {
	Currency      string `json:"currency"`
	Rate          string `json:"rate"`
	Source        string `json:"source"`
	RateDate      string `json:"rateDate"`
	FetchedAt     string `json:"fetchedAt"`
	Provisional   bool   `json:"provisional"`   // fetched during its month, which is still running
	NeedsMonthEnd bool   `json:"needsMonthEnd"` // fetched before its month ended, which it has since
}

// FetchResult reports what a fetch did, so the page can explain itself.
type FetchResult struct {
	Saved   []RateRow    `json:"saved"`
	Failed  []FailedRate `json:"failed"`
	Skipped []string     `json:"skipped"` // manual rates a refetch left alone
}

// FailedRate is a currency whose rate could not be fetched and why.
type FailedRate struct {
	Currency string `json:"currency"`
	Reason   string `json:"reason"`
}

// Rates returns the stored rates of a period.
func (s *Service) Rates(ctx context.Context, period string) ([]RateRow, error) {
	if _, err := RequestDate(period, nowTime()); err != nil {
		return nil, err
	}
	rows, err := s.st.Queries().ListFxRatesForPeriod(ctx, period)
	if err != nil {
		return nil, fmt.Errorf("无法读取汇率：%w", err)
	}
	list := make([]RateRow, len(rows))
	for i, row := range rows {
		position := IsProvisional(period, row.FetchedAt.String, nowTime())
		list[i] = RateRow{
			Currency:      row.Currency,
			Rate:          row.Rate,
			Source:        row.Source,
			RateDate:      row.RateDate.String,
			FetchedAt:     row.FetchedAt.String,
			Provisional:   position && row.Source == SourceFrankfurter,
			NeedsMonthEnd: row.Source == SourceFrankfurter && NeedsMonthEnd(period, row.FetchedAt.String, nowTime()),
		}
	}
	return list, nil
}

// Fetch obtains a period's missing rates from Frankfurter and saves the ones
// that arrive. Saved rates never change here; Refetch replaces them.
//
// A fetch that fails is not an error: the page falls back to the previous
// month's rate or the user types one, because being offline is normal.
func (s *Service) Fetch(ctx context.Context, period string, currencies []string) (FetchResult, error) {
	if _, err := RequestDate(period, nowTime()); err != nil {
		return FetchResult{}, err
	}
	missing, err := s.missing(ctx, period, currencies)
	if err != nil {
		return FetchResult{}, err
	}
	return s.fetch(ctx, period, missing)
}

// Refetch fetches every foreign currency the period uses again. Unless the
// caller asks to overwrite them, rates the user typed are kept and reported in
// Skipped, so a refetch never replaces a figure the user entered by surprise.
func (s *Service) Refetch(ctx context.Context, period string, overwriteManual bool) (FetchResult, error) {
	if _, err := RequestDate(period, nowTime()); err != nil {
		return FetchResult{}, err
	}
	inUse, err := s.st.Queries().ListCurrenciesInUse(ctx, period)
	if err != nil {
		return FetchResult{}, fmt.Errorf("无法读取币种：%w", err)
	}
	stored, err := s.st.Queries().ListFxRatesForPeriod(ctx, period)
	if err != nil {
		return FetchResult{}, fmt.Errorf("无法读取汇率：%w", err)
	}
	manual := make(map[string]bool, len(stored))
	for _, row := range stored {
		if row.Source == SourceManual {
			manual[row.Currency] = true
		}
	}
	result := FetchResult{}
	currencies := make([]string, 0, len(inUse))
	for _, currency := range inUse {
		if currency == "CNY" {
			continue
		}
		if !overwriteManual && manual[currency] {
			result.Skipped = append(result.Skipped, currency)
			continue
		}
		currencies = append(currencies, currency)
	}
	fetched, err := s.fetch(ctx, period, currencies)
	if err != nil {
		return FetchResult{}, err
	}
	result.Saved = fetched.Saved
	result.Failed = fetched.Failed
	return result, nil
}

// fetch asks the provider for the given currencies and saves what arrived.
func (s *Service) fetch(ctx context.Context, period string, currencies []string) (FetchResult, error) {
	result := FetchResult{}
	if len(currencies) == 0 {
		return result, nil
	}
	results := s.provider.Rates(ctx, period, currencies)
	for _, fetched := range results {
		if fetched.Err != nil {
			result.Failed = append(result.Failed, FailedRate{Currency: fetched.Currency, Reason: fetched.Err.Error()})
			continue
		}
		params := sqlcdb.UpsertFxRateParams{
			Period:    period,
			Currency:  fetched.Currency,
			Rate:      fetched.Rate,
			Source:    SourceFrankfurter,
			RateDate:  nullString(fetched.RateDate),
			FetchedAt: nullString(fetched.FetchedAt),
		}
		if err := s.st.Queries().UpsertFxRate(ctx, params); err != nil {
			result.Failed = append(result.Failed, FailedRate{Currency: fetched.Currency, Reason: err.Error()})
			continue
		}
		result.Saved = append(result.Saved, RateRow{
			Currency:      fetched.Currency,
			Rate:          fetched.Rate,
			Source:        SourceFrankfurter,
			RateDate:      fetched.RateDate,
			FetchedAt:     fetched.FetchedAt,
			Provisional:   IsProvisional(period, fetched.FetchedAt, nowTime()),
			NeedsMonthEnd: NeedsMonthEnd(period, fetched.FetchedAt, nowTime()),
		})
	}
	if len(result.Saved) > 0 {
		s.notify(period)
	}
	return result, nil
}

// SetRate saves a rate typed or corrected by the user; its source becomes
// manual.
func (s *Service) SetRate(ctx context.Context, period, currency, rate string) error {
	if _, err := RequestDate(period, nowTime()); err != nil {
		return err
	}
	if err := validateRate(rate); err != nil {
		return err
	}
	if currency == "" || currency == "CNY" {
		return errors.New("本位币不需要汇率")
	}
	params := sqlcdb.UpsertFxRateParams{
		Period:   period,
		Currency: currency,
		Rate:     rate,
		Source:   SourceManual,
	}
	if err := s.st.Queries().UpsertFxRate(ctx, params); err != nil {
		return fmt.Errorf("无法保存汇率：%w", err)
	}
	s.notify(period)
	return nil
}

// ClearRate deletes a stored rate, so the next fetch asks for it again.
func (s *Service) ClearRate(ctx context.Context, period, currency string) error {
	if err := s.st.Queries().DeleteFxRate(ctx, sqlcdb.DeleteFxRateParams{Period: period, Currency: currency}); err != nil {
		return fmt.Errorf("无法删除汇率：%w", err)
	}
	s.notify(period)
	return nil
}

// missing returns the currencies that need fetching.
func (s *Service) missing(ctx context.Context, period string, currencies []string) ([]string, error) {
	if len(currencies) == 0 {
		inUse, err := s.st.Queries().ListCurrenciesInUse(ctx, period)
		if err != nil {
			return nil, fmt.Errorf("无法读取币种：%w", err)
		}
		currencies = inUse
	}
	stored, err := s.st.Queries().ListFxRatesForPeriod(ctx, period)
	if err != nil {
		return nil, fmt.Errorf("无法读取汇率：%w", err)
	}
	have := make(map[string]bool, len(stored))
	for _, row := range stored {
		have[row.Currency] = true
	}
	var need []string
	for _, currency := range currencies {
		if currency != "CNY" && !have[currency] {
			need = append(need, currency)
		}
	}
	return need, nil
}
