import * as React from "react"
import { ChartTooltip, ChartTooltipContent } from "@/components/ui/chart"
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { formatCNY } from "@/lib/money"
import { cn } from "@/lib/utils"

/**
 * The chart chrome every page shares: one legend and one hover card. It builds
 * on shadcn/ui's chart component, which reads the theme's --chart-N variables,
 * so charts follow the window between light and dark. Series config lives in
 * lib/chart.ts.
 */

export type LegendItem = { key: string; label: string; color: string }

/**
 * ChartLegend is one quiet row of swatches. onToggle makes an entry clickable
 * for charts that can hide a series; without it the legend is static.
 */
export function ChartLegend({
  items,
  hidden = {},
  onToggle,
}: {
  items: LegendItem[]
  hidden?: Record<string, boolean>
  onToggle?: (key: string) => void
}) {
  if (items.length === 0) {
    return null
  }
  return (
    <div className="text-muted-foreground flex flex-wrap items-center gap-x-4 gap-y-1.5 px-1 pt-2 text-xs">
      {items.map((item) => {
        const off = hidden[item.key]
        const content = (
          <>
            <span
              className="size-2 rounded-[2px] transition-opacity"
              style={{
                backgroundColor: item.color,
                opacity: off ? 0.3 : 1,
              }}
            />
            <span className={cn("transition-opacity", off && "line-through opacity-40")}>
              {item.label}
            </span>
          </>
        )
        return onToggle ? (
          <button
            key={item.key}
            type="button"
            className="hover:text-foreground flex items-center gap-1.5 transition-colors"
            aria-pressed={!off}
            onClick={() => onToggle(item.key)}
          >
            {content}
          </button>
        ) : (
          <span key={item.key} className="flex items-center gap-1.5">
            {content}
          </span>
        )
      })}
    </div>
  )
}

/** ChartCard frames a chart with a heading, a hint line and an optional action. */
export function ChartCard({
  title,
  hint,
  hintTitle,
  action,
  children,
  className,
}: {
  title: string
  hint?: string
  /** Hover text for the hint line: the longer formula or the controls. */
  hintTitle?: string
  action?: React.ReactNode
  children: React.ReactNode
  className?: string
}) {
  return (
    <Card className={cn("gap-3 py-4", className)}>
      <CardHeader className="gap-1">
        <CardTitle className="text-sm">{title}</CardTitle>
        {hint ? (
          <CardDescription className={cn("text-xs", hintTitle && "hover-hint")} title={hintTitle}>
            {hint}
          </CardDescription>
        ) : null}
        {action ? <CardAction>{action}</CardAction> : null}
      </CardHeader>
      <CardContent className="min-h-0 flex-1 px-3">{children}</CardContent>
    </Card>
  )
}

/**
 * ChartHover is the hover card on Recharts' Tooltip, with every figure in the
 * app's money format. It fades in beside the pointer instead of sliding in from
 * its last position, and glides only between points.
 */
export function ChartHover({
  valueFormatter = formatCNY,
  totalLabel,
  hideLabel,
  labelFormatter,
}: {
  valueFormatter?: (value: number) => string
  totalLabel?: string
  hideLabel?: boolean
  /** Replaces the heading, e.g. with a month's full name where the axis shows its number. */
  labelFormatter?: React.ComponentProps<typeof ChartTooltipContent>["labelFormatter"]
}) {
  const [settled, onActiveChange] = useSettledHover()
  return (
    <ChartTooltip
      cursor={{ stroke: "var(--border)", strokeWidth: 1 }}
      isAnimationActive={settled ? "auto" : false}
      content={
        <HoverCard
          onActiveChange={onActiveChange}
          className="animate-in fade-in-0 duration-150 motion-reduce:animate-none"
          indicator="dot"
          hideLabel={hideLabel}
          labelFormatter={labelFormatter}
          formatter={(value, name, item, index, payload) => (
            <TooltipRow
              value={Number(value)}
              label={String(name ?? "")}
              color={String(item?.color ?? "var(--muted-foreground)")}
              valueFormatter={valueFormatter}
              total={
                totalLabel && index === 0
                  ? sumPayload(payload as unknown as Record<string, unknown>[])
                  : undefined
              }
              totalLabel={totalLabel}
            />
          )}
        />
      }
    />
  )
}

/**
 * useSettledHover says when the hover card may glide to a new position.
 * Recharts sets the position and its transition in one update, so the
 * transition stays off until two frames after the card appears and goes off
 * again when it hides.
 */
function useSettledHover(): [boolean, (active: boolean) => void] {
  const [settled, setSettled] = React.useState(false)
  const frame = React.useRef(0)
  const onActiveChange = React.useCallback((active: boolean) => {
    cancelAnimationFrame(frame.current)
    setSettled(false)
    if (active) {
      frame.current = requestAnimationFrame(() => {
        frame.current = requestAnimationFrame(() => setSettled(true))
      })
    }
  }, [])
  return [settled, onActiveChange]
}

/**
 * HoverCard is the card Recharts renders on hover. It receives Recharts'
 * `active` flag, so it is the one place that knows when the card appears.
 */
function HoverCard({
  onActiveChange,
  ...props
}: React.ComponentProps<typeof ChartTooltipContent> & {
  onActiveChange: (active: boolean) => void
}) {
  const active = Boolean(props.active)
  React.useEffect(() => {
    onActiveChange(active)
  }, [active, onActiveChange])
  return <ChartTooltipContent {...props} />
}

/**
 * TooltipRow is one series line: its swatch, its name and a right-aligned
 * amount, with an optional total under the last line. ChartTooltipContent
 * renders whatever the formatter returns, so the money formatting lives here.
 */
function TooltipRow({
  value,
  label,
  color,
  valueFormatter,
  total,
  totalLabel,
}: {
  value: number
  label: string
  color: string
  valueFormatter: (value: number) => string
  total?: number
  totalLabel?: string
}) {
  return (
    <div className="grid gap-1">
      <div className="flex w-full items-center gap-2">
        <span className="h-2.5 w-2.5 shrink-0 rounded-[2px]" style={{ backgroundColor: color }} />
        <span className="text-muted-foreground flex-1">{label}</span>
        <span className="num text-foreground font-medium tabular-nums">
          {Number.isFinite(value) ? valueFormatter(value) : "—"}
        </span>
      </div>
      {total !== undefined && totalLabel ? (
        <div className="mt-0.5 flex w-full items-center justify-between gap-2 border-t pt-1.5">
          <span className="text-muted-foreground">{totalLabel}</span>
          <span className="num text-foreground font-medium tabular-nums">
            {valueFormatter(total)}
          </span>
        </div>
      ) : null}
    </div>
  )
}

/** sumPayload adds up the month's series, for a tooltip's total line. */
function sumPayload(payload: Record<string, unknown>[] | undefined): number {
  return (payload ?? []).reduce((sum, entry) => {
    const value = Number(entry?.value)
    return Number.isFinite(value) ? sum + value : sum
  }, 0)
}
