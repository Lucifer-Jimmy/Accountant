import { describe, expect, it } from "vitest"

import type { Overview } from "@bindings/accountant/internal/ledger"
import { FLOW_CATEGORIES, layoutFlow, type FlowLayout, type FlowNode } from "@/lib/flow-layout"

type RowTuple = [id: number, name: string, accountType: string, balanceCny: number]

function rows(tuples: RowTuple[]): Overview["rows"] {
  return tuples.map(([id, name, accountType, balanceCny]) => ({
    account: { id, name, accountType, currency: "CNY" },
    balanceCny,
  })) as unknown as Overview["rows"]
}

const OPTIONS = { flowHeight: 260, gap: 20 }

/** The test data in bin\data for 2026-11, in hundredths of a yuan at the month's rates. */
const MONTH = rows([
  [1, "招商银行活期", "bank_current", 551_200_000],
  [2, "工商银行活期", "bank_current", 348_400_000],
  [3, "支付宝余额宝", "money_market", 1_012_400_000],
  [4, "微信零钱通", "money_market", 235_600_000],
  [5, "招银理财稳健", "bank_wealth", 1_568_800_000],
  [6, "沪深300ETF", "fund", 1_007_600_000],
  [7, "标普500 QDII", "fund", 1_842_878_400],
  [8, "腾讯控股", "stock", 626_112_960],
  [9, "定期存单 3年", "time_deposit", 2_000_000_000],
  [10, "个人养老金账户", "pension_account", 233_200_000],
  [11, "公积金", "housing_fund", 1_056_800_000],
  [12, "借给表哥", "lent_out", 300_000_000],
  [13, "自有住房", "property", 26_000_000_000],
  [14, "家里的车", "vehicle", 1_200_000_000],
  [15, "信用卡", "credit_card", -34_800_000],
  [16, "房贷", "mortgage", -9_548_000_000],
])

function column(layout: FlowLayout, index: number): FlowNode[] {
  return layout.nodes.filter((node) => node.column === index)
}

function laidOut(input: Overview["rows"]): FlowLayout {
  const layout = layoutFlow(input, OPTIONS)
  if (!layout) {
    throw new Error("expected a layout")
  }
  return layout
}

describe("layoutFlow", () => {
  it("has nothing to draw without assets", () => {
    expect(layoutFlow(rows([]), OPTIONS)).toBeNull()
    expect(layoutFlow(rows([[1, "信用卡", "credit_card", -50_000]]), OPTIONS)).toBeNull()
  })

  it("splits the assets into the debts and net worth on the left", () => {
    const layout = laidOut(MONTH)
    expect(layout.assets).toBe(37_982_991_360)
    expect(layout.liabilities).toBe(9_582_800_000)
    expect(layout.netWorth).toBe(28_400_191_360)
    expect(column(layout, 0).map((node) => node.name)).toEqual(["房贷", "信用卡", "净资产"])
  })

  it("stacks the categories as the reference does, each account inside its category", () => {
    const layout = laidOut(MONTH)
    // Liquid, fixed assets, investments, receivables: the category legend's
    // order, not the account form's.
    expect(column(layout, 2).map((node) => node.key)).toEqual([
      "liquid",
      "fixed_asset",
      "investment",
      "receivable",
    ])
    const accounts = column(layout, 3)
    const rank = accounts.map((node) => FLOW_CATEGORIES.indexOf(node.category!))
    expect(rank).toEqual([...rank].sort((a, b) => a - b))
    expect(accounts.slice(0, 6).map((node) => node.name)).toEqual([
      "支付宝余额宝",
      "招商银行活期",
      "工商银行活期",
      "微信零钱通",
      "自有住房",
      "家里的车",
    ])
  })

  it("draws every bar and ribbon to one scale", () => {
    const layout = laidOut(MONTH)
    expect(layout.junction.y1 - layout.junction.y0).toBeCloseTo(OPTIONS.flowHeight)
    for (const node of layout.nodes) {
      if (node.kind !== "junction") {
        expect(node.y1 - node.y0).toBeCloseTo(node.value * layout.ky)
      }
    }
    for (const link of layout.links) {
      expect(link.width).toBeCloseTo(link.value * layout.ky)
    }
  })

  it("keeps the bars of a column a gap apart, in order and inside the plot", () => {
    const layout = laidOut(MONTH)
    for (let index = 0; index < 4; index++) {
      const nodes = column(layout, index)
      nodes.forEach((node, i) => {
        expect(node.y0).toBeGreaterThanOrEqual(-1e-6)
        expect(node.y1).toBeLessThanOrEqual(layout.height + 1e-6)
        if (i > 0) {
          expect(node.y0 - nodes[i - 1].y1).toBeGreaterThanOrEqual(OPTIONS.gap - 1e-6)
        }
      })
    }
    // The column with the most bars sets the height: 14 accounts, 13 gaps.
    expect(layout.height).toBeCloseTo(OPTIONS.flowHeight + 13 * OPTIONS.gap)
  })

  it("stacks each bar's ribbons edge to edge at both ends", () => {
    const layout = laidOut(MONTH)
    for (const node of layout.nodes) {
      let out = node.y0
      for (const link of node.sourceLinks) {
        expect(link.y0).toBeCloseTo(out)
        out += link.width
      }
      let into = node.y0
      for (const link of node.targetLinks) {
        expect(link.y1).toBeCloseTo(into)
        into += link.width
      }
    }
    // Net worth and the debts fill the junction exactly, as the assets do.
    const junction = layout.junction
    const incoming = junction.targetLinks.reduce((total, link) => total + link.width, 0)
    const outgoing = junction.sourceLinks.reduce((total, link) => total + link.width, 0)
    expect(incoming).toBeCloseTo(junction.y1 - junction.y0)
    expect(outgoing).toBeCloseTo(junction.y1 - junction.y0)
  })

  it("centres the junction, the categories and the accounts on one line", () => {
    const layout = laidOut(MONTH)
    for (const index of [1, 2, 3]) {
      const nodes = column(layout, index)
      expect((nodes[0].y0 + nodes[nodes.length - 1].y1) / 2).toBeCloseTo(layout.height / 2)
    }
  })

  it("hangs the sources from the junction's top", () => {
    const layout = laidOut(MONTH)
    const first = column(layout, 0)[0]
    expect(first.y0).toBeCloseTo(layout.junction.y0)
    // The first debt runs level into the top of the liabilities bar.
    expect(first.sourceLinks[0].y1).toBeCloseTo(first.y0)
  })

  it("draws debts larger than the assets without a net worth bar", () => {
    const layout = laidOut(
      rows([
        [1, "支付宝", "alipay", 2_000_000],
        [2, "汽车", "vehicle", 8_000_000],
        [3, "车贷", "car_loan", -12_000_000],
        [4, "信用卡", "credit_card", -500_000],
      ]),
    )
    expect(layout.netWorth).toBe(-2_500_000)
    expect(column(layout, 0).map((node) => node.kind)).toEqual(["debt", "debt"])
    // The debts set the scale; the assets are the shorter part of the junction.
    expect(layout.junction.y1 - layout.junction.y0).toBeCloseTo(OPTIONS.flowHeight)
    expect(layout.assets * layout.ky).toBeLessThan(OPTIONS.flowHeight)
  })

  it("leaves out empty assets and debts that are not owed", () => {
    const layout = laidOut(
      rows([
        [1, "活期", "bank_current", 1_000_000],
        [2, "空账户", "fund", 0],
        [3, "信用卡", "credit_card", 20_000],
      ]),
    )
    expect(layout.nodes.map((node) => node.name)).toEqual(["总资产", "净资产", "流动资金", "活期"])
    expect(layout.liabilities).toBe(0)
  })
})
