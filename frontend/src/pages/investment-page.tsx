import { useMemo, useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { ChevronLeft, ChevronRight, Download, MoreHorizontal, Plus } from "lucide-react"
import { Bar, BarChart, CartesianGrid, Cell, Line, LineChart, XAxis, YAxis } from "recharts"

import { Service as WeeklyService } from "@bindings/accountant/internal/weekly"
import type {
  Account,
  AccountInput,
  Entry,
  Report,
  WeekRow,
} from "@bindings/accountant/internal/weekly"
import { ChartCard, ChartHover, ChartLegend } from "@/components/chart-frame"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { KpiCard } from "@/components/kpi-card"
import { chartConfig, paddedDomain } from "@/lib/chart"
import { MoneyInput } from "@/components/money-input"
import { WeekPicker } from "@/components/week-picker"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { ChartContainer } from "@/components/ui/chart"
import { Checkbox } from "@/components/ui/checkbox"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import {
  EmptyState,
  PageDescription,
  PageHeader,
  PageTitle,
  QueryError,
} from "@/components/page-header"
import { formatDay } from "@/lib/dates"
import { errorMessage } from "@/lib/errors"
import {
  CURRENCIES,
  LEDGER_TYPES,
  colorForLedgerType,
  currencyLabel,
  ledgerTypeLabel,
} from "@/lib/labels"
import { centsToInput, formatBPPercent, formatCNY, formatMoney, formatPeriod } from "@/lib/money"
import { formatWeek, shiftWeek, weeksBetween, weeksLabel } from "@/lib/week"
import { cn } from "@/lib/utils"

/** The three ranges the page offers. */
const RANGES = [
  { key: "ytd", label: "今年" },
  { key: "12w", label: "近 12 周" },
  { key: "all", label: "全部" },
] as const

/**
 * InvestmentPage is the weekly investment ledger: its own accounts, one entry per
 * account per week, and returns that never touch net worth.
 */
export function InvestmentPage() {
  const queryClient = useQueryClient()
  const [week, setWeek] = useState<string | null>(null)
  const [range, setRange] = useState<string>("12w")
  const [editing, setEditing] = useState<Account | null>(null)
  const [accountForm, setAccountForm] = useState<{ account: Account | null } | null>(null)
  const [menuFor, setMenuFor] = useState<number | null>(null)
  const [archiving, setArchiving] = useState<Account | null>(null)
  const [removingAccount, setRemovingAccount] = useState<Account | null>(null)
  const [syncing, setSyncing] = useState(false)

  const current = useQuery({
    queryKey: ["weekly-current-week"],
    queryFn: () => WeeklyService.CurrentWeek(),
  })
  const reportWeek = week ?? current.data ?? ""

  const report = useQuery({
    queryKey: ["weekly-report", reportWeek, range],
    queryFn: () => WeeklyService.Report(reportWeek, range),
    enabled: reportWeek !== "",
  })

  const invalidate = () => void queryClient.invalidateQueries()

  const ledgerAccounts = useQuery({
    queryKey: ["weekly-ledger-accounts"],
    queryFn: () => WeeklyService.LedgerAccounts(),
  })

  const archive = useMutation({
    mutationFn: ({ account, archived }: { account: Account; archived: boolean }) =>
      WeeklyService.SetLedgerArchived(account.id, archived),
    onSuccess: (_result, input) => {
      toast.success(input.archived ? "已归档，周记录保留" : "已取消归档")
      setArchiving(null)
      invalidate()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const removeAccount = useMutation({
    mutationFn: (account: Account) => WeeklyService.DeleteLedgerAccount(account.id),
    onSuccess: () => {
      toast.success("投资账户已删除")
      setRemovingAccount(null)
      invalidate()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const saveEntry = useMutation({
    mutationFn: (input: {
      ledgerAccountId: number
      inflow: string
      outflow: string
      gain: string
      note: string
      clearing: boolean
    }) =>
      WeeklyService.SaveEntry({
        week: reportWeek,
        ledgerAccountId: input.ledgerAccountId,
        inflow: input.inflow,
        outflow: input.outflow,
        gain: input.gain,
        note: input.note,
      }),
    onSuccess: (_result, input) => {
      toast.success(input.clearing ? "已清除这一周的记录" : "已保存这一周")
      setEditing(null)
      invalidate()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const data = report.data
  const accounts = useMemo(() => data?.accounts ?? [], [data])
  const filledCount = accounts.filter((entry) => entry.row.hasEntry).length
  const rangeLabel = RANGES.find((entry) => entry.key === range)?.label ?? ""
  const isCurrentWeek = current.data !== undefined && reportWeek === current.data
  const archived = (ledgerAccounts.data ?? []).filter((account) => account.archived)

  return (
    <div>
      <PageHeader>
        <div>
          <PageTitle>投资记账</PageTitle>
          <PageDescription>每周记转入、转出和收益，其余自动算</PageDescription>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <ToggleGroup
            type="single"
            variant="outline"
            size="sm"
            value={range}
            onValueChange={(value) => value && setRange(value)}
            aria-label="统计区间"
            className="mr-1.5"
          >
            {RANGES.map((entry) => (
              <ToggleGroupItem key={entry.key} value={entry.key} className="px-2.5 text-xs">
                {entry.label}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
          <Button variant="outline" size="sm" onClick={() => setSyncing(true)}>
            <Download /> 从账户同步
          </Button>
          <Button variant="outline" size="sm" onClick={() => setAccountForm({ account: null })}>
            <Plus /> 新建投资账户
          </Button>
        </div>
      </PageHeader>

      {report.isError ? (
        <QueryError
          message={errorMessage(report.error)}
          onRetry={() => void report.refetch()}
          retrying={report.isFetching}
        />
      ) : null}

      <div className="mt-4 grid gap-4">
        {data?.hasAny ? (
          <>
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
              <KpiCard
                label="累积收益"
                value={formatCNY(data.totals.gain)}
                tone={toneOf(data.totals.gain)}
              />
              <KpiCard
                label="资金加权收益率"
                value={
                  data.returns.hasMoneyWeighted
                    ? formatBPPercent(data.returns.moneyWeightedBp, 2)
                    : "—"
                }
                tone={toneOf(data.returns.moneyWeightedBp)}
                note={rangeLabel ? `${rangeLabel} · 按投入时间加权` : undefined}
              />
              <KpiCard
                label="年化收益率"
                hint={data.returns.hasXirr ? "按每一笔投入的日期折算的年度收益率" : undefined}
                value={
                  data.returns.hasXirr
                    ? formatBPPercent(data.returns.xirrBp, 2)
                    : data.returns.xirrNote || "—"
                }
                tone={toneOf(data.returns.xirrBp)}
                note={
                  data.returns.hasXirr
                    ? `自 ${formatDay(data.returns.xirrFrom)} 起算 · 与区间无关`
                    : undefined
                }
              />
              <KpiCard
                label="记录周数"
                value={`${data.totals.weeks} 周`}
                note={
                  data.rangeFrom && data.rangeTo
                    ? `区间共 ${weeksBetween(data.rangeFrom, data.rangeTo)} 周`
                    : undefined
                }
              />
            </div>

            <Card>
              <CardHeader>
                <CardTitle>区间金额</CardTitle>
                <CardDescription>
                  {[
                    rangeLabel,
                    data.rangeFrom && data.rangeTo ? weeksLabel(data.rangeFrom, data.rangeTo) : "",
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </CardDescription>
              </CardHeader>
              <CardContent className="grid grid-cols-2 gap-x-6 gap-y-4 md:grid-cols-5">
                <Figure label="期初金额" value={formatCNY(data.totals.opening)} />
                <Figure label="总资产" value={formatCNY(data.totals.closing)} />
                <Figure label="资金投入" value={formatCNY(data.totals.inflow)} />
                <Figure label="资金转出" value={formatCNY(data.totals.outflow)} />
                <Figure label="净投入" value={formatCNY(data.totals.netInflow)} />
                {(data.excludedAccounts ?? []).length > 0 ? (
                  <p className="text-muted-foreground col-span-2 mt-1 text-xs md:col-span-5">
                    合计不含：{(data.excludedAccounts ?? []).join("、")}
                  </p>
                ) : null}
              </CardContent>
            </Card>
          </>
        ) : null}

        <Card>
          <CardHeader>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <CardTitle>每周明细</CardTitle>
                {accounts.length > 0 && filledCount === accounts.length ? (
                  <span className="text-success inline-flex items-center gap-1 text-xs">
                    <span className="bg-success size-1.5 rounded-full" aria-hidden />
                    已记 {filledCount}/{accounts.length}
                  </span>
                ) : accounts.length > 0 ? (
                  <span
                    className={cn(
                      "rounded-full border px-2 py-0.5 text-xs",
                      filledCount === 0 && isCurrentWeek
                        ? "border-warning/40 text-warning"
                        : "text-muted-foreground",
                    )}
                  >
                    {filledCount === 0
                      ? isCurrentWeek
                        ? "本周未记"
                        : `${formatWeek(reportWeek)}未记`
                      : `已记 ${filledCount}/${accounts.length}`}
                  </span>
                ) : null}
              </div>
              <WeekStepper
                week={reportWeek}
                onChange={setWeek}
                disabled={!current.data}
                nextDisabled={reportWeek >= (current.data ?? "")}
              />
            </div>
          </CardHeader>
          <CardContent>
            {report.isPending ? (
              <Skeleton className="h-40 w-full" />
            ) : report.isError ? null : accounts.length === 0 ? (
              <EmptyState
                title="还没有投资账户"
                description="点「从账户同步」把投资类账户拷贝过来，或者自己新建一个。"
              />
            ) : (
              <div className="overflow-x-auto rounded-lg border">
                <table className="w-full text-sm">
                  <thead className="bg-muted/70 text-muted-foreground text-xs">
                    <tr>
                      <th className="px-3 py-2 text-left font-medium">账户</th>
                      <th className="px-3 py-2 text-right font-medium">期初</th>
                      <th className="px-3 py-2 text-right font-medium">转入</th>
                      <th className="px-3 py-2 text-right font-medium">转出</th>
                      <th className="px-3 py-2 text-right font-medium">净投入</th>
                      <th className="px-3 py-2 text-right font-medium">当周收益</th>
                      <th className="px-3 py-2 text-right font-medium">期末</th>
                      <th className="px-3 py-2 text-right font-medium">周收益率</th>
                      <th className="px-3 py-2" />
                    </tr>
                  </thead>
                  <tbody className="divide-y">
                    {accounts.map((entry) => (
                      <tr key={entry.account.id} className="hover:bg-muted/30">
                        <td className="px-3 py-2">
                          <div className="flex items-center gap-2">
                            <span
                              className="size-2 shrink-0 rounded-full"
                              style={{
                                backgroundColor: colorForLedgerType(entry.account.ledgerType),
                              }}
                            />
                            <span className="font-medium">{entry.account.name}</span>
                            <span className="text-muted-foreground text-xs">
                              {ledgerTypeLabel(entry.account.ledgerType)} · {entry.account.currency}
                            </span>
                          </div>
                        </td>
                        <WeekCell
                          row={entry.row}
                          field="opening"
                          currency={entry.account.currency}
                        />
                        <WeekCell
                          row={entry.row}
                          field="inflow"
                          currency={entry.account.currency}
                        />
                        <WeekCell
                          row={entry.row}
                          field="outflow"
                          currency={entry.account.currency}
                        />
                        <WeekCell
                          row={entry.row}
                          field="netInflow"
                          currency={entry.account.currency}
                        />
                        <WeekCell
                          row={entry.row}
                          field="gain"
                          currency={entry.account.currency}
                          tone={
                            entry.row.gain > 0
                              ? "positive"
                              : entry.row.gain < 0
                                ? "negative"
                                : undefined
                          }
                        />
                        <WeekCell
                          row={entry.row}
                          field="closing"
                          currency={entry.account.currency}
                        />
                        {/* A week nobody filled in has no rate: 0.00% beside a
                            dash for its gain would read as a flat week. */}
                        <td
                          className={cn(
                            "num px-3 py-2 text-right",
                            entry.row.hasEntry && entry.row.returnBp > 0
                              ? "text-positive"
                              : entry.row.hasEntry && entry.row.returnBp < 0
                                ? "text-negative"
                                : "text-muted-foreground",
                          )}
                        >
                          {entry.row.hasEntry ? formatBPPercent(entry.row.returnBp, 2) : "—"}
                        </td>
                        <td className="px-3 py-2 text-right">
                          <div className="flex items-center justify-end gap-0.5">
                            <Button
                              variant={entry.row.hasEntry ? "ghost" : "default"}
                              size="sm"
                              aria-label={`${entry.row.hasEntry ? "修改" : "记这一周"}：${entry.account.name}`}
                              onClick={() => setEditing(entry.account)}
                            >
                              {entry.row.hasEntry ? "修改" : "记这一周"}
                            </Button>
                            <Popover
                              open={menuFor === entry.account.id}
                              onOpenChange={(open) => setMenuFor(open ? entry.account.id : null)}
                            >
                              <PopoverTrigger asChild>
                                <Button
                                  variant="ghost"
                                  size="icon-sm"
                                  aria-label={`账户操作：${entry.account.name}`}
                                >
                                  <MoreHorizontal />
                                </Button>
                              </PopoverTrigger>
                              <PopoverContent align="end" className="w-36 p-1">
                                <button
                                  type="button"
                                  className="hover:bg-muted w-full rounded px-2 py-1.5 text-left text-sm"
                                  onClick={() => {
                                    setMenuFor(null)
                                    setAccountForm({ account: entry.account })
                                  }}
                                >
                                  编辑账户
                                </button>
                                <button
                                  type="button"
                                  className="hover:bg-muted w-full rounded px-2 py-1.5 text-left text-sm"
                                  onClick={() => {
                                    setMenuFor(null)
                                    setArchiving(entry.account)
                                  }}
                                >
                                  归档
                                </button>
                                <button
                                  type="button"
                                  className="text-destructive hover:bg-muted w-full rounded px-2 py-1.5 text-left text-sm"
                                  onClick={() => {
                                    setMenuFor(null)
                                    setRemovingAccount(entry.account)
                                  }}
                                >
                                  删除
                                </button>
                              </PopoverContent>
                            </Popover>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            {data?.totalNote ? (
              <p className="text-muted-foreground mt-2 text-xs">{data.totalNote}</p>
            ) : null}
          </CardContent>
        </Card>

        {data?.hasAny ? (
          <>
            <ChartCard
              title="资金与总资产"
              hint="总资产 = 期初金额 + 净投入 + 累积收益"
              hintTitle="资金投入、资金转出按周累加；累积收益在页首"
            >
              <ChartContainer
                config={chartConfig([
                  { key: "in", label: "资金投入", color: "var(--chart-3)" },
                  { key: "out", label: "资金转出", color: "var(--chart-4)" },
                  { key: "closing", label: "总资产", color: "var(--chart-1)" },
                  { key: "net", label: "净投入", color: "var(--chart-6)" },
                ])}
                className="h-[300px] w-full"
              >
                <LineChart
                  data={curveData(data)}
                  margin={{ top: 8, right: 12, bottom: 0, left: 0 }}
                >
                  <CartesianGrid strokeDasharray="3 3" vertical={false} />
                  <XAxis dataKey="label" tickLine={false} axisLine={false} minTickGap={12} />
                  <YAxis
                    tickLine={false}
                    axisLine={false}
                    tickFormatter={(value: number) => formatCNY(value)}
                    width={82}
                    domain={paddedDomain(curveValues(data), { includeZero: true, margin: 0.1 })}
                  />
                  <ChartHover />
                  {/* The solid 净投入 line is drawn first, so the dashed 资金投入
                      and 资金转出 lines stay visible where their values coincide. */}
                  <Line
                    type="monotone"
                    dataKey="net"
                    name="净投入"
                    stroke="var(--color-net)"
                    strokeWidth={1.6}
                    dot={false}
                  />
                  <Line
                    type="monotone"
                    dataKey="in"
                    name="资金投入"
                    stroke="var(--color-in)"
                    strokeWidth={1.8}
                    strokeDasharray="5 4"
                    dot={false}
                  />
                  <Line
                    type="monotone"
                    dataKey="out"
                    name="资金转出"
                    stroke="var(--color-out)"
                    strokeWidth={1.8}
                    strokeDasharray="5 4"
                    dot={false}
                  />
                  <Line
                    type="monotone"
                    dataKey="closing"
                    name="总资产"
                    stroke="var(--color-closing)"
                    strokeWidth={2.2}
                    dot={false}
                  />
                </LineChart>
              </ChartContainer>
              <CurveLegend report={data} />
            </ChartCard>

            <ChartCard title="每周收益" hint="赚红亏绿">
              <ChartContainer
                config={chartConfig([{ key: "gain", label: "当周收益", color: "var(--chart-1)" }])}
                className="h-[220px] w-full"
              >
                <BarChart data={barData(data)} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" vertical={false} />
                  <XAxis dataKey="short" tickLine={false} axisLine={false} minTickGap={8} />
                  <YAxis
                    tickLine={false}
                    axisLine={false}
                    tickFormatter={(value: number) => formatCNY(value)}
                    width={82}
                  />
                  <ChartHover />
                  <Bar dataKey="gain" name="当周收益" radius={[3, 3, 0, 0]} maxBarSize={28}>
                    {barData(data).map((entry) => (
                      <Cell
                        key={entry.week}
                        fill={entry.gain >= 0 ? "var(--positive)" : "var(--negative)"}
                      />
                    ))}
                  </Bar>
                </BarChart>
              </ChartContainer>
            </ChartCard>
          </>
        ) : null}

        {archived.length > 0 ? (
          <Card>
            <CardHeader>
              <CardTitle>已归档</CardTitle>
              <CardDescription>周记录保留，不再计入投资页和合计</CardDescription>
            </CardHeader>
            <CardContent className="grid gap-1">
              {archived.map((account) => (
                <div
                  key={account.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-md px-1 py-1.5"
                >
                  <span className="text-sm">
                    {account.name}
                    <span className="text-muted-foreground ml-2 text-xs">{account.currency}</span>
                  </span>
                  <span className="flex items-center gap-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={archive.isPending}
                      onClick={() => archive.mutate({ account, archived: false })}
                    >
                      恢复
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      className="text-destructive"
                      onClick={() => setRemovingAccount(account)}
                    >
                      删除
                    </Button>
                  </span>
                </div>
              ))}
            </CardContent>
          </Card>
        ) : null}
      </div>

      <EntryDialog
        account={editing}
        report={data}
        saving={saveEntry.isPending}
        onClose={() => setEditing(null)}
        onSave={(values) => saveEntry.mutate(values)}
      />

      <SyncDialog
        open={syncing}
        onClose={() => setSyncing(false)}
        onDone={() => {
          setSyncing(false)
          invalidate()
        }}
      />

      <AccountDialog
        form={accountForm}
        onClose={() => setAccountForm(null)}
        onDone={() => {
          setAccountForm(null)
          invalidate()
        }}
      />

      <ConfirmDialog
        open={archiving !== null}
        title={`归档「${archiving?.name ?? ""}」？`}
        description="归档后不再出现在投资页和合计里，周记录全部保留；可在页面底部的「已归档」里恢复。"
        confirmLabel="归档"
        busy={archive.isPending}
        onCancel={() => setArchiving(null)}
        onConfirm={() => {
          if (archiving) {
            archive.mutate({ account: archiving, archived: true })
          }
        }}
      />

      <ConfirmDialog
        open={removingAccount !== null}
        title={`删除「${removingAccount?.name ?? ""}」？`}
        description="连同它记过的全部周记录一起删除，无法恢复。只想停止记录的话用「归档」。"
        confirmLabel="删除"
        destructive
        busy={removeAccount.isPending}
        onCancel={() => setRemovingAccount(null)}
        onConfirm={() => {
          if (removingAccount) {
            removeAccount.mutate(removingAccount)
          }
        }}
      />
    </div>
  )
}

/** WeekCell is one right-aligned amount, or a dash when the week has no entry. */
function WeekCell({
  row,
  field,
  currency,
  tone,
}: {
  row: WeekRow
  field: "opening" | "inflow" | "outflow" | "netInflow" | "gain" | "closing"
  currency: string
  tone?: "positive" | "negative"
}) {
  const value = row[field]
  return (
    <td
      className={cn(
        "num px-3 py-2 text-right",
        tone === "positive" && "text-positive",
        tone === "negative" && "text-negative",
        value === 0 && "text-muted-foreground",
      )}
    >
      {value === 0 ? "—" : formatMoney(value, currency)}
    </td>
  )
}

/** Figure is one amount in the range's second row: its name above its value. */
function Figure({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <p className="text-muted-foreground text-xs">{label}</p>
      <p className="num mt-0.5 font-medium">{value}</p>
    </div>
  )
}

/** toneOf colours a figure red for good news and green for bad, as the app does. */
function toneOf(value: number): "positive" | "negative" | undefined {
  return value > 0 ? "positive" : value < 0 ? "negative" : undefined
}

/** curveValues lists the four series' values, so the axis can hold zero inside. */
function curveValues(report: Report): number[] {
  const points = report.curve?.points ?? []
  return points.flatMap((point) => [
    point.cumulativeIn,
    point.cumulativeOut,
    point.cumulativeNet,
    point.closing,
  ])
}

/** CurveLegend shows each series with its value at the end of the range. */
function CurveLegend({ report }: { report: Report }) {
  const last = (report.curve?.points ?? []).at(-1)
  if (!last) {
    return null
  }
  return (
    <ChartLegend
      items={[
        { key: "in", label: `资金投入 ${formatCNY(last.cumulativeIn)}`, color: "var(--chart-3)" },
        {
          key: "out",
          label: `资金转出 ${formatCNY(last.cumulativeOut)}`,
          color: "var(--chart-4)",
        },
        { key: "closing", label: `总资产 ${formatCNY(last.closing)}`, color: "var(--chart-1)" },
        {
          key: "net",
          label: `净投入 ${formatCNY(last.cumulativeNet)}`,
          color: "var(--chart-6)",
        },
      ]}
    />
  )
}

/** curveData maps the combined curve onto the chart's four series. */
function curveData(report: Report) {
  return (report.curve?.points ?? []).map((point) => ({
    label: point.shortLabel,
    in: point.cumulativeIn,
    out: point.cumulativeOut,
    closing: point.closing,
    net: point.cumulativeNet,
  }))
}

/** barData maps the weekly gains onto the bar chart. */
function barData(report: Report) {
  return (report.bars ?? []).map((bar) => ({
    week: bar.week,
    short: bar.shortLabel,
    gain: bar.gain,
  }))
}

/** WeekStepper moves one ISO week at a time; the next week stops at the current one. */
function WeekStepper({
  week,
  onChange,
  disabled,
  nextDisabled,
}: {
  week: string
  onChange: (week: string) => void
  disabled: boolean
  nextDisabled?: boolean
}) {
  const shift = (weeks: number) => onChange(shiftWeek(week, weeks))
  return (
    <div className="flex items-center gap-1">
      <Button
        variant="outline"
        size="icon"
        aria-label="上一周"
        disabled={disabled}
        onClick={() => shift(-1)}
      >
        <ChevronLeft />
      </Button>
      <WeekPicker value={week} onChange={onChange} disabled={disabled} className="w-52" />
      <Button
        variant="outline"
        size="icon"
        aria-label="下一周"
        disabled={disabled || nextDisabled}
        onClick={() => shift(1)}
      >
        <ChevronRight />
      </Button>
    </div>
  )
}

/** EntryDialog records one account's week: money in, money out and the week's gain. */
function EntryDialog({
  account,
  report,
  saving,
  onClose,
  onSave,
}: {
  account: Account | null
  report: Report | undefined
  saving: boolean
  onClose: () => void
  onSave: (values: {
    ledgerAccountId: number
    inflow: string
    outflow: string
    gain: string
    note: string
    clearing: boolean
  }) => void
}) {
  const existing: Entry | undefined = useMemo(() => {
    if (!account || !report) {
      return undefined
    }
    const found = (report.accounts ?? []).find((entry) => entry.account.id === account.id)
    if (!found || !found.row.hasEntry) {
      return undefined
    }
    return {
      ledgerAccountId: account.id,
      week: found.row.week,
      inflow: found.row.inflow,
      outflow: found.row.outflow,
      gain: found.row.gain,
      note: found.row.entryNote,
    }
  }, [account, report])

  const [inflow, setInflow] = useState<string>("")
  const [outflow, setOutflow] = useState<string>("")
  const [gain, setGain] = useState<string>("")
  const [note, setNote] = useState<string>("")
  const [seededFor, setSeededFor] = useState<number | null>(null)

  // Seed the fields from the stored entry once per account, so typing is never
  // wiped by a background refresh (the same rule the monthly page follows).
  if (account && seededFor !== account.id) {
    setInflow(existing ? centsToInput(existing.inflow) : "")
    setOutflow(existing ? centsToInput(existing.outflow) : "")
    setGain(existing ? centsToInput(existing.gain) : "")
    setNote(existing?.note ?? "")
    setSeededFor(account.id)
  }
  if (!account && seededFor !== null) {
    setSeededFor(null)
  }

  const row = (report?.accounts ?? []).find((entry) => entry.account.id === account?.id)?.row
  // A week nobody changed needs no save; a stored week cleared to nothing is a
  // delete, and the button says so.
  const seeded = {
    inflow: existing ? centsToInput(existing.inflow) : "",
    outflow: existing ? centsToInput(existing.outflow) : "",
    gain: existing ? centsToInput(existing.gain) : "",
    note: existing?.note ?? "",
  }
  const dirty =
    inflow !== seeded.inflow ||
    outflow !== seeded.outflow ||
    gain !== seeded.gain ||
    note !== seeded.note
  const clearing =
    existing !== undefined &&
    inflow.trim() === "" &&
    outflow.trim() === "" &&
    gain.trim() === "" &&
    note.trim() === ""
  return (
    <Dialog open={account !== null} onOpenChange={(open) => (!open ? onClose() : undefined)}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>
            {account && report ? `${account.name} · ${formatWeek(report.week)}` : "记这一周"}
          </DialogTitle>
        </DialogHeader>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            if (!account) {
              return
            }
            onSave({ ledgerAccountId: account.id, inflow, outflow, gain, note, clearing })
          }}
        >
          <FieldGroup className="gap-4">
            <div className="text-muted-foreground grid grid-cols-2 gap-2 text-xs">
              <span>期初 {row ? formatMoney(row.opening, account?.currency ?? "CNY") : "—"}</span>
              <span>期末 {row ? formatMoney(row.closing, account?.currency ?? "CNY") : "—"}</span>
            </div>
            {/* The same three words as the table's columns. */}
            <Field>
              <FieldLabel htmlFor="entry-inflow">转入</FieldLabel>
              <MoneyInput
                id="entry-inflow"
                value={inflow}
                onValueChange={setInflow}
                currency={account?.currency}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="entry-outflow">转出</FieldLabel>
              <MoneyInput
                id="entry-outflow"
                value={outflow}
                onValueChange={setOutflow}
                currency={account?.currency}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="entry-gain">当周收益</FieldLabel>
              <MoneyInput
                id="entry-gain"
                value={gain}
                onValueChange={setGain}
                currency={account?.currency}
              />
              <FieldDescription>亏了填负数</FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor="entry-note">备注</FieldLabel>
              <Input
                id="entry-note"
                value={note}
                onChange={(event) => setNote(event.target.value)}
                maxLength={120}
              />
            </Field>
          </FieldGroup>
          <DialogFooter className="mt-6 items-center gap-2 sm:justify-between">
            <p className="text-muted-foreground text-xs">
              {clearing ? "清空后这一周就没有记录了" : dirty ? "" : "这一周没有变动，就不用记"}
            </p>
            <div className="flex items-center gap-2">
              <Button type="button" variant="outline" onClick={onClose}>
                取消
              </Button>
              <Button type="submit" disabled={saving || !dirty}>
                {saving ? "保存中…" : clearing ? "清除这一周的记录" : "保存"}
              </Button>
            </div>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** SyncDialog copies the investment accounts chosen from the monthly records. */
function SyncDialog({
  open,
  onClose,
  onDone,
}: {
  open: boolean
  onClose: () => void
  onDone: () => void
}) {
  const candidates = useQuery({
    queryKey: ["weekly-sync-candidates"],
    queryFn: () => WeeklyService.SyncCandidates(),
    enabled: open,
  })
  const [picked, setPicked] = useState<number[]>([])
  const seed = useMutation({
    mutationFn: (ids: number[]) => WeeklyService.SeedFromAccounts(ids),
    onSuccess: () => {
      toast.success("已同步为投资账户")
      setPicked([])
      onDone()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const list = candidates.data ?? []

  return (
    <Dialog open={open} onOpenChange={(next) => (!next ? onClose() : undefined)}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>从账户同步</DialogTitle>
          <DialogDescription>
            只拷贝一次：名称、币种和最近一个月的余额作为期初，之后两边各自独立。
          </DialogDescription>
        </DialogHeader>
        {!candidates.isSuccess ? null : list.length === 0 ? (
          <p className="text-muted-foreground py-6 text-sm">
            没有可同步的账户；投资类和货币基金账户同步过一次后就不再出现在这里。
          </p>
        ) : (
          <div className="grid gap-1.5">
            {list.map((candidate) => (
              <label
                key={candidate.accountId}
                className="hover:bg-muted/40 flex cursor-pointer items-center justify-between gap-3 rounded-md px-2 py-1.5"
              >
                <span className="flex items-center gap-2 text-sm">
                  <Checkbox
                    checked={picked.includes(candidate.accountId)}
                    onCheckedChange={(checked) =>
                      setPicked((current) =>
                        checked
                          ? [...current, candidate.accountId]
                          : current.filter((id) => id !== candidate.accountId),
                      )
                    }
                  />
                  {candidate.name}
                  <span className="text-muted-foreground text-xs">{candidate.currency}</span>
                </span>
                <span className="num text-muted-foreground text-xs">
                  {candidate.hasBalance
                    ? `${formatPeriod(candidate.balancePeriod)} ${formatMoney(candidate.balance, candidate.currency)}`
                    : "还没有余额"}
                </span>
              </label>
            ))}
          </div>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            取消
          </Button>
          <Button
            disabled={picked.length === 0 || seed.isPending}
            onClick={() => seed.mutate(picked)}
          >
            {seed.isPending ? "同步中…" : picked.length > 0 ? `同步 ${picked.length} 个` : "同步"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** AccountDialog creates a ledger account by hand, or edits one from its row menu. */
function AccountDialog({
  form,
  onClose,
  onDone,
}: {
  form: { account: Account | null } | null
  onClose: () => void
  onDone: () => void
}) {
  const account = form?.account ?? null
  const save = useMutation({
    mutationFn: (input: AccountInput) => WeeklyService.SaveLedgerAccount(input),
    onSuccess: (_result, input) => {
      toast.success(input.id ? "投资账户已更新" : "已添加投资账户")
      onDone()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const [name, setName] = useState("")
  const [ledgerType, setLedgerType] = useState<string>("growth")
  const [currency, setCurrency] = useState("CNY")
  const [openingAmount, setOpeningAmount] = useState("")
  const [openingDate, setOpeningDate] = useState("")
  const [seededFor, setSeededFor] = useState<number | null>(null)

  // Seed the fields once per account, so a background refresh never wipes typing.
  if (form && seededFor !== (account?.id ?? 0)) {
    setName(account?.name ?? "")
    setLedgerType(account?.ledgerType ?? "growth")
    setCurrency(account?.currency ?? "CNY")
    setOpeningAmount(account ? centsToInput(account.openingAmount) : "")
    setOpeningDate(account?.openingDate ?? "")
    setSeededFor(account?.id ?? 0)
  }
  if (!form && seededFor !== null) {
    setSeededFor(null)
  }

  return (
    <Dialog open={form !== null} onOpenChange={(next) => (!next ? onClose() : undefined)}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{account ? "编辑投资账户" : "新建投资账户"}</DialogTitle>
        </DialogHeader>
        <form
          onSubmit={(event) => {
            event.preventDefault()
            save.mutate({
              id: account?.id ?? 0,
              name,
              ledgerType,
              currency,
              openingAmount,
              openingDate,
              note: account?.note ?? "",
              sortOrder: account?.sortOrder ?? 0,
            })
          }}
        >
          <FieldGroup className="gap-4">
            <Field>
              <FieldLabel htmlFor="ledger-name">名称</FieldLabel>
              <Input
                id="ledger-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder="例如 沪深300ETF"
                maxLength={40}
              />
            </Field>
            <Field>
              <FieldLabel>类型</FieldLabel>
              <ToggleGroup
                type="single"
                variant="outline"
                value={ledgerType}
                onValueChange={(value) => value && setLedgerType(value)}
                aria-label="类型"
                className="w-full"
              >
                {LEDGER_TYPES.map((type) => (
                  <ToggleGroupItem key={type} value={type} className="flex-1 text-xs">
                    <span
                      className="inline-block size-2 rounded-full"
                      style={{ backgroundColor: colorForLedgerType(type) }}
                    />
                    {ledgerTypeLabel(type)}
                  </ToggleGroupItem>
                ))}
              </ToggleGroup>
            </Field>
            {/* The same list as the account form, by name, since a typed code
                is easy to get wrong. */}
            <Field>
              <FieldLabel htmlFor="ledger-currency">币种</FieldLabel>
              <Select value={currency} onValueChange={setCurrency}>
                <SelectTrigger id="ledger-currency" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent position="popper" className="w-(--radix-select-trigger-width)">
                  {CURRENCIES.map((code) => (
                    <SelectItem key={code} value={code}>
                      {currencyLabel(code)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <Field>
              <FieldLabel htmlFor="ledger-opening">期初金额</FieldLabel>
              <MoneyInput
                id="ledger-opening"
                value={openingAmount}
                onValueChange={setOpeningAmount}
                currency={currency}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="ledger-opening-date">期初日期</FieldLabel>
              <Input
                id="ledger-opening-date"
                type="date"
                value={openingDate}
                onChange={(event) => setOpeningDate(event.target.value)}
                className="num w-44"
              />
            </Field>
          </FieldGroup>
          <DialogFooter className="mt-6">
            <Button type="button" variant="outline" onClick={onClose}>
              取消
            </Button>
            <Button type="submit" disabled={save.isPending || !name.trim()}>
              {save.isPending ? "保存中…" : "保存"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
