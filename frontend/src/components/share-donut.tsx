import { memo, useMemo } from "react"
import { Cell, Pie, PieChart, useChartHeight, useChartWidth } from "recharts"

import { ChartCard, ChartHover } from "@/components/chart-frame"
import { ChartContainer } from "@/components/ui/chart"
import { chartConfig } from "@/lib/chart"
import {
  DONUT_END_ANGLE,
  DONUT_PADDING_ANGLE,
  DONUT_START_ANGLE,
  layoutDonut,
} from "@/lib/donut-layout"

/** One slice: what it is, how much it holds, and its colour. */
export type DonutSlice = { key: string; label: string; value: number; color: string }

type LabelledSlice = DonutSlice & { share: string }

/** px: the labels' type and the least distance between two of them. */
const FONT_SIZE = 12
const LINE_HEIGHT = 16
/** The ring is laid out to the chart's own edges, so the chart keeps no margin. */
const NO_MARGIN = { top: 0, right: 0, bottom: 0, left: 0 }

/**
 * ShareDonut is a donut that names each slice and its share at the end of a
 * leader line. It is memoised, and given slices that change only with the data,
 * because Recharts hides the labels while it replays its entrance animation on
 * every render.
 */
export const ShareDonut = memo(function ShareDonut({
  title,
  hint,
  slices,
}: {
  title: string
  hint: string
  slices: DonutSlice[]
}) {
  const labelled = useMemo(() => {
    const shown = slices.filter((slice) => slice.value > 0)
    const total = shown.reduce((sum, slice) => sum + slice.value, 0)
    return shown.map((slice) => ({ ...slice, share: shareText(slice.value, total) }))
  }, [slices])
  const config = useMemo(() => chartConfig(labelled), [labelled])
  return (
    <ChartCard title={title} hint={hint}>
      {labelled.length === 0 ? (
        <p className="text-muted-foreground px-2 py-10 text-sm">这个月没有这类资产</p>
      ) : (
        <ChartContainer config={config} className="h-64 w-full">
          <PieChart margin={NO_MARGIN}>
            <LabelledRing slices={labelled} />
            <ChartHover hideLabel />
          </PieChart>
        </ChartContainer>
      )}
    </ChartCard>
  )
})

/**
 * LabelledRing draws the ring and its labels inside the PieChart, where the
 * chart's measured size is known. Both come from one layout, so every leader
 * line ends on its own slice, and the ring shrinks when the card is too narrow
 * for the labels beside it.
 */
function LabelledRing({ slices }: { slices: LabelledSlice[] }) {
  const width = useChartWidth() ?? 0
  const height = useChartHeight() ?? 0
  const geometry = useMemo(
    () =>
      layoutDonut({
        slices: slices.map((slice) => ({
          key: slice.key,
          value: slice.value,
          textWidth: labelWidth(slice),
        })),
        width,
        height,
        lineHeight: LINE_HEIGHT,
      }),
    [slices, width, height],
  )
  if (width <= 0 || height <= 0) {
    return null
  }
  return (
    <>
      <Pie
        data={slices}
        dataKey="value"
        nameKey="label"
        cx={geometry.cx}
        cy={geometry.cy}
        innerRadius={geometry.innerRadius}
        outerRadius={geometry.outerRadius}
        startAngle={DONUT_START_ANGLE}
        endAngle={DONUT_END_ANGLE}
        paddingAngle={DONUT_PADDING_ANGLE}
        stroke="var(--card)"
        strokeWidth={2}
        animationDuration={600}
      >
        {slices.map((slice) => (
          <Cell key={slice.key} fill={slice.color} />
        ))}
      </Pie>
      {/* The labels fade in while the ring sweeps in, rather than pointing at
          slices that are not drawn yet. */}
      <g className="animate-in fade-in-0 pointer-events-none duration-500 motion-reduce:animate-none">
        {geometry.labels.map((label, index) => {
          const slice = slices[index]
          return (
            <g key={label.key}>
              <polyline
                points={label.points.map(([x, y]) => `${x},${y}`).join(" ")}
                fill="none"
                stroke={slice.color}
                strokeWidth={1}
              />
              <text
                x={label.textX}
                y={label.textY}
                textAnchor={label.side === "right" ? "start" : "end"}
                dominantBaseline="central"
                style={{ fontSize: FONT_SIZE }}
              >
                <tspan className="fill-muted-foreground">{slice.label}：</tspan>
                <tspan className="fill-foreground font-medium tabular-nums">{slice.share}</tspan>
              </text>
            </g>
          )
        })}
      </g>
    </>
  )
}

/** shareText writes a share with one decimal: 5.6%. */
function shareText(value: number, total: number): string {
  return total > 0 ? `${((value / total) * 100).toFixed(1)}%` : "0%"
}

/** labelWidth is the width of a slice's label (name, colon, share) in px, as drawn. */
function labelWidth(slice: LabelledSlice): number {
  return textWidth(`${slice.label}：`, 400) + textWidth(slice.share, 500)
}

let measuring: { context: CanvasRenderingContext2D | null; fontFamily: string } | undefined

/**
 * textWidth measures text in the window's own font with a canvas, which is what
 * keeps a long name from running off the card. Without a canvas it guesses: a
 * Chinese character is as wide as the type is tall, anything else about 0.6 of
 * that.
 */
function textWidth(text: string, weight: number): number {
  if (measuring === undefined) {
    const browser = typeof document !== "undefined"
    measuring = {
      context: browser ? document.createElement("canvas").getContext("2d") : null,
      fontFamily: browser ? getComputedStyle(document.body).fontFamily : "",
    }
  }
  const { context, fontFamily } = measuring
  if (!context) {
    return [...text].reduce(
      (sum, char) => sum + (char.charCodeAt(0) > 0x2e80 ? FONT_SIZE : FONT_SIZE * 0.6),
      0,
    )
  }
  context.font = `${weight} ${FONT_SIZE}px ${fontFamily}`
  return context.measureText(text).width
}
