package ledger

import "accountant/internal/fx"

// Account is one asset or liability.
//
// Optional values carry a Has flag instead of a pointer, because the Wails
// bindings only carry int64, string, bool and slices.
type Account struct {
	ID                     int64        `json:"id"`
	Name                   string       `json:"name"`
	AccountType            AccountType  `json:"accountType"`
	Currency               string       `json:"currency"`
	OpeningKind            OpeningKind  `json:"openingKind"`
	StartPeriod            fx.Period    `json:"startPeriod"`
	EndPeriod              fx.Period    `json:"endPeriod"` // empty while the account is active
	BucketID               int64        `json:"bucketId"`  // allocation bucket; 0 = not in the allocation
	Institution            string       `json:"institution"`
	AccountNoMasked        string       `json:"accountNoMasked"` // e.g. 6225****1234; the full number is never kept
	HasDefaultContribution bool         `json:"hasDefaultContribution"`
	DefaultContribution    int64        `json:"defaultContribution"` // investment and provident-fund accounts: regular monthly net contribution
	HasAnnualRate          bool         `json:"hasAnnualRate"`
	AnnualRateBp           int64        `json:"annualRateBp"` // liability accounts
	HasPurchasePrice       bool         `json:"hasPurchasePrice"`
	PurchasePrice          int64        `json:"purchasePrice"`
	PurchasePeriod         fx.Period    `json:"purchasePeriod"`
	HasDepreciation        bool         `json:"hasDepreciation"`
	Depreciation           Depreciation `json:"depreciation"`
	Note                   string       `json:"note"`
}

// IsOpenIn reports whether the account is open in a period.
func (a Account) IsOpenIn(period fx.Period) bool {
	cmpStart, err := fx.ComparePeriods(a.StartPeriod, period)
	if err != nil || cmpStart > 0 {
		return false
	}
	if a.EndPeriod == "" {
		return true
	}
	cmpEnd, err := fx.ComparePeriods(a.EndPeriod, period)
	return err == nil && cmpEnd >= 0
}

// DepreciationOf returns the fixed asset's depreciation rule, if it has one.
func (a Account) DepreciationOf() (Depreciation, bool) {
	if !a.HasDepreciation || !a.AccountType.IsDepreciable() {
		return Depreciation{}, false
	}
	rule := a.Depreciation
	rule.PurchasePeriod = a.PurchasePeriod
	return rule, true
}
