-- Accounts: every asset and liability.

-- name: ListAccounts :many
SELECT *
FROM accounts
ORDER BY id;

-- name: GetAccount :one
SELECT *
FROM accounts
WHERE id = ?;

-- name: ListAccountsOpenInPeriod :many
-- The accounts whose range contains the period: a new account never shows up
-- as missing in earlier months, and a closed one still shows in the months it
-- existed.
SELECT *
FROM accounts
WHERE start_period <= sqlc.arg(period)
  AND (end_period IS NULL OR end_period >= sqlc.arg(period))
ORDER BY id;

-- name: CreateAccount :one
INSERT INTO accounts (
  name, account_type, currency, opening_kind, start_period, end_period, bucket_id,
  institution, account_no_masked, default_contribution, annual_rate_bp,
  purchase_price, purchase_period, depreciation_method, depreciation_rate_bp,
  base_value, base_period, note
) VALUES (
  ?, ?, ?, ?, ?, ?, ?,
  ?, ?, ?, ?,
  ?, ?, ?, ?,
  ?, ?, ?
)
RETURNING *;

-- name: UpdateAccount :exec
UPDATE accounts
SET name                 = ?,
    account_type         = ?,
    bucket_id            = ?,
    institution          = ?,
    account_no_masked    = ?,
    default_contribution = ?,
    annual_rate_bp       = ?,
    purchase_price       = ?,
    purchase_period      = ?,
    depreciation_method  = ?,
    depreciation_rate_bp = ?,
    base_value           = ?,
    base_period          = ?,
    note                 = ?,
    updated_at           = datetime('now', 'localtime')
WHERE id = ?;

-- name: SetAccountBase :exec
-- Re-bases a fixed asset after a revaluation or a parameter change, so earlier
-- months never change.
UPDATE accounts
SET base_value  = ?,
    base_period = ?,
    updated_at  = datetime('now', 'localtime')
WHERE id = ?;

-- name: CloseAccount :exec
UPDATE accounts
SET end_period = ?, updated_at = datetime('now', 'localtime')
WHERE id = ?;

-- name: DeleteAccount :exec
DELETE FROM accounts WHERE id = ?;

-- name: ListCurrenciesInUse :many
-- The foreign currencies that need a rate for the period: those of accounts
-- open in it.
SELECT DISTINCT currency
FROM accounts
WHERE currency <> 'CNY'
  AND start_period <= sqlc.arg(period)
  AND (end_period IS NULL OR end_period >= sqlc.arg(period))
ORDER BY currency;
