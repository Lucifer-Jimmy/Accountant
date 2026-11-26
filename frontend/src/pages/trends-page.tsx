import { memo, useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Bar, BarChart, CartesianGrid, ComposedChart, XAxis, YAxis } from "recharts"
import { ChevronLeft, ChevronRight } from "lucide-react"

import { Service as ReportService } from "@bindings/accountant/internal/report"
import type { TrendPoint } from "@bindings/accountant/internal/report"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { ChartContainer } from "@/components/ui/chart"
import { Skeleton } from "@/components/ui/skeleton"
import {
  EmptyState,
  PageDescription,
  PageHeader,
  PageTitle,
  QueryError,
} from "@/components/page-header"
import { formatCNY, formatPeriod } from "@/lib/money"
import { ChartHover } from "@/components/chart-frame"
import { barAxis, barAxisTick, chartConfig, wanTick } from "@/lib/chart"
import { errorMessage } from "@/lib/errors"
import { CATEGORY_ORDER, categoryLabel, colorForCategory } from "@/lib/labels"

/** The month names on a year's axis, one to twelve in Chinese numerals. */
const MONTH_NAMES = ["一", "二", "三", "四", "五", "六", "七", "八", "九", "十", "十一", "十二"]

/** TrendsPage shows the monthly savings and the month-on-month change. */
export function TrendsPage() {
  const trend = useQuery({ queryKey: ["report-trend"], queryFn: () => ReportService.Trend() })
  const trendPoints = useMemo(() => trend.data ?? [], [trend.data])

  const points = useMemo(
    () =>
      trendPoints.map((point) => ({
        period: formatPeriod(point.period),
        savings: point.savingsCny,
        savingsPositive: Math.max(point.savingsCny, 0),
        complete: point.complete,
      })),
    [trendPoints],
  )

  // The savings chart never shows a negative axis: a month that saved nothing
  // shows a zero-height bar rather than one hanging below the line, and the
  // tooltip still carries the real figure when it is negative.
  const savingsDomain = useMemo((): [number, number] => {
    const peak = Math.max(1, ...points.map((point) => Math.max(point.savings, 0)))
    return [0, peak * 1.12]
  }, [points])

  // The category totals are read one year at a time; the latest year opens
  // first, and a year picked earlier stays while it still has records.
  const years = useMemo(() => yearsOf(trendPoints), [trendPoints])
  const [chosenYear, setChosenYear] = useState<string | null>(null)
  const year = chosenYear !== null && years.includes(chosenYear) ? chosenYear : (years.at(-1) ?? "")

  return (
    <div>
      <PageHeader>
        <div>
          <PageTitle>趋势</PageTitle>
          <PageDescription>每个月存下的钱，以及各类资产怎么变</PageDescription>
        </div>
      </PageHeader>

      {trend.isLoading ? <Skeleton className="h-32 w-full" /> : null}
      {trend.isError ? (
        <QueryError
          message={errorMessage(trend.error)}
          onRetry={() => void trend.refetch()}
          retrying={trend.isFetching}
        />
      ) : !trend.isSuccess ? null : points.length === 0 ? (
        <EmptyState
          title="还没有可以画趋势的月份"
          description="至少要有两个月的记录。从第二个月起，这里显示每月存下的钱和各类资产的变化。"
        />
      ) : (
        <div className="grid gap-4">
          <Card>
            <CardHeader>
              <CardTitle>每月存下的钱</CardTitle>
              <CardDescription
                className="hover-hint"
                title="净资产的变化，扣掉投资收益、折旧、重估、汇率变化和新加的账户后剩下的部分"
              >
                不含投资收益和资产涨跌
              </CardDescription>
            </CardHeader>
            <CardContent>
              <ChartContainer
                config={chartConfig([
                  { key: "savingsPositive", label: "存下的钱", color: "var(--chart-2)" },
                ])}
                className="h-80 w-full"
              >
                <ComposedChart data={points} margin={{ top: 8, right: 8, bottom: 0, left: 8 }}>
                  <CartesianGrid strokeDasharray="3 3" vertical={false} />
                  <XAxis dataKey="period" tickLine={false} axisLine={false} minTickGap={8} />
                  <YAxis
                    yAxisId="amount"
                    tickLine={false}
                    axisLine={false}
                    tickFormatter={wanTick}
                    domain={savingsDomain}
                    allowDataOverflow={false}
                    tickCount={5}
                    width={58}
                  />
                  <ChartHover />
                  <Bar
                    yAxisId="amount"
                    dataKey="savingsPositive"
                    name="存下的钱"
                    fill="var(--color-savingsPositive)"
                    radius={[4, 4, 0, 0]}
                    maxBarSize={36}
                  />
                </ComposedChart>
              </ChartContainer>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>各类资产月度总额</CardTitle>
              <CardDescription>每张图的纵轴各自缩放</CardDescription>
              <CardAction>
                <YearPicker years={years} value={year} onChange={setChosenYear} />
              </CardAction>
            </CardHeader>
            <CardContent className="grid gap-7">
              {CATEGORY_ORDER.map((category) => (
                <CategoryYearRow
                  key={category}
                  category={category}
                  year={year}
                  points={trendPoints}
                />
              ))}
            </CardContent>
          </Card>
        </div>
      )}
    </div>
  )
}

/** YearPicker steps through the years that have records, oldest to newest. */
function YearPicker({
  years,
  value,
  onChange,
}: {
  years: string[]
  value: string
  onChange: (year: string) => void
}) {
  const index = years.indexOf(value)
  return (
    <div className="flex items-center gap-1">
      <Button
        variant="outline"
        size="icon"
        className="size-8"
        disabled={index <= 0}
        onClick={() => onChange(years[index - 1])}
        aria-label="上一年"
      >
        <ChevronLeft />
      </Button>
      <span className="w-16 text-center text-sm font-medium tabular-nums">{value}年</span>
      <Button
        variant="outline"
        size="icon"
        className="size-8"
        disabled={index < 0 || index >= years.length - 1}
        onClick={() => onChange(years[index + 1])}
        aria-label="下一年"
      >
        <ChevronRight />
      </Button>
    </div>
  )
}

/** One month of a category row: its axis name, its full name, and its total. */
type MonthSlot = { month: string; periodLabel: string; total: number | null }

/**
 * CategoryYearRow is one category over one year: twelve month slots with a bar in
 * the category's colour for every recorded month. Its axis (barAxis) starts at a
 * round value below the smallest bar and shows its ticks, so a change of a few
 * percent stays visible and no bar's height reads as a share of the total.
 */
const CategoryYearRow = memo(function CategoryYearRow({
  category,
  year,
  points,
}: {
  category: string
  year: string
  points: TrendPoint[]
}) {
  const { series, axis, tick, last, empty } = useMemo(() => {
    const series = yearSeries(points, category, year)
    const recorded = series.filter(
      (slot): slot is MonthSlot & { total: number } => slot.total !== null,
    )
    const axis = barAxis(recorded.map((slot) => slot.total))
    return {
      series,
      axis,
      tick: barAxisTick(axis),
      last: recorded.at(-1),
      empty: recorded.every((slot) => slot.total === 0),
    }
  }, [points, category, year])
  const color = colorForCategory(category)
  const config = useMemo(
    () => chartConfig([{ key: "total", label: categoryLabel(category), color }]),
    [category, color],
  )
  return (
    <div>
      <div className="mb-1.5 flex items-baseline justify-between gap-3">
        <span className="flex items-center gap-2 text-sm font-medium">
          <span className="size-2 rounded-[2px]" style={{ backgroundColor: color }} />
          {categoryLabel(category)}
        </span>
        <span className="num text-muted-foreground text-xs tabular-nums">
          {last ? `${last.periodLabel} ${formatCNY(last.total)}` : "—"}
        </span>
      </div>
      {empty ? (
        <p className="text-muted-foreground flex h-44 items-center justify-center rounded-lg border border-dashed text-xs">
          {year}年没有这类资产的记录
        </p>
      ) : (
        <ChartContainer config={config} className="h-44 w-full">
          <BarChart data={series} margin={{ top: 8, right: 4, bottom: 0, left: 0 }}>
            <CartesianGrid strokeDasharray="3 3" vertical={false} />
            <XAxis dataKey="month" tickLine={false} axisLine={false} interval={0} tickMargin={6} />
            <YAxis
              tickLine={false}
              axisLine={false}
              domain={axis.domain}
              ticks={axis.ticks}
              tickFormatter={tick}
              interval={0}
              width={60}
            />
            <ChartHover labelFormatter={periodOfSlot} />
            <Bar
              dataKey="total"
              name="总额"
              fill={color}
              fillOpacity={0.85}
              radius={[3, 3, 0, 0]}
              maxBarSize={44}
            />
          </BarChart>
        </ChartContainer>
      )}
    </div>
  )
})

/** yearsOf lists the years that have a recorded month, oldest first. */
function yearsOf(points: TrendPoint[]): string[] {
  return [...new Set(points.map((point) => point.period.slice(0, 4)))].sort()
}

/** yearSeries is one category's twelve months of a year; a month not recorded has no total. */
function yearSeries(points: TrendPoint[], category: string, year: string): MonthSlot[] {
  return MONTH_NAMES.map((month, index) => {
    const period = `${year}-${String(index + 1).padStart(2, "0")}`
    const point = points.find((entry) => entry.period === period)
    const balance = (point?.categories ?? []).find((item) => item.category === category)?.balanceCny
    return {
      month,
      periodLabel: formatPeriod(period),
      // A liability is stored negative; the row shows how much is owed, which
      // is the figure a reader means by "my credit card total".
      total: point ? Math.abs(balance ?? 0) : null,
    }
  })
}

/** periodOfSlot names a bar's month in full in the hover card: "三" → "2026年3月". */
const periodOfSlot: React.ComponentProps<typeof ChartHover>["labelFormatter"] = (label, payload) =>
  (payload?.[0]?.payload as MonthSlot | undefined)?.periodLabel ?? label
