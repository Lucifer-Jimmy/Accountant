import { memo, useMemo, useState } from "react"
import { Link } from "react-router"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  LabelList,
  Rectangle,
  XAxis,
  YAxis,
} from "recharts"
import { ArrowDown, ArrowUp, Minus } from "lucide-react"

import { Service as LedgerService } from "@bindings/accountant/internal/ledger"
import type { Overview } from "@bindings/accountant/internal/ledger"
import { SettingsService } from "@bindings/accountant/internal/store"
import { ChartCard, ChartHover } from "@/components/chart-frame"
import { FlowChart, FlowLabelsToggle, type FlowLabels } from "@/components/flow-chart"
import { MonthPicker } from "@/components/month-picker"
import { ShareDonut, type DonutSlice } from "@/components/share-donut"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { ChartContainer } from "@/components/ui/chart"
import { Label } from "@/components/ui/label"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"
import {
  EmptyState,
  PageDescription,
  PageHeader,
  PageTitle,
  QueryError,
} from "@/components/page-header"
import { barAxisTick, chartConfig, niceAxis } from "@/lib/chart"
import { formatDay } from "@/lib/dates"
import { errorMessage } from "@/lib/errors"
import {
  ASSET_CATEGORIES,
  CATEGORY_ORDER,
  categoryLabel,
  colorForCategory,
  currencyName,
  isLiabilityType,
} from "@/lib/labels"
import { formatBPPercent, formatCNY, formatPeriod, formatSignedCNY } from "@/lib/money"
import { mergeSettings } from "@/lib/settings"
import { cn } from "@/lib/utils"

/**
 * OverviewPage answers where the money is and how it moved this month, colouring
 * a change by what it means for the user, not by its sign. Its charts are
 * memoised on data that changes only with the month, because Recharts replays its
 * entrance animation on every render and hides the labels while it plays.
 */
export function OverviewPage() {
  const queryClient = useQueryClient()
  const thisMonth = useMemo(() => currentPeriod(), [])
  const [period, setPeriod] = useState(thisMonth)
  // The flow chart opens as the reference picture does, names only; the
  // amounts are one click away and always in the hover card.
  const [flowLabels, setFlowLabels] = useState<FlowLabels>("hidden")

  const settings = useQuery({ queryKey: ["settings"], queryFn: () => SettingsService.Get() })
  const excludeFixed = Boolean(settings.data?.excludeFixedAssets)
  const toggleExcludeFixed = useMutation({
    mutationFn: (next: boolean) => {
      const input = mergeSettings(settings.data, { excludeFixedAssets: next })
      if (!input) {
        throw new Error("设置还没读出来")
      }
      return SettingsService.Set(input)
    },
    onSuccess: (saved) => queryClient.setQueryData(["settings"], saved),
  })

  const overview = useQuery({
    queryKey: ["overview", period],
    queryFn: () => LedgerService.Overview(period),
  })

  // Every array the charts get is kept as long as the data is the same, so the
  // memoised charts below skip the page's other re-renders.
  const points = useMemo(() => overview.data?.points ?? [], [overview.data])
  const rows = useMemo(() => overview.data?.rows ?? [], [overview.data])
  const changes = useMemo(() => overview.data?.changes ?? [], [overview.data])
  const categories = useMemo(() => overview.data?.categories ?? [], [overview.data])
  const assetSlices = useMemo(() => categorySlices(overview.data?.categories), [overview.data])
  const currencyShares = useMemo(() => currencySlices(rows), [rows])
  const current = overview.data?.current
  const hasFigures = Boolean(current?.hasFigures)
  const figures = hasFigures ? current?.figures : undefined
  const headline = excludeFixed ? figures?.assetTotalExFixedCny : figures?.assetTotalCny
  // What excluding fixed assets takes off the headline, read from the month's
  // category balances rather than worked out here.
  const fixedAssetCny =
    (overview.data?.categories ?? []).find((entry) => entry.category === "fixed_asset")
      ?.balanceCny ?? 0
  const debtRatioBp =
    figures && figures.assetTotalCny > 0
      ? Math.round((figures.totalLiabilitiesCny * 10000) / figures.assetTotalCny)
      : 0

  return (
    <div>
      <PageHeader>
        <div>
          <PageTitle>总览</PageTitle>
          <PageDescription>钱现在在哪，这个月变了多少</PageDescription>
        </div>
        <MonthPicker value={period} onChange={setPeriod} className="w-40" />
      </PageHeader>

      {overview.isLoading ? <Skeleton className="h-40 w-full" /> : null}
      {overview.isError ? (
        <QueryError
          message={errorMessage(overview.error)}
          onRetry={() => void overview.refetch()}
          retrying={overview.isFetching}
        />
      ) : null}

      {/* The empty state waits for a successful answer, so it never shows under
          the skeleton or claims there are no records beside a read error. */}
      {overview.isSuccess && points.length === 0 ? (
        <EmptyState
          title="还没有任何月度记录"
          description="先添加账户，再在「月度记录」填第一个月的余额。"
          action={
            <div className="mt-2 flex gap-2">
              <Button asChild>
                <Link to="/accounts">添加账户</Link>
              </Button>
              <Button variant="outline" asChild>
                <Link to="/monthly">去月度记录</Link>
              </Button>
            </div>
          }
        />
      ) : null}

      {points.length > 0 ? (
        <div className="grid gap-4">
          <Card className="py-6">
            <CardContent className="px-7">
              <div className="flex flex-wrap items-start justify-between gap-x-10 gap-y-5">
                {!hasFigures ? (
                  <div className="grid gap-3">
                    <p className="text-muted-foreground text-xs tracking-wide">总资产</p>
                    <p className="text-lg font-medium">
                      {formatPeriod(period)}还没有填完，先把这个月的余额补齐
                    </p>
                    <Button asChild size="sm" className="w-fit">
                      <a href="#/monthly">去填这个月</a>
                    </Button>
                  </div>
                ) : (
                  <div>
                    <p className="text-muted-foreground text-xs tracking-wide">总资产</p>
                    <p className="mt-2 text-[2.75rem] leading-none font-semibold tracking-tight tabular-nums select-text">
                      {formatCNY(headline ?? 0)}
                    </p>
                    <p className="text-muted-foreground mt-2.5 text-xs tabular-nums">
                      {[
                        current?.hasUpdate
                          ? `${formatDay(current.updateDate)}更新`
                          : "还没有记录更新日期",
                        excludeFixed ? `已扣除固定资产 ${formatCNY(fixedAssetCny)}` : "",
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </p>
                  </div>
                )}

                {hasFigures ? (
                  <dl className="flex items-start gap-10 pt-1">
                    <div>
                      <dt className="text-muted-foreground text-xs tracking-wide">净资产</dt>
                      <dd className="mt-1.5 text-xl font-semibold tabular-nums">
                        {formatCNY(figures!.netWorthCny)}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-muted-foreground text-xs tracking-wide">资产负债率</dt>
                      <dd className="mt-1.5 text-xl font-semibold tabular-nums">
                        {formatBPPercent(debtRatioBp, 2)}
                      </dd>
                      {/* The switch changes the headline only; the ratio keeps
                          dividing by every asset. */}
                      {excludeFixed ? (
                        <dd className="text-muted-foreground mt-1 text-xs">按全部资产算</dd>
                      ) : null}
                    </div>
                  </dl>
                ) : null}

                <ExcludeFixedSwitch
                  checked={excludeFixed}
                  loaded={settings.isSuccess}
                  busy={toggleExcludeFixed.isPending}
                  onChange={(next) => toggleExcludeFixed.mutate(next)}
                />
              </div>
            </CardContent>
          </Card>

          {hasFigures ? (
            <MonthChange figures={figures!} changes={changes} categories={categories} />
          ) : null}

          {/* The flow picture reads left to right and needs the full width; a
              half-width card leaves its four columns about 100px each. */}
          <ChartCard
            title="钱从哪来，到哪去"
            hint="净资产和负债 → 各个账户"
            hintTitle="滚轮缩放，放大后可拖动，双击还原"
            action={<FlowLabelsToggle value={flowLabels} onChange={setFlowLabels} />}
          >
            <FlowChart rows={rows} labels={flowLabels} />
          </ChartCard>

          <NetWorthTrend points={points} />

          <div className="grid gap-4 md:grid-cols-2">
            <ShareDonut title="资产构成" hint="按类别，不含负债" slices={assetSlices} />
            <ShareDonut title="币种构成" hint="外币按当月汇率折算" slices={currencyShares} />
          </div>
        </div>
      ) : null}
    </div>
  )
}

/** NetWorthTrend is the net worth line, one point per recorded month. */
const NetWorthTrend = memo(function NetWorthTrend({ points }: { points: Overview["points"] }) {
  const data = useMemo(() => trendData(points), [points])
  const axis = useMemo(() => niceAxis((points ?? []).map((point) => point.netWorthCny)), [points])
  return (
    <ChartCard title="净资产走势" hint="纵轴不从 0 开始">
      <ChartContainer
        config={chartConfig([{ key: "netWorth", label: "净资产", color: "var(--chart-1)" }])}
        className="h-[300px] w-full"
      >
        <AreaChart data={data} margin={{ top: 6, right: 12, bottom: 0, left: 0 }}>
          <defs>
            <linearGradient id="netWorthFill" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="var(--color-netWorth)" stopOpacity={0.34} />
              <stop offset="100%" stopColor="var(--color-netWorth)" stopOpacity={0.02} />
            </linearGradient>
          </defs>
          <CartesianGrid strokeDasharray="3 3" vertical={false} />
          <XAxis
            dataKey="period"
            tickLine={false}
            axisLine={false}
            tickMargin={8}
            minTickGap={12}
          />
          <YAxis
            tickLine={false}
            axisLine={false}
            domain={axis.domain}
            ticks={axis.ticks}
            tickFormatter={barAxisTick(axis)}
            interval={0}
            width={64}
          />
          <ChartHover />
          <Area
            type="monotone"
            dataKey="netWorth"
            name="净资产"
            stroke="var(--color-netWorth)"
            strokeWidth={2}
            fill="url(#netWorthFill)"
            dot={{ r: 2.5, strokeWidth: 0, fill: "var(--color-netWorth)" }}
          />
        </AreaChart>
      </ChartContainer>
    </ChartCard>
  )
})

/**
 * ExcludeFixedSwitch takes fixed assets out of the headline. It changes what the
 * headline shows, never what is measured: the debt ratio keeps dividing by the
 * asset total with fixed assets.
 */
function ExcludeFixedSwitch({
  checked,
  loaded,
  busy,
  onChange,
}: {
  checked: boolean
  loaded: boolean
  busy: boolean
  onChange: (next: boolean) => void
}) {
  // Until the settings are read, a flip would have nothing to save the other
  // fields from.
  const unavailable = !loaded || busy
  return (
    <div
      title={loaded ? undefined : "设置还没读出来"}
      className={cn(
        "flex items-center gap-2.5 rounded-full border px-4 py-2 transition-colors",
        checked ? "border-foreground/25 bg-muted text-foreground" : "text-muted-foreground",
        unavailable && "opacity-60",
      )}
    >
      <Label htmlFor="exclude-fixed" className="text-xs whitespace-nowrap">
        排除固定资产
      </Label>
      <Switch
        id="exclude-fixed"
        checked={checked}
        disabled={unavailable}
        onCheckedChange={onChange}
        aria-label="排除固定资产"
      />
    </div>
  )
}

/** One direction a figure moved in: the sign of the change, nothing else. */
type Direction = "up" | "down" | "flat"

/**
 * MonthChange compares the month with the last recorded one: the arrow follows
 * the number's own direction and the colour says whether that is good news, so
 * falling debt is a red down arrow. It is memoised so the page's unrelated
 * re-renders leave the bar labels alone.
 */
const MonthChange = memo(function MonthChange({
  figures,
  changes,
  categories,
}: {
  figures: NonNullable<Overview["current"]>["figures"]
  changes: Overview["changes"]
  categories: Overview["categories"]
}) {
  const categoryBars = useMemo(() => {
    const changeList = changes ?? []
    const categoryList = categories ?? []
    return CATEGORY_ORDER.map((category) => {
      const liability = category === "liability"
      const balanceChange = changeList.find((entry) => entry.category === category)?.changeCny ?? 0
      // A category balance counts debt as negative, so its change has the
      // opposite sign of the change in what is owed. The liabilities bar speaks
      // of the debt itself, like the total liabilities figure: owing more is up.
      const change = liability ? -balanceChange : balanceChange
      const balance = categoryList.find((entry) => entry.category === category)?.balanceCny ?? 0
      const previous = Math.abs(liability ? -balance + balanceChange : balance - balanceChange)
      const bp = previous === 0 ? null : Math.round((change * 10000) / previous)
      return {
        category,
        label: categoryLabel(category),
        value: change,
        // The bar is always drawn upward; the arrow above it carries the sign.
        magnitude: Math.abs(change),
        color: colorForCategory(category),
        direction: directionOf(change),
        tone: toneOf(change, liability),
        note:
          change === 0
            ? "没有变化"
            : bp === null
              ? "上月末为 0"
              : `${change > 0 ? "增加" : "减少"} ${formatBPPercent(Math.abs(bp))}`,
      }
    })
  }, [changes, categories])

  const peak = Math.max(1, ...categoryBars.map((bar) => Math.abs(bar.value)))

  return (
    <Card className="py-6">
      <CardContent className="px-7">
        <h2 className="text-sm font-semibold">相比上月末</h2>

        <div className="mt-5 grid gap-3 sm:grid-cols-3">
          <ChangeFigure
            label="总资产"
            value={figures.assetTotalChangeCny}
            base={figures.prevAssetTotalCny}
            betterWhenNegative={false}
          />
          <ChangeFigure
            label="总负债"
            value={figures.totalLiabilitiesChangeCny}
            base={figures.prevTotalLiabilitiesCny}
            betterWhenNegative
          />
          <ChangeFigure
            label="净资产"
            value={figures.netWorthChangeCny}
            base={figures.prevNetWorthCny}
            betterWhenNegative={false}
          />
        </div>

        <div className="mt-6 border-t pt-5">
          <p className="text-muted-foreground mb-2 text-xs">按类别</p>
          <ChartContainer
            config={chartConfig([{ key: "change", label: "变化", color: "var(--chart-1)" }])}
            className="h-52 w-full"
          >
            <BarChart data={categoryBars} margin={{ top: 30, right: 8, bottom: 0, left: 8 }}>
              <YAxis hide domain={[0, peak * 1.2]} />
              <XAxis
                dataKey="label"
                tickLine={false}
                axisLine={{ stroke: "var(--border)" }}
                tickMargin={10}
                interval={0}
              />
              <ChartHover
                labelFormatter={(label) => {
                  const bar = categoryBars.find((entry) => entry.label === label)
                  return bar ? `${bar.label} · ${bar.note}` : String(label)
                }}
              />
              {/* One fill for every bar: the categories are named under each bar,
                  and five hues would be noisy beside the coloured arrows. */}
              <Bar
                dataKey="magnitude"
                name="变化"
                radius={[4, 4, 0, 0]}
                maxBarSize={32}
                fill="var(--color-change)"
                shape={BAR_SHAPE}
                // The bars are small and read at a glance; the entrance
                // animation only blanks the labels on every replay.
                isAnimationActive={false}
              >
                {/* Each label finds its bar by category, never by position:
                    Recharts numbers labels by the bars it draws, so a category
                    without a bar would shift every later label. */}
                <LabelList
                  dataKey="category"
                  content={(props) => {
                    const bar = categoryBars.find((entry) => entry.category === props.value)
                    if (!bar) {
                      return null
                    }
                    const x = Number(props.x) + Number(props.width) / 2
                    const y = Number(props.y)
                    if (bar.value === 0) {
                      return (
                        <g transform={`translate(${x},${y})`} className="text-muted-foreground">
                          <line
                            x1={-6}
                            x2={6}
                            y1={-2}
                            y2={-2}
                            stroke="currentColor"
                            strokeWidth={2}
                            strokeLinecap="round"
                          />
                          <text
                            y={-8}
                            textAnchor="middle"
                            className="fill-muted-foreground"
                            style={{ fontSize: 11.5 }}
                          >
                            没有变化
                          </text>
                        </g>
                      )
                    }
                    // The arrow sits above the amount, both centred on the bar,
                    // so nothing here estimates the text's width. It is drawn as
                    // a path in the chart's own coordinates: a nested icon svg
                    // ignores the group's offset and lands off centre.
                    return (
                      <g transform={`translate(${x},${y})`} className={bar.tone}>
                        <g transform="translate(0,-29)">
                          <path
                            d={
                              bar.direction === "up"
                                ? "M0 11 V1 M-4.5 5.5 L0 1 L4.5 5.5"
                                : "M0 1 V11 M-4.5 6.5 L0 11 L4.5 6.5"
                            }
                            fill="none"
                            stroke="currentColor"
                            strokeWidth={2.5}
                            strokeLinecap="round"
                            strokeLinejoin="round"
                            aria-label={bar.direction === "up" ? "上升" : "下降"}
                          />
                        </g>
                        {/* SVG text paints with fill, which a text-* class does
                            not set, so the amount takes the text colour itself
                            or it is black on the dark card; the arrow above it
                            keeps the tone. */}
                        <text
                          y={-5}
                          textAnchor="middle"
                          className="fill-foreground"
                          style={{ fontSize: 12, fontWeight: 500 }}
                        >
                          {formatSignedCNY(bar.value)}
                        </text>
                      </g>
                    )
                  }}
                />
              </Bar>
            </BarChart>
          </ChartContainer>
        </div>
      </CardContent>
    </Card>
  )
})

/**
 * BAR_SHAPE is Recharts' own bar rectangle, handed over as an element. Without a
 * shape of its own, Recharts drops a zero-height bar and its label, so a category
 * that did not move would lose its "no change" label.
 */
const BAR_SHAPE = <Rectangle />

/** ChangeFigure is one of the three headline movements. */
function ChangeFigure({
  label,
  value,
  base,
  betterWhenNegative,
}: {
  label: string
  value: number
  base: number
  betterWhenNegative: boolean
}) {
  const direction = directionOf(value)
  const tone = toneOf(value, betterWhenNegative)
  const rateBp = base !== 0 ? Math.round((value * 10000) / Math.abs(base)) : 0
  return (
    <div className="rounded-xl border px-5 py-4">
      <p className="text-muted-foreground text-xs tracking-wide">{label}</p>
      <p
        className={cn(
          "mt-1.5 flex items-baseline gap-1.5 text-2xl font-semibold tabular-nums",
          tone,
        )}
      >
        <span className="-translate-y-px">{arrowOf(direction, tone)}</span>
        {value === 0 ? "没有变化" : formatSignedCNY(value)}
      </p>
      {/* The card's heading already names the comparison with last month-end,
          and an unchanged figure says so itself, so the line only gives the rate. */}
      {value !== 0 ? (
        <p className="text-muted-foreground mt-1 text-xs tabular-nums">
          {base !== 0
            ? `${value > 0 ? "增加" : "减少"} ${formatBPPercent(Math.abs(rateBp))}`
            : "上月末为 0"}
        </p>
      ) : null}
    </div>
  )
}

/** directionOf is the sign of the change: up points up, down points down. */
function directionOf(value: number): Direction {
  if (value === 0) {
    return "flat"
  }
  return value > 0 ? "up" : "down"
}

/**
 * toneOf says whether the movement is good news: more assets, less debt and more
 * net worth take the positive token (red app-wide), the reverse the negative one.
 */
function toneOf(value: number, betterWhenNegative: boolean): string {
  if (value === 0) {
    return "text-muted-foreground"
  }
  const better = betterWhenNegative ? value < 0 : value > 0
  return better ? "text-positive" : "text-negative"
}

/** arrowOf draws the direction as an arrow, flat as a dash, in the movement's colour. */
function arrowOf(direction: Direction, tone: string) {
  const className = cn("size-4 shrink-0", tone)
  switch (direction) {
    case "up":
      return <ArrowUp className={className} aria-label="上升" />
    case "down":
      return <ArrowDown className={className} aria-label="下降" />
    default:
      return <Minus className={cn("size-3.5 shrink-0", tone)} aria-label="无变化" />
  }
}

/** categorySlices is one slice per asset category, in the categories' own colours. */
function categorySlices(categories: Overview["categories"] | undefined): DonutSlice[] {
  return ASSET_CATEGORIES.map((category) => ({
    key: category,
    label: categoryLabel(category),
    value: (categories ?? []).find((entry) => entry.category === category)?.balanceCny ?? 0,
    color: colorForCategory(category),
  }))
}

/**
 * currencySlices turns the month's rows into one slice per currency, named in
 * Chinese so its label reads like the others.
 */
function currencySlices(rows: Overview["rows"]): DonutSlice[] {
  const totals = new Map<string, number>()
  for (const row of rows ?? []) {
    if (isLiabilityType(row.account.accountType)) {
      continue
    }
    totals.set(row.account.currency, (totals.get(row.account.currency) ?? 0) + row.balanceCny)
  }
  const palette = ["var(--chart-1)", "var(--chart-2)", "var(--chart-3)", "var(--chart-4)"]
  return [...totals.entries()]
    .sort((a, b) => b[1] - a[1])
    .map(([currency, value], index) => ({
      key: currency,
      label: currencyName(currency),
      value,
      color: palette[index % palette.length],
    }))
}

/** trendData is one row per month with the total for the line chart. */
function trendData(points: Overview["points"]) {
  return (points ?? []).map((point) => ({
    period: formatPeriod(point.period),
    netWorth: point.netWorthCny,
  }))
}

/** currentPeriod returns the current month as "YYYY-MM", from the local clock. */
function currentPeriod(): string {
  const now = new Date()
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`
}
