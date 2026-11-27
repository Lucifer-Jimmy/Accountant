package weekly

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"accountant/internal/money"
	"accountant/internal/store/sqlcdb"
)

// LedgerType is the ledger's own three-way classification of an account:
// liquid, steady or growth. It is unrelated to the monthly account types and
// to the allocation buckets.
type LedgerType string

// The three ledger types.
const (
	LedgerTypeLiquid LedgerType = "liquid"
	LedgerTypeSteady LedgerType = "steady"
	LedgerTypeGrowth LedgerType = "growth"
)

// LedgerTypes lists the three types in display order.
func LedgerTypes() []LedgerType {
	return []LedgerType{LedgerTypeLiquid, LedgerTypeSteady, LedgerTypeGrowth}
}

// Valid reports whether t is one of the three ledger types.
func (t LedgerType) Valid() bool {
	switch t {
	case LedgerTypeLiquid, LedgerTypeSteady, LedgerTypeGrowth:
		return true
	default:
		return false
	}
}

// Account is one ledger account as the frontend sees it. It is the ledger's own
// record, never an entry from the monthly side.
//
// Optional values carry a Has flag instead of a pointer: the Wails bindings
// carry only int64, string, bool and slices.
type Account struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	LedgerType    LedgerType `json:"ledgerType"`
	Currency      string     `json:"currency"`
	OpeningAmount int64      `json:"openingAmount"` // hundredths of Currency
	OpeningDate   string     `json:"openingDate"`   // "YYYY-MM-DD"; dates the opening flow of the annualised return
	OpeningWeek   Week       `json:"openingWeek"`   // OpeningDate as an ISO week; "" when there is no date
	HasSource     bool       `json:"hasSource"`
	SourceAccount int64      `json:"sourceAccountId"` // the monthly account it was seeded from, if any
	Note          string     `json:"note"`
	SortOrder     int64      `json:"sortOrder"`
	Archived      bool       `json:"archived"`
}

// AccountInput is the form the investment page submits. Amounts arrive as
// strings and are parsed here, so the frontend never does arithmetic.
type AccountInput struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	LedgerType    string `json:"ledgerType"`
	Currency      string `json:"currency"`
	OpeningAmount string `json:"openingAmount"`
	OpeningDate   string `json:"openingDate"` // "YYYY-MM-DD"
	Note          string `json:"note"`
	SortOrder     int64  `json:"sortOrder"`
}

// EntryInput is one week's typed figures for one ledger account. All four
// amounts arrive as strings, and an empty string means zero.
type EntryInput struct {
	LedgerAccountID int64  `json:"ledgerAccountId"`
	Week            string `json:"week"`
	Inflow          string `json:"inflow"`
	Outflow         string `json:"outflow"`
	Gain            string `json:"gain"`
	Note            string `json:"note"`
}

// The limits a form's values must stay inside.
const (
	maxNameRunes = 40 // the same name limit the monthly accounts use
	dateLayout   = "2006-01-02"
	dateHint     = "请输入日期，例如 2026-11-16"
)

// LedgerAccounts returns every ledger account, archived ones included, in page
// order.
func (s *Service) LedgerAccounts(ctx context.Context) ([]Account, error) {
	rows, err := s.st.Queries().ListLedgerAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("无法读取投资账户：%w", err)
	}
	accounts := make([]Account, len(rows))
	for index, row := range rows {
		accounts[index] = accountFromRow(row)
	}
	return accounts, nil
}

// SaveLedgerAccount creates a ledger account, or updates one when the form
// carries an id. It never touches the monthly side, even for an account that
// was seeded from a monthly one.
func (s *Service) SaveLedgerAccount(ctx context.Context, in AccountInput) (Account, error) {
	params, err := s.validateAccountInput(in)
	if err != nil {
		return Account{}, err
	}
	s.backUpBeforeChange(ctx)
	if in.ID == 0 {
		row, err := s.st.Queries().CreateLedgerAccount(ctx, sqlcdb.CreateLedgerAccountParams{
			Name:          params.Name,
			LedgerType:    params.LedgerType,
			Currency:      params.Currency,
			OpeningAmount: params.OpeningAmount,
			OpeningDate:   params.OpeningDate,
			Note:          params.Note,
			SortOrder:     params.SortOrder,
		})
		if err != nil {
			return Account{}, fmt.Errorf("无法保存投资账户：%w", err)
		}
		s.notify()
		return accountFromRow(row), nil
	}
	if _, err := s.st.Queries().GetLedgerAccount(ctx, in.ID); err != nil {
		return Account{}, errors.New("找不到这个投资账户")
	}
	update := sqlcdb.UpdateLedgerAccountParams{
		Name:          params.Name,
		LedgerType:    params.LedgerType,
		Currency:      params.Currency,
		OpeningAmount: params.OpeningAmount,
		OpeningDate:   params.OpeningDate,
		Note:          params.Note,
		ID:            in.ID,
	}
	if err := s.st.Queries().UpdateLedgerAccount(ctx, update); err != nil {
		return Account{}, fmt.Errorf("无法保存投资账户：%w", err)
	}
	s.notify()
	row, err := s.st.Queries().GetLedgerAccount(ctx, in.ID)
	if err != nil {
		return Account{}, fmt.Errorf("无法读取投资账户：%w", err)
	}
	return accountFromRow(row), nil
}

// DeleteLedgerAccount deletes a ledger account together with its entries. The
// monthly account it was seeded from is untouched: the copy is one-way.
func (s *Service) DeleteLedgerAccount(ctx context.Context, id int64) error {
	if _, err := s.st.Queries().GetLedgerAccount(ctx, id); err != nil {
		return errors.New("找不到这个投资账户")
	}
	s.backUpBeforeChange(ctx)
	if err := s.st.Queries().DeleteLedgerAccount(ctx, id); err != nil {
		return fmt.Errorf("无法删除投资账户：%w", err)
	}
	s.notify()
	return nil
}

// SetLedgerArchived archives an account or brings it back. An archived account
// keeps its weekly entries but leaves the page's figures, which is how a
// finished investment stops being tracked without losing its history.
func (s *Service) SetLedgerArchived(ctx context.Context, id int64, archived bool) error {
	if _, err := s.st.Queries().GetLedgerAccount(ctx, id); err != nil {
		return errors.New("找不到这个投资账户")
	}
	s.backUpBeforeChange(ctx)
	var flag int64
	if archived {
		flag = 1
	}
	if err := s.st.Queries().SetLedgerAccountArchived(ctx, sqlcdb.SetLedgerAccountArchivedParams{
		IsArchived: flag,
		ID:         id,
	}); err != nil {
		return fmt.Errorf("无法归档投资账户：%w", err)
	}
	s.notify()
	return nil
}

// accountParams is a validated form, ready for either an insert or an update.
type accountParams struct {
	Name          string
	LedgerType    string
	Currency      string
	OpeningAmount int64
	OpeningDate   sql.NullString
	Note          sql.NullString
	SortOrder     int64
}

// validateAccountInput checks every rule the schema only enforces as a safety
// net, and returns Chinese messages.
func (s *Service) validateAccountInput(in AccountInput) (accountParams, error) {
	var params accountParams
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return params, errors.New("请输入投资账户名称")
	}
	if utf8.RuneCountInString(name) > maxNameRunes {
		return params, errors.New("投资账户名称不能超过 40 个字")
	}
	ledgerType := LedgerType(in.LedgerType)
	if !ledgerType.Valid() {
		return params, errors.New("请选择投资账户类型：活期、稳健或成长")
	}
	currency, err := normalizeCurrency(in.Currency)
	if err != nil {
		return params, err
	}
	opening := int64(0)
	if strings.TrimSpace(in.OpeningAmount) != "" {
		opening, err = money.Parse(in.OpeningAmount)
		if err != nil {
			return params, fmt.Errorf("期初金额：%w", err)
		}
	}
	openingDate := sql.NullString{}
	if date := strings.TrimSpace(in.OpeningDate); date != "" {
		parsed, err := time.Parse(dateLayout, date)
		if err != nil {
			return params, errors.New(dateHint)
		}
		// The date is informational, so it is kept as written after a round trip
		// through the parser, which rejects 2026-02-30.
		openingDate = sql.NullString{String: parsed.Format(dateLayout), Valid: true}
	}
	return accountParams{
		Name:          name,
		LedgerType:    string(ledgerType),
		Currency:      currency,
		OpeningAmount: opening,
		OpeningDate:   openingDate,
		Note:          nullString(in.Note),
		SortOrder:     in.SortOrder,
	}, nil
}

// accountFromRow turns a stored row into the type that crosses to the frontend.
func accountFromRow(row sqlcdb.LedgerAccount) Account {
	account := Account{
		ID:            row.ID,
		Name:          row.Name,
		LedgerType:    LedgerType(row.LedgerType),
		Currency:      row.Currency,
		OpeningAmount: row.OpeningAmount,
		OpeningDate:   row.OpeningDate.String,
		Note:          row.Note.String,
		SortOrder:     row.SortOrder,
		Archived:      row.IsArchived != 0,
	}
	if row.OpeningDate.Valid {
		account.OpeningWeek = openingWeekOf(row.OpeningDate.String)
	}
	if row.SourceAccountID.Valid {
		account.HasSource = true
		account.SourceAccount = row.SourceAccountID.Int64
	}
	return account
}

// openingWeekOf turns a stored opening date into the week the account's chain
// starts in. An unparsable date yields "", and the chain then starts at the
// account's first entry.
func openingWeekOf(date string) Week {
	parsed, err := time.Parse(dateLayout, date)
	if err != nil {
		return ""
	}
	return WeekOf(parsed)
}
