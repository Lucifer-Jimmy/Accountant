import { useState } from "react"
import { Link } from "react-router"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { Plus, Trash2 } from "lucide-react"

import {
  Service as LedgerService,
  type Account,
  type AccountInput,
} from "@bindings/accountant/internal/ledger"
import { AccountNumberInput } from "@/components/account-number-input"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { MonthPicker } from "@/components/month-picker"
import { Button } from "@/components/ui/button"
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
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { EmptyState, PageDescription, PageHeader, PageTitle } from "@/components/page-header"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { errorMessage } from "@/lib/errors"
import {
  ACCOUNT_TYPES_BY_CATEGORY,
  BUCKETS,
  CATEGORY_ORDER,
  CURRENCIES,
  accountTypeLabel,
  bucketName,
  canTakeBucket,
  currencyLabel,
  defaultBucketFor,
  categoryLabel,
  colorForCategory,
  depreciationMethodLabel,
  isFixedAssetType,
  isLiabilityType,
  openingKindLabel,
  takesNetContribution,
} from "@/lib/labels"
import { centsToInput, formatPeriod } from "@/lib/money"
import { displayAccountNo } from "@/lib/mask"

/**
 * AccountsPage lists every account and edits them in a dialog, so the list never
 * jumps and the user keeps their place.
 */
export function AccountsPage() {
  const queryClient = useQueryClient()
  const accounts = useQuery({
    queryKey: ["accounts"],
    queryFn: () => LedgerService.ListAccounts(),
  })
  const [editing, setEditing] = useState<AccountInput | null>(null)
  const [closing, setClosing] = useState<Account | null>(null)
  const [closePeriod, setClosePeriod] = useState(currentPeriod())
  const [removing, setRemoving] = useState<Account | null>(null)

  const save = useMutation({
    mutationFn: (input: AccountInput) =>
      input.id ? LedgerService.UpdateAccount(input) : LedgerService.CreateAccount(input),
    onSuccess: (_result, input) => {
      toast.success(input.id ? "账户已更新" : `已添加「${input.name}」`)
      setEditing(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const closeAccount = useMutation({
    mutationFn: ({ id, period }: { id: number; period: string }) =>
      LedgerService.CloseAccount(id, period),
    onSuccess: () => {
      toast.success("账户已停用，之后的月份不再出现")
      setClosing(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const remove = useMutation({
    mutationFn: (account: Account) => LedgerService.DeleteAccount(account.id),
    onSuccess: () => {
      toast.success("账户已删除")
      setRemoving(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const list = accounts.data ?? []
  const active = list.filter((account) => !account.endPeriod)
  const closed = list.filter((account) => account.endPeriod)

  return (
    <div>
      <PageHeader>
        <div>
          <PageTitle>账户</PageTitle>
          <PageDescription>每个账户建一条，每月只更新余额</PageDescription>
        </div>
        <Button onClick={() => setEditing(emptyAccountInput())}>
          <Plus /> 添加账户
        </Button>
      </PageHeader>

      {accounts.isLoading ? <Skeleton className="h-32 w-full" /> : null}
      {accounts.isError ? (
        <p className="text-destructive text-sm">{errorMessage(accounts.error)}</p>
      ) : null}

      <Card>
        <CardHeader>
          <CardTitle>正在使用</CardTitle>
          {/* The empty state below says it when there is none. */}
          {active.length > 0 ? <CardDescription>共 {active.length} 个账户</CardDescription> : null}
        </CardHeader>
        <CardContent>
          {accounts.isSuccess && active.length === 0 ? (
            <EmptyState
              title="先添加一个账户"
              description="从最常用的银行卡开始，可以之后再补。有了账户，月度记录页才知道要你填哪些余额。"
              action={
                <Button className="mt-2" onClick={() => setEditing(emptyAccountInput())}>
                  <Plus /> 添加账户
                </Button>
              }
            />
          ) : (
            <AccountTable
              accounts={active}
              onEdit={(account) => setEditing(inputOf(account))}
              onClose={(account) => {
                setClosePeriod(currentPeriod())
                setClosing(account)
              }}
              onRemove={setRemoving}
            />
          )}
        </CardContent>
      </Card>

      {closed.length > 0 ? (
        <Card className="mt-4">
          <CardHeader>
            <CardTitle>已停用</CardTitle>
            <CardDescription>停用的账户保留全部历史，只是不再出现在新的月份里</CardDescription>
          </CardHeader>
          <CardContent>
            <AccountTable accounts={closed} onEdit={(account) => setEditing(inputOf(account))} />
          </CardContent>
        </Card>
      ) : null}

      <AccountDialog
        draft={editing}
        saving={save.isPending}
        onClose={() => setEditing(null)}
        onSave={(input) => save.mutate(input)}
      />

      <ConfirmDialog
        open={closing !== null}
        title={`停用「${closing?.name ?? ""}」？`}
        description="停用后它不再出现在之后的月份里，已记录的月份保持不变。"
        confirmLabel="停用账户"
        busy={closeAccount.isPending}
        onCancel={() => setClosing(null)}
        onConfirm={() => {
          if (closing) {
            closeAccount.mutate({ id: closing.id, period: closePeriod })
          }
        }}
      >
        <Field>
          <FieldLabel>最后一个月</FieldLabel>
          <MonthPicker value={closePeriod} onChange={setClosePeriod} />
          <FieldDescription>
            这个月的余额要先记成 0：把钱转走后，到「月度记录」填 0。
          </FieldDescription>
        </Field>
      </ConfirmDialog>

      <ConfirmDialog
        open={removing !== null}
        title={`删除「${removing?.name ?? ""}」？`}
        description="只有还没记过余额的账户能删除（比如建错了）；记过余额的请用「停用」，历史会保留。删除后无法恢复。"
        confirmLabel="删除"
        destructive
        busy={remove.isPending}
        onCancel={() => setRemoving(null)}
        onConfirm={() => {
          if (removing) {
            remove.mutate(removing)
          }
        }}
      />
    </div>
  )
}

function AccountTable({
  accounts,
  onEdit,
  onClose,
  onRemove,
}: {
  accounts: Account[]
  onEdit: (account: Account) => void
  onClose?: (account: Account) => void
  onRemove?: (account: Account) => void
}) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>名称</TableHead>
          <TableHead>类型</TableHead>
          <TableHead>币种</TableHead>
          <TableHead>机构 / 账号</TableHead>
          <TableHead>起始月份</TableHead>
          <TableHead className="w-36 text-right">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {accounts.map((account) => (
          <TableRow key={account.id}>
            <TableCell>
              <div className="flex flex-col">
                <Link
                  to={`/accounts/${account.id}`}
                  className="hover:text-primary font-medium underline-offset-4 hover:underline"
                >
                  {account.name}
                </Link>
                {account.note ? (
                  <span className="text-muted-foreground max-w-56 truncate text-xs">
                    {account.note}
                  </span>
                ) : null}
              </div>
            </TableCell>
            <TableCell className="text-muted-foreground text-xs">
              {accountTypeLabel(account.accountType)}
            </TableCell>
            <TableCell className="text-muted-foreground text-xs">{account.currency}</TableCell>
            <TableCell className="text-muted-foreground text-xs">
              {[account.institution, displayAccountNo(account.accountNoMasked)]
                .filter(Boolean)
                .join(" · ") || "—"}
            </TableCell>
            <TableCell className="text-muted-foreground text-xs">
              {formatPeriod(account.startPeriod)}
            </TableCell>
            <TableCell className="text-right">
              <div className="flex justify-end gap-1">
                <Button variant="ghost" size="sm" onClick={() => onEdit(account)}>
                  编辑
                </Button>
                {onClose && !account.endPeriod ? (
                  <Button variant="ghost" size="sm" onClick={() => onClose(account)}>
                    停用
                  </Button>
                ) : null}
                {onRemove ? (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`删除账户 ${account.name}`}
                    title={`删除账户 ${account.name}`}
                    onClick={() => onRemove(account)}
                  >
                    <Trash2 />
                  </Button>
                ) : null}
              </div>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

/** AccountDialog is the add/edit form, shown over the list. */
function AccountDialog({
  draft,
  saving,
  onClose,
  onSave,
}: {
  draft: AccountInput | null
  saving: boolean
  onClose: () => void
  onSave: (input: AccountInput) => void
}) {
  const fixed = draft ? isFixedAssetType(draft.accountType) : false
  const liability = draft ? isLiabilityType(draft.accountType) : false

  return (
    <Dialog open={draft !== null} onOpenChange={(open) => (!open ? onClose() : undefined)}>
      <DialogContent className="max-h-[88vh] max-w-2xl overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{draft?.id ? "编辑账户" : "添加账户"}</DialogTitle>
        </DialogHeader>
        {draft ? (
          <AccountFormFields
            draft={draft}
            fixed={fixed}
            liability={liability}
            onSave={onSave}
            saving={saving}
            onClose={onClose}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function AccountFormFields({
  draft,
  fixed,
  liability,
  saving,
  onClose,
  onSave,
}: {
  draft: AccountInput
  fixed: boolean
  liability: boolean
  saving: boolean
  onClose: () => void
  onSave: (input: AccountInput) => void
}) {
  const [form, setForm] = useState<AccountInput>(draft)
  const set = <K extends keyof AccountInput>(key: K, value: AccountInput[K]) => {
    setForm((current) => ({ ...current, [key]: value }))
  }

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        onSave(form)
      }}
    >
      <FieldGroup className="gap-4">
        <div className="grid gap-3 sm:grid-cols-2">
          <Field>
            {/* The save button stays off until there is a name; the label says why. */}
            <FieldLabel htmlFor="account-name">
              账户名称
              <span className="text-muted-foreground text-xs font-normal">必填</span>
            </FieldLabel>
            <Input
              id="account-name"
              autoFocus
              value={form.name}
              placeholder="例如招商银行储蓄卡"
              onChange={(event) => set("name", event.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel>类型</FieldLabel>
            <Select value={form.accountType} onValueChange={(value) => set("accountType", value)}>
              <SelectTrigger className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent position="popper" className="w-(--radix-select-trigger-width)">
                {CATEGORY_ORDER.map((category) => (
                  <SelectGroup key={category}>
                    <SelectLabel>
                      <span
                        className="mr-1.5 inline-block size-2 rounded-[2px] align-middle"
                        style={{ backgroundColor: colorForCategory(category) }}
                      />
                      {categoryLabel(category)}
                    </SelectLabel>
                    {ACCOUNT_TYPES_BY_CATEGORY[category].map((value) => (
                      <SelectItem key={value} value={value}>
                        {accountTypeLabel(value)}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Field>
            <FieldLabel>币种</FieldLabel>
            <Select
              value={form.currency}
              onValueChange={(value) => set("currency", value)}
              disabled={Boolean(form.id)}
            >
              <SelectTrigger className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent position="popper" className="w-(--radix-select-trigger-width)">
                {CURRENCIES.map((currency) => (
                  <SelectItem key={currency} value={currency}>
                    {currencyLabel(currency)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {form.id ? <FieldDescription>有余额后不可修改</FieldDescription> : null}
          </Field>
          {canTakeBucket(form.accountType) ? (
            <Field>
              <FieldLabel>配置桶</FieldLabel>
              <Select
                value={String(form.bucketId)}
                onValueChange={(value) => set("bucketId", Number(value))}
              >
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent position="popper" className="w-(--radix-select-trigger-width)">
                  {/* Names the bucket the type default resolves to in Go
                      (allocationBucket), so the default is not a mystery. */}
                  <SelectItem value="0">
                    按类型（{bucketName(defaultBucketFor(form.accountType))}）
                  </SelectItem>
                  {BUCKETS.map((bucket) => (
                    <SelectItem key={bucket.id} value={String(bucket.id)}>
                      {bucket.name}
                    </SelectItem>
                  ))}
                  <SelectItem value="-1">不参与配置</SelectItem>
                </SelectContent>
              </Select>
              <FieldDescription>决定这个账户在资产配置里算哪一类</FieldDescription>
            </Field>
          ) : null}
          <Field>
            <FieldLabel>起始月份</FieldLabel>
            <MonthPicker
              value={form.startPeriod}
              onChange={(period) => set("startPeriod", period)}
              className="w-full"
            />
            <FieldDescription>从哪个月开始记这个账户</FieldDescription>
          </Field>
          <Field>
            <FieldLabel htmlFor="account-institution">开户机构</FieldLabel>
            <Input
              id="account-institution"
              value={form.institution}
              placeholder="选填"
              onChange={(event) => set("institution", event.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel>卡号或账号</FieldLabel>
            <AccountNumberInput
              value={form.accountNoMasked}
              onValueChange={(value) => set("accountNoMasked", value)}
            />
          </Field>
        </div>

        {form.id === 0 ? (
          // The explanation sits outside the field so it gets the whole width while
          // the select keeps half; inside, it would stretch the select too.
          <div className="grid gap-2">
            <Field className="sm:w-1/2">
              <FieldLabel>开户方式</FieldLabel>
              <Select
                value={form.openingKind || "existing"}
                onValueChange={(value) => set("openingKind", value)}
              >
                <SelectTrigger className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent position="popper" className="w-(--radix-select-trigger-width)">
                  <SelectItem value="existing">{openingKindLabel("existing")}</SelectItem>
                  <SelectItem value="funded">{openingKindLabel("funded")}</SelectItem>
                </SelectContent>
              </Select>
            </Field>
            {/* Both choices side by side, so the difference is read before
                choosing: derive.go treats a funded account's previous month
                as 0. */}
            <FieldDescription>
              原有账户：记账前就有的钱，第一个月只当起点。
              <br />
              本月新开/买入：用已经记过的钱新开或买入，按上月为 0 算，第一个月的收益也能单独算出来。
            </FieldDescription>
          </div>
        ) : null}

        {takesNetContribution(form.accountType) ? (
          <Field className="sm:w-1/2">
            <FieldLabel htmlFor="default-contribution">每月固定投入</FieldLabel>
            <Input
              id="default-contribution"
              value={form.defaultContribution}
              inputMode="decimal"
              placeholder="选填，每月自动填进净投入"
              onChange={(event) => set("defaultContribution", event.target.value)}
            />
          </Field>
        ) : null}

        {liability ? (
          <Field className="sm:w-1/2">
            <FieldLabel htmlFor="annual-rate">年利率</FieldLabel>
            <Input
              id="annual-rate"
              type="number"
              step="0.01"
              value={form.annualRateBp ? form.annualRateBp / 100 : ""}
              placeholder="选填"
              onChange={(event) =>
                set("annualRateBp", Math.round((Number(event.target.value) || 0) * 100))
              }
            />
            <FieldDescription>百分比，例如 4.35 表示 4.35%</FieldDescription>
          </Field>
        ) : null}

        {fixed ? (
          <FieldSet className="rounded-lg border p-4">
            <FieldLegend variant="label">固定资产</FieldLegend>
            <div className="grid gap-3 sm:grid-cols-2">
              <Field>
                <FieldLabel htmlFor="purchase-price">购入价格</FieldLabel>
                <Input
                  id="purchase-price"
                  value={form.purchasePrice}
                  inputMode="decimal"
                  placeholder="0.00"
                  onChange={(event) => set("purchasePrice", event.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel>购入月份</FieldLabel>
                <MonthPicker
                  value={form.purchasePeriod}
                  onChange={(period) => set("purchasePeriod", period)}
                  className="w-full"
                />
              </Field>
              <Field>
                <FieldLabel>折旧方式</FieldLabel>
                <Select
                  value={form.depreciationMethod || "default"}
                  onValueChange={(value) =>
                    set("depreciationMethod", value === "default" ? "" : value)
                  }
                >
                  <SelectTrigger className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent position="popper" className="w-(--radix-select-trigger-width)">
                    <SelectItem value="default">按类型默认</SelectItem>
                    <SelectItem value="straight_line">
                      {depreciationMethodLabel("straight_line")}
                    </SelectItem>
                    <SelectItem value="declining_balance">
                      {depreciationMethodLabel("declining_balance")}
                    </SelectItem>
                  </SelectContent>
                </Select>
              </Field>
              <Field>
                <FieldLabel htmlFor="depreciation-rate">年折旧率</FieldLabel>
                <Input
                  id="depreciation-rate"
                  type="number"
                  step="0.1"
                  value={form.depreciationRateBp ? form.depreciationRateBp / 100 : ""}
                  placeholder="默认"
                  onChange={(event) =>
                    set("depreciationRateBp", Math.round((Number(event.target.value) || 0) * 100))
                  }
                />
                <FieldDescription>百分比，留空按类型默认</FieldDescription>
              </Field>
            </div>
          </FieldSet>
        ) : null}

        <Field>
          <FieldLabel htmlFor="account-note">备注</FieldLabel>
          <Textarea
            id="account-note"
            value={form.note}
            placeholder="选填"
            onChange={(event) => set("note", event.target.value)}
          />
        </Field>
      </FieldGroup>

      <DialogFooter className="mt-6">
        <Button type="button" variant="outline" onClick={onClose}>
          取消
        </Button>
        <Button type="submit" disabled={saving || !form.name.trim()}>
          {saving ? "保存中…" : "保存"}
        </Button>
      </DialogFooter>
    </form>
  )
}

function emptyAccountInput(): AccountInput {
  return {
    id: 0,
    name: "",
    accountType: "bank_current",
    currency: "CNY",
    openingKind: "existing",
    startPeriod: currentPeriod(),
    bucketId: 0,
    institution: "",
    accountNoMasked: "",
    defaultContribution: "",
    annualRateBp: 0,
    purchasePrice: "",
    purchasePeriod: "",
    depreciationMethod: "",
    depreciationRateBp: 0,
    baseValue: "",
    basePeriod: "",
    note: "",
  }
}

function inputOf(account: Account): AccountInput {
  return {
    id: account.id,
    name: account.name,
    accountType: account.accountType,
    currency: account.currency,
    openingKind: account.openingKind,
    startPeriod: account.startPeriod,
    // A stored 0 means "not in the allocation" but the form's 0 means "use the
    // type default", so an account left out on purpose opens as -1; as 0, the
    // next save would put it back into the allocation.
    bucketId:
      (account.bucketId ?? 0) > 0 ? account.bucketId : canTakeBucket(account.accountType) ? -1 : 0,
    institution: account.institution ?? "",
    accountNoMasked: account.accountNoMasked ?? "",
    defaultContribution: account.hasDefaultContribution
      ? centsToInput(account.defaultContribution)
      : "",
    annualRateBp: account.hasAnnualRate ? account.annualRateBp : 0,
    purchasePrice: account.hasPurchasePrice ? centsToInput(account.purchasePrice) : "",
    purchasePeriod: account.purchasePeriod ?? "",
    depreciationMethod: account.hasDepreciation ? account.depreciation.method : "",
    depreciationRateBp: account.hasDepreciation ? account.depreciation.rateBp : 0,
    baseValue: account.hasDepreciation ? centsToInput(account.depreciation.baseValue) : "",
    basePeriod: account.hasDepreciation ? account.depreciation.basePeriod : "",
    note: account.note ?? "",
  }
}

function currentPeriod(): string {
  const now = new Date()
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`
}
