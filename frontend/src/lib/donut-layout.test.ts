import { describe, expect, it } from "vitest"

import { layoutDonut, midAngles } from "@/lib/donut-layout"

describe("midAngles", () => {
  it("runs clockwise from twelve o'clock with the gap after each slice", () => {
    // Two halves with a 2° gap: 356° shared, 178° each. The first runs from 90°
    // to -88°, the second from -90° to -268°.
    expect(midAngles([1, 1])).toEqual([1, -179])
  })

  it("gives a single slice the whole ring", () => {
    expect(midAngles([5])).toEqual([-90])
  })

  it("shares the ring in proportion to the values", () => {
    const [small, large] = midAngles([1, 3])
    // 356° shared: 89° and 267°.
    expect(small).toBeCloseTo(90 - 89 / 2)
    expect(large).toBeCloseTo(90 - 89 - 2 - 267 / 2)
  })
})

describe("layoutDonut", () => {
  const frame = { width: 520, height: 256 }

  it("puts each label on its slice's side, clear of the ring and inside the frame", () => {
    const slices = [
      { key: "liquid", value: 56, textWidth: 86 },
      { key: "investment", value: 120, textWidth: 92 },
      { key: "fixed_asset", value: 800, textWidth: 92 },
      { key: "receivable", value: 24, textWidth: 80 },
    ]
    const geometry = layoutDonut({ slices, ...frame })
    expect(geometry.labels).toHaveLength(4)
    for (const [index, label] of geometry.labels.entries()) {
      const right = Math.cos((label.midAngle * Math.PI) / 180) >= 0
      expect(label.side).toBe(right ? "right" : "left")
      // The text starts outside the ring; a label near twelve o'clock sits
      // above it rather than beside it.
      const distance = Math.hypot(label.textX - geometry.cx, label.textY - geometry.cy)
      expect(distance).toBeGreaterThan(geometry.outerRadius + 8)
      const width = slices[index].textWidth
      if (label.side === "right") {
        expect(label.textX + width).toBeLessThanOrEqual(frame.width)
      } else {
        expect(label.textX - width).toBeGreaterThanOrEqual(0)
      }
      expect(label.textY).toBeGreaterThan(0)
      expect(label.textY).toBeLessThan(frame.height)
    }
  })

  it("spreads the labels of thin neighbouring slices a line apart", () => {
    // Three slivers at the top right would otherwise share one height.
    const slices = [
      { key: "a", value: 1, textWidth: 80 },
      { key: "b", value: 1, textWidth: 80 },
      { key: "c", value: 1, textWidth: 80 },
      { key: "d", value: 400, textWidth: 80 },
    ]
    const geometry = layoutDonut({ slices, ...frame, lineHeight: 16 })
    for (const side of ["left", "right"] as const) {
      const heights = geometry.labels
        .filter((label) => label.side === side)
        .map((label) => label.textY)
        .sort((a, b) => a - b)
      for (let index = 1; index < heights.length; index++) {
        expect(heights[index] - heights[index - 1]).toBeGreaterThanOrEqual(16 - 1e-9)
      }
    }
  })

  it("keeps a moved label's leader outside the ring", () => {
    const slices = [
      { key: "a", value: 1, textWidth: 80 },
      { key: "b", value: 1, textWidth: 80 },
      { key: "c", value: 1, textWidth: 80 },
      { key: "d", value: 400, textWidth: 80 },
    ]
    const geometry = layoutDonut({ slices, ...frame })
    for (const label of geometry.labels) {
      const [, elbow] = label.points
      const distance = Math.hypot(elbow[0] - geometry.cx, elbow[1] - geometry.cy)
      expect(distance).toBeGreaterThanOrEqual(geometry.outerRadius)
    }
  })

  it("shrinks the ring to leave room for long labels in a narrow frame", () => {
    const slices = [
      { key: "a", value: 1, textWidth: 90 },
      { key: "b", value: 1, textWidth: 90 },
    ]
    const wide = layoutDonut({ slices, width: 520, height: 256 })
    const narrow = layoutDonut({ slices, width: 320, height: 256 })
    expect(wide.outerRadius).toBe(96)
    expect(narrow.outerRadius).toBeLessThan(wide.outerRadius)
    expect(narrow.innerRadius).toBeLessThan(narrow.outerRadius)
    for (const label of narrow.labels) {
      if (label.side === "right") {
        expect(label.textX + 90).toBeLessThanOrEqual(320)
      } else {
        expect(label.textX - 90).toBeGreaterThanOrEqual(0)
      }
    }
  })
})
