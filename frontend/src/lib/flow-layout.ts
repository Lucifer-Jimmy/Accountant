import type { Overview } from "@bindings/accountant/internal/ledger"
import { categoryLabel, categoryOfType, isLiabilityType, type Category } from "@/lib/labels"

/**
 * The geometry of the overview's flow chart: four columns of bars joined by
 * ribbons, after the reference chart the user chose.
 *
 *   debts ─────┐                              ┌─ liquid ───────┬─ accounts
 *              ├─ liabilities │ total assets ─┼─ fixed assets ─┼─ …
 *   net worth ─┘                              ├─ investments ──┤
 *                                             └─ receivables ──┘
 *
 * Everything is drawn to one scale, so a ribbon is as thick as the money it
 * carries, and the bars of a column keep a fixed gap, so a small account is a
 * thin line with its own name. As in the reference, the junction, categories
 * and accounts are each centred on one line and the sources hang from the
 * junction's top; the fixed order within each column keeps ribbons from crossing.
 */

/**
 * The order the categories are stacked in, top to bottom, as in the category
 * legend and the reference: the large fixed-asset band sits in the middle, with
 * the liquid flows fanning out above it and investments and receivables below.
 */
export const FLOW_CATEGORIES: Category[] = ["liquid", "fixed_asset", "investment", "receivable"]

/** What a bar stands for; it decides the bar's colour and its label. */
export type FlowNodeKind = "debt" | "net_worth" | "junction" | "category" | "account"

export interface FlowNode {
  key: string
  kind: FlowNodeKind
  /** 0 the sources, 1 the liabilities | total-assets junction, 2 the categories, 3 the accounts. */
  column: number
  name: string
  /** Hundredths of a yuan, always above zero. The junction holds the asset total. */
  value: number
  category: Category | undefined
  /** Top and bottom after layout, in px from the top of the plot. */
  y0: number
  y1: number
  /** Ribbons leaving to the right and arriving from the left, top to bottom. */
  sourceLinks: FlowLink[]
  targetLinks: FlowLink[]
}

export interface FlowLink {
  key: string
  source: FlowNode
  target: FlowNode
  value: number
  /** Thickness in px, and the ribbon's top where it leaves and where it lands. */
  width: number
  y0: number
  y1: number
}

export interface FlowLayout {
  nodes: FlowNode[]
  links: FlowLink[]
  junction: FlowNode
  /** Hundredths of a yuan. Net worth is below zero when the debts are larger. */
  assets: number
  liabilities: number
  netWorth: number
  /** px per hundredth of a yuan. */
  ky: number
  /** The height the bars use, px; every bar lies between 0 and this. */
  height: number
}

export interface FlowOptions {
  /** The junction's height in px: how thick the whole flow is drawn. */
  flowHeight: number
  /** The gap between two bars of a column, px. */
  gap: number
}

/**
 * layoutFlow turns the month's rows into laid-out bars and ribbons, or null when
 * the month has no assets to draw.
 *
 * Assets with a balance of zero or below and debts that are not owed (a credit
 * card paid in advance) are left out: a ribbon cannot be thinner than nothing.
 */
export function layoutFlow(rows: Overview["rows"], options: FlowOptions): FlowLayout | null {
  const list = rows ?? []
  const assetRows = list.filter(
    (row) =>
      row.balanceCny > 0 &&
      !isLiabilityType(row.account.accountType) &&
      categoryOfType(row.account.accountType) !== undefined,
  )
  const debtRows = list.filter(
    (row) => row.balanceCny < 0 && isLiabilityType(row.account.accountType),
  )
  const assets = sum(assetRows.map((row) => row.balanceCny))
  if (assets <= 0) {
    return null
  }
  const liabilities = sum(debtRows.map((row) => -row.balanceCny))
  const netWorth = assets - liabilities

  const nodes: FlowNode[] = []
  const links: FlowLink[] = []
  const addNode = (
    key: string,
    kind: FlowNodeKind,
    column: number,
    name: string,
    value: number,
    category: Category | undefined,
  ): FlowNode => {
    const node: FlowNode = {
      key,
      kind,
      column,
      name,
      value,
      category,
      y0: 0,
      y1: 0,
      sourceLinks: [],
      targetLinks: [],
    }
    nodes.push(node)
    return node
  }
  const addLink = (source: FlowNode, target: FlowNode, value: number) => {
    const link: FlowLink = {
      key: `${source.key}>${target.key}`,
      source,
      target,
      value,
      width: 0,
      y0: 0,
      y1: 0,
    }
    source.sourceLinks.push(link)
    target.targetLinks.push(link)
    links.push(link)
  }

  const junction = addNode("junction", "junction", 1, "总资产", assets, undefined)

  // The sources: each debt, largest first, then net worth below them.
  for (const row of [...debtRows].sort(largestFirst)) {
    const debt = addNode(
      accountKey(row.account.id),
      "debt",
      0,
      row.account.name,
      -row.balanceCny,
      "liability",
    )
    addLink(debt, junction, debt.value)
  }
  if (netWorth > 0) {
    addLink(addNode("net_worth", "net_worth", 0, "净资产", netWorth, undefined), junction, netWorth)
  }

  // The categories in their fixed order, each with its accounts largest first.
  for (const category of FLOW_CATEGORIES) {
    const inCategory = assetRows
      .filter((row) => categoryOfType(row.account.accountType) === category)
      .sort(largestFirst)
    if (inCategory.length === 0) {
      continue
    }
    const value = sum(inCategory.map((row) => row.balanceCny))
    const categoryNode = addNode(category, "category", 2, categoryLabel(category), value, category)
    addLink(junction, categoryNode, value)
    for (const row of inCategory) {
      const account = addNode(
        accountKey(row.account.id),
        "account",
        3,
        row.account.name,
        row.balanceCny,
        category,
      )
      addLink(categoryNode, account, account.value)
    }
  }

  const { flowHeight, gap } = options
  // The junction is as tall as the larger side: the assets, or the debts when
  // they exceed the assets.
  const ky = flowHeight / Math.max(assets, liabilities)
  const size = (node: FlowNode) =>
    node.kind === "junction" ? Math.max(assets, liabilities) * ky : node.value * ky
  for (const link of links) {
    link.width = link.value * ky
  }

  const columns: FlowNode[][] = [[], [], [], []]
  for (const node of nodes) {
    columns[node.column].push(node)
  }
  const extent = (column: FlowNode[]) =>
    sum(column.map(size)) + Math.max(0, column.length - 1) * gap
  const height = Math.max(...columns.map(extent))

  // The junction, the categories and the accounts share one centre line.
  for (const column of columns.slice(1)) {
    stack(column, (height - extent(column)) / 2, size, gap)
  }
  // The sources hang from the junction's top, as far as the plot allows.
  stack(columns[0], Math.max(0, Math.min(junction.y0, height - extent(columns[0]))), size, gap)
  placeLinks(nodes)

  return { nodes, links, junction, assets, liabilities, netWorth, ky, height }
}

/** accountKey is the node key of an account, on either side of the junction. */
export function accountKey(id: number): string {
  return `account:${id}`
}

/** stack places a column's bars from top down, a gap apart, in their order. */
function stack(column: FlowNode[], top: number, size: (node: FlowNode) => number, gap: number) {
  let y = top
  for (const node of column) {
    node.y0 = y
    node.y1 = y + size(node)
    y = node.y1 + gap
  }
}

/** placeLinks stacks each bar's ribbons from its top, in order, at both ends. */
function placeLinks(nodes: FlowNode[]) {
  for (const node of nodes) {
    let out = node.y0
    for (const link of node.sourceLinks) {
      link.y0 = out
      out += link.width
    }
    let into = node.y0
    for (const link of node.targetLinks) {
      link.y1 = into
      into += link.width
    }
  }
}

function sum(values: number[]): number {
  return values.reduce((total, value) => total + value, 0)
}

/** largestFirst orders rows by the size of their balance, then by account. */
function largestFirst(
  a: NonNullable<Overview["rows"]>[number],
  b: NonNullable<Overview["rows"]>[number],
): number {
  return Math.abs(b.balanceCny) - Math.abs(a.balanceCny) || a.account.id - b.account.id
}
