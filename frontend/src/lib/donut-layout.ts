/**
 * The geometry of the overview's asset and currency donuts. Each slice's name and
 * share sit outside the ring at the end of a leader line; labels on one side are
 * spread at least a line apart, as ECharts does, and pushed clear of the ring.
 *
 * The slice angles repeat Recharts' Pie (clockwise from twelve o'clock, with the
 * same padding), so the labels meet the slices Recharts draws.
 */

/** The gap between two slices, in degrees; the Pie must use the same. */
export const DONUT_PADDING_ANGLE = 2
/** The first slice starts at twelve o'clock and the slices run clockwise. */
export const DONUT_START_ANGLE = 90
export const DONUT_END_ANGLE = -270

/** px: the spoke out of the ring, the level stroke, the gap before the text. */
const SPOKE = 10
const RUN = 10
const TEXT_GAP = 4
/** px kept clear along the frame. */
const EDGE = 4
/** The ring's thickness as a share of its outer radius. */
const INNER_RATIO = 0.64
const MAX_RADIUS = 96
const MIN_RADIUS = 40

export interface DonutLabelInput {
  key: string
  /** Above zero. */
  value: number
  /** px the label's text takes. */
  textWidth: number
}

export interface DonutLabel {
  key: string
  /** The slice's middle, in Recharts' degrees: 0 at three o'clock, counter-clockwise. */
  midAngle: number
  side: "left" | "right"
  /** The leader line: off the ring, the elbow, the end beside the text. */
  points: [number, number][]
  /** Where the text starts (right side) or ends (left side). */
  textX: number
  /** The text's vertical middle. */
  textY: number
}

export interface DonutGeometry {
  cx: number
  cy: number
  innerRadius: number
  outerRadius: number
  labels: DonutLabel[]
}

/**
 * layoutDonut places the ring in a width × height frame and a label beside
 * every slice. lineHeight is the least vertical distance between two labels.
 */
export function layoutDonut({
  slices,
  width,
  height,
  lineHeight = 16,
}: {
  slices: DonutLabelInput[]
  width: number
  height: number
  lineHeight?: number
}): DonutGeometry {
  const cx = width / 2
  const cy = height / 2
  const widest = Math.max(0, ...slices.map((slice) => slice.textWidth))
  const byWidth = width / 2 - EDGE - SPOKE - RUN - TEXT_GAP - widest
  const byHeight = height / 2 - EDGE - lineHeight
  const outerRadius = Math.round(Math.max(MIN_RADIUS, Math.min(MAX_RADIUS, byWidth, byHeight)))
  const innerRadius = Math.round(outerRadius * INNER_RATIO)

  const angles = midAngles(slices.map((slice) => slice.value))
  const placed = slices.map((slice, index) => {
    const angle = angles[index]
    const elbow = pointAt(cx, cy, outerRadius + SPOKE, angle)
    return {
      key: slice.key,
      midAngle: angle,
      side: (Math.cos(toRadians(angle)) >= 0 ? "right" : "left") as DonutLabel["side"],
      from: pointAt(cx, cy, outerRadius + 1, angle),
      reach: Math.abs(elbow[0] - cx),
      y: elbow[1],
    }
  })

  const top = EDGE + lineHeight / 2
  const bottom = height - EDGE - lineHeight / 2
  for (const side of ["left", "right"] as const) {
    spread(
      placed.filter((label) => label.side === side),
      top,
      bottom,
      lineHeight,
    )
  }

  const clearance = outerRadius + SPOKE
  const labels = placed.map((label): DonutLabel => {
    const direction = label.side === "right" ? 1 : -1
    // A label moved up or down must still clear the ring at its new height.
    const dy = label.y - cy
    const clear = Math.abs(dy) < clearance ? Math.sqrt(clearance ** 2 - dy ** 2) : 0
    const reach = Math.max(label.reach, clear)
    const elbowX = cx + direction * reach
    const endX = elbowX + direction * RUN
    return {
      key: label.key,
      midAngle: label.midAngle,
      side: label.side,
      points: [label.from, [elbowX, label.y], [endX, label.y]],
      textX: endX + direction * TEXT_GAP,
      textY: label.y,
    }
  })

  return { cx, cy, innerRadius, outerRadius, labels }
}

/**
 * midAngles repeats Recharts' Pie sector angles for DONUT_START_ANGLE,
 * DONUT_END_ANGLE and DONUT_PADDING_ANGLE (recharts/es6/polar/Pie.js): every
 * slice is followed by the padding, and the rest of the circle is shared in
 * proportion to the values.
 */
export function midAngles(values: number[]): number[] {
  const total = values.reduce((sum, value) => sum + value, 0)
  if (total <= 0) {
    return values.map(() => DONUT_START_ANGLE)
  }
  const sweep = DONUT_END_ANGLE - DONUT_START_ANGLE
  const direction = Math.sign(sweep)
  const padding = values.length <= 1 ? 0 : DONUT_PADDING_ANGLE
  const shared = Math.abs(sweep) - values.length * padding
  const angles: number[] = []
  let start = DONUT_START_ANGLE
  values.forEach((value, index) => {
    if (index > 0) {
      start += direction * padding
    }
    const end = start + direction * (value / total) * shared
    angles.push((start + end) / 2)
    start = end
  })
  return angles
}

/**
 * spread moves one side's labels apart: sorted top to bottom, each is pushed
 * down to a line below the one above it, and if the last one then runs out of
 * the frame, the run is pushed back up from the bottom.
 */
function spread(labels: { y: number }[], top: number, bottom: number, lineHeight: number) {
  labels.sort((a, b) => a.y - b.y)
  labels.forEach((label, index) => {
    const floor = index === 0 ? top : labels[index - 1].y + lineHeight
    label.y = Math.max(label.y, floor)
  })
  for (let index = labels.length - 1; index >= 0; index--) {
    const ceiling = index === labels.length - 1 ? bottom : labels[index + 1].y - lineHeight
    labels[index].y = Math.min(labels[index].y, ceiling)
  }
}

function toRadians(degrees: number): number {
  return (degrees * Math.PI) / 180
}

/** pointAt is Recharts' polarToCartesian: y grows downward, angles counter-clockwise. */
function pointAt(cx: number, cy: number, radius: number, degrees: number): [number, number] {
  const radians = toRadians(degrees)
  return [cx + radius * Math.cos(radians), cy - radius * Math.sin(radians)]
}
