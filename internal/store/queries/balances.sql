-- One row per account per month: the month-end balance.

-- name: ListBalancesForPeriod :many
SELECT *
FROM monthly_balances
WHERE period = ?;

-- name: UpsertBalance :exec
INSERT INTO monthly_balances (
  period, account_id, balance, net_contribution, earnings,
  balance_source, disposal_price, as_of, note
) VALUES (
  ?, ?, ?, ?, ?,
  ?, ?, ?, ?
)
ON CONFLICT (period, account_id) DO UPDATE SET
  balance          = excluded.balance,
  net_contribution = excluded.net_contribution,
  earnings         = excluded.earnings,
  balance_source   = excluded.balance_source,
  disposal_price   = excluded.disposal_price,
  note             = excluded.note;

-- name: ListBalancesForAccountFromPeriod :many
-- One account's history from a month on: the account detail page, and the
-- recomputation after a revaluation.
SELECT *
FROM monthly_balances
WHERE account_id = sqlc.arg(account_id)
  AND period >= sqlc.arg(period)
ORDER BY period;

-- name: ListBalancesFromPeriod :many
-- The trend reads every balance from the first recorded month on.
SELECT *
FROM monthly_balances
WHERE period >= sqlc.arg(from_period)
ORDER BY period, account_id;

-- name: GetRecordedPeriodRange :one
-- The first and the last month that have any balance ("" for both while
-- nothing is recorded). Months stay continuous between them.
SELECT
  CAST(COALESCE(MIN(period), '') AS TEXT) AS first_period,
  CAST(COALESCE(MAX(period), '') AS TEXT) AS last_period
FROM monthly_balances;

-- name: CountBalancesForAccount :one
SELECT COUNT(*) FROM monthly_balances WHERE account_id = ?;
