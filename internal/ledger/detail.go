package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"accountant/internal/fx"
	"accountant/internal/money"
	"accountant/internal/store/sqlcdb"
)

// AccountDetail is an account's settings and whole history, one entry per
// recorded month.
type AccountDetail struct {
	Account Account        `json:"account"`
	Months  []AccountMonth `json:"months"`
	// Totals over the recorded months, in CNY.
	CurrentCNY           int64 `json:"currentCny"` // the newest month's balance
	ChangeCNY            int64 `json:"changeCny"`  // newest minus oldest, when both exist
	TotalContributionCNY int64 `json:"totalContributionCny"`
	TotalGainCNY         int64 `json:"totalGainCny"`
	HasChange            bool  `json:"hasChange"`
	// Trend is one point per month, for the balance chart.
	Trend []AccountPoint `json:"trend"`
}

// AccountMonth is one month of an account's history.
type AccountMonth struct {
	Period             fx.Period     `json:"period"`
	Balance            int64         `json:"balance"`
	BalanceCNY         int64         `json:"balanceCny"`
	BalanceSource      BalanceSource `json:"balanceSource"`
	PrevBalance        int64         `json:"prevBalance"`
	Change             int64         `json:"change"` // in the account's currency
	HasPrev            bool          `json:"hasPrev"`
	HasNetContribution bool          `json:"hasNetContribution"`
	NetContribution    int64         `json:"netContribution"`
	HasEarnings        bool          `json:"hasEarnings"`
	Earnings           int64         `json:"earnings"`
	GainCNY            int64         `json:"gainCny"` // investment and cash-management accounts only
	DisposalPrice      int64         `json:"disposalPrice"`
	AsOf               string        `json:"asOf"` // "YYYY-MM-DD" the balance was read; "" when unknown
	Note               string        `json:"note"`
}

// AccountPoint is one point on the account's balance chart.
type AccountPoint struct {
	Period     fx.Period `json:"period"`
	BalanceCNY int64     `json:"balanceCny"`
	HasRate    bool      `json:"hasRate"`
}

// AccountDetail returns one account with its monthly history.
func (s *Service) AccountDetail(ctx context.Context, id int64) (AccountDetail, error) {
	account, err := s.st.Queries().GetAccount(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AccountDetail{}, errors.New("找不到这个账户")
		}
		return AccountDetail{}, fmt.Errorf("无法读取账户：%w", err)
	}
	detail := AccountDetail{Account: accountFromRow(account), Months: []AccountMonth{}, Trend: []AccountPoint{}}

	balances, err := s.st.Queries().ListBalancesForAccountFromPeriod(ctx,
		sqlcdb.ListBalancesForAccountFromPeriodParams{AccountID: id, Period: ""})
	if err != nil {
		return AccountDetail{}, fmt.Errorf("无法读取余额：%w", err)
	}
	if len(balances) == 0 {
		return detail, nil
	}

	rates, err := s.st.Queries().ListFxRatesFromPeriod(ctx, "")
	if err != nil {
		return AccountDetail{}, fmt.Errorf("无法读取汇率：%w", err)
	}
	ratesByPeriod := groupRates(rates)
	accountType := detail.Account.AccountType
	rule, hasRule := detail.Account.DepreciationOf()

	var previous *sqlcdb.MonthlyBalance
	for _, balance := range balances {
		month := AccountMonth{
			Period:             balance.Period,
			Balance:            balance.Balance,
			BalanceSource:      BalanceSource(balance.BalanceSource),
			AsOf:               balance.AsOf.String,
			Note:               balance.Note.String,
			DisposalPrice:      balance.DisposalPrice.Int64,
			HasNetContribution: balance.NetContribution.Valid,
			NetContribution:    balance.NetContribution.Int64,
			HasEarnings:        balance.Earnings.Valid,
			Earnings:           balance.Earnings.Int64,
		}
		point := AccountPoint{Period: balance.Period}
		rate, rateErr := rateFor(ratesByPeriod[balance.Period], detail.Account.Currency)
		if rateErr == nil {
			point.HasRate = true
			if month.BalanceCNY, err = money.Convert(balance.Balance, rate); err != nil {
				return AccountDetail{}, err
			}
			point.BalanceCNY = month.BalanceCNY
		}
		detail.Trend = append(detail.Trend, point)

		if previous != nil {
			month.HasPrev = true
			month.PrevBalance = previous.Balance
			month.Change = balance.Balance - previous.Balance
			if rateErr == nil {
				// The gain is the change at this month's rate minus the net
				// contribution.
				automatic := balance.Balance
				if hasRule {
					if value, err := automaticValue(rule, Row{
						Account:       detail.Account,
						Balance:       balance.Balance,
						BalanceSource: month.BalanceSource,
						HasPrev:       true,
						PrevBalance:   previous.Balance,
					}, true, balance.Period); err == nil {
						automatic = value
					}
				}
				prevRate, prevErr := rateFor(ratesByPeriod[previous.Period], detail.Account.Currency)
				if prevErr != nil {
					prevRate = rate
				}
				row := Row{
					Account:            detail.Account,
					Balance:            balance.Balance,
					PrevBalance:        previous.Balance,
					HasPrev:            true,
					NetContribution:    month.NetContribution,
					HasNetContribution: month.HasNetContribution,
					Earnings:           month.Earnings,
					HasEarnings:        month.HasEarnings,
					AutomaticValue:     automatic,
					BalanceSource:      month.BalanceSource,
					DisposalPrice:      month.DisposalPrice,
				}
				_, _, gain, _, _ := flows(row, accountType, rate, prevRate)
				month.GainCNY = gain
				detail.TotalGainCNY += gain
				if month.HasNetContribution {
					if contributionCNY, err := money.Convert(month.NetContribution, rate); err == nil {
						detail.TotalContributionCNY += contributionCNY
					}
				}
			}
		}
		detail.Months = append(detail.Months, month)
		copied := balance
		previous = &copied
	}

	newest := detail.Months[len(detail.Months)-1]
	oldest := detail.Months[0]
	detail.CurrentCNY = newest.BalanceCNY
	if len(detail.Months) > 1 && newest.BalanceCNY != 0 && oldest.BalanceCNY != 0 {
		detail.HasChange = true
		detail.ChangeCNY = newest.BalanceCNY - oldest.BalanceCNY
	}
	return detail, nil
}
