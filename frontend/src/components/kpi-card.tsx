import type * as React from "react"

import { Card, CardContent } from "@/components/ui/card"
import { cn } from "@/lib/utils"

/**
 * KpiCard is one headline figure in a page's top row: the account detail's
 * totals and the investment page's period returns share it, so a figure sits in
 * the same place and reads the same on both.
 */
export function KpiCard({
  label,
  value,
  tone,
  hint,
  note,
  className,
}: {
  label: string
  value: string
  /** Red for good news, green for bad, as the app colours every figure. */
  tone?: "positive" | "negative"
  /** Hover text on the label: what the figure is measured from. */
  hint?: string
  /** A line under the value: a date, why the figure is missing, or where to go. */
  note?: React.ReactNode
  className?: string
}) {
  return (
    <Card className={cn("py-4", className)}>
      <CardContent className="px-4">
        <p className={cn("text-muted-foreground text-xs", hint && "hover-hint")} title={hint}>
          {label}
        </p>
        <p
          className={cn(
            "mt-1 text-lg font-semibold tabular-nums select-text",
            tone === "positive" && "text-positive",
            tone === "negative" && "text-negative",
          )}
        >
          {value}
          {/* Colour alone must not carry the verdict: screen readers hear it. */}
          {tone ? (
            <span className="sr-only">{tone === "positive" ? "（好消息）" : "（坏消息）"}</span>
          ) : null}
        </p>
        {note ? <p className="text-muted-foreground mt-1.5 text-xs leading-snug">{note}</p> : null}
      </CardContent>
    </Card>
  )
}
