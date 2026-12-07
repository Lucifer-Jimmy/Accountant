# 个人财务：开发审计与修复规格

| 项目 | 内容 |
|---|---|
| 版本 | 1.0 |
| 日期 | 2026-12-07 |
| 状态 | 待实施 |
| 审计基线 | commit `337737b` |
| 关系 | 本文是 [personal-finance-dev-spec.md](personal-finance-dev-spec.md) v3.2 的补充与修订；产品规则仍以主规格为准，本文负责把已知缺口、错误和未完成项落成可执行要求 |

## 0. 阅读须知

### 0.1 这份文档解决什么

主规格描述了产品**应该**是什么；实现审计发现，部分功能没有按主规格落地，部分账务边界会算出错误数字。本文把这些差异按工作包编号（R-01 起）汇总，供后续开发 Agent 按优先级实施。

每一条包含：

- 优先级：P0（会算错账/数据丢失）、P1（功能缺口或明显误导）、P2（硬化、体验、文档一致性）；
- 当前行为，带代码位置（行号基于 `337737b`，改动后需重新定位）；
- 目标行为与实现要求；
- 至少一个回归测试；
- 验收标准。

### 0.2 全局约束

- 金额继续用 `int64` 分，汇率/折旧/比率继续用 `decimal`；不得引入浮点算钱。
- 用户可见文字、Go 返回给前端的错误继续用简体中文；代码标识符、注释、日志用英文。
- 派生值继续按需计算，不新增派生值存储；固定资产月值仍是唯一例外。
- 周记（`internal/weekly`）继续与月度账本隔离，不读写 `monthly_balances`。
- 改 Go 导出结构后重新生成 `frontend/bindings/`，不手改生成文件。
- 每个工作包完成后至少运行对应包的 `go test`；全部完成后运行 `wails3 task check`。
- 新行为必须同步主规格和相关 docs，不能只改代码。

### 0.3 当前完成度判断

| 里程碑 | 状态 | 说明 |
|---|---|---|
| M1 月度记录 | 主体完成，不可验收 | 余额、净投入、货币基金收益、汇率、自动折旧、重估、备份恢复已实现；**固定资产购置/处置/编辑路径有错误** |
| M2 报表 | 基本完成 | 总览、趋势、环图、桑基图、参考指标已实现；**未完成月份会被当作真实数据** |
| M3 资产配置 | 部分完成 | 方案、偏离、目标金额已实现；**下月新增资金拆分缺失** |
| M4 CSV 导出 | 完成 | 7 个 CSV，中文表头、UTF-8 BOM |
| M5 投资记账 | 基本完成 | 3.2 的区间 Modified Dietz + XIRR 已实现；边缘语义待收口 |

### 0.4 工作包索引

| ID | 优先级 | 标题 |
|---|---|---|
| R-01 | P0 | 固定资产购置月按纯转移处理 |
| R-02 | P0 | 编辑固定资产时保留重估基准 |
| R-03 | P0 | 早期重估传播到后续月份 |
| R-04 | P0 | 重估月重新保存幂等 |
| R-05 | P1 | 固定资产处置 UI |
| R-06 | P0 | 珠宝/收藏品不得默认记 0 |
| R-07 | P2 | 固定资产表单、基准值与折旧参数 |
| R-08 | P2 | 月度备注与贡献收入展示 |
| R-09 | P1 | `as_of` 保存 |
| R-10 | P1 | 未完成月份不进入派生汇总 |
| R-11 | P1 | 首月不显示月度变化 |
| R-12 | P1 | 趋势页显示负储蓄 |
| R-13 | P1 | 投资收益率排除养老金、修正年度化 |
| R-14 | P1 | 下月新增资金拆分 |
| R-15 | P1 | 配置桶类型校验 |
| R-16 | P2 | 方案调仓线与比例校验 |
| R-17 | P1 | 起始月份/币种控件 |
| R-18 | P1 | 任意 ISO 币种输入 |
| R-19 | P2 | 停用/删除生命周期校验 |
| R-20 | P2 | 账户详情首月与缺失汇率 |
| R-21 | P2 | 周记未来账户、曲线与归档 |
| R-22 | P2 | 外币受限账户缺汇率 |
| R-23 | P2 | API 返回值与死代码清理 |
| R-24 | P2 | 文档同步 |

---

## 1. 固定资产（P0–P2）

### R-01 固定资产购置月必须按“纯转移”处理

**优先级：P0**

**现状**

- [derive.go:202-226](../internal/ledger/derive.go#L202-L226) 对首月 `funded` 账户构造 `PrevBalance = 0`、`AutomaticValue = Balance`。
- [derive.go:249-260](../internal/ledger/derive.go#L249-L260) 固定资产折旧按 `PrevBalance − AutomaticValue` 计算，于是购置月折旧变成 `0 − 购价 = −购价`，重估为 0。
- 结果：用已记录现金买一辆 10 万元的车，现金 −10 万、固定资产 +10 万，净资产不变，但当月“存下的钱”显示 **−10 万**。
- 如果用户把开户方式选成 `existing` 而不是 `funded`，则通过 `NewlyTracked = +10 万` 得到同样的错误储蓄。

**目标行为**

规格 4.5 要求：固定资产购置月是纯转移，**折旧 = 0、重估 = 0、新增账户 = 0**。购置月支付的资金体现在其他账户的变动里，资产本身只作为资金形态转换。

判定购置月用 `accounts.purchase_period`，不要只依赖 `opening_kind`：

```
isAcquisition =
  accountType.IsFixedAsset()
  && period == purchase_period
  && (no previous balance || previous balance == 0)
```

满足时：

- `flow = conv(balance, rate)`（上月视为 0）；
- `depreciation = 0`；
- `revaluation = 0`；
- `newly_tracked = 0`。

`opening_kind = existing` 且 `period != purchase_period` 的固定资产仍按“原有账户首月 = 新增账户”处理，不得误伤“记账前就存在的资产”。

**实现要点**

- 在 `deriveRow` 进入 `flows` 之前识别上面这个条件，避免再走 `funded.AutomaticValue = Balance` 的旧路径。
- `flows` 的固定资产分支保留正常月份的 `D = prev − automatic`、`R = flow + D`；只在购置月特殊处理。
- 购置月之后的一个月恢复正常折旧，基准仍是 `(purchase_price, purchase_period)`。

**测试**

新增 `internal/ledger` 测试：

- `TestDeriveFundedFixedAssetPurchase`：现金 100,000 → 0，固定资产 0 → 100,000，`Dep=0, Reval=0, New=0, Savings=0, ΔNW=0`。
- `TestDeriveFixedAssetPurchaseAfterStart`：账户从 9 月就在册但价值为 0，10 月购入；结果同上，不能出现负折旧。
- `TestDeriveExistingFixedAssetFirstMonth`：2019 年购买、2026 年首次记账，首月仍是 `New=价值`，不触发购置月规则。

**验收**

上述三个测试通过，且现有 `TestDeriveWorkedExample`、`TestDeriveDisposal`、`TestRevaluationRebasesFixedAsset` 不回归。

---

### R-02 编辑固定资产账户时必须保留重估后的基准

**优先级：P0**

**现状**

- [service.go:354-390](../internal/ledger/service.go#L354-L390) 的 `fillFixedAsset` 永远把 `BaseValue` 设为购入价、`BasePeriod` 设为购入月。
- [service.go:186-200](../internal/ledger/service.go#L186-L200) 的 `UpdateAccount` 在折旧参数未变时直接写入 `params.BaseValue`。
- `sameDepreciationParams` 只决定“是否用最新余额重新设基准”，不会保留已有重估基准。

**可复现的错误**

10 月把房子从 100 万重估到 120 万；11 月只改账户名称或备注；保存后 `base_value` 回到 100 万，12 月的自动价值重新按原购入价折旧，重估被抹掉。

**目标行为**

- 编辑非折旧参数（名称、备注、机构、卡号、配置桶、年利率等）时，`base_value` / `base_period` **原样保留**。
- 只有购入价、购入月份、折旧方式或年折旧率变化时，才按“最新已记录月的价值”重新设基准（沿用现有 `latestBase` 思路）。
- 固定资产类型内部变更（如 `property` → `vehicle`）且折旧参数未变时，同样保留已有基准。

**实现要点**

- 区分 create 与 update 的基准处理。`fillFixedAsset` 不应在 update 路径无条件覆盖基准。
- 当 `sameDepreciationParams(existing, params)` 为真时，使用 `existing.BaseValue` / `existing.BasePeriod`，不要用 `params` 里的购入价。
- 为 update 增加明确的辅助函数，例如 `preserveOrRebaseFixedAsset(existing, params, paramsChanged)`，避免逻辑散落。

**测试**

- `TestUpdateAccountKeepsRevaluationBase`：10 月重估 120 万，11 月只改名称；断言基准仍为 120 万/10 月，12 月自动值从 120 万继续折旧。
- `TestUpdateAccountRateChangeRebasesAtLatest`：改年折旧率时，以最新已记录月价值为新基准。
- `TestUpdateAccountTypeChangeKeepsBase`：`property` → `vehicle` 且参数不变时，基准不变。

**验收**

编辑账户后不改变任何历史月份的余额或派生数字；基准只在参数真正变化时改变。

---

### R-03 早期月份重估后，后续已保存月份必须按新基准重算

**优先级：P0**

**现状**

- [month.go:531-539](../internal/ledger/month.go#L531-L539) 先 `SetAccountBase` 更新数据库中的基准。
- [month.go:627-660](../internal/ledger/month.go#L627-L660) 随后调用 `recomputeLaterValues(ctx, q, account, period)`，但传入的 `account` 仍是事务开始时读到的旧结构，`BaseValue/BasePeriod` 是旧基准。

结果是“重算”实际用旧基准重写了后续月份，而不是新基准。再次打开后续月份时，存储余额是旧值、页面自动价值是新基准算出的值，会产生虚假的重估或负折旧。

**目标行为**

规格 4.4：修改较早月份的重估值，后续自动折旧值要重算，直到遇到下一次手工重估或处置。

**实现要点**

- `SetAccountBase` 之后重新读取账户，或用新基准构造 `Depreciation`，显式传入 `recomputeLaterValues`，禁止使用过期结构。
- `recomputeLaterValues` 遇到 `balance_source = revaluation` 或 `disposal` 时停止，保持现状。
- 重算只更新自动折旧行，不应清空 `as_of`、`note`、`net_contribution`、`earnings` 等与固定资产无关的字段。与 R-09 的 `as_of` 修复一起处理。
- 如果重算某行失败，整个事务回滚，不能留下部分更新。

**测试**

- `TestRevaluationOfEarlierMonthRecalculatesLaterValues`：建 9–12 月，12 月重估；回头修改 10 月重估；断言 11、12 月存储值按新基准变化，且只有 10 月有重估额。
- `TestRevaluationStopsAtNextManualValue`：后续月份已有手工重估/处置时，不越过它重算。
- `TestRecomputePreservesAsOfAndNote`：重算后 `as_of`、`note` 不变。

**验收**

在已有后续月份的情况下修正早期重估，后续所有自动折旧值立即一致，不需要逐月重新保存。

---

### R-04 重估月重新保存必须幂等，不能把重估降级为折旧

**优先级：P0**

**现状**

- [month.go:225-240](../internal/ledger/month.go#L225-L240) 的 `automaticValue` 对重估月使用“上月余额继续折旧”的值，用于页面提示。
- [month.go:484-539](../internal/ledger/month.go#L484-L539) 的 `saveFixedAsset` 却拿用户输入和 `rule.ValueAt(period)`（重估后的新基准）比较。
- 用户重新打开重估月并保存时，前端会把已存的重估值发回；后端发现它等于新基准的自动值，就把 `balance_source` 从 `revaluation` 改成 `depreciation`。之后该月折旧变成负数、重估额变成 0。

**目标行为**

- 同一个月的同一输入重复保存，结果必须完全一致：`balance`、`balance_source`、`base_value`、`base_period`、派生数字都不变。
- 已保存为重估的月份，用户不修改数值直接保存时，仍保持 `revaluation`。
- 用户明确修改重估值时，才按新的值重设基准；用户明确改回“自动折旧值”时，才把来源改为 `depreciation` 并清除该月重估（此操作需要有明确 UI 语义，见下）。

**实现要点**

- 在 `saveFixedAsset` 开头读取当前月已有快照；若已存在且提交值等于已有 `balance`，直接保留该快照（包括来源、处置价、备注、`as_of`），不重设基准、不触发重算。
- 若提交值不同，再走“与自动值比较”的逻辑；比较所用的自动值必须和 `automaticValue` 页面展示一致，不能用两个不同口径。
- 考虑抽出一个 `automaticValueFor(row, period)`，让 `buildMonth` 与 `saveFixedAsset` 共用。
- 前端“留空保存”行为应保持“保留本月已记录值”，不要把它变成重估或折旧切换。

**测试**

- `TestResavingRevaluationMonthIsIdempotent`：重估 10 月 → 重新加载 → 用相同值保存；断言来源仍为 `revaluation`，基准未变，`Dep/Reval` 与第一次一致。
- `TestChangingRevaluationValueRebases`：改成另一个值，断言来源 `revaluation` 且新基准。
- `TestSavingDepreciationMonthTwiceIsIdempotent`：普通折旧月重复保存无变化。

**验收**

“打开重估月 → 保存”不产生任何数据变化；`balance_source`、导出汇总和页面提示保持一致。

---

### R-05 固定资产处置必须有 UI 入口

**优先级：P1（M1 验收阻断项）**

**现状**

后端完整支持处置：

- [monthly-page.tsx:71-78](../frontend/src/pages/monthly-page.tsx#L71-L78) 有 `disposalPrice` 状态；
- [monthly-page.tsx:487-500](../frontend/src/pages/monthly-page.tsx#L487-L500) 会把它提交；
- [month.go:476-514](../internal/ledger/month.go#L476-L514) 会写 `balance_source = disposal`、保存售价、把账户停用。

但月度页的 `AccountDialog`（[monthly-page.tsx:516-672](../frontend/src/pages/monthly-page.tsx#L516-L672)）没有“卖出价格”输入框。固定资产点“停用”又被 [service.go:247-249](../internal/ledger/service.go#L247-L249) 拒绝，要求去月度页处置。

实际结果：用户无法记录卖出/报废，固定资产只能永远留在账上自动折旧。

**目标行为**

- 固定资产的月度编辑对话框增加“处置（卖出/报废）”区域：
  - 复选框“本月卖出或报废”；
  - 卖出价格 `MoneyInput`，允许 0（报废）；
  - 说明文字：“售价与当月账面价值的差额记为重估损益；售价本身作为转回现金账户的转移，不计储蓄。”
- 勾选后保存：后端写 `balance_source = disposal`，本月价值为 0，账户 `end_period = 本月`。
- 未勾选时不发送 `disposalPrice`，普通月份行为不变。
- 已保存的处置月重新打开时显示已勾选和售价；本期允许修改售价后重新保存，但**不把处置改成未处置**（撤销处置另开任务，见 §11）。
- 外币固定资产处置前必须有本月汇率；沿用 [month.go:662-681](../internal/ledger/month.go#L662-L681) 的校验，并给出中文提示。

**实现要点**

- `RowState.disposalPrice` 只在勾选时使用；勾选后余额输入可禁用或只读，显示 0。
- 保存前增加一个确认对话框，明确“保存后账户本月停用，不能直接恢复”，避免误触。
- 保持 `asOf`、备注字段的正常提交。
- 这个工作包不改后端派生逻辑；后端已有 `TestDeriveDisposal` 作为公式保护。

**测试**

- 后端：新增 `TestMonthDisposalEndToEnd`，通过 `SaveMonth` 填售价，断言快照来源、账户停用、次月不再出现在 `ListAccountsOpenInPeriod`、派生 `Dep/Reval` 与 `TestDeriveDisposal` 一致。
- 前端：项目目前没有组件测试基础设施，至少做一次手动验收（见 §9.1）。

**验收**

一个固定资产可以在月度页完成“卖出 → 售价记录 → 自动停用”；账户详情显示售价；次月不再出现。

---

### R-06 珠宝/收藏品不得被悄悄记成 0 元

**优先级：P0**

**现状**

[monthly-page.tsx:877-887](../frontend/src/pages/monthly-page.tsx#L877-L887) 的 `loadedBalance` 把所有固定资产都当作“已加载”，包括没有上月值、也没有本月值的珠宝/收藏品。于是：

- 新珠宝账户显示 `¥0.00`，状态圆点显示已填；
- 用户不输入直接保存时，[monthly-page.tsx:894-901](../frontend/src/pages/monthly-page.tsx#L894-L901) 会把 `0.00` 发给后端，后端写入一条 0 元重估；
- [monthly-page.tsx:919-931](../frontend/src/pages/monthly-page.tsx#L919-L931) 还对珠宝提示“自动折旧后 0.00”。

后端 [month.go:183-193](../internal/ledger/month.go#L183-L193) 对“珠宝无上月值”是算作缺失的，前后端判断矛盾。

**目标行为**

- 珠宝/收藏品没有上月值、也没有本月值时，显示“还没填”，计入缺失；不自动发 0。
- 有上月值时，显示沿用值，提示“沿用上月 X”，不是“自动折旧”。
- 用户主动填 0 才保存 0。
- 账户表单中珠宝/收藏品不显示折旧方式/年折旧率；购入价格不是必填（启用 R-07 后）。

**实现要点**

- 新增前端辅助函数区分“可折旧固定资产”和“不折旧固定资产”，不要用统一的 `isFixedAssetType` 判断自动值。
- `loadedBalance` 的建议逻辑：
  - `row.hasBalance` → 已保存值；
  - 可折旧固定资产 → 自动值；
  - 不折旧固定资产且有上月值 → 上月值；
  - 否则 `null`。
- `balanceHint` 对珠宝/收藏品单独文案。
- 后端 `saveValuation` 的空值路径已经正确（无当前/上月值就不写），保持；不要用前端 0 绕过它。

**测试**

- `TestJewelryWithoutValueIsMissing`：新珠宝账户没有余额时 `MissingCount` 增加，`SaveMonth` 不写任何 `monthly_balances`。
- 现有的 `TestJewelleryCarriesForward` 必须保持通过：已有 5 万估值，下月不填时沿用 5 万，来源 `manual`，`Dep=0, Reval=0`。
- 前端：为 `loadedBalance`/`balanceHint` 抽出纯函数并加 Vitest，或在手动验收中覆盖“新珠宝不显示已填”。

**验收**

新建珠宝账户后，月度页明确提示未估值；必须由用户输入价值后才会变成已填。

---

### R-07 固定资产账户表单与折旧参数硬化

**优先级：P2**

**现状**

- [account-dialog.tsx:296-356](../frontend/src/components/account-dialog.tsx#L296-L356) 对所有固定资产都显示购入价、折旧方式、年折旧率；珠宝/收藏品也被要求填购入价，而这些字段对它们没有意义。
- [service.go:376-387](../internal/ledger/service.go#L376-L387)：只有 `method` 无效时才套用类型默认值。用户明确选了“直线法”但年折旧率留空（`rateBp == 0`）时，资产会变成 0% 折旧，和界面提示“留空按类型默认”相反。
- [service.go:369-375](../internal/ledger/service.go#L369-L375)：购入月份格式非法或在未来时静默改成起始月份，用户以为保存了计划，实际被改成本月。
- [account-dialog.tsx:296-356](../frontend/src/components/account-dialog.tsx#L296-L356) 没有 `BaseValue` / `BasePeriod` 输入；[03-会计模型.md:129-133](../docs/03-会计模型.md#L129-L133) 却说可以在追踪前购买的资产上手工设当前价值作为基准。

**目标行为**

- 珠宝/收藏品：
  - 隐藏折旧方式、年折旧率；
  - “购入价格”改为“初始估值（可选）”，允许为空；
  - 不要求折旧参数。
- 可折旧固定资产：
  - 购入价格必填；
  - 折旧方式为空 → 使用类型默认方式和默认利率；
  - 折旧方式明确但利率为空 → 使用该类型默认利率，不能静默变成 0%；
  - 购入月份格式非法或未来 → 返回中文错误，不静默回退。
- “当前价值作为基准”：
  - 创建固定资产时提供可选“当前基准值/基准月”（仅用于追踪前已购买的资产）；
  - 填写时覆盖 `BaseValue/BasePeriod`，不填写时仍用购入价/购入月；
  - 编辑时基准只读，重估仍通过月度页完成，避免又出现 R-02 的隐式重设。

**实现要点**

- 把 `fillFixedAsset` 拆成 create/update 两条路径，避免更新路径无条件改写基准。
- 对非折旧类型跳过折旧参数校验；`purchase_price` 可为空。
- `rateBp == 0` 且类型有默认利率时，填入 `DefaultMethod` 的利率；如果将来需要“故意 0% 折旧”，用显式开关表达，不要和空值混淆。
- 购入月份统一用 `fx.ComparePeriods`/`fx.RequestDate` 校验；错误信息包含账户名和月份。

**测试**

- `TestFixedAssetBlankRateUsesDefault`
- `TestFixedAssetInvalidPurchasePeriodReturnsError`
- `TestJewelryPurchasePriceOptional`
- `TestCreateFixedAssetWithCurrentBase`
- 前端手动验收：珠宝表单不出现折旧字段；可折旧资产留空利率后仍按默认折旧。

---

## 2. 月度与报表的数据完整性（P1 / P2）

### R-08 月度备注与贡献收入展示

**优先级：P2**

**现状**

- `monthly_balances.note` 有字段，`AccountDetail` 会显示，但月度页没有备注输入；`SaveButton` 固定发送 `note: ""`（[monthly-page.tsx:498](../frontend/src/pages/monthly-page.tsx#L498)），任何已有备注都会被保存清空。
- `Row.ContributionIncomeCNY` 在 Go 里计算，但前端没有任何引用；[04-计算公式.md:96](../docs/04-计算公式.md#L96) 说“只在账户行上显示”，实际未显示。

**目标行为**

- 月度账户对话框增加可选备注：
  - 打开时载入已保存备注；
  - 保存时发送当前文本，不再固定空字符串；
  - 用户主动清空 = 清空备注；未打开过的行保留原备注。
- 公积金/养老金账户显示“收入贡献（工资代缴 + 利息）”：可在月度账户对话框或账户详情显示 `contributionIncomeCny`。
- 如果产品决定不展示贡献收入，则同步删除文档中的相反描述，不留半截功能。

**实现要点**

- 给 `RowState` 增加 `note`，`rowStateOf` 从 `row.note` 初始化；`SaveButton` 发送 `state.note`。
- 后端 `UpsertBalance` 已更新 `note`，无需改表。
- 贡献收入展示只读 `Row.ContributionIncomeCNY`，不要在前端重算。
- 注意与 R-09 的 `as_of` 语义区分：`as_of` 空值保留已有，备注空值表示用户主动清空；两者用不同策略时要在 UI 说明。

**测试**

- `TestMonthlyNoteRoundTrip`：保存备注 → 重新读取 → 备注仍在；再次保存同一备注不变。
- `TestMonthlyNoteCanBeCleared`：明确清空后保存为空。
- `TestContributionIncomeIsReturnedForPension`：服务返回的 `Row.ContributionIncomeCNY` 非零。

---

### R-09 余额更新日期 `as_of` 必须能保存

**优先级：P1**

**现状**

[balances.sql:16-22](../internal/store/queries/balances.sql#L16-L22) 的 `ON CONFLICT DO UPDATE` 没有更新 `as_of`；而月度页 [monthly-page.tsx:496](../frontend/src/pages/monthly-page.tsx#L496) 会提交用户编辑的日期。第一次保存生效，之后修改日期不生效。

**目标行为**

- 用户修改“更新日期”并保存后，数据库和页面都显示新日期。
- 空日期保留已有值，不清空。
- `recomputeLaterValues` 等内部更新不得清空已有 `as_of`。

**实现要点**

- 将冲突更新改为：

```sql
as_of = COALESCE(excluded.as_of, as_of)
```

- 如果后续重算只该更新余额/来源，考虑新增专用查询，不要把所有字段重新 upsert 一遍。
- 重新生成 sqlc 代码。

**测试**

- `TestBalanceUpsertUpdatesAsOf`：插入日期 A，更新为 B，断言为 B。
- `TestBalanceUpsertEmptyAsOfKeepsStored`：`as_of` 为空时保留 B。
- `TestRecomputePreservesAsOf`：重算后日期不丢。

---

### R-10 未完成月份不得作为 0 余额进入图表、指标和配置

**优先级：P1**

**现状**

- [series.go:47-68](../internal/ledger/series.go#L47-L68) 把所有“有任意余额”的月份都交给 `buildMonth`，包括未填完的月份。
- `deriveRow` 对没有本月余额的账户使用默认 0；如果上月有余额，会被当成“全部转出”，产生巨大的负现金流。
- 总览趋势、分类变化、总资产、趋势页“每月存下的钱”、配置基数、参考指标、CSV 汇总都会使用这些月份。
- 前端虽然拿到 `Complete`（如 [trends-page.tsx:46](../frontend/src/pages/trends-page.tsx#L46)），但几乎没有使用。

**目标行为**

- 未完成月份不进入任何**派生汇总**：总览变化卡、趋势储蓄、分类总额、配置基数/偏离、参考指标、导出汇总的派生列。
- 月度页仍可显示未完成月份，并提示还差多少；账户详情仍可按账户显示已记录月份（它是单账户视图，不受其他账户缺失影响）。
- 总览默认选中的月份如果未完成，显示“这个月还没填完”，不画会误导的变化图；可以退回最近一个完整月份展示历史图表。
- 配置页选到未完成月份时，显示明确中文提示，不显示 base/drift/positions。
- 报表服务（`report.Metrics/Health/Trend`）遇到未完成月份返回“数据不足/本月未填完”的提示，而不是部分数字。
- CSV 导出保留“是否完整”列；未完成月份的派生汇总列应留空或明确标注，不得当作真实值导出。

**实现要点**

- 不要改变 `Series` 的职责（导出/原始视图仍需要全部月份），而是在消费者层过滤：
  - `ledger.Overview` 的 `Points`/`Changes`/`Categories`/`Rows` 只使用完整月份；
  - `report.Trend`、`report.ComputeMetrics`、`allocation.Report` 显式检查 `Complete`；
  - 前端总览/趋势只画 `complete` 点。
- 如果希望当前月显示“部分快照”，必须新增独立字段（如 `Partial`），不能复用 `Figures`。
- 考虑在 `MonthSeries` 上增加 `Derived` 或 `HasDerived`，避免每个消费者重复判断。

**测试**

- `TestIncompleteMonthIsExcludedFromOverviewAndTrend`：9 月完整、10 月只填一个账户；10 月不得出现在趋势储蓄/总览变化中，`Report.Health("2026-10")` 返回数据不足提示。
- `TestIncompleteMonthIsExcludedFromAllocation`：配置 `Report` 返回未完成状态，不产生 base/drift。
- `TestCompleteMonthStillIncluded`：完整月份不回归。
- `TestExportKeepsIncompleteFlagWithBlankDerivedTotals`：CSV 每月汇总保留“未完成”，派生列留空/标注，不写假数字。
- 前端：至少验证趋势页不再把未完成月份的 0 当作真实数据。

**验收**

用户只填了一部分当前月时，不会在总览/趋势/配置看到净资产骤降或巨大负储蓄。

---

### R-11 第一个月只是起点，总览和趋势不得显示月度变化

**优先级：P1**

**现状**

- [overview.go:63-75](../internal/ledger/overview.go#L63-L75) 只判断 `Complete`，没有判断是否还有更早月份；第一个完整月会显示“总资产 +全部资产、净资产 +全部净资产”。
- `categoryDeltas` 对首月返回空，但 `MonthChange` 仍使用 `NetWorthChangeCNY` / `AssetTotalChangeCNY`。
- 月度页有 `FirstMonth` 保护，总览没有。
- 趋势页首月会画一个 0 储蓄柱，与“从第二个月才有派生数字”的文案不一致。

**目标行为**

- 派生数字从第二个月开始；第一个记录月只显示余额/起点说明。
- 总览：选定首月时隐藏“相比上月末”的变化卡，显示“第一个月只是起点，下个月起显示变化”。
- 趋势：储蓄图跳过首月；分类总额图可以保留首月（它是余额快照），但不要把它解释为变化。
- 参考指标：首月的资产/负债率可以显示；净资产变化不应作为月度变化展示。

**实现要点**

- 在 `Overview.MonthSummary`、`report.TrendPoint`、`report.Metrics` 增加 `HasEarlier`（或 `FirstMonth`）字段；不要用「月份索引」在 DTO 外猜。
- `ledger.Overview` 从 `MonthSeries.HasEarlier` 填充；`report` 同理。
- 前端按字段隐藏变化卡/柱。

**测试**

- `TestOverviewFirstMonthHasNoMonthChange`：单月记录，`current.hasEarlier=false`，变化卡不渲染；前端手动验收。
- `TestTrendSkipsFirstMonthSavings`：首月不产生储蓄柱。
- `TestSecondMonthStillShowsChange`。

---

### R-12 趋势页必须保留负储蓄的真实信息

**优先级：P1**

**现状**

[trends-page.tsx:42-57](../frontend/src/pages/trends-page.tsx#L42-L57) 把 `savings` 映射成 `Math.max(savings, 0)`，图表 `dataKey` 也是 `savingsPositive`。tooltip 只读取被绘制的柱值，所以负储蓄月份显示 0；注释声称 tooltip 仍能显示真实值，但代码没有做到。

**目标行为**

- 每月一根柱，**正负都可见**；负储蓄月份不得伪装成 0。
- tooltip 始终显示真实 `savingsCny`。
- Y 轴包含 0；正负方向按应用统一规则着色（可选：正储蓄 `--chart-2`，负储蓄保留同一系列色或用 `--negative`，但不得隐藏）。
- 首月按 R-11 跳过。

**实现要点**

- 去掉 `savingsPositive` 映射，直接使用 `savings`。
- 使用包含 0 的 `paddedDomain` 或新增带符号的 bar axis helper，确保负柱可见。
- 如果产品确实要求“不画负轴”，则必须把真实值写入 tooltip 和柱标签，并提供明确的“负储蓄”提示；不能只显示 0。

**测试**

- 新增/扩展前端纯函数测试：`savingsAxis` 或页面数据映射保留负值。
- 手动验收：构造一个月储蓄为负，确认柱子和 tooltip。

---

### R-13 投资收益率口径必须排除养老金缴费，并修正年度化月份计数

**优先级：P1**

**现状**

- [report/service.go:160-194](../internal/report/service.go#L160-L194) 的 `portfolioReturn` 纳入所有 `IsInvestment()` 账户，包括 `pension_account`。
- [report/metrics.go:52-71](../internal/report/metrics.go#L52-L71) 的 `MonthlyReturn` 对养老金因为没有净投入，把 `closing − opening` 全部当作收益。
- 但 [derive.go:261-263](../internal/ledger/derive.go#L261-L263) 和前端 `takesGain` 都把养老金增长排除在投资收益之外，算作 contribution income。

结果是“投资收益（年化）”可能被工资代扣的养老金大幅推高，和 3% 参考值比较失真。

另外，[report/service.go:141-156](../internal/report/service.go#L141-L156) 的 `trailingReturns` 会跳过无法计算的月份，而 `Annualize(chain, len(returns))` 把非连续月份当成连续月份，年度化可能偏差。

**目标行为**

- 养老金账户（`HasContributionIncome()` 中的 `pension_account`）不进入投资收益率组合；它的增长不改变“投资收益”指标。
- 不再“跳过中间月份后继续链式”。从选中月份向前取连续可计算区间；遇到第一个无法计算的月份就停止，用这一段计算链式和年化，年化分母使用这段的实际月数。一段都没有时，指标不可用并说明原因。
- 投资占比仍可包含养老金资产（规格 5 的“投资类资产 / 净资产”）。

**实现要点**

- 在 `MonthlyReturn` 和 `portfolioReturn` 开头跳过 `accountType.HasContributionIncome()`。
- `trailingReturns` 改为从选中月份向前扫描，遇到第一个不可计算月份停止，返回连续段；`ChainMonthly` 和 `Annualize` 只用这一段，`Annualize` 的月份数就是段长。
- 健康卡片在月份不足/缺数据时继续给明确原因。

**测试**

- `TestPensionGrowthIsNotInvestmentReturn`：养老金从 100k 增到 110k，同时一只基金收益 10%；组合年化只反映基金，不包含养老金。
- `TestAnnualizeUsesContiguousMonths`：中间有一个不可计算月份时，只使用选中月份之前连续的一段，不得跨过缺口。
- `TestMoneyMarketEarningsStillCount`：货币基金收益仍进入组合。

---

## 3. 配置功能（P1 / P2）

### R-14 实现规格 6.2 的“下月新增资金拆分”

**优先级：P1（M3 验收阻断项）**

**现状**

规格 6.2 与 M3 要求：

```
T     = sum(current_i) + S
gap_i = max(0, target_ratio_i × T − current_i)
put_i = S × gap_i / Σgap
```

当前 [allocation.go](../internal/allocation/allocation.go) 没有这个算法，`Current` 也没有下月分配字段；页面只显示当前/目标/差额，在调仓线以内只说“靠每月新存的钱慢慢补”，不给金额。规格 M3 标着“done 2026-11-23”，实际未完成。

**目标行为**

- 以所选月份的 `Figures.SavingsCNY` 作为 S（只有在 R-10 之后、月份完整时可用）。
- 正值 S：只补给低于目标的桶，按缺口比例分配；分到分，使用最大余数法，`Σput_i == S`。
- 负值 S：反向从超配桶撤出，仍按缺口比例分配，`Σput_i == S`（负数总额保持一致）。
- 如果所有桶正好在目标（`Σgap == 0`）：
  - S = 0 → 全 0；
  - S ≠ 0 → 按目标比例分配（保持目标），且总额精确等于 S。
- 页面展示每个桶的“当前 / 目标 / 下月分配”三项金额；下月金额不带红绿色。
- 若当月不完整或没有储蓄数据，显示“—”和原因，不计算。

**接口建议**

不要在前端算金额。可由 `allocation.Report` 新增字段：

```go
type Split struct {
    BucketID  int64 `json:"bucketId"`
    AmountCNY int64 `json:"amountCny"`
}
```

并给 `Current` 增加：

```go
SavingsCNY int64  `json:"savingsCny"`
NextMonth  []Split `json:"nextMonth"`
```

或新增 `AllocationService.NextMonth(period)`；无论哪种，前端只显示 Go 计算的值。

**测试**

- `TestSplitWorkedExample`：规格 6.2 的 8,000 元例子 → 1,600 / 2,400 / 4,000。
- `TestSplitLargestRemainder`：S=1 分、三个缺口时总额仍为 1 分，余数落在最大余数桶。
- `TestSplitNegativeSavings`：S=-2,000，从超配桶撤出，总额 -2,000。
- `TestSplitAtTarget`：所有桶正好在目标时，按目标比例分配且总额精确。
- `TestSplitRequiresCompleteMonth`：未完成月份不返回分配。

**验收**

规格 6.2 的算例和边界测试逐条通过；页面能直接读出“下个月每个桶放多少钱”。

---

### R-15 配置桶必须只作用于 liquid / investment 类型

**优先级：P1**

**现状**

- [service.go:61-76](../internal/ledger/service.go#L61-L76) 的 `allocationBucket` 对 `chosen > 0` 直接返回桶，不检查账户类型。
- 前端在类型变成应收款后隐藏配置桶字段，但 `form.bucketId` 仍保留并提交。
- [allocation.go:280-289](../internal/allocation/allocation.go#L280-L289) 又把所有 `BucketID > 0` 且非负债的账户加进配置基数。

因此把“银行活期”改成“借给他人的钱”后，应收款会继续留在配置桶里，违反规格“应收款不参与配置”。

**目标行为**

- 只有 `category = liquid` 或 `category = investment` 的账户可以保存非空 `bucket_id`。
- 创建/更新时发现不合法桶：返回中文错误，或自动置空并提示；**不能静默写入**。
- 类型变更后，前端立即把 `bucketId` 重置为类型默认或“不参与配置”。
- `allocation.Report` 做防御性检查：即使数据库有脏数据，也只统计 liquid/investment。
- 现有脏数据（如果已有）要清理；建议启动时或迁移中执行一次：
  `UPDATE accounts SET bucket_id = NULL WHERE account_type NOT IN (...)`。

**测试**

- `TestIneligibleAccountCannotTakeBucket`：创建应收款/固定资产/负债并传正桶 ID，被拒绝或桶为空。
- `TestTypeChangeClearsBucket`：活期 → 应收款后，账户不再出现在配置基数。
- `TestAllocationIgnoresDirtyBucketRow`：直接写一条应收款带桶的脏数据，`Report` 仍不计入。

**验收**

配置页不会出现应收款/固定资产/负债的金额；账户类型变更不会留下隐形桶。

---

### R-16 方案调仓线与比例校验

**优先级：P2**

**现状**

- `Plan.RebalanceBandBp` 存在并默认 500，但 `PlanInput` 没有该字段，页面无法修改，`SavePlan` 也不保存。
- `normalizeRatios` 只检查总和为 10000，允许重复的 `BucketID`、允许遗漏某个桶（API 可以构造，UI 目前不会）。
- `positionsFor` 只遍历计划中有的桶；如果计划漏桶，有资金的桶可能不显示，偏离统计也不完整。

**目标行为**

- 方案编辑对话框增加“调仓线（%）”，范围 0–100，默认 5；保存到 `allocation_plans.rebalance_band_bp`。
- 方案必须为三个配置桶各提供一条比例（允许 0），不允许重复 bucket，总和 10000。
- 如果产品不想暴露调仓线编辑，至少从 `Plan`/`PlanInput` 删除该字段，避免“有字段但不可改”的假象；本文推荐实现编辑。

**测试**

- `TestSavePlanPersistsBand`
- `TestSavePlanRejectsDuplicateBucket`
- `TestSavePlanRequiresAllBuckets`

---

## 4. P1/P2：账户与币种

### R-17 编辑账户时“起始月份”和“币种”不能是无效控件

**优先级：P1**

**现状**

- [account-dialog.tsx:207-216](../frontend/src/components/account-dialog.tsx#L207-L216) 编辑时仍显示起始月份；[service.go:174-203](../internal/ledger/service.go#L174-L203) 的 `UpdateAccount` 根本不更新 `start_period`，保存后无变化。
- [account-dialog.tsx:165-178](../frontend/src/components/account-dialog.tsx#L165-L178) 编辑时无条件禁用币种；规格只说“有余额后不可修改”，后端也只在该情况下拒绝，而且 `UpdateAccount` 的 SQL 没有更新 `currency`，所以无余额时也改不了。

**目标行为**

- 方案 A（推荐，范围小）：编辑时起始月份只读，并显示提示“起始月份在创建后不可修改”；币种只在无余额时可改。
- 方案 B：允许修改起始月份，但必须定义它如何影响账户可见月份和历史派生；本规格暂不开放，避免引入未定义行为。
- 币种：
  - 无余额 → 允许改，`UpdateAccount` 更新 `currency`；
  - 有余额 → 禁用并显示原因；
  - 保存时后端再次校验 `CountBalancesForAccount`。

**实现要点**

- 如果采用方案 A，`AccountFormFields` 对 `form.id > 0` 禁用 `MonthPicker`，并移除“保存后可变”的暗示。
- 币种若要支持修改，需要给 `UpdateAccountParams` 增加 `Currency` 并更新 SQL；同时保留“有余额不可改”的后端校验。
- 前端不要只依赖 `form.id` 决定禁用，应基于账户是否有余额（后端已有 `CountBalancesForAccount`，可在 `Account` DTO 增加 `HasBalances` 或提供接口）。

**测试**

- `TestUpdateAccountRejectsCurrencyWithBalances`
- `TestUpdateAccountChangesCurrencyWithoutBalances`
- 前端手动验收：编辑起始月份控件不可用，不再出现“看似保存成功”的假象。

---

### R-18 币种输入必须覆盖任意 ISO 4217

**优先级：P1**

**现状**

[labels.ts:197-209](../frontend/src/lib/labels.ts#L197-L209) 的 `CURRENCIES` 只有 11 种，账户表单是 `Select`，没有自由输入；后端 `normalizeCurrency` 接受任意三字母代码，Frankfurter 也支持 CHF、NZD、SEK、KRW、THB 等。用户有这些币种账户时无法创建。

**目标行为**

- 账户表单和投资记账账户表单允许输入任意合法 ISO 4217 三字母代码。
- 常用币种仍显示中文名称；未知代码显示代码本身。
- 输入统一转为大写、去空格；非法格式给出中文错误。
- `TWD`、`MOP` 等 ECB 不提供的币种继续允许手动汇率；Frankfurter 404 时的中文提示保持有效。

**实现要点**

- 用可输入的 Combobox 或“常用币种 Select + 其他（输入代码）”实现；不要新增大型依赖，优先复用现有 Input/Popover。
- 抽出 `normalizeCurrencyInput` 纯函数，前后端使用同一规则（`^[A-Za-z]{3}$`）。
- `AccountInput.currency` 仍传字符串；Go 的 `normalizeCurrency` 已有。

**测试**

- 前端 Vitest：`normalizeCurrencyInput("usd") === "USD"`、拒绝 `"US"`/`"USDD"`。
- 手动验收：创建 CHF 账户，月度页可填汇率/余额，报告正常折算。

---

### R-19 停用/删除账户的生命周期校验

**优先级：P2**

**现状**

- [service.go:238-260](../internal/ledger/service.go#L238-L260) 的 `CloseAccount`：
  - 所选月份没有余额行时也允许停用（没有“必须记录为 0”的约束）；
  - 不检查该月之后是否还有已记录余额。
- 停用过早会让后续月份变成“没有该账户但仍有余额行”的孤儿记录，月份仍被判为已记录，但账户不再计入。
- [service.go:264-282](../internal/ledger/service.go#L264-L282) 的 `DeleteAccount` 不检查 `ledger_accounts.source_account_id`，删除已同步到投资记账的账户会得到原始 SQLite 外键错误，而不是中文说明。

**目标行为**

- 停用普通账户：必须在所选月份有一条已保存的 `balance = 0`，并提示“请先在月度页把这个月余额记为 0”；该月之后不能再有余额记录。
- 固定资产停用继续拒绝，要求走处置（R-05）。
- 删除账户：如果已被投资记账同步，返回中文提示“这个账户已同步到投资记账，请先删除或归档投资账户”，不暴露 SQLite 错误。
- 删除只允许完全没有余额的账户（现状保留）。

**测试**

- `TestCloseRequiresZeroBalanceInMonth`
- `TestCloseRejectsLaterBalances`
- `TestDeleteSeededAccountGivesChineseError`

---

### R-20 账户详情补齐首月与缺失汇率

**优先级：P2**

**现状**

- [detail.go:108-153](../internal/ledger/detail.go#L108-L153) 的累计收益/累计净投入从第二条余额记录开始算；funded 账户首月的收益和净投入不会进入“累计”。
- 缺汇率时 `month.BalanceCNY` 保持 0，页面“当前余额”显示 `¥0.00`，趋势里又被过滤掉，容易误解。
- `HasChange` 要求最新和最旧余额都非 0，真实的 0 余额会被当成“没有变化”。

**目标行为**

- 第一条记录也按首月规则计算：`existing` 首月不计收益/投入；`funded` 首月按 `prev = 0` 计算收益和投入，与 `Derive` 一致。
- 缺汇率的月份在详情里显示“—”或“缺汇率”，不要显示 `¥0.00`；`CurrentCNY` 增加 `HasRate`/`HasCurrent` 标志。
- `HasChange` 只要求有两条记录且两天都有汇率；0 是有效余额。

**测试**

- `TestAccountDetailFundedFirstMonthGain`
- `TestAccountDetailMissingRateShowsNoAmount`
- `TestAccountDetailZeroBalanceHasChange`

---

## 5. P2：周记模块边缘语义

### R-21 周记未来账户、单账户曲线与归档语义

**优先级：P2**

**现状**

- [weekly/derive.go:118-123](../internal/weekly/derive.go#L118-L123) 对未来开户周强行从区间起点造一条平线；[weekly/report.go:332-334](../internal/weekly/report.go#L332-L334) 又把它排除在合计外，导致表格显示余额、合计不含它。
- [weekly/derive.go:183](../internal/weekly/derive.go#L183) 的 `CumulativeGain` 用的是账户期初金额，不是所选区间的期初；当区间从账户中途开始时，单账户曲线包含区间之前的收益。
- [weekly/report.go:129-134](../internal/weekly/report.go#L129-L134) 跳过归档账户；归档会让 XIRR 的起点和历史现金流都改变，与“年化从第一笔钱起算、与区间无关”冲突。
- `SaveLedgerAccount` 的 update 不更新 `sort_order`，`AccountInput.note` 也没有 UI；这些字段目前是死功能。

**目标行为**

- 报告周之前尚未开始的账户：
  - 表格显示“未开始”或暂不列出；
  - 不显示伪造的期初/期末；
  - 不进入合计、曲线、柱、收益率。
- 单账户曲线（`AccountReport.Curve`）的 `CumulativeGain` 与组合曲线一致：使用所选区间开始前的账户余额，不使用账户自身期初。
- 归档语义必须明确并写入主规格，二选一：
  - **推荐**：归档只影响“当前页面是否显示”，不改变历史收益/XIRR；为归档账户记录归档周，报告只排除归档周之后的数据；
  - 或者：归档明确表示“从此不再计入任何投资页数字”，主规格同步说明 XIRR 会随归档变化。
  在决定前不要扩大当前 `is_archived` 布尔值的语义。
- 如果不打算支持排序/备注，删除 `sort_order` 更新和 `note` 字段的暗示；如果要支持，补 UI 和 update SQL。推荐最小化：保留列，但不在本期实现排序，备注在账户对话框补输入。

**测试**

- `TestFutureAccountNotShownAsCurrent`
- `TestAccountCurveGainUsesRangeOpening`
- `TestArchivedAccountSemantics`（按最终决定断言）

---

## 6. 派生完整性（P2）

### R-22 外币受限账户缺汇率不得清空整月

**优先级：P2**

**现状**

[derive.go:111-118](../internal/ledger/derive.go#L111-L118) 的 `contributionIncomeInCNY` 遇到缺汇率直接返回 `Figures{}, err`；`buildMonth` 忽略 `ErrMissingRate` 后使用这个零值，导致其他账户的派生数字也消失。其他账户类型在 `deriveRow` 里是逐行跳过并标记 `complete=false` 的，行为不一致。

**目标行为**

- 一个外币公积金/养老金缺汇率时，只有该账户的贡献收入不可用；其他账户的净资产、收益、折旧、储蓄继续计算。
- 整月 `Complete=false`，页面提示是哪个币种/哪个账户缺汇率。
- `Figures.Complete` 必须由 `view.Complete` 和派生完整性共同决定，不能被覆盖。

**实现要点**

- 把 contribution income 的计算移入 `deriveRow`，或用返回 `(total, complete, error)` 的收集函数，缺汇率时跳过并标记。
- [month.go:217-220](../internal/ledger/month.go#L217-L220) 不要直接用 `figures.Complete = view.Complete` 覆盖；应合并。
- 当前月汇率存在、上月汇率缺失时，也应把该行标记为不可派生；`MissingRates`/`Complete` 要把“上月缺汇率”纳入提示。
- `AccountDetail` 的 `HasRate` 逻辑同步（见 R-20）。

**测试**

- `TestForeignRestrictedAccountMissingRateDoesNotBlankMonth`
- `TestMissingPreviousRateMarksMonthIncomplete`
- `TestCompleteMonthHasCompleteFigures`

---

### R-23 API 返回值与死代码清理

**优先级：P2**

**现状**

- [service.go:143-210](../internal/ledger/service.go#L143-L210) 的 `UpdateAccount` 返回 `Account{}`，前端虽然忽略返回值，但 API 语义是“更新后账户”，容易让后续调用方误用。
- [weekly/account.go:136-144](../internal/weekly/account.go#L136-L144) 的 `UpdateLedgerAccount` 不更新 `sort_order`，但 `AccountInput` 接受它；目前没有排序 UI，属于半截能力。
- 以下导出/字段目前无人使用：
  - `fx.Service.ClearRate`（[fx/service.go:207-214](../internal/fx/service.go#L207-L214)）；
  - `ledger.AccountType.IsCashFlowOnly`（[class.go:152-157](../internal/ledger/class.go#L152-L157)）；
  - `report.MetricResult`（[report/service.go:49-54](../internal/report/service.go#L49-L54)）；
  - `report.TrendPoint.ChangeByCategory`（[report/charts.go:18-21](../internal/report/charts.go#L18-L21)）；
  - `ledger.MonthSeries.Currencies`（[series.go:18](../internal/ledger/series.go#L18)）。

**目标行为**

- `UpdateAccount` 更新后返回真实账户（复用 `GetAccount` 或更新后的行）。
- 周记账户编辑如果要保留 `sort_order` 字段，就实现更新和 UI；否则从 `AccountInput`/文档中移除，避免“传了但无效”。
- 上述死代码二选一：
  - 接入 UI/报表（例如把 `ChangeByCategory` 用于趋势页的环比展示）；
  - 或删除，减少后续 Agent 误以为已有能力。
- 不要求性能重构，但记录一个后续性能事项：`ledger.Series` 每构造一个月份都会重复查询账户/余额/汇率，`allocation.Report`、`report.Health`、`Overview` 在同一页面各调一次；历史变长后应增加一次性的 `SeriesSnapshot` 读取。本期只做注释/issue，不强制实现。

**测试**

- `TestUpdateAccountReturnsUpdatedAccount`
- 与 R-02 共用的 `TestUpdateAccountKeepsRevaluationBase` 也要覆盖返回值不为零值。
- 清理死代码后现有测试不回归。

---

## 7. 实施顺序

### 第一批：账务正确性（先做）

1. R-01 固定资产购置月
2. R-02 编辑账户保留重估基准
3. R-03 早期重估传播
4. R-04 重估月重复保存
5. R-09 `as_of`
6. R-06 珠宝 0 值
7. R-22 外币受限账户缺汇率

这一批完成后先跑 `go test ./internal/...`，确认 `ledger`、`report` 的现有测试全部通过。

### 第二批：M1/M3 阻断项

8. R-05 处置 UI
9. R-14 下月分配算法
10. R-15 配置桶校验
11. R-10 未完成月份
12. R-11 首月
13. R-17 起始月份/币种
14. R-18 币种输入

### 第三批：报表/账户/周记边缘

15. R-12 负储蓄
16. R-13 养老金/年度化
17. R-19 停用/删除
18. R-20 账户详情
19. R-21 周记边缘
20. R-16 方案调仓线/比例
21. R-07 固定资产表单/基准值
22. R-08 月度备注/贡献收入

### 第四批：清理与全量验证

23. R-23 API 返回值/死代码清理
24. R-24 文档同步（见下）
25. `wails3 task check`
26. 用 `tools/seed` 生成一套数据，逐页手动走查

---

## 8. 文档同步（R-24）

代码行为确定后，必须同步修改：

- [personal-finance-dev-spec.md](personal-finance-dev-spec.md)：
  - M3 状态：在下月分配完成前不能标“done”；
  - 固定资产购置月规则（R-01）；
  - 重估/编辑/重复保存语义（R-02–R-04）；
  - 处置 UI 与不可撤销性（R-05）；
  - 未完成月份与首月报表规则（R-10、R-11）；
  - 归档语义（R-21）；
  - 如果采用“编辑时起始月份只读”，写明。
- [07-数据库结构.md](../docs/07-数据库结构.md)：归档功能不再是“尚未开放”；如保留，写明 `is_archived` 的最终语义。
- [04-计算公式.md](../docs/04-计算公式.md)：固定资产购置月公式/边界；养老金不计入投资收益率；未完成月份不进入派生汇总。
- [10-常见问题.md](../docs/10-常见问题.md)：补充“如何处置固定资产”“为什么某个月不在趋势里”“为什么编辑账户不改起始月份”。
- [09-代码规范与测试.md](../docs/09-代码规范与测试.md)：把新增测试类型加入清单。
- 如果本期不实现 R-08 的备注/贡献收入展示，删除或修正文档中的相反描述。

---

## 9. 验收与测试矩阵

| 工作包 | 必跑测试 |
|---|---|
| R-01 | `TestDeriveFundedFixedAssetPurchase`、`TestDeriveFixedAssetPurchaseAfterStart`、`TestDeriveExistingFixedAssetFirstMonth` |
| R-02 | `TestUpdateAccountKeepsRevaluationBase`、`TestUpdateAccountRateChangeRebasesAtLatest` |
| R-03 | `TestRevaluationOfEarlierMonthRecalculatesLaterValues`、`TestRevaluationStopsAtNextManualValue` |
| R-04 | `TestResavingRevaluationMonthIsIdempotent`、`TestChangingRevaluationValueRebases` |
| R-05 | `TestMonthDisposalEndToEnd` + 手动验收 |
| R-06 | `TestJewelryWithoutValueIsMissing`、`TestJewelleryCarriesForward`（现有） |
| R-07 | `TestFixedAssetBlankRateUsesDefault`、`TestFixedAssetInvalidPurchasePeriodReturnsError`、`TestJewelryPurchasePriceOptional`、`TestCreateFixedAssetWithCurrentBase` |
| R-08 | `TestMonthlyNoteRoundTrip`、`TestMonthlyNoteCanBeCleared`、`TestContributionIncomeIsReturnedForPension` |
| R-09 | `TestBalanceUpsertUpdatesAsOf`、`TestBalanceUpsertEmptyAsOfKeepsStored` |
| R-10 | `TestIncompleteMonthIsExcludedFromOverviewAndTrend`、`TestIncompleteMonthIsExcludedFromAllocation`、`TestExportKeepsIncompleteFlagWithBlankDerivedTotals` |
| R-11 | `TestOverviewFirstMonthHasNoMonthChange`、`TestTrendSkipsFirstMonthSavings` |
| R-12 | 前端轴/映射测试 + 手动验收 |
| R-13 | `TestPensionGrowthIsNotInvestmentReturn`、`TestAnnualizeUsesContiguousMonths` |
| R-14 | `TestSplitWorkedExample`、`TestSplitLargestRemainder`、`TestSplitNegativeSavings`、`TestSplitAtTarget` |
| R-15 | `TestIneligibleAccountCannotTakeBucket`、`TestTypeChangeClearsBucket`、`TestAllocationIgnoresDirtyBucketRow` |
| R-17 | `TestUpdateAccountChangesCurrencyWithoutBalances`、`TestUpdateAccountRejectsCurrencyWithBalances` |
| R-18 | `normalizeCurrencyInput` Vitest + 手动 CHF 账户验收 |
| R-19 | `TestCloseRequiresZeroBalanceInMonth`、`TestDeleteSeededAccountGivesChineseError` |
| R-20 | `TestAccountDetailFundedFirstMonthGain`、`TestAccountDetailMissingRateShowsNoAmount` |
| R-21 | `TestFutureAccountNotShownAsCurrent`、`TestAccountCurveGainUsesRangeOpening` |
| R-22 | `TestForeignRestrictedAccountMissingRateDoesNotBlankMonth`、`TestMissingPreviousRateMarksMonthIncomplete` |
| R-23 | `TestUpdateAccountReturnsUpdatedAccount` + 现有测试不回归 |

最终命令：

```bash
go test ./internal/...
cd frontend && npm run test
wails3 task check
```

### 9.1 手动验收脚本

在没有真实数据的临时文件夹中运行（不要使用 `bin\data` 或真实账本）：

1. 用 `tools/seed` 生成一份有完整月份、固定资产和汇款的数据，逐页打开确认没有报错。
2. 先在首月记录现金 100,000；下个月把现金记录为 0，并新建一个 `funded` 固定资产 100,000（购置月为下个月）；保存后确认下个月“存下的钱”为 0，而不是 −100,000。
3. 给固定资产做一次重估，随后只修改账户名称；确认下个月自动价值仍从重估值折旧。
4. 修改较早月份的重估值；确认后续月份余额/重估/折旧同步变化。
5. 在月度页处置一辆车，填写售价；确认价值归 0、账户停用、次月不再出现、账户详情显示售价。
6. 新建珠宝账户不填价值；确认显示“还没填”，不出现 0.00；填入估值后下月沿用。
7. 只填当前月一个账户，打开总览/趋势；确认不出现净资产骤降；填齐后确认恢复。
8. 在配置页用 40/30/30 方案、8,000 元储蓄；确认下月分配为 1,600 / 2,400 / 4,000。
9. 把活期账户类型改为“借给他人的钱”；确认它从配置基数中消失。
10. 新建 CHF 账户；确认可输入币种、月度页可填 CHF 汇率和余额。
11. 新建一个开户日期在未来的投资记账账户；确认表格不显示伪造的当前余额，合计不含它。
12. 切换浅色/深色主题，确认新增的图表/表格在两种主题下可读。

---

## 10. 不在本期范围

以下问题已识别，但本期不做，避免 scope 膨胀：

- 安装包、移动端、多用户、云同步、银行/券商自动连接。
- 单笔交易、消费分类、收入/支出/储蓄率。
- 预测、目标、方案收益预测。
- 投资记账与月度账户的自动同步/漂移提醒；一次性拷贝仍是设计。
- 手动备份的 UI 删除功能（可继续通过“打开备份文件夹”在资源管理器删除）。
- 周记账账户排序/归档后的历史重建，除非 R-21 的产品决定要求。
- 为历史数据做大规模迁移；未发布阶段优先修正写入路径，必要时用一次性清理 SQL。

## 11. 已定的默认决策

为避免后续 Agent 反复询问，本期按以下默认值执行；如产品负责人改变决定，先改本节再改代码：

1. 固定资产购置月按 `purchase_period` 识别，`opening_kind` 不再是唯一依据（R-01）。
2. 编辑账户时，起始月份**只读**；币种在无余额时可改（R-17）。
3. 未完成月份不进入派生图表/指标/配置（R-10）。
4. 趋势页显示负储蓄柱，不隐藏（R-12）。
5. 下月分配使用当月完整月份的 `Figures.SavingsCNY`（JSON `savingsCny`）作为 S（R-14）。
6. 珠宝/收藏品没有估值时为缺失，不自动记 0（R-06）。
7. 归档语义在 R-21 中二选一；默认推荐“归档保留历史，只影响当前展示”，并在实现前先更新主规格。
8. 本期处置不可撤销；撤销处置另立需求（R-05）。
