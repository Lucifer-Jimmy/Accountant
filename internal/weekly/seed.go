package weekly

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"accountant/internal/ledger"
	"accountant/internal/store/sqlcdb"
)

// This file is the one-time copy from the monthly side into the ledger. It
// reads accounts and monthly_balances and writes only ledger_accounts. The copy
// is one-way: afterwards a monthly balance never moves a ledger figure, and
// deleting the ledger account leaves the monthly one untouched.

// SyncCandidate is one monthly account that can be seeded into the ledger: an
// investment-category or money-market account that has no ledger account yet.
type SyncCandidate struct {
	AccountID     int64  `json:"accountId"`
	Name          string `json:"name"`
	AccountType   string `json:"accountType"`
	Currency      string `json:"currency"`
	BalancePeriod string `json:"balancePeriod"` // the latest recorded month, "" when none
	Balance       int64  `json:"balance"`       // that month's balance, in the account's currency
	HasBalance    bool   `json:"hasBalance"`
}

// SyncCandidates returns the monthly accounts the page can copy: investment and
// money-market accounts without a ledger account yet, each with its latest
// recorded balance as the opening amount.
func (s *Service) SyncCandidates(ctx context.Context) ([]SyncCandidate, error) {
	rows, err := s.st.Queries().ListSyncCandidates(ctx)
	if err != nil {
		return nil, fmt.Errorf("无法读取账户：%w", err)
	}
	candidates := make([]SyncCandidate, 0, len(rows))
	for _, row := range rows {
		accountType := ledger.AccountType(row.AccountType)
		// The query lists by type name; the type's own rule decides, so the two
		// can never disagree about which accounts are investment accounts.
		if !maySeed(accountType) {
			continue
		}
		candidate := SyncCandidate{
			AccountID:     row.AccountID,
			Name:          row.Name,
			AccountType:   row.AccountType,
			Currency:      row.Currency,
			BalancePeriod: row.BalancePeriod.String,
		}
		if row.Balance.Valid {
			candidate.Balance = row.Balance.Int64
			candidate.HasBalance = true
		}
		candidates = append(candidates, candidate)
	}
	return candidates, nil
}

// maySeed reports whether a monthly account can be copied into the ledger: its
// category is investment, or it is a money-market account.
func maySeed(accountType ledger.AccountType) bool {
	return accountType.Category() == ledger.CategoryInvestment || accountType == ledger.TypeMoneyMarket
}

// SeedFromAccounts copies the chosen monthly accounts into the ledger.
//
// Each copy takes the monthly name and currency, the latest recorded balance as
// the opening amount and that month's last day as the opening date;
// source_account_id records the origin. The ledger type starts as steady for
// investments and liquid for money-market accounts; the user may change it.
//
// The monthly side is never written. The copy is all or nothing: one account
// that cannot be seeded, or is already seeded, rejects the whole call, so the
// user never has to guess which accounts went through.
func (s *Service) SeedFromAccounts(ctx context.Context, accountIDs []int64) ([]Account, error) {
	if len(accountIDs) == 0 {
		return nil, errors.New("请选择要同步的账户")
	}
	ids := make([]int64, 0, len(accountIDs))
	seen := make(map[int64]bool, len(accountIDs))
	for _, id := range accountIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}

	type pending struct {
		monthly   sqlcdb.Account
		balance   sqlcdb.MonthlyBalance
		hasLatest bool
	}

	s.backUpBeforeChange(ctx)
	var created []Account
	// One transaction, so a list that fails part-way seeds nothing.
	err := s.st.WithTx(ctx, func(q *sqlcdb.Queries) error {
		plans := make([]pending, 0, len(ids))
		for _, id := range ids {
			monthly, err := q.GetAccount(ctx, id)
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("找不到账户 %d", id)
			}
			if err != nil {
				return fmt.Errorf("无法读取账户：%w", err)
			}
			accountType := ledger.AccountType(monthly.AccountType)
			if !maySeed(accountType) {
				return fmt.Errorf("「%s」不是投资理财或货币基金账户，不能同步到投资记账", monthly.Name)
			}
			seeded, err := q.CountLedgerAccountsSeededFrom(ctx, nullInt(id))
			if err != nil {
				return fmt.Errorf("无法读取投资账户：%w", err)
			}
			if seeded > 0 {
				return fmt.Errorf("「%s」已经同步过，不能重复同步", monthly.Name)
			}
			plan := pending{monthly: monthly}
			balances, err := q.ListBalancesForAccountFromPeriod(ctx, sqlcdb.ListBalancesForAccountFromPeriodParams{
				AccountID: id,
				Period:    "",
			})
			if err != nil {
				return fmt.Errorf("无法读取余额：%w", err)
			}
			if len(balances) > 0 {
				plan.balance = balances[len(balances)-1]
				plan.hasLatest = true
			}
			plans = append(plans, plan)
		}

		order, err := nextSortOrder(ctx, q)
		if err != nil {
			return err
		}
		created = make([]Account, 0, len(plans))
		for index, plan := range plans {
			opening := int64(0)
			openingDate := sql.NullString{}
			if plan.hasLatest {
				opening = plan.balance.Balance
				if lastDay, err := lastDayOfPeriod(plan.balance.Period); err == nil {
					openingDate = nullString(lastDay)
				}
			}
			row, err := q.CreateLedgerAccount(ctx, sqlcdb.CreateLedgerAccountParams{
				Name:            plan.monthly.Name,
				LedgerType:      string(defaultLedgerType(ledger.AccountType(plan.monthly.AccountType))),
				Currency:        plan.monthly.Currency,
				OpeningAmount:   opening,
				OpeningDate:     openingDate,
				SourceAccountID: nullInt(plan.monthly.ID),
				SortOrder:       order + int64(index),
			})
			if err != nil {
				return fmt.Errorf("无法保存投资账户：%w", err)
			}
			created = append(created, accountFromRow(row))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.notify()
	return created, nil
}

// defaultLedgerType picks a seeded account's starting type: liquid for a
// money-market account, whose money is available at any time, and steady for
// investments. The user picks growth where it applies.
func defaultLedgerType(accountType ledger.AccountType) LedgerType {
	if accountType == ledger.TypeMoneyMarket {
		return LedgerTypeLiquid
	}
	return LedgerTypeSteady
}

// nextSortOrder returns the sort order after the newest ledger account.
func nextSortOrder(ctx context.Context, q *sqlcdb.Queries) (int64, error) {
	rows, err := q.ListLedgerAccounts(ctx)
	if err != nil {
		return 0, fmt.Errorf("无法读取投资账户：%w", err)
	}
	var next int64
	for _, row := range rows {
		next = max(next, row.SortOrder+1)
	}
	return next, nil
}

// lastDayOfPeriod returns a month's last calendar day, "YYYY-MM-DD".
func lastDayOfPeriod(period string) (string, error) {
	first, err := time.Parse("2006-01", period)
	if err != nil {
		return "", errors.New("月份格式不正确")
	}
	return first.AddDate(0, 1, -1).Format(dateLayout), nil
}
