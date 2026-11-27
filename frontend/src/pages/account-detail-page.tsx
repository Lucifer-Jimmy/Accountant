import { useMemo, useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useParams } from "react-router"
import { toast } from "sonner"
import { ArrowLeft, Pencil } from "lucide-react"
import { Area, AreaChart, CartesianGrid, XAxis, YAxis } from "recharts"

import { Service as LedgerService, type AccountInput } from "@bindings/accountant/internal/ledger"
import { AccountDialog } from "@/components/account-dialog"
import { KpiCard } from "@/components/kpi-card"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { ChartContainer } from "@/components/ui/chart"
import { Skeleton } from "@/components/ui/skeleton"
import {
  EmptyState,
  PageDescription,
  PageHeader,
  PageTitle,
  QueryError,
} from "@/components/page-header"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { inputOf } from "@/lib/account-input"
import { errorMessage } from "@/lib/errors"
import { currentPeriod } from "@/lib/dates"
import {
  accountTypeLabel,
  currencyLabel,
  isLiabilityType,
  takesGain,
  takesNetContribution,
  valueSourceLabel,
} from "@/lib/labels"
import { formatCNY, formatMoney, formatPeriod, formatSignedCNY } from "@/lib/money"
import { barAxisTick, chartConfig, niceAxis } from "@/lib/chart"
import { displayAccountNo } from "@/lib/mask"
import { cn } from "@/lib/utils"
import { ChartHover } from "@/components/chart-frame"

/**
 * AccountDetailPage shows one account's whole history: its settings, a balance
 * chart and month-by-month detail. It shows only the figures the account's type
 * has, since ¥0.00 cards and columns of dashes read like missing data.
 */
export function AccountDetailPage() {
  const params = useParams()
  const id = Number(params.accountId ?? 0)
  const queryClient = useQueryClient()
  const [showAll, setShowAll] = useState(false)
  const [editing, setEditing] = useState<AccountInput | null>(null)
  const detail = useQuery({
    queryKey: ["account-detail", id],
    queryFn: () => LedgerService.AccountDetail(id),
    enabled: id > 0,
  })

  const save = useMutation({
    mutationFn: (input: AccountInput) => LedgerService.UpdateAccount(input),
    onSuccess: () => {
      toast.success("账户已更新")
      setEditing(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const data = detail.data
  const months = useMemo(() => {
    const list = data?.months ?? []
    return showAll ? list : list.slice(-12).reverse()
  }, [data, showAll])

  const trend = useMemo(
    () =>
      (data?.trend ?? [])
        .filter((point) => point.hasRate)
        .map((point) => ({
          period: formatPeriod(point.period),
          balance: point.balanceCny,
        })),
    [data],
  )
  // The balance cards carry the month they were read, so a stale figure never
  // reads as "now".
  const newestPeriod = data?.months?.at(-1)?.period ?? ""

  // The axis follows the balance instead of starting at zero, so a small month
  // on a large account still shows its shape; the ticks land on round values.
  const balanceAxis = useMemo(
    () =>
      niceAxis(
        trend.map((point) => point.balance),
        { margin: 0.06 },
      ),
    [trend],
  )

  const accountType = data?.account.accountType ?? ""
  const foreign = data !== undefined && data.account.currency !== "CNY"
  const showContribution = takesNetContribution(accountType)
  const showGain = takesGain(accountType)
  const liability = isLiabilityType(accountType)
  const showNotes = months.some((month) => monthNote(month) !== "")

  if (detail.isError) {
    return (
      <div>
        <PageHeader>
          <PageTitle>账户详情</PageTitle>
        </PageHeader>
        <QueryError
          message={errorMessage(detail.error)}
          onRetry={() => void detail.refetch()}
          retrying={detail.isFetching}
        />
      </div>
    )
  }

  return (
    <div>
      <PageHeader>
        <div className="flex items-start gap-3">
          <Button variant="ghost" size="icon" asChild aria-label="返回账户列表">
            <Link to="/accounts">
              <ArrowLeft />
            </Link>
          </Button>
          <div>
            <PageTitle>{data?.account.name ?? "账户详情"}</PageTitle>
            <PageDescription>
              {data
                ? [
                    accountTypeLabel(data.account.accountType),
                    currencyLabel(data.account.currency),
                    data.account.institution,
                    displayAccountNo(data.account.accountNoMasked),
                    `自 ${formatPeriod(data.account.startPeriod)}`,
                    data.account.endPeriod ? `至 ${formatPeriod(data.account.endPeriod)}` : "",
                  ]
                    .filter(Boolean)
                    .join(" · ")
                : "正在读取…"}
            </PageDescription>
          </div>
        </div>
        {data ? (
          <Button variant="outline" size="sm" onClick={() => setEditing(inputOf(data.account))}>
            <Pencil /> 修改账户
          </Button>
        ) : null}
      </PageHeader>

      {detail.isLoading ? <Skeleton className="h-32 w-full" /> : null}

      {data && (data.months ?? []).length === 0 ? (
        <EmptyState
          title="这个账户还没有记录"
          description="到「月度记录」填一次余额，这里就有走势和明细。"
          action={
            <Button className="mt-2" variant="outline" asChild>
              <Link to="/monthly">去月度记录</Link>
            </Button>
          }
        />
      ) : null}

      {data && (data.months ?? []).length > 0 ? (
        <div className="grid gap-4">
          <div
            className={cn(
              "grid grid-cols-2 gap-3",
              showContribution && showGain
                ? "lg:grid-cols-4"
                : showContribution || showGain
                  ? "lg:grid-cols-3"
                  : "",
            )}
          >
            <KpiCard
              label="当前余额"
              value={formatCNY(data.currentCny)}
              note={
                newestPeriod === "" ? undefined : newestPeriod === currentPeriod() ? (
                  `截至 ${formatPeriod(newestPeriod)}`
                ) : (
                  <Link
                    to="/monthly"
                    className="hover:text-foreground underline underline-offset-2"
                  >
                    本月未记 · 去月度记录
                  </Link>
                )
              }
            />
            <KpiCard
              label="累计变化"
              value={data.hasChange ? formatSignedCNY(data.changeCny) : "—"}
              tone={data.hasChange ? newsTone(data.changeCny, liability) : undefined}
            />
            {showContribution ? (
              <KpiCard label="累计净投入" value={formatCNY(data.totalContributionCny)} />
            ) : null}
            {showGain ? (
              <KpiCard
                label="累计收益"
                value={formatSignedCNY(data.totalGainCny)}
                tone={newsTone(data.totalGainCny, false)}
              />
            ) : null}
          </div>

          <Card>
            <CardHeader>
              <CardTitle>余额走势</CardTitle>
              {foreign ? <CardDescription>折合人民币</CardDescription> : null}
            </CardHeader>
            <CardContent>
              <ChartContainer
                config={chartConfig([{ key: "balance", label: "余额", color: "var(--chart-1)" }])}
                className="h-64 w-full"
              >
                <AreaChart data={trend} margin={{ top: 8, right: 8, bottom: 0, left: 8 }}>
                  <defs>
                    <linearGradient id="accountBalance" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stopColor="var(--color-balance)" stopOpacity={0.35} />
                      <stop offset="100%" stopColor="var(--color-balance)" stopOpacity={0.02} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="3 3" vertical={false} />
                  <XAxis dataKey="period" tickLine={false} axisLine={false} minTickGap={8} />
                  <YAxis
                    tickLine={false}
                    axisLine={false}
                    tickFormatter={barAxisTick(balanceAxis)}
                    domain={balanceAxis.domain}
                    ticks={balanceAxis.ticks}
                    interval={0}
                    width={64}
                  />
                  <ChartHover />
                  <Area
                    type="monotone"
                    dataKey="balance"
                    name="余额"
                    stroke="var(--color-balance)"
                    strokeWidth={2}
                    fill="url(#accountBalance)"
                  />
                </AreaChart>
              </ChartContainer>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <div className="flex items-center justify-between gap-3">
                <div>
                  <CardTitle>逐月明细</CardTitle>
                  <CardDescription>
                    {showAll ? `全部 ${(data.months ?? []).length} 个月` : "最近 12 个月"}
                  </CardDescription>
                </div>
                {(data.months ?? []).length > 12 ? (
                  <Button variant="ghost" size="sm" onClick={() => setShowAll((value) => !value)}>
                    {showAll ? "只看最近 12 个月" : "查看全部"}
                  </Button>
                ) : null}
              </div>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>月份</TableHead>
                    <TableHead className="text-right">余额</TableHead>
                    <TableHead className="text-right">变化</TableHead>
                    {showContribution ? <TableHead className="text-right">净投入</TableHead> : null}
                    {showGain ? <TableHead className="text-right">收益</TableHead> : null}
                    {foreign ? <TableHead className="text-right">折人民币</TableHead> : null}
                    {showNotes ? <TableHead>说明</TableHead> : null}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {months.map((month) => (
                    <TableRow key={month.period}>
                      <TableCell className="text-sm">{formatPeriod(month.period)}</TableCell>
                      <TableCell className="num">
                        {formatMoney(month.balance, data.account.currency)}
                      </TableCell>
                      <TableCell className="num">
                        {month.hasPrev ? (
                          <span className={toneClass(newsTone(month.change, liability))}>
                            {formatSignedCNY(month.change)}
                          </span>
                        ) : (
                          <span className="text-muted-foreground">—</span>
                        )}
                      </TableCell>
                      {showContribution ? (
                        <TableCell className="num text-muted-foreground">
                          {month.hasNetContribution
                            ? formatMoney(month.netContribution, data.account.currency)
                            : "—"}
                        </TableCell>
                      ) : null}
                      {showGain ? (
                        <TableCell className="num">
                          {month.gainCny !== 0 ? (
                            <>
                              <span className={toneClass(newsTone(month.gainCny, false))}>
                                {formatSignedCNY(month.gainCny)}
                              </span>
                              {/* Without a net contribution the whole change counts
                                  as gain, money moved in included. */}
                              {showContribution && !month.hasNetContribution ? (
                                <span
                                  className="text-muted-foreground ml-1 text-xs"
                                  title="这个月没填净投入，转进来的钱也算在收益里"
                                >
                                  含转入
                                </span>
                              ) : null}
                            </>
                          ) : (
                            <span className="text-muted-foreground">—</span>
                          )}
                        </TableCell>
                      ) : null}
                      {foreign ? (
                        <TableCell className="num">{formatCNY(month.balanceCny)}</TableCell>
                      ) : null}
                      {showNotes ? (
                        <TableCell className="text-muted-foreground text-xs">
                          {monthNote(month)}
                        </TableCell>
                      ) : null}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </div>
      ) : null}

      <AccountDialog
        draft={editing}
        saving={save.isPending}
        onClose={() => setEditing(null)}
        onSave={(input) => save.mutate(input)}
      />
    </div>
  )
}

/**
 * newsTone colours a change by what it means for the user: more of an asset or a
 * gain is good news (red app-wide), as is less debt; no change takes no colour.
 */
function newsTone(value: number, liability: boolean): "positive" | "negative" | undefined {
  if (value === 0) {
    return undefined
  }
  return (liability ? value < 0 : value > 0) ? "positive" : "negative"
}

/** toneClass colours a figure by its tone, or leaves it muted when there is none. */
function toneClass(tone: "positive" | "negative" | undefined): string {
  return tone === "positive"
    ? "text-positive"
    : tone === "negative"
      ? "text-negative"
      : "text-muted-foreground"
}

/**
 * monthNote is what is unusual about a month: an automatic or revalued value,
 * a sale and its price, or the user's note. A balance typed in by hand is the
 * normal case and says nothing.
 */
function monthNote(month: { balanceSource: string; disposalPrice: number; note: string }): string {
  return [
    month.balanceSource === "manual" ? "" : valueSourceLabel(month.balanceSource),
    month.disposalPrice ? `卖出 ${formatCNY(month.disposalPrice)}` : "",
    month.note,
  ]
    .filter(Boolean)
    .join(" · ")
}
