-- Month-end exchange rates: CNY per one unit of the currency.

-- name: ListFxRatesForPeriod :many
SELECT * FROM fx_rates WHERE period = ? ORDER BY currency;

-- name: GetFxRate :one
SELECT * FROM fx_rates WHERE period = ? AND currency = ?;

-- name: UpsertFxRate :exec
INSERT INTO fx_rates (period, currency, rate, source, rate_date, fetched_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (period, currency) DO UPDATE SET
  rate       = excluded.rate,
  source     = excluded.source,
  rate_date  = excluded.rate_date,
  fetched_at = excluded.fetched_at;

-- name: DeleteFxRate :exec
DELETE FROM fx_rates WHERE period = ? AND currency = ?;

-- name: ListFxRatesFromPeriod :many
-- The overview trend needs every month's rates from the first recorded month on.
SELECT * FROM fx_rates WHERE period >= sqlc.arg(from_period) ORDER BY period, currency;
