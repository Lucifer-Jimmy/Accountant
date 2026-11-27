import { useEffect, useMemo, useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useBlocker } from "react-router"
import { toast } from "sonner"
import {
  CalendarCheck,
  Check,
  ChevronLeft,
  ChevronRight,
  Download,
  RefreshCw,
  SlidersHorizontal,
} from "lucide-react"

import { Service as FxService } from "@bindings/accountant/internal/fx"
import {
  BalanceSource,
  Service as LedgerService,
  type MonthInputView,
  type MonthView,
  type Row,
  type RowInput,
} from "@bindings/accountant/internal/ledger"
import { Button } from "@/components/ui/button"
import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Badge } from "@/components/ui/badge"
import { Skeleton } from "@/components/ui/skeleton"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { MoneyInput } from "@/components/money-input"
import { MonthPicker } from "@/components/month-picker"
import { EmptyState, PageDescription, PageHeader, PageTitle } from "@/components/page-header"
import { formatDay } from "@/lib/dates"
import { errorMessage } from "@/lib/errors"
import {
  CATEGORY_EXAMPLES,
  CATEGORY_ORDER,
  accountTypeLabel,
  categoryLabel,
  categoryOfType,
  colorForCategory,
  currencyName,
  isFixedAssetType,
  isLiabilityType,
  takesEarnings,
  takesNetContribution,
  valueSourceLabel,
} from "@/lib/labels"
import {
  centsToInput,
  formatCNY,
  formatMoney,
  formatMoneyUnit,
  formatPeriod,
  formatSignedCNY,
  normalizeAmount,
} from "@/lib/money"
import { displayAccountNo } from "@/lib/mask"
import { cn } from "@/lib/utils"

type RowState = {
  accountId: number
  balance: string
  netContribution: string
  earnings: string
  disposalPrice: string
  asOf: string
}

/**
 * Draft is what the user has typed on the monthly page and not saved: only the
 * rows they changed. It lives in the page, not the form, so reloading the month
 * never wipes what was typed.
 */
type Draft = {
  rows: Record<number, RowState>
}

const EMPTY_DRAFT: Draft = { rows: {} }

/** The order of the category tabs: the four asset categories, then liabilities. */
const TABS = CATEGORY_ORDER

/**
 * MonthlyPage shows a month one category at a time: each tab lists its accounts
 * by name, balance and update date, and opens an account's own dialog to type
 * the figures. The tabs can be filled in any order.
 */
export function MonthlyPage() {
  const toRecord = useQuery({
    queryKey: ["period-to-record"],
    queryFn: () => LedgerService.PeriodToRecord(),
  })
  const [chosen, setChosen] = useState<string | null>(null)
  const period = chosen ?? toRecord.data ?? null
  const [draft, setDraft] = useState<Draft>(EMPTY_DRAFT)
  const [pendingPeriod, setPendingPeriod] = useState<string | null>(null)
  const [tab, setTab] = useState(0)
  const [openAccount, setOpenAccount] = useState<Row | null>(null)
  const [ratesOpen, setRatesOpen] = useState(false)

  const month = useQuery({
    queryKey: ["month", period],
    enabled: period !== null,
    queryFn: async () => {
      const current = period ?? ""
      const view = await LedgerService.Month(current)
      // A month without a stored rate fetches it even when last month's rate
      // stands in: carrying a rate is only the offline fallback.
      const unfetched = view.unfetchedRates ?? []
      if (unfetched.length === 0) {
        return view
      }
      await FxService.Fetch(current, unfetched).catch(() => undefined)
      return LedgerService.Month(current)
    },
  })

  // A draft only counts once it differs from what the month loaded with: an
  // input that was touched and left unchanged is not unsaved work.
  const dirty = month.data ? dirtyDraft(month.data, draft) : false
  const blocker = useBlocker(dirty)
  useEffect(() => {
    if (!dirty) {
      return
    }
    const guard = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ""
    }
    window.addEventListener("beforeunload", guard)
    return () => window.removeEventListener("beforeunload", guard)
  }, [dirty])

  const switchTo = (next: string) => {
    if (next === period) {
      return
    }
    if (dirty) {
      setPendingPeriod(next)
      return
    }
    // The draft belongs to the month that was open, so it goes with it; left
    // behind, it would make the next visit look edited.
    setDraft(EMPTY_DRAFT)
    setTab(0)
    setChosen(next)
  }

  const view = month.data
  const grouped = useMemo(() => groupByCategory(view?.rows ?? []), [view])
  const activeCategory = TABS[tab]
  const activeRows = grouped.get(activeCategory) ?? []

  return (
    <div>
      <PageHeader>
        <div>
          <PageTitle>月度记录</PageTitle>
          <PageDescription>每月抄一次月底余额；变化、存下的钱和收益自动算</PageDescription>
        </div>
        {period ? <PeriodPicker period={period} onChange={switchTo} /> : null}
      </PageHeader>

      {toRecord.isLoading || month.isLoading ? <Skeleton className="h-32 w-full" /> : null}
      {toRecord.isError ? (
        <p className="text-destructive text-sm">{errorMessage(toRecord.error)}</p>
      ) : null}
      {month.isError ? (
        <div className="flex flex-wrap items-center gap-3">
          <p className="text-destructive text-sm">{errorMessage(month.error)}</p>
          {toRecord.data && toRecord.data !== period ? (
            <Button variant="outline" size="sm" onClick={() => switchTo(toRecord.data!)}>
              去{formatPeriod(toRecord.data)}
            </Button>
          ) : null}
        </div>
      ) : null}

      {month.data ? (
        <div className="mt-2 grid gap-4">
          <MonthSummaryCard view={month.data} dirty={dirty} />

          <Card className="gap-0 py-0">
            <header className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-3">
              <ToggleGroup
                type="single"
                variant="default"
                size="sm"
                spacing={1}
                value={activeCategory}
                onValueChange={(value) => {
                  if (!value) {
                    return
                  }
                  const index = TABS.indexOf(value as (typeof TABS)[number])
                  if (index >= 0) {
                    setTab(index)
                  }
                }}
                className="flex-wrap"
              >
                {TABS.map((category) => {
                  const entries = grouped.get(category) ?? []
                  const missing = entries.filter(
                    (row) =>
                      shownBalance(row, draft.rows[row.account.id] ?? rowStateOf(row)) === null,
                  ).length
                  const done = entries.length > 0 && missing === 0
                  return (
                    <ToggleGroupItem
                      key={category}
                      value={category}
                      className="data-[state=on]:bg-foreground data-[state=on]:text-background gap-1.5 rounded-full px-3 text-xs"
                    >
                      <span
                        className="size-1.5 rounded-full"
                        style={{ backgroundColor: colorForCategory(category) }}
                      />
                      {categoryLabel(category)}
                      {entries.length > 0 ? (
                        <span className="tabular-nums opacity-70">
                          {done ? "✓" : `${entries.length - missing}/${entries.length}`}
                        </span>
                      ) : null}
                    </ToggleGroupItem>
                  )
                })}
              </ToggleGroup>
              <div className="flex items-center gap-2">
                <Button variant="outline" size="sm" onClick={() => setRatesOpen(true)}>
                  <SlidersHorizontal /> 汇率
                  {(month.data.missingRates ?? []).length > 0 ? (
                    <span className="bg-destructive size-1.5 rounded-full" aria-label="有缺失" />
                  ) : null}
                </Button>
                <SaveButton view={month.data} draft={draft} onSaved={() => setDraft(EMPTY_DRAFT)} />
              </div>
            </header>

            <div className="px-5 py-4">
              <div className="mb-3">
                <h2 className="text-sm font-semibold">{categoryLabel(activeCategory)}</h2>
                <p className="text-muted-foreground mt-0.5 text-xs">点一个账户填余额和更新日期</p>
              </div>

              {activeRows.length === 0 ? (
                <EmptyState
                  title={`这个月没有${categoryLabel(activeCategory)}账户`}
                  description={`${categoryLabel(activeCategory)}放${CATEGORY_EXAMPLES[activeCategory]}。在「账户」页添加时，起始月份选这个月或更早。`}
                  action={
                    // With no account at all the card above already offers this.
                    (view?.rows ?? []).length > 0 ? (
                      <Button variant="outline" size="sm" asChild>
                        <Link to="/accounts">添加账户</Link>
                      </Button>
                    ) : undefined
                  }
                />
              ) : (
                <ul className="divide-y">
                  {activeRows.map((row) => {
                    const state = draft.rows[row.account.id] ?? rowStateOf(row)
                    const shown = shownBalance(row, state)
                    const filled = shown !== null
                    return (
                      <li key={row.account.id}>
                        <Button
                          type="button"
                          variant="ghost"
                          onClick={() => setOpenAccount(row)}
                          className="h-auto w-full justify-between gap-4 rounded-md px-2 py-3 text-left"
                        >
                          <span className="flex min-w-0 items-center gap-2.5">
                            <StatusDot filled={filled} />
                            <span className="flex min-w-0 flex-col">
                              <span className="truncate text-sm font-medium">
                                {row.account.name}
                                {row.account.accountNoMasked ? (
                                  <span className="text-muted-foreground ml-1.5 text-xs font-normal">
                                    {displayAccountNo(row.account.accountNoMasked)}
                                  </span>
                                ) : null}
                              </span>
                              <span className="text-muted-foreground mt-0.5 text-xs font-normal">
                                {accountTypeLabel(row.account.accountType)}
                                {isFixedAssetType(row.account.accountType)
                                  ? ` · ${valueSourceLabel(row.balanceSource)}`
                                  : ""}
                                {state.asOf ? ` · ${formatDay(state.asOf)}更新` : ""}
                              </span>
                            </span>
                          </span>
                          <span className="flex items-center gap-3">
                            <span
                              className={cn(
                                "num text-sm tabular-nums",
                                filled ? "" : "text-muted-foreground",
                              )}
                            >
                              {shown !== null ? formatMoney(shown, row.account.currency) : "还没填"}
                            </span>
                            <ChevronRight className="text-muted-foreground size-4" />
                          </span>
                        </Button>
                      </li>
                    )
                  })}
                </ul>
              )}
            </div>
          </Card>
        </div>
      ) : null}

      {month.data ? (
        <AccountDialog
          row={openAccount}
          period={month.data.period}
          state={
            openAccount ? (draft.rows[openAccount.account.id] ?? rowStateOf(openAccount)) : null
          }
          onChange={(patch) => {
            if (!openAccount) {
              return
            }
            const row = openAccount
            setDraft((current) => {
              const next = {
                ...(current.rows[row.account.id] ?? rowStateOf(row)),
                ...patch,
              }
              // A row that ends up exactly as it loaded is not a change: the
              // dialog seeds its fields, so opening and closing one must not
              // leave the month looking edited.
              const original = rowStateOf(row)
              const same =
                next.balance === original.balance &&
                next.netContribution === original.netContribution &&
                next.earnings === original.earnings &&
                next.disposalPrice === original.disposalPrice &&
                next.asOf === original.asOf
              const rows = { ...current.rows }
              if (same) {
                delete rows[row.account.id]
              } else {
                rows[row.account.id] = next
              }
              return { ...current, rows }
            })
          }}
          onClose={() => setOpenAccount(null)}
        />
      ) : null}

      <RatesDialog
        open={ratesOpen}
        onOpenChange={setRatesOpen}
        period={month.data?.period ?? ""}
        rates={{
          saved: month.data?.rates ?? [],
          missing: month.data?.missingRates ?? [],
        }}
      />

      <ConfirmDialog
        open={pendingPeriod !== null}
        title="放弃未保存的修改？"
        description="这个月填的内容还没有保存，切换月份后会丢失。"
        confirmLabel="放弃并切换"
        destructive
        onConfirm={() => {
          setDraft(EMPTY_DRAFT)
          setTab(0)
          setChosen(pendingPeriod)
          setPendingPeriod(null)
        }}
        onCancel={() => setPendingPeriod(null)}
      />
      <ConfirmDialog
        open={blocker.state === "blocked"}
        title="放弃未保存的修改？"
        description="这个月填的内容还没有保存，离开这一页后会丢失。"
        confirmLabel="放弃并离开"
        destructive
        onConfirm={() => blocker.proceed?.()}
        onCancel={() => blocker.reset?.()}
      />
    </div>
  )
}

/** MonthSummaryCard says where the month stands and what saving produced. */
function MonthSummaryCard({ view, dirty }: { view: MonthView; dirty: boolean }) {
  const figures = view.figures
  // No account is open in the month: there is nothing to fill in yet, and
  // calling the month a starting point would send the user nowhere.
  if ((view.rows ?? []).length === 0) {
    return (
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <CardTitle>{formatPeriod(view.period)}还没有账户</CardTitle>
              <CardDescription>
                先在「账户」页添加，起始月份选这个月或更早，这里才有余额可填。
              </CardDescription>
            </div>
            <Button asChild size="sm">
              <Link to="/accounts">添加账户</Link>
            </Button>
          </div>
        </CardHeader>
      </Card>
    )
  }
  if (view.firstMonth) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>{formatPeriod(view.period)}只是起点</CardTitle>
          <CardDescription>
            第一个月没有上月可比，只建立基准。下个月起这里显示变化、存下的钱和投资收益。
          </CardDescription>
        </CardHeader>
      </Card>
    )
  }
  if (!view.complete || !figures) {
    const missing = missingText(view)
    return (
      <p className="text-muted-foreground text-sm">
        {missing ? `还差 ${missing}没填；` : ""}填齐并保存后，这里显示这个月的净资产变化。
      </p>
    )
  }
  return (
    <Card>
      <CardHeader>
        <CardTitle>已保存</CardTitle>
        <CardDescription>
          净资产 {formatSignedCNY(figures.netWorthChangeCny)} · 存下 {formatCNY(figures.savingsCny)}
          {dirty ? " · 有还没保存的修改" : ""}
        </CardDescription>
      </CardHeader>
    </Card>
  )
}

/** SaveButton stores the month and clears the draft. */
function SaveButton({
  view,
  draft,
  onSaved,
}: {
  view: MonthView
  draft: Draft
  onSaved: () => void
}) {
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (input: MonthInputView) => LedgerService.SaveMonth(input),
    onSuccess: (saved) => {
      const missing = missingText(saved)
      toast.success(saved.complete || !missing ? "已保存" : `已保存，还差 ${missing}没填`)
      queryClient.setQueryData(["month", saved.period], saved)
      onSaved()
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  return (
    <Button
      size="sm"
      disabled={save.isPending}
      onClick={() => {
        const input: MonthInputView = {
          period: view.period,
          rows: (view.rows ?? []).map<RowInput>((row) => {
            const state = draft.rows[row.account.id] ?? rowStateOf(row)
            return {
              accountId: row.account.id,
              balance: balanceToSave(row, state),
              netContribution: normalizeAmount(state.netContribution),
              earnings: normalizeAmount(state.earnings),
              disposalPrice: normalizeAmount(state.disposalPrice),
              asOf: state.asOf,
              note: "",
            }
          }),
        }
        save.mutate(input)
      }}
    >
      {save.isPending ? "保存中…" : "保存本月"}
    </Button>
  )
}

/**
 * AccountDialog is one account's page: the balance, the day it was read, and
 * every month recorded before. The amount field opens empty: only what is typed
 * counts as the new figure, an empty field keeps what the month already holds,
 * and the placeholder (balanceHint) says which figure it shows.
 */
function AccountDialog({
  row,
  period,
  state,
  onChange,
  onClose,
}: {
  row: Row | null
  period: string
  state: RowState | null
  onChange: (patch: Partial<RowState>) => void
  onClose: () => void
}) {
  const history = useQuery({
    queryKey: ["account-detail", row?.account.id],
    enabled: row !== null,
    queryFn: () => LedgerService.AccountDetail(row!.account.id),
  })
  if (row === null || state === null) {
    return null
  }
  const fixed = isFixedAssetType(row.account.accountType)
  const liability = isLiabilityType(row.account.accountType)
  // Debts are entered as the positive amount owed; a negative one means the
  // bank owes the user, which is rare enough to point out.
  const negativeBalance = liability && (shownBalance(row, state) ?? 0) < 0
  const past = (history.data?.months ?? [])
    .filter((month) => month.period !== period)
    .slice(-6)
    .reverse()

  return (
    <Dialog open onOpenChange={(next) => (!next ? onClose() : undefined)}>
      <DialogContent className="max-h-[88vh] max-w-lg overflow-y-auto">
        <DialogHeader>
          <DialogTitle>
            {row.account.name}
            {row.account.accountNoMasked ? (
              <span className="text-muted-foreground ml-2 text-sm font-normal">
                {displayAccountNo(row.account.accountNoMasked)}
              </span>
            ) : null}
          </DialogTitle>
        </DialogHeader>

        <FieldGroup className="gap-4">
          <Field>
            <FieldLabel htmlFor="as-of">更新日期</FieldLabel>
            <Input
              id="as-of"
              type="date"
              value={state.asOf}
              max={today()}
              onChange={(event) => onChange({ asOf: event.target.value })}
              className="num w-44"
            />
            <FieldDescription>查看这个余额的日期，一般填月底</FieldDescription>
          </Field>

          <Field>
            <FieldLabel>
              {fixed
                ? "本月价值"
                : liability
                  ? `${formatPeriod(period)}还欠多少`
                  : `${formatPeriod(period)}的余额`}
            </FieldLabel>
            <MoneyInput
              value={state.balance}
              onValueChange={(balance) => onChange({ balance })}
              currency={row.account.currency}
              placeholder={balanceHint(row)}
            />
            {liability ? (
              <FieldDescription className={cn(negativeBalance && "text-warning")}>
                {negativeBalance
                  ? "负数表示银行欠你钱；如果这是欠款，请填正数。"
                  : "填正数；信用卡多还了钱才填负数。"}
              </FieldDescription>
            ) : null}
            {fixed ? (
              <FieldDescription>
                {row.hasBalance && row.balanceSource === BalanceSource.BalanceSourceRevaluation
                  ? `留空就保留本月已记的 ${formatMoney(row.balance, row.account.currency)}；填了就按新填的估值记，差额算重估。`
                  : `留空就是自动折旧后的 ${formatMoney(row.automaticValue, row.account.currency)}；填了就按你填的估值记，差额算重估。`}
              </FieldDescription>
            ) : null}
            {takesNetContribution(row.account.accountType) ? (
              <Field className="mt-2">
                <FieldLabel className="text-muted-foreground text-xs font-normal">
                  本月净投入（可选）
                </FieldLabel>
                <MoneyInput
                  value={state.netContribution}
                  onValueChange={(netContribution) => onChange({ netContribution })}
                  currency={row.account.currency}
                  placeholder="0.00"
                />
                <FieldDescription className="text-xs">
                  {row.account.accountType === "housing_fund"
                    ? "工资里每月缴的不用填；取出或冲抵房贷时填负数。"
                    : "这个月从别的账户转进来的钱，转出填负数。不填按 0 算，转进来的钱会算成收益。"}
                </FieldDescription>
              </Field>
            ) : null}
            {takesEarnings(row.account.accountType) ? (
              <Field className="mt-2">
                <FieldLabel className="text-muted-foreground text-xs font-normal">
                  本月收益（可选）
                </FieldLabel>
                <MoneyInput
                  value={state.earnings}
                  onValueChange={(earnings) => onChange({ earnings })}
                  currency={row.account.currency}
                  placeholder="0.00"
                />
                <FieldDescription className="text-xs">
                  App 里看到的当月收益。不填按 0 算，余额的变化都算作存下的钱。
                </FieldDescription>
              </Field>
            ) : null}
          </Field>

          <Field>
            <FieldLabel>往月记录</FieldLabel>
            {past.length === 0 ? (
              <FieldDescription>还没有更早的记录</FieldDescription>
            ) : (
              <ul className="divide-y rounded-lg border text-sm">
                {past.map((month) => (
                  <li
                    key={month.period}
                    className="flex items-center justify-between gap-3 px-3 py-1.5"
                  >
                    <span className="text-muted-foreground text-xs">
                      {formatPeriod(month.period)}
                      {month.asOf ? ` · ${formatDay(month.asOf)}` : ""}
                    </span>
                    <span className="num tabular-nums">
                      {formatMoney(month.balance, row.account.currency)}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </Field>
        </FieldGroup>

        <DialogFooter>
          <Button onClick={onClose}>
            <Check /> 完成
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** RatesDialog holds the month's exchange rates. */
function RatesDialog({
  open,
  onOpenChange,
  period,
  rates,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  period: string
  rates: {
    saved: {
      currency: string
      rate: string
      source: string
      rateDate: string
      provisional: boolean
      carried: boolean
      needsMonthEnd: boolean
    }[]
    missing: string[]
  }
}) {
  const queryClient = useQueryClient()
  const fetchMissing = useMutation({
    mutationFn: () => FxService.Fetch(period, rates.missing),
    onSuccess: (result) => {
      if ((result.failed ?? []).length > 0) {
        toast.warning("有币种没取到汇率，请手动填写")
      } else {
        toast.success("汇率已更新")
      }
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const refetch = useMutation({
    mutationFn: (overwriteManual: boolean) => FxService.Refetch(period, overwriteManual),
    onSuccess: (result) => {
      const saved = (result.saved ?? []).length
      const skipped = (result.skipped ?? []).length
      const failed = (result.failed ?? []).length
      if (failed > 0) {
        toast.warning("有币种没取到汇率，请手动填写")
      } else if (skipped > 0) {
        toast.success(`汇率已更新；${skipped} 个手动填写的没有覆盖`)
      } else if (saved > 0) {
        toast.success("汇率已更新")
      }
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const [overwriteOpen, setOverwriteOpen] = useState(false)
  // Re-fetching keeps hand-typed rates unless the user confirms replacing them.
  const manualCount = rates.saved.filter((rate) => rate.source === "manual").length
  const updateRate = useMutation({
    mutationFn: ({ currency, rate }: { currency: string; rate: string }) =>
      FxService.SetRate(period, currency, rate),
    onSuccess: () => {
      toast.success("汇率已保存")
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>汇率</DialogTitle>
          <DialogDescription>
            外币余额按这里的汇率折成人民币。汇率可以从欧洲央行获取，也可以直接改。
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-2">
          <div className="flex items-center justify-between">
            <span className="text-sm font-medium">本月汇率</span>
            <div className="flex items-center gap-1">
              {rates.saved.some((rate) => rate.needsMonthEnd) ? (
                <Button variant="ghost" size="sm" onClick={() => refetch.mutate(false)}>
                  <CalendarCheck /> 更新为月末汇率
                </Button>
              ) : null}
              {/* Refetching replaces the ECB rates; hand-typed ones stay unless
                  the confirm above them says otherwise. */}
              {rates.saved.length + rates.missing.length > 0 ? (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => (manualCount > 0 ? setOverwriteOpen(true) : refetch.mutate(false))}
                >
                  <RefreshCw /> 重新获取
                </Button>
              ) : null}
              {rates.missing.length > 0 ? (
                <Button variant="ghost" size="sm" onClick={() => fetchMissing.mutate()}>
                  <Download /> 获取缺少的汇率
                </Button>
              ) : null}
            </div>
          </div>
          {rates.saved.length === 0 && rates.missing.length === 0 ? (
            <p className="text-muted-foreground text-sm">本月都是人民币账户，不需要汇率</p>
          ) : null}
          {rates.saved.map((rate) => (
            <div
              key={`${rate.currency}-${rate.rate}-${rate.rateDate}`}
              className="flex items-center gap-2"
            >
              <span className="w-24 shrink-0 text-sm font-medium whitespace-nowrap">
                1 {currencyName(rate.currency)} =
              </span>
              <Input
                defaultValue={rate.rate}
                className="num h-9"
                aria-label={`1 ${currencyName(rate.currency)}兑人民币`}
                onBlur={(event) => {
                  if (event.target.value !== rate.rate) {
                    updateRate.mutate({ currency: rate.currency, rate: event.target.value })
                  }
                }}
              />
              <span className="text-muted-foreground shrink-0 text-sm">元</span>
              <span className="w-24 shrink-0">
                {rateNote(rate) ? (
                  <Badge variant="outline" className="w-full justify-center font-normal">
                    {rateNote(rate)}
                  </Badge>
                ) : null}
              </span>
            </div>
          ))}
          {rates.missing.map((currency) => (
            <div key={currency} className="flex items-center gap-2">
              <span className="text-destructive w-24 shrink-0 text-sm font-medium whitespace-nowrap">
                1 {currencyName(currency)} =
              </span>
              <Input
                className="num h-9"
                placeholder="还没有汇率"
                aria-label={`1 ${currencyName(currency)}兑人民币`}
                onBlur={(event) => {
                  if (event.target.value.trim()) {
                    updateRate.mutate({ currency, rate: event.target.value })
                  }
                }}
              />
              <span className="text-muted-foreground shrink-0 text-sm">元</span>
              <span className="w-24 shrink-0" />
            </div>
          ))}
        </div>
        <DialogFooter>
          <Button onClick={() => onOpenChange(false)}>完成</Button>
        </DialogFooter>
      </DialogContent>

      <ConfirmDialog
        open={overwriteOpen}
        title="覆盖手填的汇率？"
        description={`本月有 ${manualCount} 个手填的汇率，重新获取会用欧洲央行今天的值覆盖它们。`}
        confirmLabel="覆盖并更新"
        busy={refetch.isPending}
        onCancel={() => setOverwriteOpen(false)}
        onConfirm={() => {
          refetch.mutate(true)
          setOverwriteOpen(false)
        }}
      />
    </Dialog>
  )
}

/** StatusDot marks a row filled (solid) or still waiting (hollow). */
function StatusDot({ filled }: { filled: boolean }) {
  return (
    <span
      className={cn(
        "size-2 shrink-0 rounded-full border",
        filled ? "bg-success border-transparent" : "border-muted-foreground/40",
      )}
      aria-hidden
    />
  )
}

/** groupByCategory splits the month's rows into the five category tabs. */
function groupByCategory(rows: Row[]): Map<string, Row[]> {
  const grouped = new Map<string, Row[]>()
  for (const row of rows) {
    const category = categoryOfType(row.account.accountType) ?? ""
    const list = grouped.get(category) ?? []
    list.push(row)
    grouped.set(category, list)
  }
  return grouped
}

/**
 * loadedBalance is the balance the month already holds for a row, in
 * hundredths: the saved one, or a fixed asset's automatic value. It is null
 * while the balance is still missing.
 */
function loadedBalance(row: Row): number | null {
  return row.hasBalance || isFixedAssetType(row.account.accountType) ? row.balance : null
}

/**
 * shownBalance is where a row stands with the draft applied: what was typed,
 * else what the month holds; null while the balance is still missing.
 */
function shownBalance(row: Row, state: RowState): number | null {
  return typedCents(state.balance) ?? loadedBalance(row)
}

/**
 * balanceToSave is the balance the month is saved with: what was typed, or,
 * for an empty field, what the month already holds, so that opening an account
 * and leaving its field empty changes nothing.
 */
function balanceToSave(row: Row, state: RowState): string {
  const typed = normalizeAmount(state.balance)
  if (typed !== "") {
    return typed
  }
  const loaded = loadedBalance(row)
  return loaded === null ? "" : centsToInput(loaded)
}

/** typedCents turns a typed amount into hundredths, for display; null when none is typed. */
function typedCents(value: string): number | null {
  const text = normalizeAmount(value)
  if (text === "") {
    return null
  }
  const parsed = Number(text)
  return Number.isFinite(parsed) ? Math.round(parsed * 100) : null
}

/**
 * balanceHint is the pale text in an empty balance field, naming the figure it
 * shows: this month's once saved, which an empty field keeps, else last month's,
 * which it does not carry over. A fixed asset with nothing saved shows the value
 * an empty field gives it.
 */
function balanceHint(row: Row): string {
  const currency = row.account.currency
  if (row.hasBalance) {
    return `本月已记 ${formatMoneyUnit(row.balance, currency)}，留空不改`
  }
  if (isFixedAssetType(row.account.accountType)) {
    return `自动折旧后 ${formatMoneyUnit(row.automaticValue, currency)}`
  }
  if (row.hasPrev) {
    return `上月 ${formatMoneyUnit(row.prevBalance, currency)}`
  }
  return "还没有记录过"
}

/** missingText names what the month still lacks: "2 个账户的余额、1 个币种的汇率". */
function missingText(view: MonthView): string {
  const parts: string[] = []
  if (view.missingCount > 0) {
    parts.push(`${view.missingCount} 个账户的余额`)
  }
  const rates = (view.missingRates ?? []).length
  if (rates > 0) {
    parts.push(`${rates} 个币种的汇率`)
  }
  return parts.join("、")
}

/**
 * rateNote says where a saved rate stands: last month's rate standing in, a
 * mid-month fetch, the user's own figure, or the ECB day it belongs to. A
 * fetched rate without a day says nothing rather than drawing an empty badge.
 */
function rateNote(rate: {
  source: string
  rateDate: string
  provisional: boolean
  carried: boolean
}): string {
  if (rate.carried) {
    return "沿用上月"
  }
  if (rate.provisional) {
    return "月中临时"
  }
  if (rate.source === "manual") {
    return "手动填写"
  }
  return rate.rateDate ? formatDay(rate.rateDate) : ""
}

/** dirtyDraft answers whether the draft really holds a change, not merely an entry. */
function dirtyDraft(view: MonthView, draft: Draft): boolean {
  for (const row of view.rows ?? []) {
    const changed = draft.rows[row.account.id]
    if (changed === undefined) {
      continue
    }
    const original = rowStateOf(row)
    if (
      balanceChanged(row, changed.balance) ||
      changed.netContribution !== original.netContribution ||
      changed.earnings !== original.earnings ||
      changed.disposalPrice !== original.disposalPrice ||
      changed.asOf !== original.asOf
    ) {
      return true
    }
  }
  return false
}

/**
 * balanceChanged says whether a typed balance differs from what the month
 * holds; typing the saved figure again is no change.
 */
function balanceChanged(row: Row, typed: string): boolean {
  if (normalizeAmount(typed) === "") {
    return false
  }
  const cents = typedCents(typed)
  return cents === null || cents !== loadedBalance(row)
}

/**
 * rowStateOf is the form's starting values for a row, before the user types.
 * The balance starts empty: the field shows the last record as a hint, and an
 * empty field keeps what the month holds (balanceToSave).
 */
function rowStateOf(row: Row): RowState {
  return {
    accountId: row.account.id,
    balance: "",
    // A missing entry falls back to the account's regular monthly amount, so
    // a standing transfer does not have to be typed every month.
    netContribution: row.hasNetContribution
      ? centsToInput(row.netContribution)
      : row.account.hasDefaultContribution
        ? centsToInput(row.account.defaultContribution)
        : "",
    earnings: row.hasEarnings ? centsToInput(row.earnings) : "",
    disposalPrice: row.disposalPrice ? centsToInput(row.disposalPrice) : "",
    asOf: row.asOf || today(),
  }
}

function PeriodPicker({
  period,
  onChange,
}: {
  period: string
  onChange: (period: string) => void
}) {
  const shift = (months: number) => {
    const [year, month] = period.split("-").map(Number)
    const date = new Date(year, month - 1 + months, 1)
    onChange(`${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}`)
  }
  return (
    <div className="flex items-center gap-1">
      <Button variant="outline" size="icon" onClick={() => shift(-1)} aria-label="上个月">
        <ChevronLeft />
      </Button>
      <MonthPicker value={period} onChange={onChange} className="w-32" />
      <Button variant="outline" size="icon" onClick={() => shift(1)} aria-label="下个月">
        <ChevronRight />
      </Button>
    </div>
  )
}

/** today is the local day as "YYYY-MM-DD", the default update date. */
function today(): string {
  const now = new Date()
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`
}
