package weekly

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"accountant/internal/money"
	"accountant/internal/store"
	"accountant/internal/store/sqlcdb"
)

// Service is the frontend's entry point for the weekly investment ledger. Wails
// binds its exported methods; errors are in Chinese because the UI shows them
// as they are.
//
// It never writes a monthly table: the ledger is separate from the monthly
// records, allocation and net worth.
type Service struct {
	st     *store.Store
	now    func() time.Time // replaced in tests, so the current week is fixed
	notify func()
}

// NewService wires the service to the store. notify is called after data
// changes so open views reload; app.go passes one that emits ledger:changed.
func NewService(st *store.Store, notify func()) *Service {
	if notify == nil {
		notify = func() {}
	}
	return &Service{st: st, now: time.Now, notify: notify}
}

// backUpBeforeChange writes the day's automatic backup before the day's first
// change. A failed backup is logged by the store and does not stop the change.
func (s *Service) backUpBeforeChange(ctx context.Context) {
	_ = s.st.BackupOnceADay(ctx)
}

// CurrentWeek returns the ISO week the page opens on.
func (s *Service) CurrentWeek() Week {
	return WeekOf(s.now())
}

// RecordedWeeks returns every week that has an entry, oldest first, so the week
// picker can offer the weeks the user actually filled in.
func (s *Service) RecordedWeeks(ctx context.Context) ([]Week, error) {
	rows, err := s.st.Queries().ListRecordedLedgerWeeks(ctx)
	if err != nil {
		return nil, fmt.Errorf("无法读取投资记录：%w", err)
	}
	return rows, nil
}

// Entries returns the typed figures of one week, for the entry form. The key is
// the ledger account, and an account without an entry that week is absent.
func (s *Service) Entries(ctx context.Context, week string) ([]Entry, error) {
	parsed, err := ParseWeek(week)
	if err != nil {
		return nil, err
	}
	rows, err := s.st.Queries().ListLedgerEntriesForWeek(ctx, parsed)
	if err != nil {
		return nil, fmt.Errorf("无法读取投资记录：%w", err)
	}
	entries := make([]Entry, len(rows))
	for index, row := range rows {
		entries[index] = Entry{
			LedgerAccountID: row.LedgerAccountID,
			Week:            row.Week,
			Inflow:          row.Inflow,
			Outflow:         row.Outflow,
			Gain:            row.Gain,
			Note:            row.Note.String,
		}
	}
	return entries, nil
}

// AllEntries returns every weekly entry, oldest week first and in account
// order, for the CSV export.
func (s *Service) AllEntries(ctx context.Context) ([]Entry, error) {
	rows, err := s.st.Queries().ListAllLedgerEntries(ctx)
	if err != nil {
		return nil, fmt.Errorf("无法读取投资记录：%w", err)
	}
	entries := make([]Entry, len(rows))
	for index, row := range rows {
		entries[index] = Entry{
			LedgerAccountID: row.LedgerAccountID,
			Week:            row.Week,
			Inflow:          row.Inflow,
			Outflow:         row.Outflow,
			Gain:            row.Gain,
			Note:            row.Note.String,
		}
	}
	return entries, nil
}

// SaveEntry upserts one week's typed figures for one ledger account.
//
// Nothing derived is written; opening, closing and returns are computed on
// demand, and a week may be filled in before it ends. An entry with no flow, no
// gain and no note removes the week instead of storing zeros, so the week count
// reflects only weeks the user recorded.
func (s *Service) SaveEntry(ctx context.Context, in EntryInput) (Entry, error) {
	week, err := ParseWeek(in.Week)
	if err != nil {
		return Entry{}, err
	}
	if _, err := s.st.Queries().GetLedgerAccount(ctx, in.LedgerAccountID); err != nil {
		return Entry{}, errors.New("找不到这个投资账户")
	}
	inflow, err := parseAmount(in.Inflow, "转入", false)
	if err != nil {
		return Entry{}, err
	}
	outflow, err := parseAmount(in.Outflow, "转出", false)
	if err != nil {
		return Entry{}, err
	}
	gain, err := parseAmount(in.Gain, "当周收益", true)
	if err != nil {
		return Entry{}, err
	}
	note := strings.TrimSpace(in.Note)
	s.backUpBeforeChange(ctx)
	params := sqlcdb.UpsertLedgerEntryParams{
		LedgerAccountID: in.LedgerAccountID,
		Week:            week,
		Inflow:          inflow,
		Outflow:         outflow,
		Gain:            gain,
		Note:            nullString(note),
	}
	empty := inflow == 0 && outflow == 0 && gain == 0 && note == ""
	if empty {
		// Without the row the chain carries the balance forward, which is what
		// "nothing happened" means. Keeping zeros would inflate the week count.
		if err := s.st.Queries().DeleteLedgerEntry(ctx, sqlcdb.DeleteLedgerEntryParams{
			LedgerAccountID: in.LedgerAccountID,
			Week:            week,
		}); err != nil {
			return Entry{}, fmt.Errorf("无法保存投资记录：%w", err)
		}
		s.notify()
		return Entry{Week: week}, nil
	}
	if err := s.st.Queries().UpsertLedgerEntry(ctx, params); err != nil {
		return Entry{}, fmt.Errorf("无法保存投资记录：%w", err)
	}
	s.notify()
	return Entry{
		Week:    week,
		Inflow:  inflow,
		Outflow: outflow,
		Gain:    gain,
		Note:    note,
	}, nil
}

// parseAmount reads one typed amount; an empty field is zero. A negative flow
// is rejected because the direction has its own field; a gain may be negative,
// because a losing week is a real week.
func parseAmount(raw, label string, allowNegative bool) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	value, err := money.Parse(raw)
	if err != nil {
		return 0, fmt.Errorf("%s：%w", label, err)
	}
	if value < 0 && !allowNegative {
		return 0, fmt.Errorf("%s不能为负数，请填在对应的转入或转出里", label)
	}
	return value, nil
}

// entriesOf loads one ledger account's whole entry history as the types the
// derivation takes.
func (s *Service) entriesOf(ctx context.Context, ledgerAccountID int64) ([]Entry, error) {
	rows, err := s.st.Queries().ListLedgerEntries(ctx, ledgerAccountID)
	if err != nil {
		return nil, fmt.Errorf("无法读取投资记录：%w", err)
	}
	entries := make([]Entry, len(rows))
	for index, row := range rows {
		entries[index] = Entry{
			LedgerAccountID: row.LedgerAccountID,
			Week:            row.Week,
			Inflow:          row.Inflow,
			Outflow:         row.Outflow,
			Gain:            row.Gain,
			Note:            row.Note.String,
		}
	}
	return entries, nil
}

// rateAt returns a currency's CNY-per-unit rate for a week: the rate stored for
// the month of the week's Monday, or the nearest earlier month that has one.
// CNY is always 1. It reports false when no rate is stored yet.
func (s *Service) rateAt(ctx context.Context, currency string, week Week) (string, bool, error) {
	if currency == "CNY" || currency == "" {
		return "1", true, nil
	}
	monday, err := MondayOf(week)
	if err != nil {
		return "", false, err
	}
	period := monday.Format("2006-01")
	row, err := s.st.Queries().GetFxRateAtOrBefore(ctx, sqlcdb.GetFxRateAtOrBeforeParams{
		Currency: currency,
		Period:   period,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("无法读取汇率：%w", err)
	}
	return row.Rate, true, nil
}
