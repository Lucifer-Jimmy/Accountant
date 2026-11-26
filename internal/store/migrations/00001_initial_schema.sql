-- The complete schema in one migration. While the app is unreleased, edit this
-- file in place. Once a released build has run it, stop editing and add a
-- numbered migration instead; migrations_test.go pins this file's hash.
--
-- CHECK constraints are a safety net. The Go services validate first and return
-- the user-facing messages in Chinese.

-- +goose Up
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- Allocation buckets: the three places money can sit. Each account points at
-- one; a plan gives them ratios. Seed order: stable, defensive, growth.
CREATE TABLE buckets (
  id                 INTEGER PRIMARY KEY,
  name               TEXT    NOT NULL UNIQUE CHECK (length(trim(name)) > 0),
  expected_return_bp INTEGER CHECK (expected_return_bp IS NULL OR expected_return_bp BETWEEN -10000 AND 10000),
  color              TEXT
);

INSERT INTO buckets (id, name) VALUES
  (1, '稳定'),
  (2, '抗险'),
  (3, '成长');

-- Allocation plans: named ratio sets, one active at a time. The seeds run from
-- cautious to aggressive; 积极 is active because the user invests for growth.
CREATE TABLE allocation_plans (
  id                INTEGER PRIMARY KEY,
  name              TEXT    NOT NULL UNIQUE CHECK (length(trim(name)) > 0),
  is_active         INTEGER NOT NULL DEFAULT 0 CHECK (is_active IN (0, 1)),
  rebalance_band_bp INTEGER NOT NULL DEFAULT 500 CHECK (rebalance_band_bp BETWEEN 0 AND 10000)
);

INSERT INTO allocation_plans (id, name, is_active) VALUES
  (1, '稳健', 0),
  (2, '平衡', 0),
  (3, '积极', 1);

-- Only one plan is active at a time.
CREATE UNIQUE INDEX idx_allocation_plans_active ON allocation_plans(is_active) WHERE is_active = 1;

CREATE TABLE allocation_targets (
  allocation_plan_id INTEGER NOT NULL REFERENCES allocation_plans(id) ON DELETE CASCADE,
  bucket_id          INTEGER NOT NULL REFERENCES buckets(id),
  ratio_bp           INTEGER NOT NULL CHECK (ratio_bp BETWEEN 0 AND 10000),
  PRIMARY KEY (allocation_plan_id, bucket_id)
);

INSERT INTO allocation_targets (allocation_plan_id, bucket_id, ratio_bp) VALUES
  (1, 1, 4000), (1, 2, 4000), (1, 3, 2000),
  (2, 1, 3000), (2, 2, 4000), (2, 3, 3000),
  (3, 1, 2000), (3, 2, 3000), (3, 3, 5000);

-- Weekly investment ledger: its own accounts, one entry per week each. Nothing
-- here feeds the monthly records, net worth or allocation. The three ledger
-- types are its own, not the buckets.
CREATE TABLE ledger_accounts (
  id                INTEGER PRIMARY KEY,
  name              TEXT    NOT NULL CHECK (length(trim(name)) > 0),
  ledger_type       TEXT    NOT NULL CHECK (ledger_type IN ('liquid', 'steady', 'growth')),
  currency          TEXT    NOT NULL DEFAULT 'CNY' CHECK (currency GLOB '[A-Z][A-Z][A-Z]'),
  opening_amount    INTEGER NOT NULL DEFAULT 0,
  opening_date      TEXT,
  source_account_id INTEGER REFERENCES accounts(id),
  note              TEXT,
  sort_order        INTEGER NOT NULL DEFAULT 0,
  is_archived       INTEGER NOT NULL DEFAULT 0 CHECK (is_archived IN (0, 1)),
  created_at        TEXT    NOT NULL DEFAULT (datetime('now', 'localtime')),
  updated_at        TEXT    NOT NULL DEFAULT (datetime('now', 'localtime'))
);

CREATE TABLE ledger_entries (
  ledger_account_id INTEGER NOT NULL REFERENCES ledger_accounts(id) ON DELETE CASCADE,
  week              TEXT    NOT NULL CHECK (week GLOB '[0-9][0-9][0-9][0-9]-W[0-5][0-9]'),
  inflow            INTEGER NOT NULL DEFAULT 0,
  outflow           INTEGER NOT NULL DEFAULT 0,
  gain              INTEGER NOT NULL DEFAULT 0,
  note              TEXT,
  PRIMARY KEY (ledger_account_id, week)
);
CREATE INDEX idx_ledger_entries_week ON ledger_entries(week);

CREATE TABLE accounts (
  id                   INTEGER PRIMARY KEY,
  name                 TEXT    NOT NULL CHECK (length(trim(name)) > 0),
  account_type         TEXT    NOT NULL CHECK (account_type IN (
                         'bank_current', 'alipay', 'wechat', 'money_market', 'liquid_other',
                         'bank_wealth', 'time_deposit', 'fund', 'stock', 'pension_account',
                         'insurance', 'investment_other',
                         'property', 'vehicle', 'parking_space', 'jewelry', 'collectible',
                         'fixed_asset_other',
                         'lent_out', 'housing_fund', 'receivable_other',
                         'credit_card', 'huabei', 'baitiao', 'personal_loan', 'mortgage',
                         'car_loan', 'liability_other')),
  currency             TEXT    NOT NULL DEFAULT 'CNY' CHECK (currency GLOB '[A-Z][A-Z][A-Z]'),
  opening_kind         TEXT    NOT NULL DEFAULT 'existing' CHECK (opening_kind IN ('existing', 'funded')),
  start_period         TEXT    NOT NULL CHECK (start_period GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]'),
  end_period           TEXT    CHECK (end_period IS NULL OR
                                      (end_period GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]' AND end_period >= start_period)),
  bucket_id            INTEGER REFERENCES buckets(id),
  institution          TEXT,
  account_no_masked    TEXT,
  default_contribution INTEGER,
  annual_rate_bp       INTEGER CHECK (annual_rate_bp IS NULL OR annual_rate_bp >= 0),
  purchase_price       INTEGER,
  purchase_period      TEXT    CHECK (purchase_period IS NULL OR purchase_period GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]'),
  depreciation_method  TEXT    CHECK (depreciation_method IS NULL OR depreciation_method IN ('straight_line', 'declining_balance')),
  depreciation_rate_bp INTEGER CHECK (depreciation_rate_bp IS NULL OR depreciation_rate_bp BETWEEN 0 AND 10000),
  base_value           INTEGER,
  base_period          TEXT    CHECK (base_period IS NULL OR base_period GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]'),
  note                 TEXT,
  created_at           TEXT    NOT NULL DEFAULT (datetime('now', 'localtime')),
  updated_at           TEXT    NOT NULL DEFAULT (datetime('now', 'localtime'))
);

-- No ON DELETE CASCADE: an account with balances is closed, never deleted, and
-- the foreign key enforces it.
CREATE TABLE monthly_balances (
  period           TEXT    NOT NULL CHECK (period GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]'),
  account_id       INTEGER NOT NULL REFERENCES accounts(id),
  balance          INTEGER NOT NULL,
  net_contribution INTEGER,
  earnings         INTEGER,
  balance_source   TEXT    NOT NULL DEFAULT 'manual'
                           CHECK (balance_source IN ('manual', 'depreciation', 'revaluation', 'disposal')),
  disposal_price   INTEGER,
  as_of            TEXT,                            -- day the balance was read, YYYY-MM-DD
  note             TEXT,
  PRIMARY KEY (period, account_id)
);
CREATE INDEX idx_monthly_balances_account_id_period ON monthly_balances(account_id, period);

CREATE TABLE fx_rates (
  period     TEXT NOT NULL CHECK (period GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]'),
  currency   TEXT NOT NULL CHECK (currency GLOB '[A-Z][A-Z][A-Z]' AND currency <> 'CNY'),
  rate       TEXT NOT NULL,
  source     TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'frankfurter')),
  rate_date  TEXT CHECK (rate_date IS NULL OR rate_date GLOB '[0-9][0-9][0-9][0-9]-[01][0-9]-[0-3][0-9]'),
  fetched_at TEXT,
  PRIMARY KEY (period, currency)
);

-- +goose Down
DROP TABLE ledger_entries;
DROP TABLE ledger_accounts;
DROP TABLE fx_rates;
DROP TABLE monthly_balances;
DROP TABLE accounts;
DROP TABLE allocation_targets;
DROP INDEX idx_allocation_plans_active;
DROP TABLE allocation_plans;
DROP TABLE buckets;
DROP TABLE settings;
