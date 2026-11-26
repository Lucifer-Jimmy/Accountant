package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"accountant/internal/fx"
	"accountant/internal/money"
	"accountant/internal/store/sqlcdb"
)

// MonthView is everything the monthly page shows for one period.
type MonthView struct {
	Period         fx.Period  `json:"period"`
	Rows           []Row      `json:"rows"`
	Rates          []RateView `json:"rates"`
	MissingRates   []string   `json:"missingRates"`   // foreign currencies in use with no rate in this month or the one before
	UnfetchedRates []string   `json:"unfetchedRates"` // foreign currencies in use with no stored rate for this month; the page fetches them
	MissingCount   int        `json:"missingCount"`   // accounts open in the period without a balance
	Complete       bool       `json:"complete"`       // every account has a balance and every currency a rate
	FirstMonth     bool       `json:"firstMonth"`     // no earlier month is recorded
	Figures        Figures    `json:"figures"`
}

// RateView is one exchange rate as the page shows it.
type RateView struct {
	Currency      string `json:"currency"`
	Rate          string `json:"rate"`
	Source        string `json:"source"`
	RateDate      string `json:"rateDate"`
	Provisional   bool   `json:"provisional"`   // fetched during the month, which is still running
	Carried       bool   `json:"carried"`       // last month's rate stands in until this month's arrives
	NeedsMonthEnd bool   `json:"needsMonthEnd"` // fetched before the month ended, and the month has ended since
}

// RateSourcePrevious marks a rate carried over from the month before, shown
// when this month has none yet.
const RateSourcePrevious = "previous"

// Month errors, shown to the user in Chinese. ErrMonthSkipped is wrapped in a
// message that names the month to enter first.
var (
	ErrPeriodInFuture = errors.New("不能录入未来的月份")
	ErrMonthSkipped   = errors.New("不能跳过月份")
)

// Month returns the monthly page for a period.
func (s *Service) Month(ctx context.Context, period string) (MonthView, error) {
	p, err := periodOf(period)
	if err != nil {
		return MonthView{}, err
	}
	if err := s.checkContinuous(ctx, p); err != nil {
		return MonthView{}, err
	}
	return s.buildMonth(ctx, p)
}

// PeriodToRecord returns the month the monthly page opens on: the month after
// the last recorded one, but never later than the current month. With nothing
// recorded yet it is the current month.
func (s *Service) PeriodToRecord(ctx context.Context) (fx.Period, error) {
	current := s.now()
	_, last, err := s.recordedRange(ctx)
	if err != nil || last == "" {
		return current, err
	}
	next, err := fx.NextPeriod(last)
	if err != nil {
		return "", err
	}
	if next > current {
		return current, nil
	}
	return next, nil
}

// checkContinuous keeps recorded months free of gaps: once months are
// recorded, a month opens or saves only if it lies between the month before
// the first recorded one and the month after the last.
//
// "YYYY-MM" periods order correctly as plain strings.
func (s *Service) checkContinuous(ctx context.Context, p fx.Period) error {
	first, last, err := s.recordedRange(ctx)
	if err != nil || first == "" {
		return err
	}
	before, err := fx.PrevPeriod(first)
	if err != nil {
		return err
	}
	after, err := fx.NextPeriod(last)
	if err != nil {
		return err
	}
	switch {
	case p < before:
		return fmt.Errorf("%w：最早的记录是%s，请先录入%s", ErrMonthSkipped, periodLabel(first), periodLabel(before))
	case p > after:
		return fmt.Errorf("%w：最新的记录是%s，请先录入%s", ErrMonthSkipped, periodLabel(last), periodLabel(after))
	}
	return nil
}

// recordedRange returns the first and the last month with any balance, or ""
// for both when nothing is recorded yet.
func (s *Service) recordedRange(ctx context.Context) (first, last fx.Period, err error) {
	row, err := s.st.Queries().GetRecordedPeriodRange(ctx)
	if err != nil {
		return "", "", fmt.Errorf("无法读取月度数据：%w", err)
	}
	return row.FirstPeriod, row.LastPeriod, nil
}

// periodLabel writes a period the way the UI does: "2026-05" → "2026年5月".
func periodLabel(p fx.Period) string {
	var year, month int
	if _, err := fmt.Sscanf(p, "%d-%d", &year, &month); err != nil {
		return p
	}
	return fmt.Sprintf("%d年%d月", year, month)
}

// buildMonth assembles the page from the database.
func (s *Service) buildMonth(ctx context.Context, period fx.Period) (MonthView, error) {
	view := MonthView{Period: period}
	accounts, err := s.st.Queries().ListAccountsOpenInPeriod(ctx, period)
	if err != nil {
		return MonthView{}, fmt.Errorf("无法读取账户：%w", err)
	}
	current, err := s.balancesOf(ctx, period)
	if err != nil {
		return MonthView{}, err
	}
	prevPeriod, err := fx.PrevPeriod(period)
	if err != nil {
		return MonthView{}, err
	}
	previous, err := s.balancesOf(ctx, prevPeriod)
	if err != nil {
		return MonthView{}, err
	}
	// The very first recorded month only sets the starting point.
	view.FirstMonth = len(previous) == 0

	rates, err := s.rateViews(ctx, period)
	if err != nil {
		return MonthView{}, err
	}
	view.Rates = rates.Rows
	view.MissingRates = rates.Missing
	view.UnfetchedRates = rates.Unfetched

	view.Rows = make([]Row, 0, len(accounts))
	for _, account := range accounts {
		row := Row{Account: accountFromRow(account)}
		snapshot, hasBalance := current[account.ID]
		row.HasBalance = hasBalance
		if hasBalance {
			row.Balance, row.BalanceSource, row.NetContribution, row.HasNetContribution,
				row.Earnings, row.HasEarnings, row.DisposalPrice, row.Note = balanceOf(snapshot)
			row.AsOf = asOfOf(snapshot)
		}
		if prevBalance, hasPrev := previous[account.ID]; hasPrev {
			row.HasPrev = true
			row.PrevBalance = prevBalance.Balance
		}
		if rule, hasRule := row.Account.DepreciationOf(); hasRule {
			automatic, err := automaticValue(rule, row, hasBalance, period)
			if err != nil {
				return MonthView{}, err
			}
			row.AutomaticValue = automatic
			if !hasBalance {
				// Fixed assets already show this month's depreciated value,
				// so they are never missing.
				row.Balance = automatic
				row.BalanceSource = BalanceSourceDepreciation
			}
		} else if row.Account.AccountType.IsFixedAsset() {
			// Jewellery and collectibles do not depreciate: last month's value
			// carries forward until the user re-values it.
			if row.HasPrev {
				row.AutomaticValue = row.PrevBalance
				if !hasBalance {
					row.Balance = row.PrevBalance
					row.BalanceSource = BalanceSourceManual
				}
			} else if !hasBalance {
				view.MissingCount++
			}
		} else if !hasBalance {
			view.MissingCount++
		}
		view.Rows = append(view.Rows, row)
	}

	// A month is complete when every account has a balance and every foreign
	// currency has a rate.
	view.Complete = view.MissingCount == 0 && len(view.MissingRates) == 0
	ratesMap := rateMap(rates.All)
	prevRatesMap, err := s.ratesOf(ctx, prevPeriod)
	if err != nil {
		return MonthView{}, err
	}
	figures, err := Derive(MonthInput{
		Period:     period,
		PrevPeriod: prevPeriod,
		FirstMonth: view.FirstMonth,
		Rows:       view.Rows,
		Rates:      ratesMap,
		PrevRates:  prevRatesMap,
	})
	if err != nil && !errors.Is(err, ErrMissingRate) {
		return MonthView{}, err
	}
	figures.Complete = view.Complete
	view.Figures = figures
	return view, nil
}

// automaticValue returns this month's automatic value for a fixed asset.
//
// In a month set by hand (a revaluation or a disposal), the value continues
// from last month's balance, not from the new base: its difference from the
// value set is the revaluation, which computing from the new base would hide.
func automaticValue(rule Depreciation, row Row, hasBalance bool, period fx.Period) (int64, error) {
	if hasBalance &&
		(row.BalanceSource == BalanceSourceRevaluation || row.BalanceSource == BalanceSourceDisposal) &&
		row.HasPrev {
		continued := rule
		continued.BaseValue = row.PrevBalance
		continued.BasePeriod, _ = fx.PrevPeriod(period)
		return continued.ValueAt(period)
	}
	return rule.ValueAt(period)
}

// balanceIn returns one account's balance for a period, or sql.ErrNoRows when
// that account has no record in it.
func (s *Service) balanceIn(ctx context.Context, period fx.Period, accountID int64) (sqlcdb.MonthlyBalance, error) {
	list, err := s.st.Queries().ListBalancesForPeriod(ctx, period)
	if err != nil {
		return sqlcdb.MonthlyBalance{}, fmt.Errorf("无法读取余额：%w", err)
	}
	for _, balance := range list {
		if balance.AccountID == accountID {
			return balance, nil
		}
	}
	return sqlcdb.MonthlyBalance{}, sql.ErrNoRows
}

// balancesOf returns a period's balances by account id.
func (s *Service) balancesOf(ctx context.Context, period fx.Period) (map[int64]sqlcdb.MonthlyBalance, error) {
	list, err := s.st.Queries().ListBalancesForPeriod(ctx, period)
	if err != nil {
		return nil, fmt.Errorf("无法读取余额：%w", err)
	}
	byAccount := make(map[int64]sqlcdb.MonthlyBalance, len(list))
	for _, snapshot := range list {
		byAccount[snapshot.AccountID] = snapshot
	}
	return byAccount, nil
}

// ratesOf returns a period's rates as currency → rate.
func (s *Service) ratesOf(ctx context.Context, period fx.Period) (map[string]string, error) {
	list, err := s.st.Queries().ListFxRatesForPeriod(ctx, period)
	if err != nil {
		return nil, fmt.Errorf("无法读取汇率：%w", err)
	}
	return rateMap(list), nil
}

type rateData struct {
	Rows      []RateView
	All       []sqlcdb.FxRate
	Missing   []string
	Unfetched []string
}

// rateViews collects the rate of every foreign currency in use in the period.
//
// Every currency without a stored rate is listed in Unfetched for the page to
// fetch. Until then it borrows last month's rate, with source "previous", so
// the month still reads offline; the borrowed rate joins data.All so the
// derivation converts with it. A currency with no rate in either month is
// missing, and the page asks the user to type one.
func (s *Service) rateViews(ctx context.Context, period fx.Period) (rateData, error) {
	currencies, err := s.st.Queries().ListCurrenciesInUse(ctx, period)
	if err != nil {
		return rateData{}, fmt.Errorf("无法读取币种：%w", err)
	}
	stored, err := s.st.Queries().ListFxRatesForPeriod(ctx, period)
	if err != nil {
		return rateData{}, fmt.Errorf("无法读取汇率：%w", err)
	}
	byCurrency := make(map[string]sqlcdb.FxRate, len(stored))
	for _, rate := range stored {
		byCurrency[rate.Currency] = rate
	}
	var previous map[string]string
	prevPeriod, err := fx.PrevPeriod(period)
	if err == nil {
		previous, err = s.ratesOf(ctx, prevPeriod)
		if err != nil {
			return rateData{}, err
		}
	}
	data := rateData{All: stored}
	for _, currency := range currencies {
		rate, ok := byCurrency[currency]
		if ok {
			data.Rows = append(data.Rows, RateView{
				Currency:      rate.Currency,
				Rate:          rate.Rate,
				Source:        rate.Source,
				RateDate:      rate.RateDate.String,
				Provisional:   fx.IsProvisional(period, rate.FetchedAt.String, timeNow()),
				NeedsMonthEnd: rate.Source == fx.SourceFrankfurter && fx.NeedsMonthEnd(period, rate.FetchedAt.String, timeNow()),
			})
			continue
		}
		data.Unfetched = append(data.Unfetched, currency)
		if carried, ok := previous[currency]; ok && carried != "" {
			data.Rows = append(data.Rows, RateView{
				Currency: currency,
				Rate:     carried,
				Source:   RateSourcePrevious,
				Carried:  true,
			})
			data.All = append(data.All, sqlcdb.FxRate{Period: period, Currency: currency, Rate: carried, Source: RateSourcePrevious})
			continue
		}
		data.Missing = append(data.Missing, currency)
	}
	return data, nil
}

// SaveMonth writes one month's balances in a single transaction.
//
// A fixed asset's value is written as computed ('depreciation') or as set by
// hand ('revaluation'), which also becomes its new base. A disposal writes 0
// with 'disposal' and closes the account in that month.
func (s *Service) SaveMonth(ctx context.Context, in MonthInputView) (MonthView, error) {
	period, err := periodOf(in.Period)
	if err != nil {
		return MonthView{}, err
	}
	if err := s.checkContinuous(ctx, period); err != nil {
		return MonthView{}, err
	}
	// Outside the transaction: the pool's one connection would be busy inside it.
	s.backUpBeforeChange(ctx)
	err = s.st.WithTx(ctx, func(q *sqlcdb.Queries) error {
		return s.saveMonthTx(ctx, q, period, in)
	})
	if err != nil {
		return MonthView{}, err
	}
	s.notify(period)
	return s.Month(ctx, period)
}

// MonthInputView is the form the monthly page submits. Amounts are strings; an
// empty balance leaves the account missing.
type MonthInputView struct {
	Period fx.Period  `json:"period"`
	Rows   []RowInput `json:"rows"`
}

// RowInput is one account's entry for the month.
type RowInput struct {
	AccountID       int64  `json:"accountId"`
	Balance         string `json:"balance"`
	NetContribution string `json:"netContribution"`
	Earnings        string `json:"earnings"`
	DisposalPrice   string `json:"disposalPrice"` // fixed assets only; empty = not sold
	AsOf            string `json:"asOf"`          // "YYYY-MM-DD"; empty keeps the stored date
	Note            string `json:"note"`
}

// saveMonthTx writes the form inside a transaction.
//
// Every fixed asset open in the month is written, even one the form did not
// send: its value is computed, not typed, and a month without it would make
// the next month count the asset as newly tracked.
func (s *Service) saveMonthTx(ctx context.Context, q *sqlcdb.Queries, period fx.Period, in MonthInputView) error {
	accounts, err := q.ListAccountsOpenInPeriod(ctx, period)
	if err != nil {
		return fmt.Errorf("无法读取账户：%w", err)
	}
	byID := make(map[int64]sqlcdb.Account, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}
	if err := s.validateRatesForSale(ctx, q, period, in.Rows, byID); err != nil {
		return err
	}
	submitted := make(map[int64]bool, len(in.Rows))
	for _, row := range in.Rows {
		account, ok := byID[row.AccountID]
		if !ok {
			return errors.New("有账户不在这个月的范围内，请刷新页面后重试")
		}
		submitted[row.AccountID] = true
		if err := s.saveRow(ctx, q, period, account, row); err != nil {
			return err
		}
	}
	// Fixed assets always have a value, so they are written even when the form
	// did not send them.
	for _, account := range accounts {
		if submitted[account.ID] || !AccountType(account.AccountType).IsFixedAsset() {
			continue
		}
		if err := s.saveFixedAsset(ctx, q, period, account, RowInput{}); err != nil {
			return err
		}
	}
	return nil
}

// saveRow writes one account's snapshot, applying the fixed-asset rules.
func (s *Service) saveRow(ctx context.Context, q *sqlcdb.Queries, period fx.Period, account sqlcdb.Account, in RowInput) error {
	accountType := AccountType(account.AccountType)
	params := sqlcdb.UpsertBalanceParams{Period: period, AccountID: account.ID, BalanceSource: string(BalanceSourceManual)}
	params.Note = nullString(in.Note)
	params.AsOf = nullString(in.AsOf)

	if accountType.IsFixedAsset() {
		return s.saveFixedAsset(ctx, q, period, account, in)
	}
	if strings.TrimSpace(in.Balance) == "" {
		// Not filled in yet: the month stays incomplete.
		return nil
	}
	balance, err := money.Parse(in.Balance)
	if err != nil {
		return fmt.Errorf("%s 的月末余额：%w", account.Name, err)
	}
	if balance < 0 && !accountType.IsLiability() && !accountType.IsInvestment() && !accountType.HasContributionIncome() {
		return fmt.Errorf("%s 的余额不能为负数", account.Name)
	}
	params.Balance = balance
	if accountType.TakesNetContribution() || accountType.HasContributionIncome() {
		contribution := int64(0)
		if strings.TrimSpace(in.NetContribution) != "" {
			contribution, err = money.Parse(in.NetContribution)
			if err != nil {
				return fmt.Errorf("%s 的本月净投入：%w", account.Name, err)
			}
		}
		params.NetContribution = nullInt(contribution)
	}
	if accountType.TakesEarnings() && strings.TrimSpace(in.Earnings) != "" {
		earnings, err := money.Parse(in.Earnings)
		if err != nil {
			return fmt.Errorf("%s 的本月收益：%w", account.Name, err)
		}
		params.Earnings = nullInt(earnings)
	}
	if err := q.UpsertBalance(ctx, params); err != nil {
		return fmt.Errorf("无法保存 %s 的余额：%w", account.Name, err)
	}
	return nil
}

// saveFixedAsset writes a fixed asset's value: automatic, set by hand, or a
// disposal. Jewellery and collectibles, which do not depreciate, go to
// saveValuation instead.
func (s *Service) saveFixedAsset(ctx context.Context, q *sqlcdb.Queries, period fx.Period, account sqlcdb.Account, in RowInput) error {
	if !AccountType(account.AccountType).IsDepreciable() {
		return s.saveValuation(ctx, q, period, account, in)
	}
	rule, ok := accountFromRow(account).DepreciationOf()
	if !ok {
		return fmt.Errorf("%s 缺少折旧参数，请先在账户页面补全", account.Name)
	}
	automatic, err := rule.ValueAt(period)
	if err != nil {
		return err
	}
	params := sqlcdb.UpsertBalanceParams{
		Period:        period,
		AccountID:     account.ID,
		BalanceSource: string(BalanceSourceDepreciation),
		Note:          nullString(in.Note),
		AsOf:          nullString(in.AsOf),
		Balance:       automatic,
	}
	if strings.TrimSpace(in.DisposalPrice) != "" {
		salePrice, err := money.Parse(in.DisposalPrice)
		if err != nil {
			return fmt.Errorf("%s 的出售价格：%w", account.Name, err)
		}
		if salePrice < 0 {
			return fmt.Errorf("%s 的出售价格不能为负数", account.Name)
		}
		params.Balance = 0
		params.BalanceSource = string(BalanceSourceDisposal)
		params.DisposalPrice = nullInt(salePrice)
		if err := q.UpsertBalance(ctx, params); err != nil {
			return fmt.Errorf("无法保存 %s 的处置：%w", account.Name, err)
		}
		if err := q.CloseAccount(ctx, sqlcClose(period, account.ID)); err != nil {
			return fmt.Errorf("无法停用 %s：%w", account.Name, err)
		}
		return nil
	}
	if strings.TrimSpace(in.Balance) != "" {
		value, err := money.Parse(in.Balance)
		if err != nil {
			return fmt.Errorf("%s 的当前价值：%w", account.Name, err)
		}
		if value < 0 {
			return fmt.Errorf("%s 的当前价值不能为负数", account.Name)
		}
		// The page prefills the automatic value; a different one is a
		// revaluation, which becomes the new base.
		if value != automatic {
			params.Balance = value
			params.BalanceSource = string(BalanceSourceRevaluation)
			if err := q.UpsertBalance(ctx, params); err != nil {
				return fmt.Errorf("无法保存 %s 的价值：%w", account.Name, err)
			}
			if err := q.SetAccountBase(ctx, sqlcdb.SetAccountBaseParams{
				BaseValue:  nullInt(value),
				BasePeriod: nullString(period),
				ID:         account.ID,
			}); err != nil {
				return fmt.Errorf("无法保存 %s 的重估：%w", account.Name, err)
			}
			return s.recomputeLaterValues(ctx, q, account, period)
		}
	}
	if err := q.UpsertBalance(ctx, params); err != nil {
		return fmt.Errorf("无法保存 %s 的价值：%w", account.Name, err)
	}
	return nil
}

// saveValuation writes the value of a jewellery or collectible account, which
// does not depreciate: the user's figure is the record, a blank keeps the value
// this month already holds, and with none last month's value carries forward.
func (s *Service) saveValuation(ctx context.Context, q *sqlcdb.Queries, period fx.Period, account sqlcdb.Account, in RowInput) error {
	params := sqlcdb.UpsertBalanceParams{
		Period:        period,
		AccountID:     account.ID,
		BalanceSource: string(BalanceSourceManual),
		Note:          nullString(in.Note),
		AsOf:          nullString(in.AsOf),
	}
	if strings.TrimSpace(in.DisposalPrice) != "" {
		salePrice, err := money.Parse(in.DisposalPrice)
		if err != nil {
			return fmt.Errorf("%s 的出售价格：%w", account.Name, err)
		}
		if salePrice < 0 {
			return fmt.Errorf("%s 的出售价格不能为负数", account.Name)
		}
		params.Balance = 0
		params.BalanceSource = string(BalanceSourceDisposal)
		params.DisposalPrice = nullInt(salePrice)
		if err := q.UpsertBalance(ctx, params); err != nil {
			return fmt.Errorf("无法保存 %s 的处置：%w", account.Name, err)
		}
		if err := q.CloseAccount(ctx, sqlcClose(period, account.ID)); err != nil {
			return fmt.Errorf("无法停用 %s：%w", account.Name, err)
		}
		return nil
	}
	if strings.TrimSpace(in.Balance) != "" {
		value, err := money.Parse(in.Balance)
		if err != nil {
			return fmt.Errorf("%s 的当前价值：%w", account.Name, err)
		}
		if value < 0 {
			return fmt.Errorf("%s 的当前价值不能为负数", account.Name)
		}
		params.Balance = value
		params.BalanceSource = string(BalanceSourceRevaluation)
		if err := q.UpsertBalance(ctx, params); err != nil {
			return fmt.Errorf("无法保存 %s 的价值：%w", account.Name, err)
		}
		return nil
	}
	// Nothing typed: keep what this month already holds, else carry last
	// month's value forward. The queries go through q, because the pool's one
	// connection is inside the transaction.
	current, err := q.ListBalancesForPeriod(ctx, period)
	if err != nil {
		return fmt.Errorf("无法读取余额：%w", err)
	}
	for _, snapshot := range current {
		if snapshot.AccountID == account.ID {
			return nil
		}
	}
	prevPeriod, err := fx.PrevPeriod(period)
	if err != nil {
		return nil
	}
	previous, err := q.ListBalancesForPeriod(ctx, prevPeriod)
	if err != nil {
		return fmt.Errorf("无法读取余额：%w", err)
	}
	for _, snapshot := range previous {
		if snapshot.AccountID != account.ID {
			continue
		}
		params.Balance = snapshot.Balance
		if err := q.UpsertBalance(ctx, params); err != nil {
			return fmt.Errorf("无法保存 %s 的价值：%w", account.Name, err)
		}
		return nil
	}
	return nil
}

// recomputeLaterValues rewrites the automatic values of the months after a
// revaluation, until the next value set by hand.
func (s *Service) recomputeLaterValues(ctx context.Context, q *sqlcdb.Queries, account sqlcdb.Account, from fx.Period) error {
	rule, ok := accountFromRow(account).DepreciationOf()
	if !ok {
		return nil
	}
	rows, err := q.ListBalancesForAccountFromPeriod(ctx,
		sqlcdb.ListBalancesForAccountFromPeriodParams{AccountID: account.ID, Period: from})
	if err != nil {
		return fmt.Errorf("无法读取 %s 的历史余额：%w", account.Name, err)
	}
	for _, snapshot := range rows {
		cmp, err := fx.ComparePeriods(snapshot.Period, from)
		if err != nil || cmp <= 0 {
			continue
		}
		if BalanceSource(snapshot.BalanceSource) != BalanceSourceDepreciation {
			break // a later manual value stops the recomputation
		}
		value, err := rule.ValueAt(snapshot.Period)
		if err != nil {
			return err
		}
		if err := q.UpsertBalance(ctx, sqlcdb.UpsertBalanceParams{
			Period:        snapshot.Period,
			AccountID:     account.ID,
			Balance:       value,
			BalanceSource: string(BalanceSourceDepreciation),
			Note:          snapshot.Note,
		}); err != nil {
			return fmt.Errorf("无法更新 %s 的自动折旧：%w", account.Name, err)
		}
	}
	return nil
}

// validateRatesForSale checks that every foreign-currency disposal has this
// month's rate, which the sale's figures need.
func (s *Service) validateRatesForSale(ctx context.Context, q *sqlcdb.Queries, period fx.Period, rows []RowInput, accounts map[int64]sqlcdb.Account) error {
	for _, row := range rows {
		if strings.TrimSpace(row.DisposalPrice) == "" {
			continue
		}
		account, ok := accounts[row.AccountID]
		if !ok {
			continue
		}
		if account.Currency == "CNY" {
			continue
		}
		if _, err := q.GetFxRate(ctx, sqlcdb.GetFxRateParams{Period: period, Currency: account.Currency}); err != nil {
			return fmt.Errorf("%s 的处置需要 %s 在本月的汇率", account.Name, account.Currency)
		}
	}
	return nil
}

// sqlcClose builds the close-account parameters.
func sqlcClose(period fx.Period, id int64) sqlcdb.CloseAccountParams {
	return sqlcdb.CloseAccountParams{EndPeriod: nullString(period), ID: id}
}
