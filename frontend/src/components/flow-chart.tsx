import { useCallback, useEffect, useMemo, useRef, useState } from "react"

import type { Overview } from "@bindings/accountant/internal/ledger"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { compactCNY } from "@/lib/chart"
import { layoutFlow, type FlowLayout, type FlowLink, type FlowNode } from "@/lib/flow-layout"
import { categoryLabel, colorForCategory } from "@/lib/labels"
import { formatBPPercent, formatCNY } from "@/lib/money"
import { cn } from "@/lib/utils"

/**
 * FlowChart draws where the money comes from and where it goes, after a
 * reference chart the user chose (Youzhiyouxing's household asset breakdown):
 * debts and net worth flow into a liabilities | total-assets junction, which
 * splits into the asset categories and then the accounts. The geometry comes
 * from lib/flow-layout.ts, laid out in real pixels so text is never stretched.
 */

/** What the names carry: the amount, the share of the assets, or nothing. */
export type FlowLabels = "amount" | "share" | "hidden"

const LABEL_CHOICES: { value: FlowLabels; label: string }[] = [
  { value: "amount", label: "金额" },
  { value: "share", label: "比例" },
  { value: "hidden", label: "隐藏金额" },
]

/*
 * The sizes below are the reference's, measured in CSS px off its screenshot:
 * bars, gaps, type and pills.
 */

/** Bar widths, px: the outer columns are thin, the junction's two bars wide. */
const SOURCE_BAR = 6
const JUNCTION_BAR = 18
const JUNCTION_GAP = 15
const JUNCTION_WIDTH = JUNCTION_BAR * 2 + JUNCTION_GAP
const CATEGORY_BAR = 6
const ACCOUNT_BAR = 5

/** The gap between two bars of a column, px: one line of text fits inside it. */
const NODE_GAP = 20

/** Text, px. A name longer than MAX_NAME is cut; the hover card has the rest. */
const NAME_SIZE = 14
const VALUE_SIZE = 12
const VALUE_GAP = 6
const LABEL_GAP = 18
const ACCOUNT_LABEL_GAP = 10
const MAX_NAME = 170

/**
 * The two pills above the junction, in slightly larger type than the names. A
 * pill keeps PILL_CLEARANCE away from any name, so it rises above a category
 * name that reaches up beside it.
 */
const PILL_SIZE = 16
const PILL_VALUE_SIZE = 13
const PILL_HEIGHT = 28
const PILL_PADDING = 10
const PILL_RAISE = 28
const PILL_CLEARANCE = 6

/**
 * How thick the flow is drawn, px: about a seventh of the card's width, as flat
 * as the reference, until the resize handle sets it by hand.
 */
const FLOW_PER_WIDTH = 0.145
const MIN_FLOW = 100
const MAX_FLOW = 900
const PLACEHOLDER_HEIGHT = 320

/** Space above and below the drawing, px. */
const PAD_Y = 10

/** A ribbon thinner than this is drawn as a line, so it stays visible. */
const MIN_RIBBON = 1.6

/** How far the wheel may magnify the picture. */
const MIN_ZOOM = 1
const MAX_ZOOM = 4

/**
 * The hover card sits HOVER_OFFSET px from the pointer, and opens on the other
 * side when less than HOVER_ROOM px are left to the window's edge.
 */
const HOVER_OFFSET = 14
const HOVER_ROOM_X = 300
const HOVER_ROOM_Y = 140

/**
 * The colours: net worth and the categories keep their colours from the other
 * charts, debts are a neutral grey as money that is not the user's, and the total
 * is a quiet indigo. Dark mode mixes the bars towards the card so the names stand
 * out, and lifts the total-assets pill's name further towards the text colour to
 * reach 4.5:1. Mix in oklab, never oklch: Chromium treats a grey's missing hue as
 * 0° and tints every mix pink.
 */
const PALETTE =
  "[--flow-mix:100%] [--flow-account-mix:100%] [--flow-net-mix:100%] [--flow-pill-mix:70%] " +
  "[--flow-total:oklch(0.56_0.07_280)] [--flow-debt:oklch(0.66_0_0)] " +
  "dark:[--flow-mix:58%] dark:[--flow-account-mix:72%] dark:[--flow-net-mix:80%] dark:[--flow-pill-mix:60%] " +
  "dark:[--flow-total:oklch(0.46_0.075_280)] dark:[--flow-debt:oklch(0.54_0.005_285)]"
const NET_WORTH_COLOR = "color-mix(in oklab, var(--chart-1) var(--flow-net-mix), var(--card))"
const DEBT_COLOR = "var(--flow-debt)"
const DEBTS_COLOR = "color-mix(in oklab, var(--flow-debt) 82%, var(--foreground))"
const TOTAL_COLOR = "var(--flow-total)"

export function FlowChart({ rows, labels }: { rows: Overview["rows"]; labels: FlowLabels }) {
  // State, not a ref: the frame exists only while the month has something to
  // draw, and with a ref the width and wheel listeners attach on the first render
  // only, so a chart opened on an empty month would stay blank once data arrives.
  const [frame, setFrame] = useState<HTMLDivElement | null>(null)
  const width = useWidth(frame)
  // null until the reader drags the resize handle; until then the width decides.
  const [chosenFlow, setChosenFlow] = useState<number | null>(null)
  const flowHeight = chosenFlow ?? Math.round(Math.min(320, Math.max(140, width * FLOW_PER_WIDTH)))
  const [focus, setFocus] = useState<string | null>(null)
  const [hover, setHover] = useState<Hover | null>(null)
  const zoom = useZoom(frame)
  const resize = useFlowResize(flowHeight, setChosenFlow)

  const layout = useMemo(() => layoutFlow(rows, { flowHeight, gap: NODE_GAP }), [rows, flowHeight])
  const drawing = useMemo(
    () => (layout && width > 0 ? draw(layout, width, labels) : null),
    [layout, width, labels],
  )

  if (!layout) {
    return <p className="text-muted-foreground px-2 py-12 text-sm">本月还没有可以画的资产余额</p>
  }

  const lit = focus ? highlighted(layout, focus) : null
  const show = (event: React.PointerEvent, key: string) => {
    setFocus(key)
    setHover({ x: event.clientX, y: event.clientY, ...describe(layout, key) })
  }
  const follow = (event: React.PointerEvent) => {
    setHover((current) => (current ? { ...current, x: event.clientX, y: event.clientY } : current))
  }
  const clear = () => {
    setFocus(null)
    setHover(null)
  }

  return (
    <div className="flex flex-col">
      <div
        ref={setFrame}
        className="relative w-full overflow-hidden"
        style={{ height: drawing?.height ?? PLACEHOLDER_HEIGHT }}
        onPointerDown={zoom.onPointerDown}
        onPointerMove={zoom.onPointerMove}
        onPointerUp={zoom.onPointerUp}
        onPointerCancel={zoom.onPointerUp}
        onPointerLeave={clear}
        onDoubleClick={zoom.reset}
      >
        {/* Out of the flow: the picture is sized from the frame's measured width,
            and in the flow it would hold the column open, so a narrowed window
            could never shrink the frame and the page would be cut off. */}
        {drawing ? (
          <svg
            width={width}
            height={drawing.height}
            className={cn("absolute top-0 left-0 touch-none select-none", PALETTE)}
            style={{ cursor: zoom.view.zoom > 1 ? "grab" : "default" }}
            role="img"
            aria-label={`总资产 ${formatCNY(layout.assets)}，负债 ${formatCNY(layout.liabilities)}，净资产 ${formatCNY(layout.netWorth)}`}
          >
            <g transform={`translate(${zoom.view.x} ${zoom.view.y}) scale(${zoom.view.zoom})`}>
              <g transform={`translate(0 ${drawing.top})`}>
                {drawing.ribbons.map((ribbon) => (
                  <path
                    key={ribbon.key}
                    d={ribbon.path}
                    style={
                      ribbon.tone === "line"
                        ? { stroke: ribbon.color, strokeWidth: ribbon.lineWidth, fill: "none" }
                        : { fill: ribbon.color }
                    }
                    className={cn(
                      "transition-opacity duration-150",
                      ribbonTone(ribbon.key, lit, ribbon.tone),
                    )}
                    onPointerEnter={(event) => show(event, ribbon.focus)}
                    onPointerMove={follow}
                    onPointerLeave={clear}
                  />
                ))}

                {drawing.bars.map((bar) => (
                  <rect
                    key={bar.key}
                    x={bar.x}
                    y={bar.y}
                    width={bar.width}
                    height={bar.height}
                    style={
                      bar.dashed
                        ? { fill: "none", stroke: bar.color, strokeDasharray: "3 3" }
                        : { fill: bar.color }
                    }
                    className={cn(
                      "transition-opacity duration-150",
                      lit && !lit.has(bar.focus) && "opacity-25",
                    )}
                  />
                ))}

                {drawing.labels.map((label) => (
                  <text
                    key={label.key}
                    x={label.x}
                    y={label.y}
                    textAnchor={label.anchor}
                    dominantBaseline="central"
                    fontSize={NAME_SIZE}
                    className={cn(
                      "pointer-events-none transition-opacity duration-150",
                      lit && !lit.has(label.focus) && "opacity-30",
                    )}
                  >
                    <tspan className="fill-foreground/90">{label.name}</tspan>
                    {label.value ? (
                      <tspan dx={VALUE_GAP} fontSize={VALUE_SIZE} className="fill-muted-foreground">
                        {label.value}
                      </tspan>
                    ) : null}
                  </text>
                ))}

                {drawing.pills.map((pill) => (
                  <g
                    key={pill.key}
                    className={cn(
                      "pointer-events-none transition-opacity duration-150",
                      lit && !lit.has(pill.focus) && "opacity-40",
                    )}
                  >
                    <rect
                      x={pill.x}
                      y={pill.y}
                      width={pill.width}
                      height={PILL_HEIGHT}
                      rx={6}
                      className="fill-muted"
                    />
                    <text
                      x={pill.x + PILL_PADDING}
                      y={pill.y + PILL_HEIGHT / 2}
                      dominantBaseline="central"
                      fontSize={PILL_SIZE}
                    >
                      <tspan style={{ fill: pill.color }}>{pill.name}</tspan>
                      {pill.value ? (
                        <tspan
                          dx={VALUE_GAP}
                          fontSize={PILL_VALUE_SIZE}
                          className="fill-muted-foreground"
                        >
                          {pill.value}
                        </tspan>
                      ) : null}
                    </text>
                  </g>
                ))}

                {/* Hit areas: a bar together with its name, so a thin line is
                    as easy to point at as a thick one. */}
                {drawing.targets.map((target) => (
                  <rect
                    key={target.key}
                    x={target.x}
                    y={target.y}
                    width={target.width}
                    height={target.height}
                    fill="transparent"
                    onPointerEnter={(event) => show(event, target.focus)}
                    onPointerMove={follow}
                    onPointerLeave={clear}
                  />
                ))}
              </g>
            </g>
          </svg>
        ) : null}
      </div>

      <div className="mt-1 flex justify-end">
        <button
          type="button"
          aria-label="拖动调整图表高度"
          className="text-muted-foreground hover:text-foreground flex shrink-0 cursor-ns-resize touch-none items-center gap-1 pb-1 text-[10px] transition-colors select-none"
          onPointerDown={resize.onPointerDown}
          onPointerMove={resize.onPointerMove}
          onPointerUp={resize.onPointerUp}
          onPointerCancel={resize.onPointerUp}
        >
          <span className="border-border w-8 border-t-2 border-dotted" />
          拖高
        </button>
      </div>

      {hover ? (
        <div
          className="border-border bg-popover/95 pointer-events-none fixed z-50 max-w-72 rounded-xl border px-3 py-2 shadow-lg backdrop-blur-sm"
          style={{
            left: hover.x + HOVER_OFFSET,
            top: hover.y + HOVER_OFFSET,
            transform: hoverShift(hover.x, hover.y),
          }}
        >
          <p className="text-foreground mb-1 text-xs font-medium">{hover.title}</p>
          {hover.lines.map((line) => (
            <p key={line} className="text-muted-foreground text-xs leading-5 tabular-nums">
              {line}
            </p>
          ))}
        </div>
      ) : null}
    </div>
  )
}

/** FlowLabelsToggle picks what the names carry: amount, share or nothing, as in the reference. */
export function FlowLabelsToggle({
  value,
  onChange,
}: {
  value: FlowLabels
  onChange: (next: FlowLabels) => void
}) {
  return (
    <ToggleGroup
      type="single"
      value={value}
      onValueChange={(next) => {
        if (next) {
          onChange(next as FlowLabels)
        }
      }}
      spacing={0.5}
      className="bg-muted rounded-lg p-0.5"
      aria-label="名称旁显示"
    >
      {LABEL_CHOICES.map((choice) => (
        <ToggleGroupItem
          key={choice.value}
          value={choice.value}
          className="text-muted-foreground data-[state=on]:bg-background data-[state=on]:text-foreground dark:data-[state=on]:bg-foreground/15 h-7 rounded-md px-3 text-xs hover:bg-transparent data-[state=on]:shadow-sm"
        >
          {choice.label}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  )
}

/** What the hover card shows. */
type Hover = { x: number; y: number; title: string; lines: string[] }

/**
 * hoverShift moves the hover card to the other side of the pointer near the
 * window's right or bottom edge: the account names sit at the card's right
 * edge, and a card opened to their right would run out of the window.
 */
function hoverShift(x: number, y: number): string {
  const away = `calc(-100% - ${HOVER_OFFSET * 2}px)`
  const dx = x > window.innerWidth - HOVER_ROOM_X ? away : "0px"
  const dy = y > window.innerHeight - HOVER_ROOM_Y ? away : "0px"
  return `translate(${dx}, ${dy})`
}

/**
 * How a ribbon is drawn: a band into or out of the junction, a band from a
 * category to one of its accounts, or a line for a ribbon too thin to fill.
 */
type RibbonTone = "band" | "branch" | "line"

/** The pieces of one drawing, in px, ready for JSX. */
interface Drawing {
  /** The SVG height, and how far the plot is shifted down inside it. */
  height: number
  top: number
  ribbons: {
    key: string
    focus: string
    path: string
    color: string
    tone: RibbonTone
    lineWidth: number
  }[]
  bars: {
    key: string
    focus: string
    x: number
    y: number
    width: number
    height: number
    color: string
    dashed?: boolean
  }[]
  labels: {
    key: string
    focus: string
    x: number
    y: number
    anchor: "start" | "end"
    name: string
    value: string
    /** The rendered width of the name and value, px. */
    width: number
  }[]
  pills: {
    key: string
    focus: string
    x: number
    y: number
    width: number
    color: string
    name: string
    value: string
  }[]
  targets: { key: string; focus: string; x: number; y: number; width: number; height: number }[]
}

/** The focus key of the junction's liabilities bar: all the debts together. */
const DEBTS = "debts"

/**
 * draw places the laid-out graph across the width: the names decide how much
 * room the outer columns need, and the three ribbon spans share the rest.
 */
function draw(layout: FlowLayout, width: number, mode: FlowLabels): Drawing {
  const label = (node: FlowNode) => {
    const name = fitName(node.name)
    const value = valueText(node.value, layout.assets, mode)
    return { name, value, width: textWidth(name, value) }
  }
  const named = new Map(layout.nodes.map((node) => [node.key, label(node)]))
  const widest = (column: number) =>
    Math.max(
      0,
      ...layout.nodes
        .filter((node) => node.column === column)
        .map((node) => named.get(node.key)!.width),
    )

  const left = Math.ceil(widest(0)) + LABEL_GAP + 2
  const right = Math.ceil(widest(3)) + ACCOUNT_LABEL_GAP + 2
  const span = Math.max(
    48,
    (width - left - right - SOURCE_BAR - JUNCTION_WIDTH - CATEGORY_BAR - ACCOUNT_BAR) / 3,
  )
  const x0 = left
  const x1 = x0 + SOURCE_BAR + span
  const x2 = x1 + JUNCTION_WIDTH + span
  const x3 = x2 + CATEGORY_BAR + span
  const totalX = x1 + JUNCTION_BAR + JUNCTION_GAP

  const drawing: Drawing = {
    height: 0,
    top: 0,
    ribbons: [],
    bars: [],
    labels: [],
    pills: [],
    targets: [],
  }
  const junction = layout.junction
  const assetsHeight = layout.assets * layout.ky
  const debtsHeight = layout.liabilities * layout.ky

  for (const link of layout.links) {
    const [from, to] =
      link.source.column === 0
        ? [x0 + SOURCE_BAR, x1]
        : link.source.column === 1
          ? [x1 + JUNCTION_WIDTH, x2]
          : [x2 + CATEGORY_BAR, x3]
    // Net worth has no bar in the junction: as in the reference, its ribbon runs
    // on through the liabilities column to meet the total bar across the gap.
    const run = link.source.kind === "net_worth" ? JUNCTION_BAR : 0
    const line = link.width < MIN_RIBBON
    drawing.ribbons.push({
      key: link.key,
      focus: link.source.column === 0 ? link.source.key : link.target.key,
      path: line
        ? linePath(from, link.y0 + link.width / 2, to, link.y1 + link.width / 2, run)
        : ribbonPath(from, link.y0, to, link.y1, link.width, run),
      color: nodeColor(link.source),
      tone: line ? "line" : link.source.column === 2 ? "branch" : "band",
      lineWidth: Math.max(1.25, link.width),
    })
  }

  for (const node of layout.nodes) {
    const { name, value, width: labelWidth } = named.get(node.key)!
    const height = Math.max(1.5, node.y1 - node.y0)
    const middle = node.y0 + height / 2
    const target = (key: string, x: number, w: number) =>
      drawing.targets.push({
        key: `target:${key}`,
        focus: node.key,
        x,
        y: middle - Math.max(height, 18) / 2,
        width: w,
        height: Math.max(height, 18),
      })
    switch (node.column) {
      case 0:
        drawing.bars.push(bar(node, x0, SOURCE_BAR, height))
        drawing.labels.push(text(node, x0 - LABEL_GAP, middle, "end", name, value, labelWidth))
        target(node.key, x0 - LABEL_GAP - labelWidth, labelWidth + LABEL_GAP + SOURCE_BAR + 4)
        break
      case 2:
        drawing.bars.push(bar(node, x2, CATEGORY_BAR, height))
        drawing.labels.push(text(node, x2 - LABEL_GAP, middle, "end", name, value, labelWidth))
        target(node.key, x2 - LABEL_GAP - labelWidth, labelWidth + LABEL_GAP + CATEGORY_BAR + 4)
        break
      case 3:
        drawing.bars.push(bar(node, x3, ACCOUNT_BAR, height))
        drawing.labels.push(
          text(
            node,
            x3 + ACCOUNT_BAR + ACCOUNT_LABEL_GAP,
            middle,
            "start",
            name,
            value,
            labelWidth,
          ),
        )
        target(node.key, x3 - 4, ACCOUNT_BAR + ACCOUNT_LABEL_GAP + labelWidth + 4)
        break
    }
  }

  // The junction: the debts' bar on the left, the assets' bar on the right.
  if (debtsHeight > 0) {
    drawing.bars.push({
      key: "junction:debts",
      focus: DEBTS,
      x: x1,
      y: junction.y0,
      width: JUNCTION_BAR,
      height: Math.max(1.5, debtsHeight),
      color: DEBTS_COLOR,
    })
    drawing.targets.push({
      key: "target:debts",
      focus: DEBTS,
      x: x1,
      y: junction.y0 - 4,
      width: JUNCTION_BAR,
      height: Math.max(debtsHeight, 8),
    })
  }
  drawing.bars.push({
    key: "junction:total",
    focus: junction.key,
    x: totalX,
    y: junction.y0,
    width: JUNCTION_BAR,
    height: assetsHeight,
    color: TOTAL_COLOR,
  })
  drawing.targets.push({
    key: "target:total",
    focus: junction.key,
    x: totalX,
    y: junction.y0,
    width: JUNCTION_BAR,
    height: assetsHeight,
  })
  // Debts larger than the assets: the shortfall is the dashed part of the
  // total, where the assets run out before the debts do.
  if (debtsHeight > assetsHeight + 0.5) {
    drawing.bars.push({
      key: "junction:shortfall",
      focus: junction.key,
      x: totalX + 0.5,
      y: junction.y0 + assetsHeight + 0.5,
      width: JUNCTION_BAR - 1,
      height: debtsHeight - assetsHeight - 1,
      color: TOTAL_COLOR,
      dashed: true,
    })
    // In share mode the shortfall is a share too: liabilities at 125% leave net worth at -25%.
    const value = valueText(layout.netWorth, layout.assets, mode)
    drawing.labels.push({
      key: "label:shortfall",
      focus: junction.key,
      x: totalX + JUNCTION_BAR + LABEL_GAP,
      y: junction.y0 + (assetsHeight + debtsHeight) / 2,
      anchor: "start",
      name: "净资产",
      value,
      width: textWidth("净资产", value),
    })
  }

  // The pills: liabilities ends where its bar ends, total assets starts where its bar starts.
  const debtsValue = mode === "hidden" ? "" : valueText(layout.liabilities, layout.assets, mode)
  const debtsWidth = textWidth("负债", debtsValue, PILL_SIZE, PILL_VALUE_SIZE) + PILL_PADDING * 2
  const totalValue = mode === "amount" ? compactCNY(layout.assets) : ""
  const totalWidth = textWidth("总资产", totalValue, PILL_SIZE, PILL_VALUE_SIZE) + PILL_PADDING * 2
  const pillLeft = layout.liabilities > 0 ? x1 + JUNCTION_BAR - debtsWidth : totalX
  const pillY = pillTop(
    drawing.labels,
    pillLeft,
    totalX + totalWidth,
    junction.y0 - PILL_RAISE - PILL_HEIGHT,
  )
  if (layout.liabilities > 0) {
    drawing.pills.push({
      key: "pill:debts",
      focus: DEBTS,
      x: x1 + JUNCTION_BAR - debtsWidth,
      y: pillY,
      width: debtsWidth,
      color: "var(--muted-foreground)",
      name: "负债",
      value: debtsValue,
    })
  }
  drawing.pills.push({
    key: "pill:total",
    focus: junction.key,
    x: totalX,
    y: pillY,
    width: totalWidth,
    color: `color-mix(in oklab, ${TOTAL_COLOR} var(--flow-pill-mix), var(--foreground))`,
    name: "总资产",
    value: totalValue,
  })

  // The SVG fits the plot, the names at its edges and the pills.
  const top = Math.min(-NAME_SIZE, pillY) - PAD_Y
  const bottom = layout.height + NAME_SIZE + PAD_Y
  drawing.top = -top
  drawing.height = Math.ceil(bottom - top)
  return drawing
}

/**
 * pillTop is the top of the two pills: PILL_RAISE above the junction, or higher
 * when a name beside them would otherwise touch them — a category name that
 * reaches left over the ribbons, for example, when the card is narrow.
 */
function pillTop(labels: Drawing["labels"], left: number, right: number, top: number): number {
  let y = top
  for (let moved = true; moved;) {
    moved = false
    for (const label of labels) {
      const x0 = label.anchor === "end" ? label.x - label.width : label.x
      const x1 = x0 + label.width
      const y0 = label.y - NAME_SIZE / 2 - PILL_CLEARANCE
      const y1 = label.y + NAME_SIZE / 2 + PILL_CLEARANCE
      const across = x1 + PILL_CLEARANCE > left && x0 - PILL_CLEARANCE < right
      if (across && y0 < y + PILL_HEIGHT && y1 > y) {
        y = y0 - PILL_HEIGHT
        moved = true
      }
    }
  }
  return y
}

function bar(node: FlowNode, x: number, width: number, height: number): Drawing["bars"][number] {
  return {
    key: `bar:${node.key}`,
    focus: node.key,
    x,
    y: node.y0,
    width,
    height,
    color: nodeColor(node),
  }
}

function text(
  node: FlowNode,
  x: number,
  y: number,
  anchor: "start" | "end",
  name: string,
  value: string,
  width: number,
): Drawing["labels"][number] {
  return { key: `label:${node.key}`, focus: node.key, x, y, anchor, name, value, width }
}

/** nodeColor is a bar's colour; a ribbon takes the colour of the bar it leaves. */
function nodeColor(node: FlowNode): string {
  switch (node.kind) {
    case "net_worth":
      return NET_WORTH_COLOR
    case "debt":
      return DEBT_COLOR
    case "junction":
      return TOTAL_COLOR
    case "account":
      // An account is a step brighter than its category in dark mode, as in
      // the reference; in light mode both are the category's own colour.
      return `color-mix(in oklab, ${colorForCategory(node.category ?? "")} var(--flow-account-mix), var(--card))`
    default:
      return `color-mix(in oklab, ${colorForCategory(node.category ?? "")} var(--flow-mix), var(--card))`
  }
}

/** valueText is what follows a name: the amount, the share of the assets, or nothing. */
function valueText(value: number, assets: number, mode: FlowLabels): string {
  switch (mode) {
    case "amount":
      return compactCNY(value)
    case "share":
      return shareText(value, assets)
    default:
      return ""
  }
}

/** shareText is value as a share of the assets, with a floor so a sliver reads as one. */
function shareText(value: number, assets: number): string {
  if (assets <= 0) {
    return ""
  }
  const bp = Math.round((value * 10000) / assets)
  if (bp < 10 && value > 0) {
    return "<0.1%"
  }
  return formatBPPercent(bp, 1)
}

/**
 * highlighted is what stays lit while key is pointed at: the bar, its ribbons
 * and the bars at their other ends, all the way back to the junction.
 */
function highlighted(layout: FlowLayout, key: string): Set<string> {
  const lit = new Set<string>([key])
  const addLink = (link: FlowLink) => {
    lit.add(link.key)
    lit.add(link.source.key)
    lit.add(link.target.key)
  }
  if (key === layout.junction.key) {
    for (const node of layout.nodes) {
      lit.add(node.key)
    }
    for (const link of layout.links) {
      lit.add(link.key)
    }
    lit.add(DEBTS)
    return lit
  }
  if (key === DEBTS) {
    for (const link of layout.junction.targetLinks) {
      if (link.source.kind === "debt") {
        addLink(link)
      }
    }
    return lit
  }
  const node = layout.nodes.find((entry) => entry.key === key)
  if (!node) {
    return lit
  }
  if (node.kind === "debt") {
    lit.add(DEBTS)
  }
  for (const link of node.targetLinks) {
    addLink(link)
    for (const upstream of link.source.targetLinks) {
      if (node.kind === "account") {
        addLink(upstream)
      }
    }
  }
  for (const link of node.sourceLinks) {
    addLink(link)
  }
  return lit
}

/**
 * ribbonTone is a ribbon's opacity, lit when it is part of what is pointed at.
 * The values are measured off the reference: bands about a third opaque,
 * branches over half, and lines more still so a small account's line stays
 * visible.
 */
function ribbonTone(key: string, lit: Set<string> | null, tone: RibbonTone): string {
  if (!lit) {
    switch (tone) {
      case "line":
        return "opacity-[0.6] dark:opacity-[0.75]"
      case "branch":
        return "opacity-[0.42] dark:opacity-[0.56]"
      default:
        return "opacity-[0.3] dark:opacity-[0.34]"
    }
  }
  if (!lit.has(key)) {
    return tone === "line" ? "opacity-[0.12]" : "opacity-[0.07]"
  }
  switch (tone) {
    case "line":
      return "opacity-90"
    case "branch":
      return "opacity-[0.6] dark:opacity-[0.72]"
    default:
      return "opacity-[0.5] dark:opacity-[0.56]"
  }
}

/** describe is the hover card of key: its name, amount and share of the assets. */
function describe(layout: FlowLayout, key: string): { title: string; lines: string[] } {
  const share = (value: number) => `占总资产 ${shareText(value, layout.assets)}`
  if (key === layout.junction.key) {
    return {
      title: "总资产",
      lines: [
        formatCNY(layout.assets),
        `负债 ${formatCNY(layout.liabilities)}`,
        `净资产 ${formatCNY(layout.netWorth)}`,
      ],
    }
  }
  if (key === DEBTS) {
    const count = layout.nodes.filter((node) => node.kind === "debt").length
    return {
      title: "负债",
      lines: [formatCNY(layout.liabilities), `${count} 笔`, share(layout.liabilities)],
    }
  }
  const node = layout.nodes.find((entry) => entry.key === key)
  if (!node) {
    return { title: key, lines: [] }
  }
  switch (node.kind) {
    case "category":
      return {
        title: node.name,
        lines: [`${node.sourceLinks.length} 个账户`, formatCNY(node.value), share(node.value)],
      }
    case "account":
      return {
        title: node.name,
        lines: [categoryLabel(node.category ?? ""), formatCNY(node.value), share(node.value)],
      }
    case "debt":
      return { title: node.name, lines: ["负债", formatCNY(node.value), share(node.value)] }
    default:
      return { title: node.name, lines: [formatCNY(node.value), share(node.value)] }
  }
}

/**
 * ribbonPath is a band of constant height between two bars, curved across, then
 * run px straight on past x1: net worth's ribbon continues through the
 * liabilities column to meet the total bar.
 */
function ribbonPath(
  x0: number,
  y0: number,
  x1: number,
  y1: number,
  height: number,
  run: number,
): string {
  const mid = (x0 + x1) / 2
  return [
    `M${x0},${y0}`,
    `C${mid},${y0} ${mid},${y1} ${x1},${y1}`,
    `L${x1 + run},${y1}`,
    `L${x1 + run},${y1 + height}`,
    `L${x1},${y1 + height}`,
    `C${mid},${y1 + height} ${mid},${y0 + height} ${x0},${y0 + height}`,
    "Z",
  ].join(" ")
}

/** linePath is the centre line of a ribbon too thin to fill. */
function linePath(x0: number, y0: number, x1: number, y1: number, run: number): string {
  const mid = (x0 + x1) / 2
  return `M${x0},${y0} C${mid},${y0} ${mid},${y1} ${x1},${y1} L${x1 + run},${y1}`
}

/** fitName cuts a name that would run past MAX_NAME px. */
function fitName(name: string): string {
  if (measure(name, NAME_SIZE) <= MAX_NAME) {
    return name
  }
  let cut = name
  while (cut.length > 1 && measure(`${cut}…`, NAME_SIZE) > MAX_NAME) {
    cut = cut.slice(0, -1)
  }
  return `${cut}…`
}

/** textWidth is the width of a name and the value after it, at the given sizes. */
function textWidth(
  name: string,
  value: string,
  nameSize = NAME_SIZE,
  valueSize = VALUE_SIZE,
): number {
  return measure(name, nameSize) + (value ? VALUE_GAP + measure(value, valueSize) : 0)
}

let measuring: { context: CanvasRenderingContext2D | null; family: string } | undefined

/** measure is the rendered width of text in the page's own font, px. */
function measure(text: string, size: number): number {
  if (!measuring) {
    measuring = {
      context: document.createElement("canvas").getContext("2d"),
      family: getComputedStyle(document.body).fontFamily,
    }
  }
  const { context, family } = measuring
  if (!context) {
    return text.length * size
  }
  context.font = `${size}px ${family}`
  return context.measureText(text).width
}

/** useWidth follows an element's width as the window resizes. */
function useWidth(element: HTMLElement | null): number {
  const [width, setWidth] = useState(0)
  useEffect(() => {
    if (!element) {
      return
    }
    const observer = new ResizeObserver((entries) => {
      setWidth(Math.floor(entries[0]?.contentRect.width ?? 0))
    })
    observer.observe(element)
    return () => observer.disconnect()
  }, [element])
  return width
}

type View = { zoom: number; x: number; y: number }

const WHOLE: View = { zoom: 1, x: 0, y: 0 }

/**
 * useZoom magnifies the picture around the pointer. The wheel listener is not
 * passive, so zooming in does not also scroll the page; at the whole picture a
 * wheel turned down scrolls the page as usual. A drag pans once zoomed in, and
 * a double click returns to the whole picture.
 */
function useZoom(box: HTMLElement | null) {
  const [view, setView] = useState<View>(WHOLE)
  const current = useRef<View>(WHOLE)
  const pan = useRef<{ x: number; y: number; view: View } | null>(null)

  const apply = useCallback((next: View) => {
    current.current = next
    setView(next)
  }, [])

  useEffect(() => {
    if (!box) {
      return
    }
    const onWheel = (event: WheelEvent) => {
      const before = current.current
      const zoom = Math.min(
        MAX_ZOOM,
        Math.max(MIN_ZOOM, before.zoom * (event.deltaY > 0 ? 1 / 1.15 : 1.15)),
      )
      if (zoom === before.zoom) {
        return
      }
      event.preventDefault()
      const rect = box.getBoundingClientRect()
      const px = event.clientX - rect.left
      const py = event.clientY - rect.top
      // Keep the point under the pointer still: the picture grows around it.
      const cx = (px - before.x) / before.zoom
      const cy = (py - before.y) / before.zoom
      apply({
        zoom,
        x: clampPan(px - cx * zoom, rect.width, zoom),
        y: clampPan(py - cy * zoom, rect.height, zoom),
      })
    }
    box.addEventListener("wheel", onWheel, { passive: false })
    return () => box.removeEventListener("wheel", onWheel)
  }, [box, apply])

  const onPointerDown = useCallback((event: React.PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0 || current.current.zoom <= MIN_ZOOM) {
      return
    }
    pan.current = { x: event.clientX, y: event.clientY, view: current.current }
    event.currentTarget.setPointerCapture(event.pointerId)
  }, [])

  const onPointerMove = useCallback(
    (event: React.PointerEvent<HTMLDivElement>) => {
      const origin = pan.current
      if (!origin) {
        return
      }
      const rect = event.currentTarget.getBoundingClientRect()
      apply({
        zoom: origin.view.zoom,
        x: clampPan(origin.view.x + event.clientX - origin.x, rect.width, origin.view.zoom),
        y: clampPan(origin.view.y + event.clientY - origin.y, rect.height, origin.view.zoom),
      })
    },
    [apply],
  )

  const onPointerUp = useCallback((event: React.PointerEvent<HTMLDivElement>) => {
    pan.current = null
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
  }, [])

  const reset = useCallback(() => apply(WHOLE), [apply])

  return { view, onPointerDown, onPointerMove, onPointerUp, reset }
}

/** clampPan keeps the magnified picture covering the whole frame. */
function clampPan(value: number, size: number, zoom: number): number {
  return Math.min(0, Math.max(size * (1 - zoom), value))
}

/** useFlowResize lets the reader drag the ribbons thicker or thinner. */
function useFlowResize(flowHeight: number, setFlowHeight: (next: number) => void) {
  const start = useRef<{ y: number; flowHeight: number } | null>(null)

  const onPointerDown = useCallback(
    (event: React.PointerEvent<HTMLButtonElement>) => {
      event.preventDefault()
      start.current = { y: event.clientY, flowHeight }
      event.currentTarget.setPointerCapture(event.pointerId)
    },
    [flowHeight],
  )

  const onPointerMove = useCallback(
    (event: React.PointerEvent<HTMLButtonElement>) => {
      const origin = start.current
      if (!origin) {
        return
      }
      setFlowHeight(
        Math.min(MAX_FLOW, Math.max(MIN_FLOW, origin.flowHeight + event.clientY - origin.y)),
      )
    },
    [setFlowHeight],
  )

  const onPointerUp = useCallback((event: React.PointerEvent<HTMLButtonElement>) => {
    start.current = null
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
  }, [])

  return { onPointerDown, onPointerMove, onPointerUp }
}
