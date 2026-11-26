# 投资记账：收益率与曲线重做 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把投资记账页的收益率换成「区间 Modified Dietz + 从第一笔起算的 XIRR 年化」，并把累积收益曲线改成四条都能读出来的线（资金投入、资金转出、净投入、总资产），九个数字与图例末值完全一致。

**Architecture:** 后端仍只在读取时派生一切，不写任何派生值、不改表。`internal/weekly` 里新增 `PeriodReturn`（区间 Dietz）与 `XIRR`（按日期折现的求解器）；`Report` 新增 `Returns`、`ExcludedAccounts`，页面合计改为每次现金流按当周汇率折算后累加，缺汇率的账户整体排除。前端只改投资记账页：九个数字、图例带末值、可重合的两条线用虚线、Y 轴把 0 留在画面内。

**Tech Stack:** Go 1.2x + `shopspring/decimal`（金额与比率），Wails v3 绑定，React 19 + Recharts 3 + Vitest。

**Spec:** `docs/superpowers/specs/2026-11-25-investment-returns-and-curve-design.md`

## Global Constraints

- **不做任何 git 提交**（用户 2026-11-16 的明确要求）。所有改动留在工作区，提交要用户点头。
- 金额一律 `int64` 百分之一单位（分），比率一律 `int64` 基点（1 bp = 0.01 %），四舍五入远离零。
- 除 XIRR 求解器内部外，不使用 `float64` 做金额运算；求解器里也只在把分转成浮点求根时用。
- 面向用户的文字、错误信息用中文；代码注释用简短英文，不写日期历史、不引用规格/文档编号。
- Go 接口变化后重新生成绑定：`wails3 task common:generate:bindings`；`frontend/bindings/` 永不手改。
- 改代码的每一块结束都要跑 `go test ./internal/...`；全部完成后跑 `wails3 task check` 必须通过。
- 不动图标、其它页面的图表（总览、趋势、配置、每周收益柱状图）、月度页面、表结构、导出。
- 投资记账仍然只读自己的两张表；不读不写 `monthly_balances` 或任何月度数据。
- 测试沿用现有约定：`package weekly_test`、`yuan()` 辅助函数、表驱动。

## Review Focus

按「最可能咬到用户」排序，每条都在所属任务里有测试：

1. **图例末值与九个数字对不上**（外币账户按两种口径折算）→ Task 3 的「两个汇率」测试 + Task 4 的图例直接读九个数字同一组值。
2. **年化在不满一年时出现、或随区间变化** → Task 3 的 364/365 天边界测试和区间不变性测试。
3. **缺汇率时悄悄少算一笔钱**（累积收益吸收掉一笔没进净投入的流入）→ Task 3 的整体排除测试与恒等式断言。
4. **区间中途新加的账户把区间收益率压低** → Task 3 的中途账户测试（100 bp vs 字面口径 75 bp）。
5. **报告周之后才开始的账户混进合计** → Task 3 的未来账户测试。

---

### Task 1: 区间 Modified Dietz（`PeriodReturn`）

**Files:**
- Modify: `internal/weekly/return.go`
- Test: `internal/weekly/return_test.go`

**Interfaces:**
- Produces: `func PeriodReturn(opening, closing, netInflow int64) (int64, bool)` —— 区间收益率（基点）；分母 `opening + netInflow/2 ≤ 0`、或超过 `maxRatioBP`（1000 倍）时第二个返回值为 false。参数都是百分之一单位。

- [ ] **Step 1: 写失败测试**

在 `return_test.go` 追加（保留现有 `TestClosing`、`TestWeeklyReturn`）：

```go
func TestPeriodReturn(t *testing.T) {
	tests := []struct {
		name      string
		opening   int64
		closing   int64
		netInflow int64
		want      int64
		wantOK    bool
	}{
		// (12,120 − 10,000 − 2,000) / (10,000 + 1,000) = 1.09 %.
		{name: "docs example with an inflow", opening: yuan(10_000), closing: yuan(12_120), netInflow: yuan(2_000), want: 109, wantOK: true},
		{name: "no flow reduces to gain over opening", opening: yuan(10_000), closing: yuan(10_120), netInflow: 0, want: 120, wantOK: true},
		// 90 / (10,000 − 1,000) = 1.00 %.
		{name: "an outflow lowers the base", opening: yuan(10_000), closing: yuan(8_090), netInflow: -yuan(2_000), want: 100, wantOK: true},
		{name: "a loss is negative", opening: yuan(10_000), closing: yuan(9_000), netInflow: 0, want: -1000, wantOK: true},
		{name: "no money at work", opening: 0, closing: 0, netInflow: 0, want: 0, wantOK: false},
		{name: "a negative base is not a rate", opening: -yuan(100), closing: -yuan(90), netInflow: 0, want: 0, wantOK: false},
		// 1 cent over 200 yuan is 0.5 bp, which rounds half away from zero.
		{name: "rounding is half away from zero", opening: yuan(200), closing: yuan(200) + 1, netInflow: 0, want: 1, wantOK: true},
		// A ratio past 1000 times the money at work is a data error.
		{name: "a wild ratio is refused", opening: 100, closing: 10_000_100, netInflow: 0, want: 0, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := weekly.PeriodReturn(tt.opening, tt.closing, tt.netInflow)
			if ok != tt.wantOK || got != tt.want {
				t.Fatalf("PeriodReturn(%d, %d, %d) = %d (ok=%v), want %d (ok=%v)",
					tt.opening, tt.closing, tt.netInflow, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
```

- [ ] **Step 2: 确认测试失败**

Run: `go test ./internal/weekly/ -run TestPeriodReturn -v`
Expected: FAIL —— `undefined: weekly.PeriodReturn`。

- [ ] **Step 3: 实现 `PeriodReturn`**

在 `return.go` 里 `WeeklyReturn` 之后加：

```go
// PeriodReturn is a range's money-weighted return, Modified Dietz over the
// whole range: gain / (opening + net_inflow / 2), in basis points.
func PeriodReturn(opening, closing, netInflow int64) (int64, bool)
```

实现用 decimal：`twiceWeight := 2*opening + netInflow`；`twiceWeight <= 0` 返回 `0, false`；`gain := closing - opening - netInflow`；`value := decimal.New(gain,0).Mul(decimal.NewFromInt(2*oneBP)).Div(decimal.NewFromInt(twiceWeight)).Round(0)`；`|value| > maxRatioBP` 返回 `0, false`；否则 `value.IntPart(), true`。

- [ ] **Step 4: 确认测试通过**

Run: `go test ./internal/weekly/ -run 'TestPeriodReturn|TestWeeklyReturn|TestClosing' -v`
Expected: PASS。

- [ ] **Step 5: 跑整包测试**

Run: `go test ./internal/...`
Expected: PASS（此时旧函数都还在，没有任何调用被破坏）。

---

### Task 2: XIRR 求解器

**Files:**
- Create: `internal/weekly/xirr.go`
- Test: `internal/weekly/xirr_test.go`

**Interfaces:**
- Produces: `type Flow struct { Date time.Time; Amount int64 }`；`func XIRR(flows []Flow) (int64, bool)`。金额是百分之一单位人民币，投入为负、收回为正；返回年化收益率（基点），无解、只有一个方向、或根落在 [−100 %, +100000 %] 之外时 `false`。

- [ ] **Step 1: 写失败测试（新建 `xirr_test.go`）**

```go
package weekly_test

import (
	"math"
	"testing"
	"time"

	"accountant/internal/weekly"
)

func day(base time.Time, n int) time.Time { return base.AddDate(0, 0, n) }

func TestXIRR(t *testing.T) {
	base := time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		flows  []weekly.Flow
		want   int64
		wantOK bool
	}{
		// 11,000 / 10,000 − 1 over exactly one year.
		{name: "one year of 10 %", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(10_000)},
			{Date: day(base, 365), Amount: yuan(11_000)},
		}, want: 1000, wantOK: true},
		// 1.1^(365/730) − 1 = 4.88 %.
		{name: "two years halve the rate", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(10_000)},
			{Date: day(base, 730), Amount: yuan(11_000)},
		}, want: 488, wantOK: true},
		{name: "a loss is negative", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(10_000)},
			{Date: day(base, 365), Amount: yuan(9_000)},
		}, want: -1000, wantOK: true},
		{name: "one flow cannot have a rate", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(10_000)},
		}, want: 0, wantOK: false},
		{name: "all outflows have no rate", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(1_000)},
			{Date: day(base, 30), Amount: -yuan(1_000)},
		}, want: 0, wantOK: false},
		{name: "flows on one date cancel", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -yuan(1_000)},
			{Date: day(base, 0), Amount: yuan(1_000)},
		}, want: 0, wantOK: false},
		// A root past +100000 % is a data error, not an answer.
		{name: "an absurd root is refused", flows: []weekly.Flow{
			{Date: day(base, 0), Amount: -1},
			{Date: day(base, 365), Amount: 3_000_000_000},
		}, want: 0, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := weekly.XIRR(tt.flows)
			if ok != tt.wantOK {
				t.Fatalf("XIRR ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && (got < tt.want-2 || got > tt.want+2) {
				t.Fatalf("XIRR = %d bp, want %d ± 2", got, tt.want)
			}
		})
	}
}

// A flow whose solution is known by construction, with dates out of order.
func TestXIRRMultipleFlows(t *testing.T) {
	base := time.Date(2025, 9, 30, 0, 0, 0, 0, time.UTC)
	// At 10 % a year: 10,000 for 400 days and 5,000 for 300 days.
	final := 10_000*math.Pow(1.10, 400.0/365) + 5_000*math.Pow(1.10, 300.0/365)
	flows := []weekly.Flow{
		{Date: day(base, 400), Amount: int64(math.Round(final * 100))},
		{Date: day(base, 100), Amount: -yuan(5_000)},
		{Date: day(base, 0), Amount: -yuan(10_000)},
	}
	got, ok := weekly.XIRR(flows)
	if !ok || got < 995 || got > 1005 {
		t.Fatalf("XIRR = %d (ok=%v), want 1000 ± 5", got, ok)
	}
}
```

- [ ] **Step 2: 确认测试失败**

Run: `go test ./internal/weekly/ -run TestXIRR -v`
Expected: FAIL —— `undefined: weekly.XIRR`。

- [ ] **Step 3: 实现 `xirr.go`**

```go
// Flow is one dated cash flow in hundredths of CNY: money paid in is negative,
// money received is positive.
type Flow struct {
	Date   time.Time
	Amount int64
}

// XIRR solves Σ amountᵢ / (1 + r)^(daysᵢ / 365) = 0 and returns r in basis
// points. It reports false when the flows cannot produce a rate.
func XIRR(flows []Flow) (int64, bool)
```

实现要点（照做）：
- 丢掉 `Amount == 0` 的流；至少要有 1 个负数和 1 个正数，否则 `false`。
- `d0` 取最早日期；跨度 `days == 0` 返回 `false`。
- 估值函数 `npv(r) = Σ float64(amount) / math.Pow(1+r, float64(d-d0)/365)`。
- 括区间：`lo = -0.999999`，`hi = 1.0`，当 `npv(lo)` 与 `npv(hi)` 同号时 `hi *= 2`，直到 `hi > 1000`（100000 %）为止仍同号则 `false`。
- 二分 200 次或 `hi-lo < 1e-12` 收敛后取中点，`bp = int64(math.Round(r * 10000))`；`bp < -1_000_000 || bp > 1_000_000` 返回 `false`。
- 求解器内部可以用 `float64`；金额与结果的对外类型仍是 `int64`。

- [ ] **Step 4: 确认测试通过**

Run: `go test ./internal/weekly/ -run TestXIRR -v`
Expected: PASS（两条测试都过）。

- [ ] **Step 5: 跑整包测试**

Run: `go test ./internal/...`
Expected: PASS。

---

### Task 3: 页面合计、两个收益率、合并曲线

这是核心任务。改完这一块，页面上的收益率与曲线数据就都来自新口径；旧的链式年化整段删除。

**Files:**
- Modify: `internal/weekly/report.go`
- Modify: `internal/weekly/derive.go`
- Modify: `internal/weekly/return.go`（删除旧函数）
- Modify: `internal/weekly/convert.go`（删除 `convertTotals`、`convertPoint`）
- Test: `internal/weekly/derive_test.go`、`internal/weekly/service_test.go`、`internal/weekly/return_test.go`

**Interfaces:**
- Consumes:
  - Task 1：`PeriodReturn(opening, closing, netInflow int64) (int64, bool)`
  - Task 2：`Flow{Date, Amount}`、`XIRR(flows []Flow) (int64, bool)`
  - 现有：`Derive(opening int64, entries []Entry, startWeek, from, to Week) (Derivation, error)`、`WeekRow`、`Totals`、`Service.rateAt(ctx, currency, week) (string, bool, error)`、`MondayOf`、`LastDay`、`PrevWeek`、`ValidWeek`
- Produces（前端与后续任务依赖）：

```go
// Totals (derive.go) — 删除 WeightedReturnBp/HasWeighted/ChainedBp/AnnualisedBp/HasAnnualised/MissingRateWeeks
type Totals struct {
	Weeks     int   `json:"weeks"`
	Opening   int64 `json:"opening"`
	Inflow    int64 `json:"inflow"`
	Outflow   int64 `json:"outflow"`
	NetInflow int64 `json:"netInflow"`
	Gain      int64 `json:"gain"`
	Closing   int64 `json:"closing"`
}

// Returns (report.go)
type Returns struct {
	MoneyWeightedBp  int64  `json:"moneyWeightedBp"`
	HasMoneyWeighted bool   `json:"hasMoneyWeighted"`
	XirrBp           int64  `json:"xirrBp"`
	HasXirr          bool   `json:"hasXirr"`
	XirrFrom         string `json:"xirrFrom"` // "2006-01-02"，最早一笔的日期；无则 ""
	XirrNote         string `json:"xirrNote"` // 不可用时的中文说明
}

// Report 新增
Returns          Returns  `json:"returns"`
ExcludedAccounts []string `json:"excludedAccounts"` // 缺汇率被整体排除的账户名
```

- [ ] **Step 1: 先改测试，写出新口径的期望值（会失败）**

**`derive_test.go`**：
- `TestDerivePeriodFigures`：删除 `ChainedBp` 与 `HasAnnualised`/`AnnualisedBp` 断言；保留期初/流入/流出/收益/期末/周数与每周 `ReturnBp` 断言。
- 删除 `TestDeriveWithholdsAnnualisedUnderFourWeeks`（不再有「满 4 周」概念）。
- `TestDeriveWithoutEntries`：删除 `derivation.Period.HasAnnualised` 断言，其余保留。

**`service_test.go`**：
- `TestLedgerFlowEndToEnd`：删掉 `HasWeighted`/`WeightedReturnBp`（56）与 `ChainedBp`（113）断言，加上：

```go
// (16,380 − 15,000 − 1,200) / (15,000 + 600) = 115 bp.
if !report.Returns.HasMoneyWeighted || report.Returns.MoneyWeightedBp != 115 {
	t.Fatalf("page return = %d bp (ok=%v), want 115", report.Returns.MoneyWeightedBp, report.Returns.HasMoneyWeighted)
}
if report.Returns.HasXirr || !strings.Contains(report.Returns.XirrNote, "满 1 年") {
	t.Fatalf("XIRR = %d (ok=%v, note=%q), want withheld with a 满 1 年 note",
		report.Returns.XirrBp, report.Returns.HasXirr, report.Returns.XirrNote)
}
```

- `TestReportConvertsForeignAccounts`：把 `HasWeighted`/`WeightedReturnBp != 100` 换成：

```go
if !report.Returns.HasMoneyWeighted || report.Returns.MoneyWeightedBp != 100 {
	t.Fatalf("page return = %d bp (ok=%v), want 100", report.Returns.MoneyWeightedBp, report.Returns.HasMoneyWeighted)
}
if last := report.Curve.Points[len(report.Curve.Points)-1]; last.Closing != totals.Closing {
	t.Fatalf("curve end = %d, totals closing = %d, want equal", last.Closing, totals.Closing)
}
```

- `TestCombinedReturnPoolsTheAccountsEachWeek`：改为断言 `report.Returns.MoneyWeightedBp == 1268`、`report.Returns.HasXirr == false`（账户 2026-07-01 起算，不满一年）；删除 `ChainedBp`/`AnnualisedBp` 断言。
- `TestWeekWithoutRateLeavesTheChain` → 改名 `TestAccountWithoutRateIsExcluded`，断言：

```go
if report.Returns.HasMoneyWeighted || report.Returns.HasXirr {
	t.Fatal("an excluded account must not leave return figures behind")
}
if len(report.ExcludedAccounts) != 1 || report.ExcludedAccounts[0] != "美股（周记）" {
	t.Fatalf("excluded = %v, want 美股（周记）", report.ExcludedAccounts)
}
if report.Totals.Closing != 0 || report.Totals.Gain != 0 {
	t.Fatalf("totals = %+v, want zeros without the excluded account", report.Totals)
}
if !strings.Contains(report.TotalNote, "汇率") {
	t.Fatalf("total note = %q, want the missing-rate warning", report.TotalNote)
}
```

- 新增三个测试（同一文件）：

```go
// A mid-range account puts its opening into the range's flows, not into V0.
func TestMidRangeAccountEntersAsAFlow(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	early, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "早的", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2026-07-06",
	})
	if err != nil {
		t.Fatal(err)
	}
	late, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "晚的", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2026-09-21",
	})
	if err != nil {
		t.Fatal(err)
	}
	// W28 is twelve weeks before W39; only the early account exists at its start.
	for _, in := range []weekly.EntryInput{
		{LedgerAccountID: early.ID, Week: "2026-W39", Gain: "100.00"},
		{LedgerAccountID: late.ID, Week: "2026-W39", Gain: "50.00"},
	} {
		if _, err := service.SaveEntry(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	report, err := service.Report(ctx, "2026-W39", weekly.RangeLast12Weeks)
	if err != nil {
		t.Fatal(err)
	}
	// V0 10,000, F 10,000 (the late opening at its start week), V1 20,150:
	// 150 / 15,000 = 1.00 %. Counting the late opening in V0 would read 0.75 %.
	if report.Totals.Opening != yuan(10_000) || report.Totals.Inflow != yuan(10_000) {
		t.Fatalf("totals opening/inflow = %d/%d, want 1,000,000/1,000,000",
			report.Totals.Opening, report.Totals.Inflow)
	}
	if !report.Returns.HasMoneyWeighted || report.Returns.MoneyWeightedBp != 100 {
		t.Fatalf("page return = %d bp (ok=%v), want 100", report.Returns.MoneyWeightedBp, report.Returns.HasMoneyWeighted)
	}
}

// A year or more of history unlocks the annualised figure, and it does not
// change with the range.
func TestXirrAppearsAfterOneYearAndIgnoresTheRange(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	account, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "一年", LedgerType: "growth", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2025-09-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: account.ID, Week: "2026-W40", Gain: "1000.00",
	}); err != nil {
		t.Fatal(err)
	}
	all, err := service.Report(ctx, "2026-W40", weekly.RangeAll)
	if err != nil {
		t.Fatal(err)
	}
	if !all.Returns.HasXirr {
		t.Fatalf("XIRR withheld (%q), want a figure after one year", all.Returns.XirrNote)
	}
	// 1.1^(365/398) − 1 = 9.13 %.
	if all.Returns.XirrBp < 908 || all.Returns.XirrBp > 918 {
		t.Fatalf("XIRR = %d bp, want 913 ± 5", all.Returns.XirrBp)
	}
	if all.Returns.XirrFrom != "2025-09-01" {
		t.Fatalf("XIRR from = %q, want 2025-09-01", all.Returns.XirrFrom)
	}
	ytd, err := service.Report(ctx, "2026-W40", weekly.RangeThisYear)
	if err != nil {
		t.Fatal(err)
	}
	if ytd.Returns.XirrBp != all.Returns.XirrBp || ytd.Returns.HasXirr != all.Returns.HasXirr {
		t.Fatalf("XIRR moved with the range: %d vs %d", ytd.Returns.XirrBp, all.Returns.XirrBp)
	}
}

// An account that opens after the report week is not part of the page figures.
func TestFutureAccountIsNotCounted(t *testing.T) {
	service, _, _ := newServices(t)
	ctx := context.Background()
	now, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "现在", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "10000.00", OpeningDate: "2026-09-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "将来", LedgerType: "steady", Currency: "CNY",
		OpeningAmount: "5000.00", OpeningDate: "2027-06-01",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: now.ID, Week: "2026-W44", Gain: "100.00",
	}); err != nil {
		t.Fatal(err)
	}
	report, err := service.Report(ctx, "2026-W44", weekly.RangeAll)
	if err != nil {
		t.Fatal(err)
	}
	if report.Totals.Opening != yuan(10_000) || report.Totals.Closing != yuan(10_100) {
		t.Fatalf("totals = %+v, want only the started account", report.Totals)
	}
}
```

**`return_test.go`**：删除 `TestChain`、`TestAnnualize`、`TestCashWeightedReturn`。

- [ ] **Step 2: 确认测试失败**

Run: `go test ./internal/weekly/ -run 'TestLedgerFlowEndToEnd|TestMidRange|TestXirrAppears|TestFutureAccount|TestAccountWithoutRate|TestDerivePeriodFigures|TestCombined' -v`
Expected: FAIL —— 新字段不存在（`report.Returns undefined`）或旧字段被删除后的编译错误。

- [ ] **Step 3: 改 `derive.go`**

- `Totals` 改成上面的七个字段（保留 `json` 标签）；删除 `WeightedReturnBp`、`HasWeighted`、`ChainedBp`、`AnnualisedBp`、`HasAnnualised`、`MissingRateWeeks`。
- `Derive` 里删除 `weightedOpenings / weightedFlows / weightedGains` 的收集，以及 `CashWeightedReturn`、`Chain`、`Annualize` 三行调用；`Period.Weeks` 保留（有记录的行数）。
- 删除 `Derivation.Returns()` 方法与 `returnsOf`。

- [ ] **Step 4: 改 `return.go`、`convert.go`**

- 删除 `Chain`、`Annualize`、`CashWeightedReturn`、常量 `minAnnualiseWeeks`、`weeksPerYear`、`precision`。保留 `oneBP`、`maxRatioBP`、`Closing`、`WeeklyReturn`、`PeriodReturn`。
- `convert.go`：删除 `convertTotals` 与 `convertPoint`，保留 `convertAmount`。

- [ ] **Step 5: 重写 `report.go` 的合计与曲线**

结构（名字与字段照抄，方法体按下面的规则写）：

```go
type reportBuilder struct {
	weeks    []Week
	points   map[Week]Point      // 每周四个累计序列（人民币）
	gains    map[Week]GainBar
	entryWeeks map[Week]bool     // 有记录的行，算 Totals.Weeks
	everyCny bool
	hasAny   bool
	accounts []AccountReport
	amounts  Totals
	excluded []string
	flows    []Flow
	rates    map[string]string
	missing  map[string]bool
}

// accountFigures is one account's contribution, built locally so a missing rate
// drops the whole account before anything is added.
type accountFigures struct {
	opening  int64 // money already invested at range start, converted
	inflow   int64
	outflow  int64
	closing  int64
	points   map[Week]Point
	barGains map[Week]int64
	flows    []Flow
}
```

`Report()` 里每个未归档账户：先 `entriesOf`，再 `Derive`，再 `addAccount(ctx, s, account, entries, derivation)`；归档账户照旧跳过。

`accountStart(account Account, entries []Entry) Week`：取 `account.OpeningWeek` 与最早一条 entry 的周中较早者；都没有返回 `""`。

`addAccount` 规则（逐条照做）：
1. `start := accountStart(...)`。`ValidWeek(start) && start > b.weeks[len(b.weeks)-1]` → 直接返回 nil（报告周之后才开始；不进九个数字、曲线、柱、现金流；表格行仍由 `AccountReport` 显示）。
2. 需要汇率的周 = `derivation.Rows` 中落在 `[min(from, start), report]` 的每一周（`from = b.weeks[0]`）；`rateAt` 任一缺失 → `b.excluded = append(b.excluded, account.Name)`、`b.everyCny = false`、返回 nil。
3. 期初（V0）：`start` 无效或 `start < from` → 用 `derivation.Row(PrevWeek(from))` 的 `Closing`，按那一周的汇率折算（取不到上一年最后一周时用 `from` 行）；`start == from` → `account.OpeningAmount` 按 `from` 周汇率折算。两者都记进 `figures.opening`。
4. 中途开始（`start > from`）：`figures.opening` 不记；`account.OpeningAmount` 按 `start` 周汇率折算后加进 `figures.inflow`，并作为 `start` 周的资金投入进入曲线。
5. 区间内每周：`inflow += convert(row.Inflow)`、`outflow += convert(row.Outflow)`（按该周汇率）；`barGains[week] += convert(row.Gain)`；`points[week].Closing += convert(row.Closing)`；`points[week].CumulativeIn/Out` 按周累加（先折算再累加）。期末：`derivation.Row(report).Closing` 按报告周汇率折算进 `figures.closing`。
6. XIRR 现金流（只在 `start` 有效时）：
   - 期初：日期 = `account.OpeningDate`（`time.Parse(dateLayout, ...)` 成功时）否则 `MondayOf(start)`；金额 = −期初折算值（按包含该日期的周汇率）。
   - 每周 `start..report` 的 `NetInflow != 0`：日期 = `LastDay(week)`，金额 = −当周净投入折算值。
   - 报告周：日期 = `LastDay(report)`，金额 = +期末折算值。
7. 全部成功才提交：`amounts` 各字段相加、`points`/`barGains` 合并、`flows` 追加、`entryWeeks` 标记、`lastClosing` 记 `figures.closing`（用于 Totals.Closing）。

`totals()`：
- `NetInflow = Inflow − Outflow`；`Gain = Closing − Opening − NetInflow`；`Weeks = len(entryWeeks)`。
- `Returns.MoneyWeightedBp, HasMoneyWeighted = PeriodReturn(Opening, Closing, NetInflow)`。
- XIRR：`len(flows) >= 2` 时取最早/最晚日期，跨度 `>= 365` 天才调 `XIRR`；否则 `XirrNote = "满 1 年显示"`。`XirrFrom` 总是填最早日期（有流时）。`XIRR` 返回 false 时 `XirrNote = "这段现金流没有解"`。没有任何流时 `XirrNote = "还没有起点日期"`。
- `TotalNote`：`len(excluded) > 0` → `"有账户缺汇率，合计不含它"`，其余情况 `""`。

`curve()`：每个点 `CumulativeNet = CumulativeIn − CumulativeOut`、`CumulativeGain = Closing − amounts.Opening − CumulativeNet`；`HasCny = everyCny`；`!everyCny` 时 `Note = "有账户缺汇率，这条线不含它"`。

`bars()` 与 `GainBar` 不变（`HasCny` 恒为 true，因为被排除的账户不会贡献柱）。

`Report` 新增字段 `Returns Returns`、`ExcludedAccounts []string`（`excluded` 原样）。

- [ ] **Step 6: 跑新测试**

Run: `go test ./internal/weekly/ -v`
Expected: PASS（含三个新测试与更新后的旧测试）。

- [ ] **Step 7: 跑整包与静态检查**

Run: `go test ./internal/...`
然后 Run: `go vet ./...`
Expected: PASS / 无输出。

---

### Task 4: 投资记账页

**Files:**
- Modify: `frontend/src/pages/investment-page.tsx`
- Modify: `frontend/src/lib/chart.test.ts`（补一条 Y 轴留白断言）

**Interfaces:**
- Consumes: Task 3 的 `Report.returns`（`moneyWeightedBp`、`hasMoneyWeighted`、`xirrBp`、`hasXirr`、`xirrFrom`、`xirrNote`）、`Report.excludedAccounts`、`Totals` 新字段；`ChartLegend`（`frontend/src/components/chart-frame.tsx`，不改）、`paddedDomain`（`frontend/src/lib/chart.ts`）。
- Produces: 页面上九个期间数字、四线图例、可重合线的虚线。

- [ ] **Step 1: 重新生成绑定**

Run: `wails3 task common:generate:bindings`
Expected: `frontend/bindings/accountant/internal/weekly/models.ts` 里出现 `Returns`、`ExcludedAccounts`，`Totals` 里旧的 `weightedReturnBp` 等消失。

- [ ] **Step 2: 改「期间数字」九格**

把 `CardContent` 里的 `Figure` 列表换成：

```tsx
<Figure label="期初金额" value={formatCNY(data.totals.opening)} />
<Figure label="总资产" value={formatCNY(data.totals.closing)} />
<Figure label="资金投入" value={formatCNY(data.totals.inflow)} />
<Figure label="资金转出" value={formatCNY(data.totals.outflow)} />
<Figure label="净投入" value={formatCNY(data.totals.netInflow)} />
<Figure label="累积收益" value={formatCNY(data.totals.gain)} tone={toneOf(data.totals.gain)} />
<Figure label="资金加权收益率" value={data.returns.hasMoneyWeighted ? formatBPPercent(data.returns.moneyWeightedBp, 2) : "—"} tone={toneOf(data.returns.moneyWeightedBp)} />
<Figure label="年化收益率" value={data.returns.hasXirr ? formatBPPercent(data.returns.xirrBp, 2) : data.returns.xirrNote || "—"} tone={toneOf(data.returns.xirrBp)} />
<Figure label="记录周数" value={`${data.totals.weeks} 周`} />
```

并加一个本文件内的 `toneOf(value: number) => "positive" | "negative" | undefined`（>0 → positive、<0 → negative、0 → undefined），把原来三处内联三元换成它。在网格下方加两行小字：

```tsx
{data.returns.hasXirr ? (
  <p className="text-muted-foreground col-span-2 mt-1 text-xs md:col-span-4">
    年化收益率从 {data.returns.xirrFrom} 起算，与上方区间无关
  </p>
) : null}
{data.excludedAccounts.length > 0 ? (
  <p className="text-muted-foreground col-span-2 mt-1 text-xs md:col-span-4">
    合计不含：{data.excludedAccounts.join("、")}
  </p>
) : null}
```

- [ ] **Step 3: 改曲线**

- 序列名：`资金投入`、`资金转出`、`总资产`、`净投入`（`closing` 的 label 由「资产」改「总资产」），`hint` 改为「总资产减去期初金额和净投入，剩下的才是累积收益」。
- 资金投入、资金转出的 `<Line>` 加 `strokeDasharray="5 4"`；总资产保持 `strokeWidth={2.2}`。
- Y 轴：`<YAxis domain={paddedDomain(curveValues(data), { includeZero: true, margin: 0.1 })} ... />`，本文件加：

```ts
function curveValues(report: Report): number[] {
  const points = report.curve?.points ?? []
  return points.flatMap((point) => [point.cumulativeIn, point.cumulativeOut, point.cumulativeNet, point.closing])
}
```

- 图例：在 `</ChartContainer>` 前、图表之下加（`ChartCard` 的 children 里）：

```tsx
<CurveLegend report={data} />
```

本文件实现：

```tsx
function CurveLegend({ report }: { report: Report }) {
  const last = report.curve?.points.at(-1)
  if (!last) return null
  return (
    <ChartLegend
      items={[
        { key: "in", label: `资金投入 ${formatCNY(last.cumulativeIn)}`, color: "var(--chart-3)" },
        { key: "out", label: `资金转出 ${formatCNY(last.cumulativeOut)}`, color: "var(--chart-4)" },
        { key: "closing", label: `总资产 ${formatCNY(last.closing)}`, color: "var(--chart-1)" },
        { key: "net", label: `净投入 ${formatCNY(last.cumulativeNet)}`, color: "var(--chart-2)" },
      ]}
    />
  )
}
```

从 `@/components/chart-frame` 导入 `ChartLegend`。

- [ ] **Step 4: 补一条 Y 轴测试**

在 `frontend/src/lib/chart.test.ts` 追加：

```ts
it("keeps a zero series above the bottom of the axis", () => {
  const [min] = paddedDomain([0, 0, 84_000, 250_464], { includeZero: true, margin: 0.1 })
  if (min >= 0) throw new Error(`paddedDomain min = ${min}, want it below zero`)
})
```

Run: `cd frontend && npm run test`
Expected: PASS。

- [ ] **Step 5: 类型、lint、格式、构建**

Run: `cd frontend && npm run typecheck && npm run lint && npm run format:check && npm run build`
Expected: 全部通过（`format:check` 失败就先 `npm run format` 再跑一遍）。

---

### Task 5: 文档与规格

**Files:**
- Modify: `spec/personal-finance-dev-spec.md`
- Modify: `docs/04-计算公式.md`
- Modify: `docs/06-指标与图表.md`
- Modify: `docs/02-整体设计.md`
- Modify: `docs/09-代码规范与测试.md`
- Modify: `docs/README.md`、`docs/10-常见问题.md`（只改提到旧口径的句子）

**Interfaces:** 无代码接口，只改文字；数值必须与 Task 3 的测试一致（115 bp、100 bp、1268 bp、913 bp）。

- [ ] **Step 1: 改写规格 6.3 的收益率段落**

把「Annualised return, chained over the weeks recorded for the account」到「…the page says so (2026-11-23).」这一段，换成下面两段（保留周收益率公式那一段）：

```markdown
**资金加权收益率 (money-weighted return, the chosen range).** The page applies Modified Dietz to the whole range: `r = (V1 − V0 − F) / (V0 + F/2)`, where `V0` is the portfolio at the close of the week before the range (converted at that week's rate), `F` is every week's net inflow converted at its own week's rate, and `V1` is the closing at the report week. An account that starts inside the range contributes its opening to `F` at its start week rather than to `V0`, so money added mid-range is not treated as invested all along. Withheld when `V0 + F/2 ≤ 0`.

**年化收益率 (XIRR, since the first money).** Dated cash flows run from the first money to the report week: each account's opening is negative at its opening date (or its first recorded week's Monday), each week's net contribution is negative at that week's Sunday, and the final value is positive at the report week's Sunday; all amounts are converted at their own week's rate. The solver finds the annual rate `r` with `Σ CFᵢ / (1 + r)^(daysᵢ/365) = 0` and the page shows it once the span reaches 365 days. It does not follow the range selector. An account whose rates are incomplete is left out whole — of the nine figures, the curve and both returns — and the page names it.
```

同节「Period figures」列表改成九项：期初金额、总资产、资金投入、资金转出、净投入、累积收益、资金加权收益率、年化收益率、记录周数；「累积收益曲线」段改成先折算再累加，图例带末值，资金投入与资金转出用虚线。

- [ ] **Step 2: 改写 `docs/04-计算公式.md` §5.1**

把「链式与年化」到算例结束的段落换成区间 Dietz 与 XIRR 两段，写明：

```
r区间 = (期末 − 期初 − 净投入) / (期初 + 净投入/2)
年化：Σ CFᵢ / (1 + r)^(天ᵢ/365) = 0，满 365 天显示
```

并给一个算例（期初 50,000、第 6 周转入 10,000、期末 62,400：`(62,400 − 50,000 − 10,000) / (50,000 + 5,000) = 4.36 %`）。

- [ ] **Step 3: 改其它文档**

- `docs/06-指标与图表.md`：投资记账的指标行与图表行改成九格与四线 + 图例末值 + 虚线。
- `docs/02-整体设计.md`：把「按周合并的链式年化」与第 72 行表格里 `internal/weekly` 的描述改成「区间 Modified Dietz、XIRR 年化」。
- `docs/09-代码规范与测试.md`：`internal/weekly/*_test.go` 一行改成「ISO 周跨年、期初到期末链、区间 Modified Dietz、XIRR（边界与无解）、按周折算与缺汇率排除」。
- `docs/README.md`、`docs/10-常见问题.md`：只改提到「年化（链式）」「满 4 周」的句子。
- `spec/personal-finance-dev-spec.md` 术语表：`Cash-weighted return` 行之后加 `Money-weighted return`（资金加权收益率）与 `Annualised return (XIRR)`（年化收益率）；M5 验收标准改为「九格数字、四条可见的曲线、XIRR 满一年后显示」；版本记录加 **3.2**，一句话说明这次改动。

- [ ] **Step 4: 全量检查**

Run: `wails3 task check`
Expected: 通过（gofmt、vet、staticcheck、go test、typecheck、lint、format:check、vitest）。

---

### Task 6: 用现有数据验收

**Files:** 不改代码；在 `%TEMP%` 的副本上运行构建产物。

**Interfaces:** 无。

- [ ] **Step 1: 构建**

Run: `wails3 task build`
Expected: `bin\accountant.exe` 更新。

- [ ] **Step 2: 在临时副本上运行**

把 `bin\data` 整个拷到一个新的临时目录旁边的 `data` 里（不动真实的 `bin\data`），从临时目录启动 exe，窗口固定尺寸后用 CDP 截图（先固定窗口再截图）。

- [ ] **Step 3: 核对数字（报告周 2026-W48，区间“全部”）**

| 数字 | 期望 |
|---|---|
| 资金投入 | ¥84,000.00 |
| 资金转出 | ¥0.00 |
| 净投入 | ¥84,000.00 |
| 总资产 | ¥250,464.00 |
| 年化收益率 | 8.53 % |
| 资金加权收益率 · 全部 | 8.58 % |
| 资金加权收益率 · 近 12 周 | 3.76 % |

- [ ] **Step 4: 核对图表与交互**

- 四条线全部可见；图例末值与上表一致；资金投入（虚线）与净投入（实线）重合处仍可分辨；资金转出贴在 0 附近但不在轴线上。
- 切换「今年 / 近 12 周 / 全部」：资金加权收益率随之变，年化不变。
- 周表格、录入对话框、每周收益柱状图与改动前一致。

- [ ] **Step 5: 浅色与深色两套主题**

各截一张，按对比度测量检查图例文字、虚线、九个数字的辅助文字，不靠肉眼。

- [ ] **Step 6: 收尾**

删掉临时目录；报告结果（数字与截图），不做 git 提交。

---

## Self-Review

- **Spec coverage:** §3.2 → Task 1、3；§3.3 → Task 2、3；§3.4 汇率 → Task 3；§4.1 九格 → Task 4；§4.2 曲线 → Task 3（数据）+ Task 4（画法）；§4.3 不动项 → Global Constraints；§5 代码改动 → Task 3、4；§6 测试与验收 → 各任务 + Task 6；§7 文档 → Task 5；§8/§9 细节 → 已写进 Task 3 的规则与测试。
- **Type consistency:** `PeriodReturn`、`XIRR`/`Flow`、`Returns` 字段名、`ExcludedAccounts` 在 Task 3/4/5 中一致；前端读取 `data.returns.*`。
- **Review Focus:** 五条各有测试（Task 3 的四个 service 测试 + Task 4 的图例同源值）。
- **Proportion:** 代码块只给签名、结构字段与测试断言，方法体留给实现者按规则写。
