# Personal Finance Manager — Development Specification

| | |
|---|---|
| **Version** | 3.2 |
| **Date** | 2026-11-25 |
| **Status** | Baseline for implementation |
| **History** | v3.0 (five categories, 28 types, a bucket per account) and v2.0 (six groups, twelve classes) are superseded; the 3.1 changes are below |
| **Product** | Single-user, portable desktop application (`accountant.exe`). Month-end balances are entered once a month |
| **UI language** | Simplified Chinese throughout (see 1.4) |
| **Stack** | Go 1.27 · Wails v3 · SQLite (modernc) · React 19 + TypeScript · shadcn/ui (Radix UI, Tailwind CSS 4) · Recharts |

**Changes in 3.2:** the weekly ledger's range return is Modified Dietz over the whole range; its annualised figure is XIRR over every dated cash flow since the first money, shown once that span reaches 365 days and independent of the range; its figures convert each week's flows at that week's rate; and an account with a missing rate is left out whole and named. The average weekly return and the chained annualisation are superseded.

**Changes in 3.1:** the forecast, projection and goals are out of scope; allocation deducts only short-term debt (credit cards, Huabei, Baitiao) and splits savings in cents by the largest remainder; the weekly ledger pools its accounts week by week before annualising and converts its period totals to CNY; a month without a stored rate fetches it on opening, and 重新获取 or 更新为月末汇率 refresh the ECB rates while hand-typed ones are kept; jewellery and collectibles carry their value forward.

---

## 1. Introduction

### 1.1 Purpose

This document specifies the functional design, data model and engineering conventions of a personal finance desktop application. It is the reference for implementation.

### 1.2 Scope

**In scope**
- Monthly records: accounts (assets and liabilities, in any currency), month-end balances, net contributions to investment accounts, earnings of money-market accounts, and exchange rates.
- Fixed assets (home, car, parking space, jewellery, collectibles, other valuables) with automatic monthly depreciation, revaluation and disposal.
- Derived figures: net worth in three views, savings (the part of the net worth change that nothing else explains), investment gains, exchange-rate effects, and a net worth bridge.
- Reporting: trends, asset flow, financial metrics and charts.
- Guidance: asset allocation — target ratios, drift, and how to place next month's savings (6.2).
- **A weekly investment ledger (6.3): an independent record of investment accounts' weekly contribution and gain, with returns, no link to net worth.**
- Supporting features: online exchange rates (Frankfurter), backup and restore, and a CSV export from the settings page, next to the backups (2026-11-23).

**Out of scope**
- Recording individual transactions, spending categories and category budgets.
- **Recording where money comes from.** Income (salary, bonuses, other income) is not entered, so there is no derived spending, no savings rate and no spending anomaly (docs/12, 2026-11-17).
- **Forecasting.** Next-month forecast, net-worth projection and goals (2026-11-23).
- Adding the weekly ledger's figures to net worth, asset allocation or any monthly total (6.3).
- Multiple users and cloud sync.
- Automatic bank or brokerage connections. Balances are entered manually.
- Mobile apps.
- An installer. The program ships as a portable folder (see 9.5).

### 1.3 Design summary

- Once a month the user enters what they can read off their banking, brokerage and payment apps: each account's balance. Exchange rates are fetched automatically, and everything else is derived.
- Every change in net worth is split by a bridge: savings + investment gains − depreciation ± revaluation ± exchange-rate effects + newly tracked accounts. Savings is what the bridge cannot explain otherwise.
- Allocation splits the investable part of the assets by target ratios. New money each month only tops up buckets that are below their target ratio.
- Separately, and with more frequency, the investment ledger records what an investment account received and earned each week. It answers "how is my investing doing" without touching the monthly figures.

### 1.4 User interface language

The entire user interface is in Simplified Chinese. That covers navigation, page titles, forms, tables, buttons, chart titles, axes, legends and tooltips, dialogs, notifications, validation and error messages, and the window title. Code identifiers, database values and this document stay in English.

The 中文 column of the glossary (1.5) gives the standard terms; use them consistently in the UI. Implementation details are in section 9, item 8.

### 1.5 Glossary

The Identifier column is the one name each concept has in code, written in each layer's style (9.11): `net_contribution` in SQL, `NetContribution` in Go, `netContribution` in TypeScript, and 本月净投入 in the UI.

| Term | Identifier | 中文 | Definition |
|---|---|---|---|
| Period | `period` | 月份 | A calendar month, written `YYYY-MM` |
| Week | `week` | 周 | An ISO week (Monday to Sunday), written `YYYY-Www`, for example `2026-W46` |
| Balance | `balance` | 月末余额 | An account's balance or value at month end, in the account's own currency |
| Base currency | `base_currency` | 本位币 | CNY. All totals and metrics are in CNY |
| Exchange rate | `rate` | 汇率 | CNY per one unit of a foreign currency: the ECB reference rate of the month's last working day, obtained through Frankfurter (4.6) |
| Net worth | `net_worth` | 净资产 | Total assets − total liabilities, in CNY |
| Net contribution | `net_contribution` | 本月净投入 | Money moved into an investment account or the provident fund from the user's other accounts during the month, minus money taken out, in the account's currency |
| Savings | `savings` | 存下来的钱 | The part of the net worth change that is not a gain, a depreciation, a revaluation, an exchange-rate effect or a newly tracked account (4.5) |
| Earnings | `earnings` | 本月收益 | A money-market account's earnings for the month, as shown in its app; optional |
| Investment gain | `gain` | 投资收益 | An investment account's change at this month's rate minus its net contribution, plus money-market earnings |
| Depreciation | `depreciation` | 折旧 | The automatic monthly reduction in a fixed asset's value |
| Revaluation | `revaluation` | 重估 | A manual change to a fixed asset's value, or the gain or loss when it is sold |
| FX effect | `fx_effect` | 汇率变动 | The change in CNY value caused by exchange-rate movement on last month's foreign balances |
| Newly tracked account | `newly_tracked` | 新增账户 | An account that already existed but is recorded for the first time this month |
| Asset category | `category` | 资产大类 | One of the five top-level groups: liquid, fixed asset, investment, receivable, liability (4.2) |
| Account type | `account_type` | 账户类型 | The subcategory of an account, one of 28 values; it decides the category (4.2) |
| Bucket | `bucket` | 配置桶 | An allocation group: 稳定 / 抗险 / 成长. Chosen per account by the user, and only liquid and investment accounts take one (6.2) |
| Allocation base | `base_cny` | 参与配置的资产 | Financial assets − short-term liabilities (see 6.2) |
| Ledger account | `ledger_account` | 投资账户 | An entry in the weekly investment ledger; it may be seeded from an account but is a separate record (6.3) |
| Ledger type | `ledger_type` | 投资类型 | The weekly ledger's own classification: 活期 / 稳健 / 成长 (6.3) |
| Weekly inflow / outflow | `inflow` / `outflow` | 转入 / 转出 | Money moved into or out of a ledger account during the week (6.3) |
| Weekly gain | `gain` | 当周收益 | The ledger account's gain for the week, copied from its app (6.3) |
| Cash-weighted return | `weekly_return` | 周收益率 | `weekly_gain / (opening + net_inflow / 2)` for a week (6.3) |
| Money-weighted return | `period_return` | 资金加权收益率 | Modified Dietz over the chosen range: `(V1 − V0 − F) / (V0 + F/2)` (6.3) |
| Annualised return | `xirr` | 年化收益率 | XIRR over every dated flow since the first money, in basis points; shown once the span reaches 365 days (6.3) |
| Basis point | suffix `_bp` | 基点 | 0.01 %; 20 % = 2000 bp |

---

## 2. Architecture

### 2.1 Overview

```
React + TypeScript UI (shadcn/ui, Recharts)              runs in WebView2
        │ calls generated TS bindings        ▲ receives events
        ▼                                    │
Go services on Wails v3 (ledger, fx, report, allocation, weekly)
        │ sqlc-generated queries                       │ fx only: HTTPS to Frankfurter
        ▼                                              ▼
SQLite via modernc.org/sqlite (data\accountant.db, next to accountant.exe)
```

### 2.2 Design principles

1. All calculations run in the Go backend. The frontend only collects input and displays results.
2. Money is stored as int64 hundredths of the account's currency unit. Exchange rates are stored as decimal strings (4.3). Ratios are stored or passed in basis points, and rates of return are computed in basis points. Floating point is never used for money or exchange rates.
3. Derived figures are computed from the stored balances, contributions, earnings and rates, and are never stored. Correcting an earlier month therefore updates everything after it. The one exception is fixed-asset values, which are stored each month so that a later parameter change never rewrites history (4.4).
4. The app works offline. The only network access is fetching exchange rates from Frankfurter (4.6), and the app stays fully usable when that fails.

### 2.3 Repository layout

The root holds only the entry point and configuration. Every other folder has one purpose, and generated folders are never edited by hand.

```
Accountant/
├── main.go               # entry point: embeds frontend/dist and calls app.Run
├── go.mod, go.sum
├── sqlc.yaml             # sqlc configuration
├── Taskfile.yml          # dev, build, test, check and sqlc tasks
├── README.md
├── spec/                 # this specification
├── docs/                 # developer guide in Chinese: setup, the accounting model, formulas, code layout
├── build/                # Wails build assets: icon, Windows version info
├── tools/                # development helpers: seed (test data), capture.mjs (window screenshots)
├── internal/             # backend (Go), importable only by this module
│   ├── app/              # wiring: folders, logging, single instance, error dialogs, services, window
│   ├── money/            # amounts ⇄ hundredths, currency conversion
│   ├── store/            # DB connection, PRAGMAs, migrations, backup and restore
│   │   ├── migrations/   # the schema as numbered goose migrations; append-only once released
│   │   ├── queries/      # SQL queries, the input to sqlc
│   │   └── sqlcdb/       # generated by sqlc
│   ├── fx/               # exchange rates: the Frankfurter client and month-end rules
│   ├── ledger/           # accounts, monthly records, depreciation, derived figures, net worth bridge
│   ├── report/           # metrics and chart data
│   ├── allocation/       # buckets, plans, drift and next month's split
│   └── weekly/           # the weekly investment ledger
└── frontend/
    ├── components.json   # shadcn/ui configuration
    ├── bindings/         # generated by Wails from the Go services
    └── src/
        ├── main.tsx      # entry: providers, Chinese locale, ledger:changed → refresh
        ├── index.css     # Tailwind entry and theme tokens
        ├── app/          # shell: layout, sidebar navigation, routes, providers
        ├── pages/        # one component per route: overview-page.tsx, monthly-page.tsx, trends-page.tsx, allocation-page.tsx, investment-page.tsx, accounts-page.tsx, account-detail-page.tsx, settings-page.tsx
        ├── components/   # app components, e.g. money-input.tsx, account-number-input.tsx
        │   └── ui/       # shadcn/ui components, added with its CLI and then owned by this project
        ├── hooks/        # React hooks
        └── lib/          # helpers: format, labels, errors, mask, utils
```

- A backend package owns one domain. Its Wails-facing service (`service.go`; `allocation` keeps it in `allocation.go`) only validates input, runs queries in a transaction and emits events. Calculations (the bridge, depreciation, conversion, allocation) are pure functions in their own files, so they are tested without a database.
- Dependencies point one way: `app` → domain packages (`ledger`, `fx`, `report`, `allocation`, `weekly`) → `store` and `money`. The `Period` type and its month arithmetic live in `fx`, so other domain packages import `fx` for them. No package imports `app`, and there are no cycles.
- Tests sit next to the code they test (`*_test.go`).

---

## 3. Technology Stack

### 3.1 Backend (Go)

| Purpose | Dependency | Rationale |
|---|---|---|
| Desktop framework | `github.com/wailsapp/wails/v3` | Go backend with a web UI. Generates TypeScript types from Go structs and supports single instance |
| SQLite driver | `modernc.org/sqlite` | Pure Go with no CGO, so Windows needs no gcc and builds stay simple |
| SQL layer | `sqlc` (code generation) | Plain SQL is easier to read and check than an ORM for the queries this app needs |
| Migrations | `github.com/pressly/goose/v3` | Migrations are embedded with `embed` and applied automatically at startup |
| Decimal arithmetic | `github.com/shopspring/decimal` | Parsing amounts, currency conversion, depreciation, returns |
| Export | `encoding/csv` | CSV export of accounts, monthly records, month totals, allocation and the weekly ledger from the settings page (2026-11-23) |
| Exchange rates | `net/http`, `encoding/json` | The Frankfurter client in `fx` (4.6) |
| Logging | `log/slog` | The standard library is sufficient |

### 3.2 Frontend

| Purpose | Choice |
|---|---|
| Framework | React 19 + TypeScript + Vite. `frontend/` follows the Wails v3 React template (`wails3 init -t react`, the TypeScript variant) |
| TypeScript | Pinned to exactly `5.9.3`, like every other frontend dependency. Upgrade only when the Wails template does |
| Components | shadcn/ui on Radix UI, styled with Tailwind CSS 4. Its CLI copies each component into `src/components/ui`, where the project owns and adapts it |
| Icons, toasts, theme | lucide-react, sonner; the theme lives in the app settings and is applied by `use-theme-setting` |
| Charts | Recharts through the shadcn/ui chart component, so charts share the theme's colors |
| Routing | React Router with hash history, because the app is served from embedded files |
| Server state | TanStack Query: every Go call runs through a query or a mutation, and the `ledger:changed` event invalidates the queries |
| Dates | dayjs with the zh-cn locale |
| Money display | `Intl.NumberFormat('zh-CN', { style: 'currency', currency: … })` |
| Tests | Vitest, for pure helpers such as formatting and masking |

### 3.3 Pinned versions (checked 2026-11-23)

Versions are exact, and at least seven days old when chosen.

**Go**

| Dependency | Version |
|---|---|
| Go toolchain | 1.27.3 (Wails v3 requires 1.26 or later) |
| github.com/wailsapp/wails/v3 | v3.1.0 |
| modernc.org/sqlite | v1.61.1 |
| sqlc | v1.31.1 |
| github.com/pressly/goose/v3 | v3.29.0 |
| github.com/shopspring/decimal | v1.6.0 |
| honnef.co/go/tools (staticcheck) | v0.8.2, a `tool` dependency in `go.mod`, run with `go tool staticcheck` |

**Frontend**

| Package | Version |
|---|---|
| @wailsio/runtime | 3.1.0 (always the same version as Wails; upgrade both together) |
| react / react-dom | 19.3.1 |
| react-router | 8.5.1 |
| @tanstack/react-query | 5.105.1 |
| radix-ui | 1.8.1 |
| tailwindcss / @tailwindcss/vite | 4.3.3 |
| class-variance-authority / clsx / tailwind-merge / tw-animate-css | 0.7.1 / 2.1.1 / 3.7.0 / 1.4.0 |
| lucide-react / sonner | 1.66.0 / 2.0.8 |
| recharts | 3.10.1 (added with the first chart) |
| dayjs | 1.11.23 |
| vite / @vitejs/plugin-react | 8.3.6 / 6.1.2 |
| typescript | 5.9.3 |
| @types/react / @types/react-dom / @types/node | 19.3.0 / 19.3.0 / 24.19.2 |
| shadcn (CLI, run with npx) | 4.23.0 |
| eslint / @eslint/js / typescript-eslint | 10.14.0 / 10.0.1 / 8.72.1 |
| eslint-plugin-react-hooks / eslint-plugin-react-refresh / globals | 7.1.1 / 0.5.7 / 17.14.0 |
| prettier / prettier-plugin-tailwindcss | 3.9.10 / 0.8.1 |
| vitest | 5.0.5 |

The shadcn CLI installs a component's packages at their latest versions. Re-pin them to this table afterwards.

---

## 4. Monthly Model

### 4.1 Monthly workflow

1. Open the month. The page lists the accounts open in that month (4.2) with whatever this month already holds; last month's balance is the input hint. Fixed assets already show this month's depreciated value, and jewellery and collectibles show last month's value carried forward.
2. Check the exchange rates for the foreign currencies in use. A currency without a stored rate for the month fetches its rate from Frankfurter when the month opens; a carried-over rate from the previous month is only the offline fallback and is labelled 沿用上月. Any rate can be edited, and 重新获取 refetches the ECB rates (4.6).
3. Enter each account's month-end balance in its own currency, as shown in the bank, brokerage or payment app. An empty field leaves the account missing; there is no copy-from-last-month button.
4. For each investment account except 个人养老金, enter the month's net contribution: 0 by default, or the account's regular monthly amount. For each money-market account, optionally enter the month's earnings as shown in its app. For the provident fund, enter only money moved between it and the user's other accounts, such as a mortgage offset (−) or a withdrawal (−); payroll contributions need no entry.
5. Save. The result block shows the change in net worth and the derived savings. Investment gains, depreciation, revaluation and the FX effect are derived for the bridge and the reports, but this block does not print them. Income is not entered (docs/12), so there is no spending figure and no savings rate: savings is whatever the bridge does not account for.

The first month only records the starting point; derived figures start with the second month. Any month can be corrected later, and every derived figure updates.

- **When to record**: the recommended habit is to record a month in the first days of the next one. Balances are what the apps show at that moment; for investments this can differ slightly from the true month-end value, which is acceptable. Exchange rates still come from the month's last working day (4.6).
- **Several sittings**: a month can be filled in over several sittings. Until every account open in it has a balance and every foreign currency has a rate, the month says 还差 N 个账户的余额、M 个币种的汇率 (a red dot marks the empty rows), and the result block stays hidden.
- **Continuous months**: the first month may be any past month, so older records can be entered. After it, no month can be skipped: a month can be opened or saved only from the month before the first recorded one to the month after the last, so older records are added one month at a time, and a forgotten month is entered by typing the previous month's balances again, its change then appearing in the following month. Future months cannot be entered. The monthly page opens on the month after the last recorded one, or on the current month if that comes first.

### 4.2 Asset categories and account types

Classification has two layers (docs/11). The **category** (`category`) is one of five and is derived from the account type, never stored separately. The **account type** (`account_type`) is the stored value, one of 28, and it is what the user picks when creating an account. The type decides how a balance moves; the category only decides where it is shown.

| Category | `category` | `account_type` | 中文 | Typical accounts | Kind | Month-end value |
|---|---|---|---|---|---|---|
| Liquid | `liquid` | `bank_current` | 银行活期 | Debit cards, savings accounts, brokerage cash | asset | Balance |
| | | `alipay` | 支付宝 | Alipay balance | asset | Balance |
| | | `wechat` | 微信 | WeChat Pay balance | asset | Balance |
| | | `money_market` | 货币基金 | Yu'e Bao, Lingqiantong, bank T+0 products, money market funds | asset | Balance, plus optional earnings |
| | | `liquid_other` | 其他 | Wallet cash and anything else on hand | asset | Balance |
| Investment | `investment` | `bank_wealth` | 银行理财 | R1–R2 wealth products, short-term bond funds | asset | Market value |
| | | `time_deposit` | 定期存款/大额存单 | Time deposits, CDs, government bonds | asset | Principal + accrued interest |
| | | `fund` | 基金 | Bond funds, index and equity funds, ETFs, REITs | asset | Market value |
| | | `stock` | 股票 | A-shares, Hong Kong and US stocks | asset | Market value |
| | | `pension_account` | 个人养老金账户 | The private-pension account and the products inside it | asset | Balance |
| | | `insurance` | 保险 | Endowment and annuity policies with a cash value | asset | Cash value from the insurer's app |
| | | `investment_other` | 其他 | Gold, crypto and others held for gain | asset | Market value |
| Fixed asset | `fixed_asset` | `property` | 房产 | Home, second home | asset | Automatic (4.4) |
| | | `vehicle` | 汽车 | Car | asset | Automatic (4.4) |
| | | `parking_space` | 车位 | Parking space | asset | Automatic (4.4) |
| | | `jewelry` | 金银珠宝 | Gold, jewellery, watches | asset | Manual valuation (4.4) |
| | | `collectible` | 收藏品 | Art, antiques, cards, coins | asset | Manual valuation (4.4) |
| | | `fixed_asset_other` | 其他 | Major appliances, furniture, electronics | asset | Automatic (4.4) |
| Receivable | `receivable` | `lent_out` | 借给他人的钱 | Money lent to friends and family | asset | Amount owed to the user |
| | | `housing_fund` | 公积金 | Housing provident fund | asset | Balance |
| | | `receivable_other` | 其他 | Pending reimbursements, deposits | asset | Amount owed to the user |
| Liability | `liability` | `credit_card` | 信用卡 | Credit cards | liability | Total owed at month end, including unbilled purchases |
| | | `huabei` | 花呗 | Huabei | liability | Total owed at month end |
| | | `baitiao` | 京东白条 | JD Baitiao | liability | Total owed at month end |
| | | `personal_loan` | 个人借款 | Borrowing from friends, consumer loans | liability | Remaining principal |
| | | `mortgage` | 房屋贷款 | Mortgage | liability | Remaining principal |
| | | `car_loan` | 汽车贷款 | Car loan | liability | Remaining principal |
| | | `liability_other` | 其他 | Other debts | liability | Remaining principal |

Type-specific behaviour:

- **Earnings** (本月收益, optional) belong to `money_market` only. Everyday payments come straight out of a money-market account, so a net contribution cannot be known; the user may instead enter the month's earnings from the app. They count as an investment gain and the rest of the change as cash flow. Left blank, earnings are 0 and the whole change counts as cash flow, which makes savings come out a few tens of yuan too high in a typical month.
- **Net contribution** (本月净投入, optional, default 0) belongs to the six investment types other than `pension_account`, and to `housing_fund`. It separates new money from gain, and for the provident fund it records money moved between that account and the user's other accounts, for example a mortgage offset (−) or a withdrawal (−). Payroll contributions need no entry.
- **Credit cards, Huabei and Baitiao** are valued at the total owed, not the statement balance, so purchases made since the last statement are already in the month's balance.
- **`housing_fund` is a receivable**, not a restricted asset: the money is owed to the user but cannot be spent now. It stays out of allocation (6.2) and out of liquid assets (5).
- The user chooses the granularity: one account per bank card, or one combined "stocks and funds" account.

Account rules, unchanged from v2.0:

- Every account has a `start_period`, the first month it appears on the monthly page, and once closed an `end_period`, its last month. Closing requires a balance of 0 in that month, or a disposal for a fixed asset. A month's page lists exactly the accounts whose range contains it, so a new account never shows up as missing in earlier months, and a closed one still shows in the months it existed.
- An account may carry a masked card or account number, to tell apart accounts at the same institution (9.10).
- An account without balances can be deleted; one with balances can only be closed. Its type can change while the category stays an asset or stays a liability, but not between asset and liability, and not to or from a fixed-asset type; derived figures are then recomputed.
- **The bucket is chosen by the user, per account** (6.2). It is no longer implied by the type: two accounts of the same type can sit in different buckets, and an account without a bucket stays out of allocation.

**Migrating an existing database.** None is needed: the app has never been released, so the database is rebuilt from the new schema rather than migrated (2026-11-18). The development copies under `bin\data` and `C:\Accountant\data` are recreated with a small one-off tool and checked row by row before replacing the old files, as docs/07 records. The initial schema is edited in place until a released build exists.

### 4.3 Currencies

- Each account has a currency (ISO 4217 code, default CNY). Its balances, net contributions, earnings and fixed-asset parameters are in that currency. The currency cannot change once the account has balances.
- An account has exactly one currency. An account that holds several, such as a Hong Kong or US brokerage, is recorded as one account in the currency its app totals it in; movements between the currencies inside it then count as investment gain, which is small between HKD and USD because they are pegged. To see each currency's FX effect, split it into one account per currency.
- Every period has a rate for each foreign currency in use: CNY per one unit, stored as a decimal string exactly as received or typed, for example `6.6713` (USD) or `0.00036857` (IDR). A fixed number of decimals would cut off small rates like the second. A month's derived figures need a rate for every foreign currency in use (8.3).
- Conversion: `CNY = amount × rate`, computed with decimal arithmetic and rounded half away from zero to the cent.
- Rates are the ECB reference rates published through Frankfurter (4.6). They are close to, but not the same as, the PBOC central parity (中间价); using one source consistently matters more than which one. Currencies the ECB does not publish, and any rate the user prefers, are entered manually.

### 4.4 Fixed assets and depreciation

A fixed asset is registered with its purchase price, purchase month, depreciation method and annual rate. Defaults, which the user can change per asset:

| `account_type` | Default method | Default annual rate | Value after 1 / 3 / 5 years |
|---|---|---|---|
| `vehicle` | Declining balance | 15 % | 85 % / 61 % / 44 % |
| `property` | Straight line | 2 % (about 50 years) | 98 % / 94 % / 90 % |
| `parking_space` | Straight line | 2 % | 98 % / 94 % / 90 % |
| `fixed_asset_other` | Straight line | 20 % (5 years) | 80 % / 40 % / 0 % |
| `jewelry` | None | — | Value carried over unchanged |
| `collectible` | None | — | Value carried over unchanged |

- **Jewellery and collectibles do not depreciate.** Their value comes from the user's own valuation, entered in the month it is re-appraised; between valuations each month carries the previous value forward, with zero depreciation and zero revaluation. This is the one exception to "fixed-asset values are recomputed from a base": for these two types the carried value *is* the record, and a later parameter change never rewrites it. Gold held purely for gain belongs in `investment_other` instead, because that type is part of allocation; `jewelry` is for pieces worn or kept, and it stays out of allocation.

- Values are computed in closed form from a base `(base_value, base_period)`, so no rounding error accumulates. Depreciation starts in the month after the base period. With `k` = months since the base period:
  - straight line: `value = max(0, base_value − round(base_value × rate × k / 12))`
  - declining balance: `value = round(base_value × (1 − rate)^(k / 12))`
- The base starts as (purchase price, purchase month). An asset bought before tracking began starts at its computed current value, which the user confirms or overrides.
- **Revaluation**: the user may set a fixed asset's value in any month, for example after an appraisal. The difference from the automatic value is revaluation, and the new value becomes the base.
- **Parameter changes** re-base at the previous month's value, so earlier months never change.
- **Disposal**: when an asset is sold or scrapped, the user enters the sale price, and the asset's `end_period` becomes that month. Its value becomes 0. The sale price minus that month's automatic value is revaluation, and the sale price itself is a transfer, because the money arrives in a cash account (4.5).
- **Corrections**: changing a fixed asset's value in an earlier month recomputes the automatic values of the months after it, up to the next manually set value.
- The value of every fixed asset is stored in `monthly_balances` when a month is saved (2.2, principle 3).

### 4.5 Derived figures

For period `p` and account `a` in currency `c`: balance `B`, net contribution `N` (investment and provident-fund accounts), earnings `E` (`money_market` only; blank = 0), rate `r` (`r = 1` for CNY), and CNY value `V = conv(B, r)`.

**Per account**, for accounts with a balance in both `p − 1` and `p`:
- Flow at this month's rate: `F = conv(B(p) − B(p−1), r(p))`
- FX effect: `X = V(p) − V(p−1) − F`. As a residual it also absorbs rounding, so the bridge always balances to the cent.
- Investment accounts (`category = investment`), except `pension_account`: gain `G = F − conv(N, r(p))`.
- `housing_fund` takes a net contribution `N`, which records money moved between the account and the user's other accounts, for example a mortgage offset (−) or a withdrawal (−). `max(F − conv(N, r(p)), 0)` is contribution income: payroll contributions and interest. `pension_account` has no net-contribution field; its whole positive change is contribution income. Either figure feeds no total.
- Money-market accounts (`money_market`): gain `G = conv(E, r(p))`; the rest of the change, `F − G`, is cash flow.
- Fixed assets: with `A(p)` this month's automatic value (4.4), depreciation is `D = conv(B(p−1) − A(p), r(p))` and revaluation `R = F + D`, which is 0 unless the value was set by hand. In a disposal month with sale price `S`, `R = conv(S − A(p), r(p))`, and `S` itself is a transfer to cash; otherwise the sale proceeds would count as savings. For `jewelry` and `collectible` there is no automatic value: `D = 0` and `R = F`, so a revaluation is the whole change.
- Liabilities (all seven liability types): a decrease is principal repaid and an increase is new borrowing. Both are transfers.

**An account's first month**: if it already existed (`opening_kind = 'existing'`), its value counts as newly tracked. If it was opened or bought this month with money from tracked accounts or a tracked loan (`'funded'`), its previous balance is taken as 0 and the rules above apply, so a new investment account's first-month gain is still separated out. A fixed asset's purchase month is a pure transfer, with no depreciation and no revaluation.

**Totals** (CNY; liabilities enter with a negative sign):

```
ΔNW      = NW(p) − NW(p−1)
Gain     = Σ investment and money-market G
Dep      = Σ fixed-asset D
Reval    = Σ fixed-asset R
FX       = Σ X
New      = Σ newly tracked V(p)
Savings  = ΔNW − Gain + Dep − Reval − FX − New
```

**Net worth bridge:** `ΔNW = Savings + Gain − Dep + Reval + FX + New`

Savings is a residual: the part of the change that no gain, depreciation, revaluation, exchange-rate effect or newly tracked account explains. Income is not recorded (docs/12), so there is no spending figure and no savings rate. The provident-fund figure above is still computed per account, but it feeds no total.

Worked example (all CNY, no foreign accounts): a debit card goes from 20,000 to 26,800, a credit card from 3,000 to 4,000 owed, an ETF from 50,000 to 56,200 with a net contribution of 5,000, and a car from 150,000 to its automatic value 147,982.21.

- ΔNW = 6,800 − 1,000 + 6,200 − 2,017.79 = 9,982.21
- Gain = 6,200 − 5,000 = 1,200; Dep = 2,017.79
- Savings = 9,982.21 − 1,200 + 2,017.79 = 10,800

**Checks.** The bridge balances to the cent by construction, because the FX effect is a residual. The mistake that shows up is a net contribution left out of an investment account: it counts as gain, so the month shows an unusually large gain and unusually small savings. Money moved between two tracked accounts cancels out in the totals, so it needs no entry.

### 4.6 Exchange rates (Frankfurter)

**Source.** Frankfurter (`https://api.frankfurter.dev/v1/`), a free API without keys that serves the European Central Bank's reference rates. The ECB publishes once per working day at about 16:00 CET (22:00–23:00 Beijing time), for 29 currencies besides CNY, including USD, HKD, JPY, EUR, GBP, SGD and AUD. `GET /v1/currencies` lists them.

**Request.** One request per foreign currency `X`, run concurrently:

```
GET https://api.frankfurter.dev/v1/{date}?from={X}&to=CNY
→ {"amount":1.0,"base":"USD","date":"2026-10-30","rates":{"CNY":6.6529}}
```

- A month that has ended: `{date}` is the month's last day. Frankfurter returns the rate of the last working day on or before it; for October 2026, whose last day is a Saturday, it returns 30 October.
- The current month: `{date}` is `latest`. The rate is provisional while the month is still running, and the page labels it 月中临时. Frankfurter answers 404 for future dates.
- The response `date` is stored as `rate_date` and shown next to the rate.
- Rates have five significant digits (`6.6713`, `0.042137`, `0.00036857`). Decode the JSON with `json.Number`, never `float64`, and store the string (4.3).
- Every response is validated: `base` equals `X`, `date` is not after the requested date, and the rate is positive.
- Each request has a 10-second timeout and reads at most 64 KB.
- Responses pass through a CDN that caches them for up to a day. A rate fetched within a day after the month ends can therefore be a working day old. Its date shows this, and 重新获取 fetches it again.

**Behaviour.**
- Opening a month fetches a rate for every foreign currency in use that has none stored for it, even when the previous month's rate stands in. Saved rates never change by themselves: 重新获取 fetches the ECB rates again, and a past month whose rate was fetched early offers 更新为月末汇率. A rate the user typed is never overwritten; the page reports how many were kept.
- The user can override any rate; its source then becomes `manual`.
- If a fetch fails (offline, timeout, HTTP error), the page carries the previous month's rate and labels it 沿用上月. With no previous rate, the user types one. Being offline is a normal state, not an error.
- Currencies the ECB does not publish (for example TWD and MOP; Frankfurter answers 404) are always entered manually.
- Requests carry only currency codes and dates, never amounts or account names.

**Proxy.** The client leaves proxying to Go's default transport: the `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` environment variables apply, and the Windows system proxy setting is not read. The app used to read the registry key and retry directly; that was removed on 2026-11-17 as it served no purpose. A network that only works through a local proxy needs `HTTPS_PROXY` set before the app starts.

**Interface.** The `fx` package hides Frankfurter behind a provider interface, so the monthly page only asks for "rates for period `p` and currencies `[…]`" and gets each rate with its date and source. Tests run against a local fake server.

### 4.7 Net worth views and the asset total

- **Asset total** (`asset_total`, 资产总览): every asset-side account on its own, **with liabilities left out** — the sum of the liquid, investment, fixed-asset and receivable categories. It answers "how much do I hold", as opposed to net worth, which answers "how much is mine". With the toggle below off it equals total assets.
- **Asset total without fixed assets** (`asset_total_ex_fixed_assets`, 资产总览·不计固定资产): the same sum with the five `fixed_asset`-category types left out. A switch on the overview (排除固定资产) chooses which of the two the headline shows; the switch is a view setting remembered in `settings`, not a change to any figure.
- **Total net worth**: all accounts, assets minus liabilities. The headline block shows it under the asset total, together with the debt-to-asset ratio.
- **Financial net worth**: net worth with fixed assets left out (property, vehicle, parking space, jewellery, collectible, fixed-asset other). Liabilities still count, so it can be negative while a mortgage is large. It is computed but not shown in any view (2026-11-23).
- **Investable assets**: see 6.2.

The debt-to-asset ratio divides by the asset total including fixed assets, whichever way the switch is set: the switch changes what is shown, not what is measured. Fixed-asset values are estimates, so progress is judged mainly by the asset total without fixed assets. The weekly investment ledger (6.3) is not one of these views and enters none of them.

---

## 5. Metrics

All metrics are in CNY.

| Metric | Formula | Reference value |
|---|---|---|
| Net worth change | ΔNW month on month; year on year is computed but not shown | Positive |
| Debt-to-asset ratio | Total liabilities / total assets · shown as a share of total assets, e.g. 0.65 % | ≤ 50 % |
| Investment ratio | Investment-category assets / net worth | ≥ 50 % |
| Investment return | Modified Dietz for the portfolio total: (V(p) − V(p−1) − C) / (V(p−1) + C / 2), with C = net contribution in CNY; chained monthly and annualized. Money-market accounts with earnings: E / average balance. In CNY, so foreign holdings include currency movements | The reference card compares the annualised figure with 3 % a year |
| Allocation drift | Σ \|actual weight − target weight\| / 2, against the active plan (6.2) | ≤ 5 percentage points |

Income is not recorded (docs/12), so there is no savings rate, no emergency coverage, no income volatility and no spending anomaly. What is left is measured from the balances alone.

The allocation page leads with ratios: the drift figure and each bucket's actual-versus-target share. It also shows each bucket's current, target and next-month amounts in yuan (6.2); there is no separate monthly split table.

Returns must exclude net contributions: computing (closing − opening) / opening would count newly deposited money as gains.

---

## 6. Allocation and the weekly ledger

### 6.2 Asset allocation

**Plans.** The user keeps several allocation plans and makes one active; the active plan is what the allocation page, the drift metric and next month's split use. A default set ships with the app — for example 稳健 40 / 40 / 20, 平衡 30 / 40 / 30 and 积极 20 / 30 / 50 for Stable / Defensive / Growth — and any plan's ratios can be edited or a new one added. Switching plans reads the same assets against a different intention at once, which is the point (docs/11, docs/12).

```
Financial assets (liquid + investment categories; excludes receivables, fixed assets and the weekly ledger)
 − Short-term liabilities in the Stable bucket's terms (credit cards, Huabei, Baitiao)
 = Allocation base → split by the active plan's ratios
```

There is no separate emergency fund and no living-expense reserve line. The `liquid` accounts hold both day-to-day spending money and the reserve, and the Stable ratio of the active plan says how much that should be, so a heavier Stable ratio is simply a more cautious plan. Receivables (including the provident fund), fixed assets and liabilities other than short-term ones stay outside the allocation because they cannot be re-split; a receivable becomes investable only when it is collected.

**Which accounts count.** An account counts when the user has given it a bucket. Only liquid and investment accounts are offered one. The bucket is chosen per account in the account form, and two accounts of the same type may sit in different buckets — a one-year deposit and a five-year one are both `time_deposit`, but the first is Stable and the second Defensive. Liquid accounts default to Stable and investment accounts default to Defensive; the user changes either.

**Rebalancing.** Drift is Σ |actual weight − target weight| / 2 (5). **Selling to rebalance is recommended only when drift exceeds the active plan's rebalance band, 5 percentage points by default.** Otherwise drift is corrected gradually with new money each month, which keeps trades and fees to a minimum.

**Worked example** (arithmetic corrected 2026-11-23)
- Given: cash ¥130,000, Defensive funds ¥80,000, equity ¥90,000, and a credit card balance of ¥5,000.
- Allocation base = 125,000 + 80,000 + 90,000 = **¥295,000**: the card comes off the cash. Actual: Stable 125,000 (42.37 %), Defensive 80,000 (27.12 %), Growth 90,000 (30.51 %). The cash is `money_market` or `bank_current` bucketed Stable; the ¥80,000 is `fund` bucketed Defensive and the ¥90,000 is `fund` or `stock` bucketed Growth. The type says nothing about the bucket; the user set all three.
- Under 积极 (20 / 30 / 50) the targets are ¥59,000 / ¥88,500 / ¥147,500 and drift is (22.37 + 2.88 + 19.49) / 2 = **22.37 points**: selling is recommended, moving about ¥66,000 out of cash/Stable, ¥8,500 of it to Defensive and ¥57,500 to Growth.
- Switch to 稳健 (40 / 40 / 20) and the targets become ¥118,000 / ¥118,000 / ¥59,000; drift is (2.37 + 12.88 + 10.51) / 2 = 12.88 points, still above the band, and the sales point the other way: out of Growth and into Defensive. Under a 40 / 30 / 30 plan the targets are ¥118,000 / ¥88,500 / ¥88,500, drift is (2.37 + 2.88 + 0.51) / 2 = 2.88 points, and no sale is made at all — next month's savings do the work.

**Drift colours** (2026-11-23): being over or under target is neither good nor bad news, so drift takes no red or green. A bucket whose drift is beyond the rebalance band is written in amber (`--warning`); inside the band it stays grey. The amount to invest next month carries no colour either.

**Investing the monthly savings.** Allocate savings S only to underweight buckets, without selling anything:

```
T      = sum of current bucket values + S
gap_i  = max(0, target_ratio_i × T − current_i)
put_i  = S × gap_i / Σgap
```

Σgap ≥ S always holds, so S is always fully allocated. When no bucket is overweight, the result lands exactly on target: continuing the 积极 example after the sale, the buckets sit at 59,000 / 88,500 / 147,500, and ¥8,000 of savings next month becomes ¥1,600 Stable, ¥2,400 Defensive and ¥4,000 Growth — the plan's ratios applied to the new money. Amounts are split in cents with the largest remainder method, so the total does not change. If savings are negative, the process runs in reverse and withdraws from overweight buckets.

Ratios are the user's own assumptions. The program only applies the rules and does the arithmetic.

### 6.3 Weekly investment ledger

An independent module for watching investments week by week. It answers "how is my investing doing" — what I put in, how much it gained, and what that works out to per year — and it deliberately feeds nothing else: its balances are not part of net worth, the allocation base, the metrics or any monthly figure (2026-11-18). The same money appears in both the monthly records and the ledger, and the two are allowed to differ.

**Its own accounts.** A ledger account (`ledger_accounts`) carries name, type, currency, optional note, opening amount and opening date. Its type is the ledger's own three-way classification — 活期 `liquid`, 稳健 `steady`, 成长 `growth` — and has no relation to account types (4.2) or buckets (6.2): the ledger is a separate system, and its three words are not the bucket's three.

**Seed and sync.** A ledger account can be created two ways:
- **From an existing account.** 从账户同步 lists the monthly accounts in the `investment` category (and `money_market`), lets the user pick several, and creates one ledger account for each, copying the name, currency and the latest month's balance as the opening amount, with the latest recorded month end as the opening date.
- **Typed fresh.** The name, type, currency and opening amount are entered by hand.

Sync is a **one-time copy**, not a live link: after creation the two records live independently, and a later monthly balance does not move the ledger's figures. Only the 从账户同步 dialog offers it; creating an investment account does not prompt for a sync (deferred, 2026-11-23). There is no automatic re-sync and no drift warning — divergence is expected (2026-11-18).

**The week.** Weeks are ISO weeks, Monday to Sunday, written `YYYY-Www` (`2026-W46`) and labelled 2026年第46周. An entry is keyed by (week, ledger account). A week's numbers may be filled in any time before or after that week ends; the page defaults to the current week.

**What the user enters.** Two figures and an optional note per ledger account per week:
- **转入 / 转出** (weekly inflow and outflow, default 0): money moved into or out of the account during the week.
- **当周收益** (weekly gain): the gain the app shows for the week, or the user's reading of it.

Nothing else is typed. Balance and return are derived:

```
opening      = previous week's closing, or the account's opening amount in its first week
net_inflow   = weekly_inflow − weekly_outflow
closing      = opening + net_inflow + weekly_gain
weekly_return= weekly_gain / (opening + net_inflow / 2)        (basis points)
             = 0 when the denominator is ≤ 0
```

`weekly_return` is the same cash-weighted form as the monthly Modified Dietz (5). The denominator uses half the net inflow, so money added mid-week is counted as if half of it had been invested for the week; with no flow it reduces to `gain / opening`.

**资金加权收益率 (money-weighted return, the chosen range).** The page applies Modified Dietz to the whole range:

```
V0 = the portfolio at the close of the week before the range, at that week's rate
F  = every week's net inflow at its own week's rate
V1 = the closing at the report week, at that week's rate
r  = (V1 − V0 − F) / (V0 + F/2)            (basis points)
```

An account whose first week is the range's first week belongs to `V0`; one that starts later contributes its opening to `F` at its start week, weighted as half a range instead of as if it had been invested all along. The figure is withheld when `V0 + F/2 ≤ 0`.

**年化收益率 (annualised return, XIRR).** Dated cash flows run from the first money to the report week: each account's opening is negative at its opening date (or its first recorded week's Monday), each week's net contribution is negative at that week's Sunday, and the final value is positive at the report week's Sunday; every amount is converted at its own week's rate. The solver finds the annual rate `r` with

```
Σ CFᵢ / (1 + r)^(daysᵢ / 365) = 0
```

and the page shows it once the first flow is at least 365 days back. It does not follow the range selector. A single date, no change of sign, or a root outside −100 % to +100000 % a year has no figure, and the page says so.

An account with a missing rate for any week it needs is left out whole — of the nine figures, the curve and both returns — and the page names it under 合计不含. Converting half an account would let a contribution slip into 累积收益 without entering 净投入.

**What the page shows.**
1. **This week**: each ledger account's opening, inflow, outflow, net inflow, gain, closing and weekly return in its own currency. The 期间数字 block is in CNY, converting every week's flows and balances at that week's rate, exactly as the curve does.
2. **累积收益曲线**: one combined chart in CNY, with four series over the weeks recorded, each week's flows converted at that week's rate and then accrued:
   - 资金投入 — cumulative inflow (dashed)
   - 资金转出 — cumulative outflow (dashed)
   - 净投入 — cumulative net inflow (inflow − outflow)
   - 总资产 — closing balance

   A static legend under the chart carries each series' value at the end of the range; 资金投入 and 净投入 can coincide, and the dashed line shows through the solid one. The end values equal the nine figures exactly, so 总资产 − 期初金额 − 净投入 = 累积收益 holds on the chart.
3. **每周收益**: one bar per week, red for a gain and green for a loss (the app-wide colour rule of section 7), so a bad week stands out without opening the curve.
4. **Period figures**: nine cells for the chosen range (this year, last 12 weeks, all): 期初金额, 总资产, 资金投入, 资金转出, 净投入, 累积收益 (= 总资产 − 期初金额 − 净投入), 资金加权收益率, 年化收益率 and 记录周数. Gains and returns are red for good news and green for bad (section 7); a figure with no value shows a dash, and a withheld annualised return says why.

**Currency.** A ledger account has one currency, stored like an account's. CNY conversion uses the `fx_rates` of the nearest month end at or before the week; a week with no rate yet reads the previous month's, as the monthly page does (4.6). The weekly figures themselves are never converted in storage.

**Not carried over.** The monthly page never reads the ledger, and the ledger never writes `monthly_balances`. A ledger account can be deleted with all its entries; the monthly account it was seeded from is untouched.

---
## 7. Charts

Charts use the shadcn/ui chart component, which wraps Recharts, except the asset flow, which is drawn as SVG. Their colors come from the theme's CSS variables (`--chart-1` … `--chart-6`), so they switch between light and dark mode with the rest of the UI. Every money tooltip uses the same formatter.

**Good and bad news** (2026-11-23): a figure that moved is coloured by what the movement means for the user, never by its sign, and the whole app follows the Chinese market's convention: red (`--positive`) is good news — more assets, net worth or gain, less debt — and green (`--negative`) is bad news. A status that is not a movement, such as a filled-in row or the active plan, uses `--success` and stays green.

| Page | Chart | Recharts |
|---|---|---|
| Overview | Headline block: total assets with its update date, net worth and debt ratio, with a 排除固定资产 toggle | — (numbers only) |
| | 相比上月末: 总资产, 总负债 and 净资产, then one bar per category (流动资金 / 固定资产 / 投资理财 / 应收款 / 负债) with its change, red for good news and green for bad | `BarChart`, one bar per category, 没有变化 for a flat one |
| | 钱从哪来，到哪去: net worth and liabilities on the left merging into 负债｜总资产, then the four asset categories, then the accounts inside each; a category's rows never overlap another's | Custom SVG (`components/flow-chart.tsx`, coordinates from `lib/flow-layout.ts`), not Recharts |
| | Net worth trend | `Area`, one line |
| | 资产构成 and 币种构成: one donut each | `PieChart` |
| Trends | 每月存下的钱, one bar per month | `ComposedChart` with one `Bar` |
| | 各类资产月度总额: one bar chart per category, one year at a time, axis not from zero | `BarChart` |
| Allocation | Target versus actual ratios per bucket; drift beyond the rebalance band in amber, otherwise grey (6.2); a table of current, target and next-month amounts | Ratio bars + table |
| Investment ledger | 累积收益曲线 (one combined line): 资金投入 and 资金转出 dashed, 净投入 and 总资产 solid, each week's flows converted at its own rate, with a legend carrying every series' value at the end of the range | `LineChart` |
| | 每周收益: one bar per week, red for a gain and green for a loss | `BarChart` |
| 参考指标 (a card at the foot of the allocation page) | 资产负债率, 投资占比 and 投资收益 next to their reference values, with a short note for each out-of-line figure; no score and no radar, because the app tracks net worth rather than grading the user | Table |

- **Depreciation and the FX effect are drawn nowhere.** They are derived for the bridge and the reports; the overview answers "where is my money and how did it move", and the category bars do that in one glance.
- **The structure page is gone.** Its two donuts live on the overview.
- **Legend colours**: every chart takes its colour from the category, so a type never gets two colours. In the fixed order 流动资金 / 固定资产 / 投资理财 / 应收款 / 负债 the tokens are `--chart-5`, `--chart-6`, `--chart-3`, `--chart-2`, `--chart-4`; a type inside a category is a lighter or darker step of that category's hue. There is one colour table (`CATEGORY_COLORS` in `lib/labels.ts`).

---

## 8. Data Model

### 8.1 Core schema

There is one schema file, `00001_initial_schema.sql`; every table below is created by it.

```sql
-- Settings: auto-backup retention, theme, the overview's switch, …
CREATE TABLE settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

-- Allocation buckets: 稳定 / 抗险 / 成长, seeded; not renamed from the UI
CREATE TABLE buckets (
  id                 INTEGER PRIMARY KEY,
  name               TEXT    NOT NULL UNIQUE,
  expected_return_bp INTEGER,                    -- reserved; nothing reads it since projections were dropped (2026-11-23)
  color              TEXT
);

-- Accounts: every asset and liability
CREATE TABLE accounts (
  id                   INTEGER PRIMARY KEY,
  name                 TEXT    NOT NULL,             -- e.g. CMB debit card / Yu'e Bao / CSI 300 ETF / Mortgage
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
  opening_kind         TEXT    NOT NULL DEFAULT 'existing'
                               CHECK (opening_kind IN ('existing', 'funded')),  -- see 4.5
  start_period         TEXT    NOT NULL,             -- first month on the monthly page, 'YYYY-MM'
  end_period           TEXT,                         -- last month, set when the account is closed; NULL = active
  bucket_id            INTEGER REFERENCES buckets(id), -- chosen by the user; only liquid and investment accounts take one; NULL = excluded
  institution          TEXT,
  account_no_masked    TEXT,                         -- '6225****1234' or '****1234'; never the full number (9.10)
  default_contribution INTEGER,                      -- investment and provident-fund accounts: regular monthly net contribution, e.g. a monthly provident-fund mortgage offset (negative)
  annual_rate_bp       INTEGER,                      -- liability accounts: interest rate, optional; stored, not used in a calculation
  purchase_price       INTEGER,                      -- ↓ fixed assets (4.4)
  purchase_period      TEXT,                         -- 'YYYY-MM'
  depreciation_method  TEXT CHECK (depreciation_method IN ('straight_line', 'declining_balance')),
  depreciation_rate_bp INTEGER,                      -- 15 % p.a. = 1500
  base_value           INTEGER,                      -- current depreciation base
  base_period          TEXT,
  note                 TEXT,
  created_at           TEXT    NOT NULL DEFAULT (datetime('now', 'localtime')),
  updated_at           TEXT    NOT NULL DEFAULT (datetime('now', 'localtime'))
);

-- Month-end balances: one row per account per month
CREATE TABLE monthly_balances (
  period           TEXT    NOT NULL,               -- 'YYYY-MM'
  account_id       INTEGER NOT NULL REFERENCES accounts(id),
  balance          INTEGER NOT NULL,               -- hundredths of the account's currency; liabilities as positive amounts owed
  net_contribution INTEGER,                        -- investment and provident-fund accounts (4.5); negative = money taken out
  earnings         INTEGER,                        -- money_market accounts only: the month's earnings (本月收益); NULL = 0
  balance_source   TEXT    NOT NULL DEFAULT 'manual'
                           CHECK (balance_source IN ('manual', 'depreciation', 'revaluation', 'disposal')),
  disposal_price   INTEGER,                        -- fixed assets with balance_source = 'disposal'
  as_of            TEXT,                           -- 'YYYY-MM-DD'; the day the figure was read
  note             TEXT,
  PRIMARY KEY (period, account_id)
);

-- Month-end exchange rates (M1): CNY per one unit of the currency
CREATE TABLE fx_rates (
  period     TEXT NOT NULL,
  currency   TEXT NOT NULL,
  rate       TEXT NOT NULL,                         -- decimal string, e.g. '6.6713'; positive, validated in Go
  source     TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'frankfurter')),
  rate_date  TEXT,                                  -- frankfurter: the ECB date of the rate, 'YYYY-MM-DD'
  fetched_at TEXT,                                  -- frankfurter: local time of the fetch; before the month ended = provisional
  PRIMARY KEY (period, currency)
);

-- Allocation plans (M3): several named plans, one active
CREATE TABLE allocation_plans (
  id                INTEGER PRIMARY KEY,
  name              TEXT    NOT NULL,
  is_active         INTEGER NOT NULL DEFAULT 0,         -- exactly one plan is active; enforced by a partial unique index
  rebalance_band_bp INTEGER NOT NULL DEFAULT 500        -- recommend selling only when drift exceeds 5 points
);

CREATE TABLE allocation_targets (
  allocation_plan_id INTEGER NOT NULL REFERENCES allocation_plans(id) ON DELETE CASCADE,
  bucket_id          INTEGER NOT NULL REFERENCES buckets(id),
  ratio_bp           INTEGER NOT NULL CHECK (ratio_bp BETWEEN 0 AND 10000),  -- must total 10000 per plan; validated in the service layer
  PRIMARY KEY (allocation_plan_id, bucket_id)
);

-- Weekly investment ledger: its own accounts, and one entry per week each.
-- Nothing here is read by the monthly records, net worth or allocation (6.3).
CREATE TABLE ledger_accounts (
  id            INTEGER PRIMARY KEY,
  name          TEXT    NOT NULL CHECK (length(trim(name)) > 0),
  ledger_type   TEXT    NOT NULL CHECK (ledger_type IN ('liquid', 'steady', 'growth')),  -- 活期 / 稳健 / 成长
  currency      TEXT    NOT NULL DEFAULT 'CNY' CHECK (currency GLOB '[A-Z][A-Z][A-Z]'),
  opening_amount INTEGER NOT NULL DEFAULT 0,       -- hundredths of `currency`; the balance when tracking starts
  opening_date  TEXT,                              -- 'YYYY-MM-DD'; becomes OpeningWeek, where the chain and the 'all' range start
  source_account_id INTEGER REFERENCES accounts(id), -- set when seeded by 从账户同步; NULL when typed fresh
  note          TEXT,
  sort_order    INTEGER NOT NULL DEFAULT 0,
  is_archived   INTEGER NOT NULL DEFAULT 0 CHECK (is_archived IN (0, 1)), -- reserved; nothing sets it yet (2026-11-23)
  created_at    TEXT    NOT NULL DEFAULT (datetime('now', 'localtime')),
  updated_at    TEXT    NOT NULL DEFAULT (datetime('now', 'localtime'))
);

CREATE TABLE ledger_entries (
  ledger_account_id INTEGER NOT NULL REFERENCES ledger_accounts(id) ON DELETE CASCADE,
  week              TEXT    NOT NULL CHECK (week GLOB '[0-9][0-9][0-9][0-9]-W[0-5][0-9]'),  -- ISO week, e.g. '2026-W46'
  inflow            INTEGER NOT NULL DEFAULT 0,    -- 本周转入
  outflow           INTEGER NOT NULL DEFAULT 0,    -- 本周转出
  gain              INTEGER NOT NULL DEFAULT 0,    -- 本周收益
  note              TEXT,
  PRIMARY KEY (ledger_account_id, week)
);
CREATE INDEX idx_ledger_entries_week ON ledger_entries(week);
```

- `ledger_entries` stores only what the user typed. Opening, closing, net inflow, weekly return and the annualised figure are derived (6.3) and never stored.
- The ledger's three types are its own; they are deliberately not the allocation buckets, and no foreign key is shared with `buckets`.

### 8.2 Auxiliary tables

There are none: 8.1 lists the whole schema. Forecasts, projections and goals were dropped on 2026-11-23, so no `goals` table exists.

### 8.3 Computation rules

- Derived figures follow 4.5 and are computed on demand, never stored.
- Fixed-asset values follow 4.4 and are written to `monthly_balances` when a month is saved, with `balance_source` showing where each value came from. `jewelry` and `collectible` are carried forward month to month with `balance_source = 'manual'` unless the user re-values them (implemented 2026-11-23).
- A month's derived figures are shown once every account open in that month has a balance, and every foreign currency in use has a rate.
- The weekly ledger's derived figures follow 6.3, are computed on demand, and never appear in `monthly_balances` or any monthly total.
- A ledger entry may be written for a week that has not ended yet; its figures are then provisional in the same way a month's provisional rate is, and nothing is recomputed when the week closes.
- The migrations add CHECK constraints (enum values, period, week and currency formats) as a safety net. The services validate first and return Chinese messages.

---

## 9. Engineering Conventions

1. **Money**: the frontend sends amounts to Go as strings, and Go parses them into hundredths of the currency unit with `decimal`. Every currency uses two decimal places in storage. The frontend never adds, subtracts or converts money; Go returns CNY totals ready to display.
   - Money columns are INTEGER, never REAL or DECIMAL/NUMERIC. SQLite has no exact decimal type and stores such values as binary floating point: a `DECIMAL(18,2)` column holds a `real`, and 100.00 − 100.10 comes out as −0.09999999999999432 instead of −0.10. An int64 holds about 9.2 × 10^16 yuan, and `money.Parse` caps a single amount at 10^13 yuan, so sums cannot overflow.
   - Calculations that need more than two decimals (exchange rates, depreciation, ratios) run in `decimal` and round to the cent only at the end.
2. **SQLite settings**:
   - `foreign_keys` is off by default and must be enabled on every connection.
   - Use `db.SetMaxOpenConns(1)` for this single-user desktop app to avoid `database is locked`.
   - modernc DSN: the absolute database path followed by the pragmas, with **no** `file:` prefix:
     `<folder>\data\accountant.db?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)`.
     With a `file:` prefix the driver passes the whole string to SQLite as a URI, where `%` and `#` in a Windows path are special. Without the prefix, the driver opens the path as written and applies the pragmas itself.
   - After opening, check that `PRAGMA foreign_keys` returns 1 and `PRAGMA journal_mode` returns `wal`, and refuse to start otherwise.
   - sqlc types a bare `SUM()` as a float. Wrap every money sum in `CAST(… AS INTEGER)`, and use `CAST(COALESCE(SUM(x), 0) AS INTEGER)` when the rows can be empty.
3. **Dates**: frontend and backend exchange `YYYY-MM-DD` or `YYYY-MM` strings. Do not expose `time.Time` through Wails bindings.
4. **Wails v3 services and events**:
   - Write backend logic as services. Register each one with `application.NewService(…)`; its exported methods become callable from the frontend.
   - Generate TypeScript bindings with `wails3 generate bindings`; Go structs become TypeScript types. Expose only structures made of int64, string, bool and slices. `decimal` values never leave Go.
   - After data changes, notify the frontend with `app.Event.Emit("ledger:changed", period)` so charts refresh. Register the event first with `application.RegisterEvent[string]("ledger:changed")`, so the generator produces a typed frontend API.
   - Enable single instance, keyed on the program folder (a hash of its path), so two windows never write to the same database file. Copies in different folders have separate databases and may run side by side.
   - Do not embed third-party web pages or iframes: in Wails v3, iframes can also call bound Go methods.
   - Keep WebView2's general autofill and password autosave off (`GeneralAutofillEnabled` and `PasswordAutosaveEnabled` in `WindowsWindow`, false by default in Wails v3.1.0, set explicitly anyway), so the browser engine never stores what the user types in `cache\`.
   - Set `ErrorHandler` in `application.Options`. Every error is logged. Wails' fatal errors (`FatalError`, which includes panics) are also shown in a Chinese message box before the program exits. Without the handler these go to a console that release builds do not have, and the program simply disappears.
   - WebView2 start-up failures never reach `ErrorHandler` in Wails v3.1.0: the WebView2 library resets its error callback while cleaning up the failed start, then writes `[WebView2 Error] …` through Go's standard `log` package and exits. Route the standard log into the app log, and show the Chinese message box when that line appears. Recheck this after every Wails upgrade (item 7).
5. **Storage, backup and restore (portable layout)**:
   - The program runs from any writable folder on a local disk and keeps its data next to itself:
     ```
     <folder>\
     ├── accountant.exe
     ├── data\accountant.db       (plus accountant.db-wal and -shm while the app runs)
     ├── data\accountant.log
     ├── backup\accountant-YYYYMMDD-HHMMSS-<manual|auto>.db
     ├── export\accountant-export-YYYYMMDD-HHMMSS\   (CSV exports; safe to delete)
     └── cache\                   (WebView2's browser profile; disposable)
     ```
   - Resolve the folder from `os.Executable()`, never from the current working directory, which depends on how the program was launched.
   - At startup, create `data\`, `backup\`, `export\` and `cache\` if they are missing and check that the folder is writable. If it is not (for example, under `C:\Program Files`), show a message box in Chinese that explains where to move the program, log the error and exit.
   - Point WebView2's user data folder (`WebviewUserDataPath`) at `cache\`. Nothing is then written to `%APPDATA%`, and copies in different folders never share a browser profile: WebView2 refuses to share one between processes started with different settings, and the later process exits.
   - Close the database on shutdown, so SQLite merges the WAL and removes the `-wal` and `-shm` files. A closed app leaves one complete `accountant.db`, which is safe to copy.
   - Do not put the folder on a network drive or in a cloud-synced folder: WAL mode needs a local disk, and sync tools can copy the file in the middle of a write.
   - **Backups** are written with `VACUUM INTO`, which makes a consistent copy while the app is running. Each new backup is opened and checked with `PRAGMA quick_check`. A copy that fails the check is deleted and the error is reported. Backups are made:
     - when the user clicks 立即备份 (`manual`; kept until the user deletes them);
     - before the day's first change to accounts or monthly data (`auto`), so the state before that day's changes can be restored. A backup that fails is logged and does not stop the change;
     - before pending migrations run on an existing database (`auto`);
     - before a restore (`auto`).

     Only the newest N `auto` backups are kept (default 12; 1–999, stored in `settings`). Pruning never deletes the backup that is being restored.
   - **Restore**: the user picks a backup and confirms. The app copies it to `data\accountant.db.restoring` and runs the migrations on that copy, which upgrades an older backup. A backup made by a newer version of the program is refused, and a copy that fails `PRAGMA quick_check` is discarded. Up to this point nothing has changed, and the file in `backup\` stays as it was. Then, while no save can run, the app writes an `auto` backup of the current database, closes it, deletes its `-wal` and `-shm`, renames the prepared copy to `data\accountant.db` and reopens it. If that fails, the current database is put back from the backup just made, so the app never runs without one. Finally it emits `ledger:changed` so every view reloads.
   - At startup, a database written by a newer version of the program is refused with a message in Chinese, instead of being opened by a program that does not know its schema.
   - A button opens `backup\` in Explorer, so the user can copy backups to another disk.
6. **Tests**: table-driven unit tests for the net worth bridge (including foreign currencies, money-market earnings, newly tracked and funded accounts, and disposals), the savings residual, depreciation (both methods, re-basing, disposal, and the no-depreciation types), the account-type → category mapping and the per-type behaviour flags (earnings, net contribution), currency conversion and rounding, the Frankfurter client (month-end and current-month requests, validation and failures, against a fake server), Modified Dietz, the allocation algorithm, ISO week arithmetic (including the year-boundary weeks 2026-W53 and 2027-W01), the ledger's opening → closing chain, its cash-weighted weekly return and its chained annualised return (including a week with no entry, a zero opening balance and a negative gain).
7. **Version pinning**: Wails v3 ships a new minor version every week. Pin exact versions of Wails in `go.mod` and of `@wailsio/runtime` in `package.json`, upgrade both together, and rerun the tests from item 6 after every upgrade.
8. **Simplified Chinese UI (zh-CN)**:
   - Set the Chinese locale everywhere:
     - HTML: `<html lang="zh-CN">`.
     - shadcn/ui components contain no built-in text, so every label, placeholder and empty state is written in Chinese in the project's code.
     - dayjs: `dayjs.locale('zh-cn')`.
   - Format money with `Intl.NumberFormat('zh-CN', …)` and show periods in Chinese, e.g. `2026年11月`. Foreign amounts show their own currency symbol next to the CNY equivalent.
   - Enum values (`account_type`, `balance_source`, `ledger_type`, currency codes) stay in English in code and in the database. Map them to Chinese labels in one frontend module. Only Simplified Chinese is required, so no i18n framework is needed.
   - Seed data uses Chinese names, for example the default buckets 稳定, 抗险 and 成长.
   - Validation and error messages that Go services return to the user are written in Simplified Chinese.
   - Use one font stack for the whole app, with Microsoft YaHei for Windows; charts inherit it from CSS.
9. **Network**: only the `fx` package may use the network, and only to call Frankfurter over HTTPS (4.6). Everything else works offline.
10. **Account numbers**: the optional `account_no_masked` exists only to tell apart accounts at the same institution, and the full number is never kept.
    - Masking happens in the frontend while the number is typed or pasted, so the full number never reaches Go, the logs or the database (Wails logs call arguments at debug level). This is a deliberate exception to principle 1 in 2.2.
    - Spaces and hyphens are ignored. Digits, letters and `*` are accepted, so a number copied in masked form from a bank app also works.
    - Twelve characters or more keep the first 4 and the last 4 (`6225****1234`). Shorter numbers, or numbers whose first four contain `*`, keep only the last 4 (`****1234`): the first digits of a short number would reveal most of it. The last four must be digits or letters, and fewer than four characters are rejected.
    - Go accepts only the masked form, `^([0-9A-Za-z]{4})?\*{4}[0-9A-Za-z]{4}$`, and rejects anything else.
    - The input sets `autocomplete="off"`. The UI shows `6225 **** 1234`, or 尾号 1234 when there is no prefix.
11. **Naming**: one concept has one name in every layer, taken from the Identifier column of the glossary (1.5) and written in each layer's style. Names that drift are renamed rather than given exceptions.

    | Layer | Style | Example |
    |---|---|---|
    | SQL tables | `snake_case`, plural | `accounts`, `monthly_balances`, `ledger_entries` |
    | SQL columns, enum values, settings keys | `snake_case` | `start_period`, `net_contribution`; `money_market`, `credit_card` |
    | Foreign keys, booleans | referenced table in the singular + `_id`; `is_` prefix | `account_id`, `ledger_account_id`; `is_active` |
    | Go packages | one lowercase word | `ledger`, `fx`, `money`, `weekly` |
    | Go identifiers | `PascalCase` exported, `camelCase` unexported; initialisms in one case; no repeat of the package name | `ledger.Account`, `AccountID`, `fx.Rate`, `startPeriod` |
    | Go enum constants | typed, with the type name as prefix | `TypeBankCurrent`, `CategoryLiquid`, `OpeningKindFunded`, `BackupKindManual` |
    | Go files | `snake_case`, with platform and build suffixes | `depreciation.go`, `errorbox_windows.go` |
    | JSON and TypeScript fields | `camelCase`, initialisms written as words | `startPeriod`, `accountId`, `annualRateBp` |
    | Frontend files and folders | `kebab-case` | `monthly-page.tsx`, `use-ledger-changed.ts`, `components/ui/dropdown-menu.tsx` |
    | React components, TypeScript types | `PascalCase`; route components end in `Page` | `MonthlyPage`, `MoneyInput`, `AccountRow` |
    | React hooks | `use` + `PascalCase` | `useLedgerChanged` |
    | TypeScript constants | `UPPER_SNAKE_CASE` | `CATEGORY_ORDER` |
    | Events | `domain:action` | `ledger:changed` |
    | Migrations | five-digit number + description | `00001_initial_schema.sql` |
    | Indexes | `idx_` + table + columns | `idx_monthly_balances_account_id_period` |
    | sqlc queries | verb + noun | `ListAccounts`, `UpsertBalance` |

    - Units are part of the name. Money is an `int64` of hundredths of the account's currency and has no suffix (`balance`). A CNY amount ends in `_cny` / `CNY` (`balance_cny`, `BalanceCNY`). Basis points end in `_bp`, months in `_period`, dates in `_date` and timestamps in `_at`.
    - Code, identifiers, comments, logs and commit messages are in English. UI text, and the error messages Go returns to the user, are in Simplified Chinese.
    - Every exported Go identifier has a doc comment.
    - Frontend imports use the `@/` alias for `src/`. Prettier formats with no semicolons and double quotes, as in the shadcn/ui source.
    - `wails3 task check` runs every check and must pass before each hand-over: `gofmt`, `go vet` (with and without the `production` tag), `staticcheck`, the Go tests, `tsc`, ESLint (`typescript-eslint` with naming rules, `eslint-plugin-react-hooks`), Prettier (with `prettier-plugin-tailwindcss`, which keeps class lists in a fixed order) and the Vitest tests. `wails3 task fmt` applies both formatters.

---

## 10. Development Environment

### 10.1 Prerequisites

| Tool | Version | Notes |
|---|---|---|
| Go | 1.27.3 | Wails v3 requires 1.26 or later. `go.mod` pins 1.27.3, and Go downloads it automatically when an older 1.27 is installed |
| Node.js | 22.12+ or 24 (LTS) | Required by Vitest 5. Vite 8 alone would accept 20.19+ |
| WebView2 Runtime | — | Preinstalled on Windows 11 |
| Wails CLI (`wails3`) | v3.1.0 | Same version as the Go module and `@wailsio/runtime` |
| sqlc CLI | v1.31.1 | `go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1` builds without CGO |

### 10.2 Project setup

```powershell
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
wails3 doctor                     # check the toolchain
# wails3 init always creates <dir>\<name> and refuses a folder that is not empty, so generate the
# project in an empty temporary folder, then move everything (including dotfiles) into the repository root.
wails3 init -n accountant -t react -mod accountant -d $env:TEMP\wails-init   # React + TypeScript template

# Go dependencies and tools
go get modernc.org/sqlite@v1.61.1 github.com/pressly/goose/v3@v3.29.0 github.com/shopspring/decimal@v1.6.0
go get -tool honnef.co/go/tools/cmd/staticcheck@v0.8.2

# Frontend: dependencies at the exact versions in 3.3, then shadcn/ui
cd frontend
npm install --save-exact react@19.3.1 react-dom@19.3.1 react-router@8.5.1 @tanstack/react-query@5.105.1 dayjs@1.11.23
npm install --save-exact --save-dev tailwindcss@4.3.3 @tailwindcss/vite@4.3.3 @types/node@24.19.2   # and the rest of 3.3
npx shadcn@4.23.0 init --template vite --base radix
npx shadcn@4.23.0 add sidebar card sonner   # then re-pin what the CLI installed
cd ..

wails3 dev                        # live development with hot reload
```

After `wails3 init`:
- In `frontend/package.json`, replace the template's version ranges with exact versions (for example, `react` `^18.2.0` → `19.3.1`, `typescript` `~5.9.3` → `5.9.3`).
- The template pins `@wailsio/runtime` to the CLI's version. Keep it equal to the Wails version in `go.mod`.
- `wails3 init` writes the product information to `build/windows/info.json` but leaves placeholders in `build/config.yml`. Copy it there too, or the next `wails3 task common:update:build-assets` overwrites it.

Build with `wails3 build`; the release program is `bin\accountant.exe`. The app ships as that single file in a portable folder (see 9.5), with no installer. Wails' stock NSIS installer does not fit this layout: by default it installs into `C:\Program Files`, which the program cannot write to, and its uninstaller deletes the whole program folder, including `data\` and `backup\`.

---

## 11. Milestones

| # | Milestone | Scope | Done when |
|---|---|---|---|
| M1 | Monthly records | The React + shadcn/ui shell with sidebar navigation; accounts under the 28-type taxonomy, any currency, fixed-asset parameters; exchange rates from Frankfurter, with manual override and offline fallback; the monthly page (balances, net contributions, money-market earnings, automatic depreciation, revaluation and disposal); derived figures and the bridge; backup, restore and settings | A month can be entered with accounts in at least two currencies; month-end and current-month rates are fetched automatically, and the app stays usable offline; savings, gains, FX effect and depreciation match the unit tests; fixed assets depreciate without input; a backup can be restored |
| M2 | Reports | The metrics in section 5 and the charts in section 7 except the ledger's | Every metric and chart is computed from the monthly records |
| M3 | Allocation (done 2026-11-23) | Buckets per account, plans, drift and next month's split; ratios with drift beyond the band in amber | Unit tests reproduce the worked example in 6.2 exactly |
| M4 | Export (done 2026-11-23) | CSV export from the settings page, next to the backups: 账户, 月度记录, 每月汇总, 配置目标, 配置现状, 投资记账账户, 投资记账每周 | The files open in Excel with Chinese headers and match the stored months |
| M5 | Weekly investment ledger | Its own accounts (typed fresh or seeded from investment accounts), ISO-week entries of inflow, outflow and gain, derived opening/closing/return, the cumulative curve, the weekly bars and the nine period figures (6.3) | A ledger account seeded from a monthly account keeps its own figures after the monthly balance changes; the range Modified Dietz, the XIRR figure (withheld under 365 days) and the missing-rate exclusion match the unit tests; the page shows the four-series curve with its end values and the nine period figures; nothing in it changes net worth |


---

## Appendix A. Reference Projects

- **Wealthfolio** (Tauri, AGPL-3.0): the closest match in features (net worth tracking, ratio-based rebalancing). Use it as a reference for feature design only; do not copy its code.
