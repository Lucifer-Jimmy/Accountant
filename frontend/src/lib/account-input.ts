import type { Account, AccountInput } from "@bindings/accountant/internal/ledger"
import { currentPeriod } from "@/lib/dates"
import { canTakeBucket } from "@/lib/labels"
import { centsToInput } from "@/lib/money"

/** emptyAccountInput is the blank form the accounts page opens to add one. */
export function emptyAccountInput(): AccountInput {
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

/** inputOf turns a stored account into the form that edits it. */
export function inputOf(account: Account): AccountInput {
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
