package ledger

import (
	"errors"
	"fmt"

	"accountant/internal/fx"
	"accountant/internal/money"
)

// Row is one account's line on the monthly page, with its derived figures.
//
// Amounts are in the account's own currency except the fields ending in CNY.
// Nullable amounts carry a Has flag instead of a pointer, because the frontend
// bindings only carry int64, string, bool and slices.
type Row struct {
	Account            Account       `json:"account"`
	HasBalance         bool          `json:"hasBalance"` // a balance is saved for this month; a fixed asset without one shows its automatic value
	Balance            int64         `json:"balance"`    // this month's month-end balance; fixed assets: the automatic or set value
	BalanceSource      BalanceSource `json:"balanceSource"`
	HasNetContribution bool          `json:"hasNetContribution"`
	NetContribution    int64         `json:"netContribution"`
	HasEarnings        bool          `json:"hasEarnings"`
	Earnings           int64         `json:"earnings"`
	DisposalPrice      int64         `json:"disposalPrice"` // fixed asset sold this month; 0 = not sold
	HasPrev            bool          `json:"hasPrev"`       // a balance was recorded last month
	PrevBalance        int64         `json:"prevBalance"`
	AutomaticValue     int64         `json:"automaticValue"` // fixed assets: this month's automatic value
	AsOf               string        `json:"asOf"`           // "YYYY-MM-DD" the balance was read; "" when unknown
	Note               string        `json:"note"`

	// Derived, in CNY.
	BalanceCNY            int64  `json:"balanceCny"`
	FlowCNY               int64  `json:"flowCny"`     // the change at this month's rate
	FxEffectCNY           int64  `json:"fxEffectCny"` // the part of the CNY change the flow does not explain
	GainCNY               int64  `json:"gainCny"`     // investment and cash-management accounts
	DepreciationCNY       int64  `json:"depreciationCny"`
	RevaluationCNY        int64  `json:"revaluationCny"`
	ContributionIncomeCNY int64  `json:"contributionIncomeCny"` // restricted accounts: payroll contributions and interest
	NewlyTrackedCNY       int64  `json:"newlyTrackedCny"`
	NetWorthCNY           int64  `json:"netWorthCny"` // this month, liabilities negative
	PrevNetWorthCNY       int64  `json:"prevNetWorthCny"`
	NetContributionCNY    int64  `json:"netContributionCny"` // the month's net contribution at this month's rate
	EarningsCNY           int64  `json:"earningsCny"`        // cash-management earnings at this month's rate
	Rate                  string `json:"rate"`               // CNY per one unit of the account's currency this month
}

// Figures are one month's totals and the net worth bridge, all in CNY with
// liabilities negative.
//
//	NetWorthChangeCNY = Savings + Gain − Depreciation + Revaluation + FxEffect + NewlyTracked
//
// Savings is the residual: the part of the change in net worth that is not a
// gain, a depreciation, a revaluation, an exchange-rate effect or a newly
// tracked account. Income is not recorded, so there is no spending figure or
// savings rate.
type Figures struct {
	NetWorthCNY               int64 `json:"netWorthCny"`
	AssetTotalCNY             int64 `json:"assetTotalCny"`        // every asset, liabilities left out
	AssetTotalExFixedCNY      int64 `json:"assetTotalExFixedCny"` // the same without fixed assets
	TotalLiabilitiesCNY       int64 `json:"totalLiabilitiesCny"`  // positive amount owed
	PrevAssetTotalCNY         int64 `json:"prevAssetTotalCny"`    // last month's asset total
	PrevTotalLiabilities      int64 `json:"prevTotalLiabilitiesCny"`
	AssetTotalChangeCNY       int64 `json:"assetTotalChangeCny"` // this month − last month
	TotalLiabilitiesChangeCNY int64 `json:"totalLiabilitiesChangeCny"`
	FinancialNetWorthCNY      int64 `json:"financialNetWorthCny"` // excludes fixed assets
	PrevNetWorthCNY           int64 `json:"prevNetWorthCny"`
	NetWorthChangeCNY         int64 `json:"netWorthChangeCny"`
	SavingsCNY                int64 `json:"savingsCny"`
	ContributionIncomeCNY     int64 `json:"contributionIncomeCny"` // restricted accounts: payroll contributions and interest
	GainCNY                   int64 `json:"gainCny"`
	DepreciationCNY           int64 `json:"depreciationCny"`
	RevaluationCNY            int64 `json:"revaluationCny"`
	FxEffectCNY               int64 `json:"fxEffectCny"`
	NewlyTrackedCNY           int64 `json:"newlyTrackedCny"`
	Complete                  bool  `json:"complete"` // every account has a balance and every currency a rate
}

// MonthInput is everything the derivation needs for one period. It is plain
// data, so the arithmetic is tested without a database.
type MonthInput struct {
	Period     fx.Period
	PrevPeriod fx.Period // "" for the very first month in the database
	FirstMonth bool      // no earlier record exists
	Rows       []Row
	Rates      map[string]string // currency → CNY per unit, this month
	PrevRates  map[string]string // currency → CNY per unit, last month
}

// ErrMissingRate reports a foreign currency in use without a rate for the period.
var ErrMissingRate = errors.New("缺少汇率")

// rateFor returns the rate of a currency for the given map, 1 for CNY.
func rateFor(rates map[string]string, currency string) (string, error) {
	if currency == "" || currency == "CNY" {
		return "1", nil
	}
	rate, ok := rates[currency]
	if !ok || rate == "" {
		return "", fmt.Errorf("%w：%s", ErrMissingRate, currency)
	}
	return rate, nil
}

// Derive computes every figure of one month from its recorded balances,
// without touching the database.
//
// In an account's first month, an 'existing' account counts as newly tracked,
// while a 'funded' one is treated as if last month's balance were 0, so a new
// investment's first-month gain is still separated out.
func Derive(in MonthInput) (Figures, error) {
	figures := Figures{}
	restrictedIncome, err := contributionIncomeInCNY(in.Rows, in.Rates)
	if err != nil {
		return Figures{}, err
	}
	figures.ContributionIncomeCNY = restrictedIncome

	complete := true
	for i := range in.Rows {
		if err := deriveRow(&in.Rows[i], in); err != nil {
			if !errors.Is(err, ErrMissingRate) {
				return Figures{}, err
			}
			// One missing rate must not blank the rest of the month: the row
			// keeps zero figures and the month is marked incomplete.
			complete = false
		}
		row := in.Rows[i]
		figures.NetWorthCNY += row.NetWorthCNY
		figures.PrevNetWorthCNY += row.PrevNetWorthCNY
		if row.Account.AccountType.IsLiability() {
			figures.TotalLiabilitiesCNY -= row.NetWorthCNY
			figures.PrevTotalLiabilities -= row.PrevNetWorthCNY
		} else {
			// The asset total leaves liabilities out: it answers "how much do I
			// hold", where net worth answers "how much is mine".
			figures.AssetTotalCNY += row.NetWorthCNY
			figures.PrevAssetTotalCNY += row.PrevNetWorthCNY
		}
		if !row.Account.AccountType.IsFixedAsset() {
			figures.FinancialNetWorthCNY += row.NetWorthCNY
			figures.AssetTotalExFixedCNY += row.NetWorthCNY
		}
		figures.GainCNY += row.GainCNY
		figures.DepreciationCNY += row.DepreciationCNY
		figures.RevaluationCNY += row.RevaluationCNY
		figures.FxEffectCNY += row.FxEffectCNY
		figures.NewlyTrackedCNY += row.NewlyTrackedCNY
	}
	figures.NetWorthChangeCNY = figures.NetWorthCNY - figures.PrevNetWorthCNY
	figures.AssetTotalChangeCNY = figures.AssetTotalCNY - figures.PrevAssetTotalCNY
	figures.TotalLiabilitiesChangeCNY = figures.TotalLiabilitiesCNY - figures.PrevTotalLiabilities
	figures.Complete = complete
	figures.SavingsCNY = figures.NetWorthChangeCNY - figures.GainCNY +
		figures.DepreciationCNY - figures.RevaluationCNY -
		figures.FxEffectCNY - figures.NewlyTrackedCNY
	return figures, nil
}

// deriveRow fills one row's derived figures except contribution income, which
// Derive sums for the whole month separately.
func deriveRow(row *Row, in MonthInput) error {
	rate, err := rateFor(in.Rates, row.Account.Currency)
	if err != nil {
		return err
	}
	row.Rate = rate
	sign := int64(1)
	if row.Account.AccountType.IsLiability() {
		sign = -1
	}
	if row.BalanceCNY, err = money.Convert(row.Balance, rate); err != nil {
		return err
	}
	row.BalanceCNY *= sign
	if row.NetContributionCNY, err = money.Convert(row.NetContribution, rate); err != nil {
		return err
	}
	if row.HasEarnings {
		if row.EarningsCNY, err = money.Convert(row.Earnings, rate); err != nil {
			return err
		}
	}
	// Last month's rate is only needed once there is a balance to compare;
	// without one, this month's rate stands in.
	prevRate := rate
	if row.HasPrev {
		prevRate, err = rateFor(in.PrevRates, row.Account.Currency)
		if err != nil {
			return err
		}
		if row.PrevNetWorthCNY, err = money.Convert(row.PrevBalance, prevRate); err != nil {
			return err
		}
		row.PrevNetWorthCNY *= sign
	}
	row.NetWorthCNY = row.BalanceCNY
	accountType := row.Account.AccountType

	// The account's first month.
	if !row.HasPrev {
		if row.Account.OpeningKind == OpeningKindExisting {
			row.NewlyTrackedCNY = row.NetWorthCNY
			return nil
		}
		// 'funded': last month's balance is 0, so the normal rules apply.
		funded := Row{
			Balance:            row.Balance,
			HasPrev:            true,
			PrevBalance:        0,
			AutomaticValue:     0,
			HasNetContribution: row.HasNetContribution,
			NetContribution:    row.NetContribution,
			HasEarnings:        row.HasEarnings,
			Earnings:           row.Earnings,
			DisposalPrice:      row.DisposalPrice,
		}
		if accountType.IsFixedAsset() {
			// A purchase month is a pure transfer: no depreciation, no
			// revaluation.
			funded.AutomaticValue = row.Balance
		}
		row.FlowCNY, row.FxEffectCNY, row.GainCNY, row.DepreciationCNY,
			row.RevaluationCNY = flows(funded, accountType, rate, prevRate)
		return nil
	}

	row.FlowCNY, row.FxEffectCNY, row.GainCNY, row.DepreciationCNY,
		row.RevaluationCNY = flows(*row, accountType, rate, prevRate)
	return nil
}

// flows applies the account type's rules to an account with a balance in both
// months.
func flows(row Row, accountType AccountType, rate, prevRate string) (flow, fxEffect, gain, depreciation, revaluation int64) {
	sign := int64(1)
	if accountType.IsLiability() {
		sign = -1
	}
	change := row.Balance - row.PrevBalance
	flow, _ = money.Convert(change, rate)
	flow *= sign
	current, _ := money.Convert(row.Balance, rate)
	previous, _ := money.Convert(row.PrevBalance, prevRate)
	fxEffect = current*sign - previous*sign - flow

	switch {
	case accountType.IsFixedAsset():
		automatic := row.AutomaticValue
		depreciation, _ = money.Convert(row.PrevBalance-automatic, rate)
		revaluation = flow + depreciation
		if row.DisposalPrice != 0 {
			// Sold: the value drops to 0, the sale price minus the automatic
			// value is revaluation, and the proceeds are a transfer to cash.
			flow, _ = money.Convert(-row.PrevBalance, rate)
			current, _ = money.Convert(0, rate)
			fxEffect = current - previous - flow
			revaluation, _ = money.Convert(row.DisposalPrice-automatic, rate)
		}
	case accountType.IsInvestment() && !accountType.HasContributionIncome():
		contribution, _ := money.Convert(row.NetContribution, rate)
		gain = flow - contribution
	case accountType.TakesEarnings():
		earnings := int64(0)
		if row.HasEarnings {
			earnings = row.Earnings
		}
		gain, _ = money.Convert(earnings, rate)
	}
	return flow, fxEffect, gain, depreciation, revaluation
}

// contributionIncomeInCNY sums a month's contribution income: the growth of
// provident-fund and pension accounts beyond the money the user moved in,
// which is payroll contributions and interest. It feeds no total.
func contributionIncomeInCNY(rows []Row, rates map[string]string) (int64, error) {
	total := int64(0)
	for _, row := range rows {
		if !row.Account.AccountType.HasContributionIncome() || !row.HasPrev {
			continue
		}
		rate, err := rateFor(rates, row.Account.Currency)
		if err != nil {
			return 0, err
		}
		flow, err := money.Convert(row.Balance-row.PrevBalance, rate)
		if err != nil {
			return 0, err
		}
		contribution, err := money.Convert(row.NetContribution, rate)
		if err != nil {
			return 0, err
		}
		if part := flow - contribution; part > 0 {
			total += part
		}
	}
	return total, nil
}
