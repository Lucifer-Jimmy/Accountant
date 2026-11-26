-- The weekly investment ledger. Its accounts and entries are
-- independent of accounts, monthly_balances, buckets and allocation: nothing
-- here is read by the monthly records, and nothing here writes them.

-- name: ListLedgerAccounts :many
SELECT *
FROM ledger_accounts
ORDER BY sort_order, id;

-- name: GetLedgerAccount :one
SELECT *
FROM ledger_accounts
WHERE id = ?;

-- name: CreateLedgerAccount :one
INSERT INTO ledger_accounts (
  name, ledger_type, currency, opening_amount, opening_date, source_account_id,
  note, sort_order
) VALUES (
  ?, ?, ?, ?, ?, ?,
  ?, ?
)
RETURNING *;

-- name: UpdateLedgerAccount :exec
UPDATE ledger_accounts
SET name           = ?,
    ledger_type    = ?,
    currency       = ?,
    opening_amount = ?,
    opening_date   = ?,
    note           = ?,
    updated_at     = datetime('now', 'localtime')
WHERE id = ?;

-- name: SetLedgerAccountArchived :exec
UPDATE ledger_accounts
SET is_archived = ?,
    updated_at  = datetime('now', 'localtime')
WHERE id = ?;

-- name: DeleteLedgerAccount :exec
DELETE FROM ledger_accounts WHERE id = ?;

-- name: ListLedgerEntries :many
-- Every entry ever recorded for one ledger account, oldest week first: the
-- opening of a week is the previous week's closing, so the whole history is
-- needed to derive any one week.
SELECT *
FROM ledger_entries
WHERE ledger_account_id = ?
ORDER BY week;

-- name: ListLedgerEntriesSince :many
-- All entries from a week on, for every ledger account: the curve and the
-- period figures of one report.
SELECT *
FROM ledger_entries
WHERE week >= sqlc.arg(from_week)
ORDER BY ledger_account_id, week;

-- name: ListLedgerEntriesForWeek :many
SELECT *
FROM ledger_entries
WHERE week = ?;

-- name: ListRecordedLedgerWeeks :many
-- The weeks that have any entry, for the week picker.
SELECT DISTINCT week
FROM ledger_entries
ORDER BY week;

-- name: UpsertLedgerEntry :exec
INSERT INTO ledger_entries (ledger_account_id, week, inflow, outflow, gain, note)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (ledger_account_id, week) DO UPDATE SET
  inflow  = excluded.inflow,
  outflow = excluded.outflow,
  gain    = excluded.gain,
  note    = excluded.note;

-- name: DeleteLedgerEntry :exec
DELETE FROM ledger_entries
WHERE ledger_account_id = ? AND week = ?;

-- name: CountLedgerEntriesForAccount :one
SELECT COUNT(*) FROM ledger_entries WHERE ledger_account_id = ?;

-- name: CountLedgerAccountsSeededFrom :one
-- A monthly account can be seeded once; a second sync would create a duplicate
-- ledger account.
SELECT COUNT(*) FROM ledger_accounts WHERE source_account_id = ?;

-- name: ListSyncCandidates :many
-- The monthly accounts a ledger account can be seeded from: the investment
-- category and money-market accounts. The latest recorded balance
-- becomes the ledger account's opening amount; an account with no month
-- recorded yet has NULL here.
SELECT
  a.id           AS account_id,
  a.name         AS name,
  a.account_type AS account_type,
  a.currency     AS currency,
  b.period       AS balance_period,
  b.balance      AS balance
FROM accounts a
LEFT JOIN monthly_balances b
  ON b.account_id = a.id
 AND b.period = (
       SELECT MAX(m.period) FROM monthly_balances m WHERE m.account_id = a.id
     )
WHERE (
    a.account_type IN (
      'bank_wealth', 'time_deposit', 'fund', 'stock', 'pension_account',
      'insurance', 'investment_other'
    )
    OR a.account_type = 'money_market'
  )
  AND NOT EXISTS (
    SELECT 1 FROM ledger_accounts l WHERE l.source_account_id = a.id
  )
ORDER BY a.id;

-- name: GetFxRateAtOrBefore :one
-- The rate stored for a period, or for the nearest earlier period that has
-- one.
SELECT *
FROM fx_rates
WHERE currency = sqlc.arg(currency)
  AND period <= sqlc.arg(period)
ORDER BY period DESC
LIMIT 1;

-- name: ListAllLedgerEntries :many
-- Every entry ever recorded, for the CSV export.
SELECT *
FROM ledger_entries
ORDER BY ledger_account_id, week;
