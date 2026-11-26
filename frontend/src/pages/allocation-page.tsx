import { useMemo, useState } from "react"
import { Link } from "react-router"
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { Check, Pencil, Plus, Trash2 } from "lucide-react"

import { Service as AllocationService } from "@bindings/accountant/internal/allocation"
import type { Position, Plan, Target } from "@bindings/accountant/internal/allocation"
import { Service as ReportService, type HealthItem } from "@bindings/accountant/internal/report"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { MonthPicker } from "@/components/month-picker"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
  InputGroupText,
} from "@/components/ui/input-group"
import { Progress } from "@/components/ui/progress"
import { Skeleton } from "@/components/ui/skeleton"
import {
  EmptyState,
  PageDescription,
  PageHeader,
  PageTitle,
  QueryError,
} from "@/components/page-header"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { formatBPPercent, formatCNYWhole } from "@/lib/money"
import { errorMessage } from "@/lib/errors"
import { cn } from "@/lib/utils"

const HEALTH_LABELS: Record<string, string> = {
  debt_to_asset: "资产负债率",
  investment_ratio: "投资占比",
  return: "投资收益（年化）",
}

/**
 * What lands in each bucket without the user choosing: the account form starts
 * liquid accounts in "稳定", investment ones in "抗险" and none in "成长". The plan
 * dialog shows it, so a ratio is set knowing what it applies to.
 */
const BUCKET_HINTS: Record<number, string> = {
  1: "流动资金默认归这里",
  2: "投资理财默认归这里",
  3: "要在账户的配置桶里手动选",
}

/** bandText writes the rebalance band as the page says it: 500 → 5%, 250 → 2.5%. */
function bandText(bandBp: number): string {
  return formatBPPercent(bandBp, bandBp % 100 === 0 ? 0 : 1)
}

/**
 * AllocationPage answers what mix the user wants and how much money each bucket
 * is over or short, with the health metrics that need no income at the bottom.
 * The picked month and the active plan are all the page reads.
 */
export function AllocationPage() {
  const queryClient = useQueryClient()
  const months = useQuery({
    queryKey: ["report-months"],
    queryFn: () => ReportService.MonthOptions(),
  })
  const options = months.data ?? []
  const [picked, setPicked] = useState<string | null>(null)
  const period = picked ?? options[options.length - 1] ?? ""

  const [editing, setEditing] = useState<Plan | "new" | null>(null)
  const [deleting, setDeleting] = useState<Plan | null>(null)

  const report = useQuery({
    queryKey: ["allocation", period],
    queryFn: () => AllocationService.Report(period),
    enabled: period !== "",
    placeholderData: keepPreviousData,
  })
  const plans = useQuery({
    queryKey: ["allocation-plans"],
    queryFn: () => AllocationService.Plans(),
  })
  const health = useQuery({
    queryKey: ["report-health", period],
    queryFn: () => ReportService.Health(period),
    enabled: period !== "",
  })

  const savePlan = useMutation({
    mutationFn: (input: { id: number; name: string; ratios: Target[] }) =>
      AllocationService.SavePlan(input),
    onSuccess: () => {
      toast.success("方案已保存")
      setEditing(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const activate = useMutation({
    mutationFn: (plan: Plan) => AllocationService.SetActive(plan.id),
    onSuccess: (_, plan) => {
      toast.success(`已切换到「${plan.name}」，偏离按新方案重算`)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const remove = useMutation({
    mutationFn: (id: number) => AllocationService.DeletePlan(id),
    onSuccess: () => {
      toast.success("方案已删除")
      setDeleting(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const data = report.data
  const positions = useMemo(() => data?.positions ?? [], [data])
  const buckets = useMemo(() => data?.buckets ?? [], [data])
  const planOptions = plans.data ?? []
  const healthItems = useMemo(() => health.data?.items ?? [], [health.data])

  return (
    <div>
      <PageHeader>
        <div>
          <PageTitle>资产配置</PageTitle>
          <PageDescription>定一套目标比例，看现在离目标差多少钱</PageDescription>
        </div>
        <MonthPicker value={period} onChange={setPicked} className="w-40" />
      </PageHeader>

      {months.isError || report.isError || plans.isError ? (
        <QueryError
          message={errorMessage(months.error ?? report.error ?? plans.error)}
          onRetry={() => {
            void months.refetch()
            void report.refetch()
            void plans.refetch()
          }}
          retrying={months.isFetching || report.isFetching || plans.isFetching}
        />
      ) : !months.isSuccess ? null : options.length === 0 ? (
        <EmptyState
          title="还没有月度记录"
          description="在「月度记录」填完一个月后，这里会算出现在的比例和该怎么调。"
          action={
            <Button className="mt-2" variant="outline" asChild>
              <Link to="/monthly">去月度记录</Link>
            </Button>
          }
        />
      ) : (
        <div className="grid gap-4">
          <Card>
            <CardHeader>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <CardTitle>方案</CardTitle>
                </div>
                <Button variant="outline" size="sm" onClick={() => setEditing("new")}>
                  <Plus /> 新建方案
                </Button>
              </div>
            </CardHeader>
            <CardContent className="grid gap-2">
              {planOptions.map((plan) => (
                <div
                  key={plan.id}
                  className={cn(
                    "flex flex-wrap items-center justify-between gap-3 rounded-md border px-3 py-2",
                    plan.isActive && "border-foreground/30 bg-muted/40",
                  )}
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <span
                      className={cn(
                        "size-2 shrink-0 rounded-full",
                        plan.isActive ? "bg-success" : "bg-border",
                      )}
                    />
                    <span className="truncate text-sm font-medium">{plan.name}</span>
                    <span className="text-muted-foreground text-xs">
                      {bucketRatios(plan, buckets)}
                    </span>
                    {plan.isActive ? <Badge variant="secondary">生效中</Badge> : null}
                  </div>
                  <div className="flex items-center gap-1">
                    {!plan.isActive ? (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => activate.mutate(plan)}
                        disabled={activate.isPending}
                      >
                        <Check /> 设为生效
                      </Button>
                    ) : null}
                    <Button variant="ghost" size="sm" onClick={() => setEditing(plan)}>
                      <Pencil /> 编辑
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={plan.isActive}
                      onClick={() => setDeleting(plan)}
                    >
                      <Trash2 /> 删除
                    </Button>
                  </div>
                </div>
              ))}
            </CardContent>
          </Card>

          {data ? (
            <>
              <Card>
                <CardHeader>
                  <CardTitle>现在和目标</CardTitle>
                  {/* Plain words for the two figures the card rests on: what the
                      ratios are taken of, and the money that has to move, read
                      off the buckets that exceed their target. */}
                  <CardDescription className="grid gap-0.5">
                    <span className="hover-hint" title="有配置桶的账户合计，已减去信用卡等短期负债">
                      参与配置 {formatCNYWhole(data.baseCny)}
                    </span>
                    <span>
                      {data.driftBp === 0
                        ? `按「${data.plan.name}」方案，现在正好在目标上。`
                        : `按「${data.plan.name}」方案，要挪 ${formatCNYWhole(data.moveCny)} 才能回到目标。${
                            data.suggestSell
                              ? `已超过 ${bandText(data.bandBp)} 调仓线。`
                              : `在 ${bandText(data.bandBp)} 的调仓线以内，不用卖，靠每月新存的钱慢慢补。`
                          }`}
                    </span>
                  </CardDescription>
                </CardHeader>
                <CardContent className="grid gap-5">
                  {positions.map((position) => (
                    <BucketPosition
                      key={position.bucketId}
                      position={position}
                      base={data.baseCny}
                      bandBp={data.bandBp}
                    />
                  ))}
                  {data.note ? <p className="text-muted-foreground text-xs">{data.note}</p> : null}
                </CardContent>
              </Card>
            </>
          ) : report.isError ? null : (
            <Skeleton className="h-96 w-full" />
          )}

          <Card>
            <CardHeader>
              <CardTitle>参考指标</CardTitle>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-28">指标</TableHead>
                    <TableHead className="text-right">当前</TableHead>
                    <TableHead className="text-right">参考</TableHead>
                    <TableHead>说明</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {healthItems.map((item) => (
                    <TableRow key={item.key}>
                      <TableCell className="text-sm font-medium">
                        {HEALTH_LABELS[item.key] ?? item.key}
                      </TableCell>
                      <TableCell className="num">{healthValue(item)}</TableCell>
                      <TableCell className="num text-muted-foreground text-sm">
                        {healthTarget(item)}
                      </TableCell>
                      <TableCell className="text-muted-foreground text-xs">
                        {item.hasValue && item.note === "" ? "正常" : item.note || "—"}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </div>
      )}

      <PlanDialog
        draft={editing}
        buckets={report.data?.buckets ?? []}
        saving={savePlan.isPending}
        onClose={() => setEditing(null)}
        onSave={(id, name, ratios) => savePlan.mutate({ id, name, ratios })}
      />

      <ConfirmDialog
        open={deleting !== null}
        title={`删除方案「${deleting?.name ?? ""}」？`}
        description="只删除这套目标比例，不影响任何余额记录。"
        confirmLabel="删除"
        destructive
        busy={remove.isPending}
        onCancel={() => setDeleting(null)}
        onConfirm={() => {
          if (deleting) {
            remove.mutate(deleting.id)
          }
        }}
      />
    </div>
  )
}

/** PlanDialog edits a plan's name and its three ratios. */
function PlanDialog({
  draft,
  buckets,
  saving,
  onClose,
  onSave,
}: {
  draft: Plan | "new" | null
  buckets: { id: number; name: string }[]
  saving: boolean
  onClose: () => void
  onSave: (id: number, name: string, ratios: Target[]) => void
}) {
  return (
    <Dialog open={draft !== null} onOpenChange={(open) => (!open ? onClose() : undefined)}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{draft === "new" ? "新建方案" : "编辑方案"}</DialogTitle>
        </DialogHeader>
        {draft === "new" || draft ? (
          <PlanFields
            key={draft === "new" ? "new" : draft.id}
            draft={draft}
            buckets={buckets}
            saving={saving}
            onClose={onClose}
            onSave={onSave}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function PlanFields({
  draft,
  buckets,
  saving,
  onClose,
  onSave,
}: {
  draft: Plan | "new"
  buckets: { id: number; name: string }[]
  saving: boolean
  onClose: () => void
  onSave: (id: number, name: string, ratios: Target[]) => void
}) {
  const existing = draft === "new" ? null : draft
  const [name, setName] = useState(existing?.name ?? "")
  // The total turns red only once a ratio has been typed and left, so a new plan
  // does not open on a red 0% total.
  const [touched, setTouched] = useState(false)
  const [ratios, setRatios] = useState<Record<number, string>>(() => {
    const initial: Record<number, string> = {}
    for (const bucket of buckets) {
      const target = (existing?.targets ?? []).find((entry) => entry.bucketId === bucket.id)
      initial[bucket.id] = target ? String(target.ratioBp / 100) : "0"
    }
    return initial
  })
  const total = buckets.reduce((sum, bucket) => sum + (Number(ratios[bucket.id]) || 0), 0)

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        const list: Target[] = buckets.map((bucket) => ({
          bucketId: bucket.id,
          ratioBp: Math.round((Number(ratios[bucket.id]) || 0) * 100),
        }))
        onSave(existing?.id ?? 0, name, list)
      }}
    >
      <FieldGroup className="gap-4">
        <Field>
          <FieldLabel htmlFor="plan-name">方案名称</FieldLabel>
          <Input
            id="plan-name"
            value={name}
            onChange={(event) => setName(event.target.value)}
            maxLength={20}
          />
        </Field>
        {buckets.map((bucket) => (
          <Field key={bucket.id} orientation="horizontal">
            <FieldContent>
              <FieldLabel htmlFor={`ratio-${bucket.id}`}>{bucket.name}</FieldLabel>
              {BUCKET_HINTS[bucket.id] ? (
                <FieldDescription className="text-xs">{BUCKET_HINTS[bucket.id]}</FieldDescription>
              ) : null}
            </FieldContent>
            <InputGroup className="w-28">
              <InputGroupInput
                id={`ratio-${bucket.id}`}
                type="number"
                min="0"
                max="100"
                step="5"
                value={ratios[bucket.id] ?? "0"}
                onChange={(event) => setRatios({ ...ratios, [bucket.id]: event.target.value })}
                onBlur={() => setTouched(true)}
                className="text-right"
              />
              <InputGroupAddon align="inline-end">
                <InputGroupText>%</InputGroupText>
              </InputGroupAddon>
            </InputGroup>
          </Field>
        ))}
        <FieldDescription
          className={cn(
            "text-xs",
            touched && total !== 100 ? "text-destructive" : "text-muted-foreground",
          )}
        >
          {touched && total !== 100 ? `合计 ${total}%，要凑满 100%` : `合计 ${total}% / 100%`}
        </FieldDescription>
      </FieldGroup>
      <DialogFooter className="mt-6">
        <Button type="button" variant="outline" onClick={onClose}>
          取消
        </Button>
        <Button type="submit" disabled={saving || total !== 100}>
          {saving ? "保存中…" : "保存"}
        </Button>
      </DialogFooter>
    </form>
  )
}

/** bucketRatios writes a plan as labelled shares: "稳定 40% / 抗险 40% / 成长 20%". */
function bucketRatios(plan: Plan, buckets: { id: number; name: string }[]): string {
  return (plan.targets ?? [])
    .map((target) => {
      const name = buckets.find((bucket) => bucket.id === target.bucketId)?.name ?? "?"
      return `${name} ${formatBPPercent(target.ratioBp, 0)}`
    })
    .join(" / ")
}

/** sharePercent is a part of the base as a percentage; a non-positive base is 0. */
function sharePercent(part: number, base: number): number {
  if (base <= 0) {
    return 0
  }
  return Math.min(100, (part / base) * 100)
}

function shareText(part: number, base: number): string {
  if (base <= 0) {
    return "—"
  }
  return `${((part / base) * 100).toFixed(1)}%`
}

function healthValue(item: HealthItem): string {
  if (!item.hasValue) {
    return "—"
  }
  return formatBPPercent(item.valueBp, 2)
}

/**
 * healthTarget writes the reference value with the side that is good: debt is
 * best at or below it, the other two at or above it.
 */
function healthTarget(item: HealthItem): string {
  if (item.targetBp <= 0) {
    return "—"
  }
  const side = item.key === "debt_to_asset" ? "≤" : "≥"
  return `${side} ${formatBPPercent(item.targetBp, 0)}`
}

/**
 * BucketPosition is one bucket's bar: it fills to what the bucket holds now, a
 * tick marks the target, and the big figure beside the name is the money
 * between the two. The small line under the bar names the amounts it draws.
 */
function BucketPosition({
  position,
  base,
  bandBp,
}: {
  position: Position
  base: number
  bandBp: number
}) {
  const gap = position.gapCny
  const beyond = Math.abs(position.driftBp) > bandBp
  return (
    <div className="grid gap-1.5">
      <div className="flex items-baseline justify-between gap-3">
        <span className="text-sm font-medium">{position.name}</span>
        <span
          className={cn(
            "num tabular-nums",
            gap === 0 ? "text-muted-foreground text-xs" : "text-base font-semibold",
          )}
        >
          {gap === 0
            ? "正好在目标"
            : `${gap > 0 ? "多出" : "还差"} ${formatCNYWhole(Math.abs(gap))}`}
        </span>
      </div>
      <div className="relative">
        <Progress value={sharePercent(position.currentCny, base)} />
        {/* The tick stands on the track; the ring of card colour around it
            keeps it visible where the fill runs past the target. */}
        <div
          className="bg-foreground pointer-events-none absolute inset-y-0 -ml-0.5 w-1 rounded-full"
          style={{ left: `${position.targetRatioBp / 100}%`, boxShadow: "0 0 0 2px var(--card)" }}
          title={`目标 ${formatBPPercent(position.targetRatioBp, 0)}`}
        />
      </div>
      <div className="text-muted-foreground flex justify-between gap-3 text-xs tabular-nums">
        <span className={cn(beyond && "text-warning font-medium")}>
          现在 {formatCNYWhole(position.currentCny)} · {shareText(position.currentCny, base)}
        </span>
        <span>
          目标 {formatCNYWhole(position.targetCny)} · {formatBPPercent(position.targetRatioBp, 0)}
        </span>
      </div>
    </div>
  )
}
