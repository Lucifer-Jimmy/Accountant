import { useState } from "react"

import type { AccountInput } from "@bindings/accountant/internal/ledger"
import { AccountNumberInput } from "@/components/account-number-input"
import { MonthPicker } from "@/components/month-picker"
import { Button } from "@/components/ui/button"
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
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Textarea } from "@/components/ui/textarea"
import {
  ACCOUNT_TYPES_BY_CATEGORY,
  BUCKETS,
  CATEGORY_ORDER,
  CURRENCIES,
  accountTypeLabel,
  bucketName,
  canTakeBucket,
  categoryLabel,
  colorForCategory,
  currencyLabel,
  defaultBucketFor,
  depreciationMethodLabel,
  isFixedAssetType,
  isLiabilityType,
  openingKindLabel,
  takesNetContribution,
} from "@/lib/labels"

/**
 * AccountDialog is the add/edit form, shared by the account list and one
 * account's own page, so both places edit an account the same way.
 */
export function AccountDialog({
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
            <FieldLabel htmlFor="account-type">类型</FieldLabel>
            <Select value={form.accountType} onValueChange={(value) => set("accountType", value)}>
              <SelectTrigger id="account-type" className="w-full">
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
            <FieldLabel htmlFor="account-currency">币种</FieldLabel>
            <Select
              value={form.currency}
              onValueChange={(value) => set("currency", value)}
              disabled={Boolean(form.id)}
            >
              <SelectTrigger id="account-currency" className="w-full">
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
              <FieldLabel htmlFor="account-bucket">配置桶</FieldLabel>
              <Select
                value={String(form.bucketId)}
                onValueChange={(value) => set("bucketId", Number(value))}
              >
                <SelectTrigger id="account-bucket" className="w-full">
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
            <FieldLabel htmlFor="account-start">起始月份</FieldLabel>
            <MonthPicker
              id="account-start"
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
            <FieldLabel htmlFor="account-number">卡号或账号</FieldLabel>
            <AccountNumberInput
              id="account-number"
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
              <FieldLabel htmlFor="account-opening">开户方式</FieldLabel>
              <Select
                value={form.openingKind || "existing"}
                onValueChange={(value) => set("openingKind", value)}
              >
                <SelectTrigger id="account-opening" className="w-full">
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
