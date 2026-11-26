package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"accountant/internal/fx"
	"accountant/internal/money"
	"accountant/internal/store"
	"accountant/internal/store/sqlcdb"
)

// Service is the frontend's entry point for accounts and monthly records.
// Wails binds its exported methods; errors are in Chinese because the UI shows
// them as they are.
type Service struct {
	st     *store.Store
	now    func() string // "YYYY-MM", replaced in tests
	notify func(period fx.Period)
}

// NewService wires the service to the store. notify is called after data
// changes so open views reload; app.go passes one that emits ledger:changed.
func NewService(st *store.Store, notify func(period fx.Period)) *Service {
	if notify == nil {
		notify = func(fx.Period) {}
	}
	return &Service{st: st, now: currentPeriod, notify: notify}
}

func currentPeriod() string {
	return timeNow().Format("2006-01")
}

// backUpBeforeChange writes the day's automatic backup before the day's first
// change to accounts or monthly records. A failed backup is logged by the
// store and does not stop the change.
func (s *Service) backUpBeforeChange(ctx context.Context) {
	_ = s.st.BackupOnceADay(ctx)
}

// The allocation buckets the schema seeds.
const (
	bucketStable    int64 = 1
	bucketDefensive int64 = 2
	bucketGrowth    int64 = 3
)

// allocationBucket resolves the account's bucket.
//
// chosen comes from the form: a positive id is that bucket, 0 means "use the
// type default", and a negative value leaves the account out of the
// allocation. Keep 0 and "excluded" apart, or an excluded liquid account is
// silently counted in Stable.
//
// The bucket is the user's choice; the defaults only fill the form, with
// liquid types in Stable and investment types in Defensive.
func allocationBucket(chosen int64, accountType AccountType) sql.NullInt64 {
	if chosen > 0 {
		return nullInt(chosen)
	}
	if chosen < 0 {
		return sql.NullInt64{}
	}
	switch accountType.Category() {
	case CategoryLiquid:
		return nullInt(bucketStable)
	case CategoryInvestment:
		return nullInt(bucketDefensive)
	default:
		return sql.NullInt64{}
	}
}

// AccountInput is the form the accounts page submits. Amounts arrive as
// strings and are parsed here, so the frontend never does arithmetic.
type AccountInput struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	AccountType         string `json:"accountType"`
	Currency            string `json:"currency"`
	OpeningKind         string `json:"openingKind"`
	StartPeriod         string `json:"startPeriod"`
	BucketID            int64  `json:"bucketId"` // >0 bucket id, 0 = type default, <0 = excluded
	Institution         string `json:"institution"`
	AccountNoMasked     string `json:"accountNoMasked"`
	DefaultContribution string `json:"defaultContribution"`
	AnnualRateBp        int64  `json:"annualRateBp"`
	PurchasePrice       string `json:"purchasePrice"`
	PurchasePeriod      string `json:"purchasePeriod"`
	DepreciationMethod  string `json:"depreciationMethod"`
	DepreciationRateBp  int64  `json:"depreciationRateBp"`
	BaseValue           string `json:"baseValue"`
	BasePeriod          string `json:"basePeriod"`
	Note                string `json:"note"`
}

// ListAccounts returns every account, active or closed, in page order.
func (s *Service) ListAccounts(ctx context.Context) ([]Account, error) {
	rows, err := s.st.Queries().ListAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("无法读取账户：%w", err)
	}
	accounts := make([]Account, len(rows))
	for i, row := range rows {
		accounts[i] = accountFromRow(row)
	}
	return accounts, nil
}

// GetAccount returns one account.
func (s *Service) GetAccount(ctx context.Context, id int64) (Account, error) {
	row, err := s.st.Queries().GetAccount(ctx, id)
	if err != nil {
		return Account{}, fmt.Errorf("无法读取账户：%w", err)
	}
	return accountFromRow(row), nil
}

// CreateAccount validates the form and inserts the account.
func (s *Service) CreateAccount(ctx context.Context, in AccountInput) (Account, error) {
	params, err := s.validateAccount(ctx, in, 0)
	if err != nil {
		return Account{}, err
	}
	s.backUpBeforeChange(ctx)
	row, err := s.st.Queries().CreateAccount(ctx, params)
	if err != nil {
		return Account{}, fmt.Errorf("无法保存账户：%w", err)
	}
	s.notify(row.StartPeriod)
	return accountFromRow(row), nil
}

// UpdateAccount validates the form and saves the changes.
//
// The currency cannot change once the account has balances, and the type only
// within assets or within liabilities. A change to a fixed asset's rule
// re-bases it at its newest stored value, so earlier months never change.
func (s *Service) UpdateAccount(ctx context.Context, in AccountInput) (Account, error) {
	existing, err := s.st.Queries().GetAccount(ctx, in.ID)
	if err != nil {
		return Account{}, fmt.Errorf("无法读取账户：%w", err)
	}
	params, err := s.validateAccount(ctx, in, existing.ID)
	if err != nil {
		return Account{}, err
	}
	if params.Currency != existing.Currency {
		count, err := s.st.Queries().CountBalancesForAccount(ctx, existing.ID)
		if err != nil {
			return Account{}, fmt.Errorf("无法读取账户：%w", err)
		}
		if count > 0 {
			return Account{}, fmt.Errorf("%s 已有月末余额，不能修改币种", existing.Name)
		}
	}
	// A type can change within assets or within liabilities, never between the
	// two and never to or from a fixed-asset type: the first would flip the sign
	// of the account's whole history, the second would leave depreciation rows
	// on an account that no longer depreciates.
	oldType, newType := AccountType(existing.AccountType), AccountType(params.AccountType)
	if oldType != newType {
		if oldType.IsLiability() != newType.IsLiability() {
			return Account{}, errors.New("类型只能在资产之间或负债之间修改，不能在资产与负债之间切换")
		}
		if oldType.IsFixedAsset() != newType.IsFixedAsset() {
			return Account{}, errors.New("类型不能在固定资产与其他类型之间切换")
		}
	}
	update := sqlcdb.UpdateAccountParams{
		Name:                params.Name,
		AccountType:         params.AccountType,
		BucketID:            params.BucketID,
		Institution:         params.Institution,
		AccountNoMasked:     params.AccountNoMasked,
		DefaultContribution: params.DefaultContribution,
		AnnualRateBp:        params.AnnualRateBp,
		PurchasePrice:       params.PurchasePrice,
		PurchasePeriod:      params.PurchasePeriod,
		DepreciationMethod:  params.DepreciationMethod,
		DepreciationRateBp:  params.DepreciationRateBp,
		BaseValue:           params.BaseValue,
		BasePeriod:          params.BasePeriod,
		Note:                params.Note,
		ID:                  existing.ID,
	}
	if newType.IsFixedAsset() {
		if !sameDepreciationParams(existing, params) && existing.BaseValue.Valid {
			// The rule changed: keep every earlier month as recorded and
			// continue from the newest stored value.
			base, basePeriod, err := s.latestBase(ctx, existing)
			if err != nil {
				return Account{}, err
			}
			update.BaseValue, update.BasePeriod = base, basePeriod
		}
	} else {
		update.BaseValue, update.BasePeriod = sql.NullInt64{}, sql.NullString{}
	}
	s.backUpBeforeChange(ctx)
	if err := s.st.Queries().UpdateAccount(ctx, update); err != nil {
		return Account{}, fmt.Errorf("无法保存账户：%w", err)
	}
	s.notify(existing.StartPeriod)
	return Account{}, nil
}

// sameDepreciationParams reports whether a fixed asset's value rule is
// unchanged, so editing a name or a note does not re-base the asset.
func sameDepreciationParams(existing sqlcdb.Account, params sqlcdb.CreateAccountParams) bool {
	return existing.PurchasePrice.Int64 == params.PurchasePrice.Int64 &&
		existing.PurchasePeriod.String == params.PurchasePeriod.String &&
		existing.DepreciationMethod.String == params.DepreciationMethod.String &&
		existing.DepreciationRateBp.Int64 == params.DepreciationRateBp.Int64
}

// latestBase returns the newest value recorded for a fixed asset and the month
// it belongs to: the asset continues from there after a parameter change.
func (s *Service) latestBase(ctx context.Context, existing sqlcdb.Account) (sql.NullInt64, sql.NullString, error) {
	rows, err := s.st.Queries().ListBalancesForAccountFromPeriod(ctx,
		sqlcdb.ListBalancesForAccountFromPeriodParams{AccountID: existing.ID, Period: existing.StartPeriod})
	if err != nil {
		return sql.NullInt64{}, sql.NullString{}, fmt.Errorf("无法读取账户：%w", err)
	}
	if len(rows) == 0 {
		return existing.BaseValue, existing.BasePeriod, nil
	}
	newest := rows[len(rows)-1]
	return nullInt(newest.Balance), nullString(newest.Period), nil
}

// CloseAccount closes an account in a month where its balance is 0. A fixed
// asset is closed by recording a disposal instead.
func (s *Service) CloseAccount(ctx context.Context, id int64, period fx.Period) error {
	account, err := s.st.Queries().GetAccount(ctx, id)
	if err != nil {
		return fmt.Errorf("无法读取账户：%w", err)
	}
	if _, err := fx.RequestDate(period, timeNow()); err != nil {
		return err
	}
	accountType := AccountType(account.AccountType)
	if accountType.IsFixedAsset() {
		return errors.New("固定资产请在月度页面中登记处置，不要直接停用")
	}
	balance, err := s.balanceIn(ctx, period, id)
	if err == nil && balance.Balance != 0 {
		return fmt.Errorf("%s 在这个月仍有余额，请先转出或记录为 0 再停用", account.Name)
	}
	s.backUpBeforeChange(ctx)
	if err := s.st.Queries().CloseAccount(ctx, sqlcdb.CloseAccountParams{EndPeriod: nullString(period), ID: id}); err != nil {
		return fmt.Errorf("无法停用账户：%w", err)
	}
	s.notify(period)
	return nil
}

// DeleteAccount deletes an account that has no balances. One with balances can
// only be closed.
func (s *Service) DeleteAccount(ctx context.Context, id int64) error {
	account, err := s.st.Queries().GetAccount(ctx, id)
	if err != nil {
		return fmt.Errorf("无法读取账户：%w", err)
	}
	count, err := s.st.Queries().CountBalancesForAccount(ctx, id)
	if err != nil {
		return fmt.Errorf("无法读取账户：%w", err)
	}
	if count > 0 {
		return fmt.Errorf("%s 已有 %d 个月的余额，不能删除，请改为停用账户", account.Name, count)
	}
	s.backUpBeforeChange(ctx)
	if err := s.st.Queries().DeleteAccount(ctx, id); err != nil {
		return fmt.Errorf("无法删除账户：%w", err)
	}
	s.notify(account.StartPeriod)
	return nil
}

// validateAccount turns the form into query parameters and checks every rule
// the database only enforces as a safety net.
func (s *Service) validateAccount(ctx context.Context, in AccountInput, existingID int64) (sqlcdb.CreateAccountParams, error) {
	params := sqlcdb.CreateAccountParams{}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return params, errors.New("请输入账户名称")
	}
	if utf8Len(name) > maxNameRunes {
		return params, errors.New("账户名称不能超过 40 个字")
	}
	accountType := AccountType(in.AccountType)
	if !accountType.Valid() {
		return params, errors.New("请选择账户类型")
	}
	currency, err := normalizeCurrency(in.Currency)
	if err != nil {
		return params, err
	}
	opening := OpeningKind(in.OpeningKind)
	if !opening.Valid() {
		opening = OpeningKindExisting
	}
	startPeriod := in.StartPeriod
	if startPeriod == "" {
		startPeriod = s.now()
	}
	if _, err := fx.RequestDate(startPeriod, timeNow()); err != nil {
		return params, fmt.Errorf("起始月份不正确：%w", err)
	}
	if in.AccountNoMasked != "" && !maskedAccountNo.MatchString(in.AccountNoMasked) {
		return params, errors.New("账号只保存后 4 位，例如 6225****1234")
	}

	params = sqlcdb.CreateAccountParams{
		Name:            name,
		AccountType:     string(accountType),
		Currency:        currency,
		OpeningKind:     string(opening),
		StartPeriod:     startPeriod,
		BucketID:        allocationBucket(in.BucketID, accountType),
		Institution:     nullString(in.Institution),
		AccountNoMasked: nullString(in.AccountNoMasked),
		Note:            nullString(in.Note),
	}
	if in.DefaultContribution != "" && !accountType.IsFixedAsset() {
		value, err := money.Parse(in.DefaultContribution)
		if err != nil {
			return params, fmt.Errorf("默认月投入：%w", err)
		}
		params.DefaultContribution = nullInt(value)
	}
	if accountType.IsLiability() {
		if in.AnnualRateBp < 0 || in.AnnualRateBp > 10000 {
			return params, errors.New("年利率应在 0–100% 之间")
		}
		if in.AnnualRateBp > 0 {
			params.AnnualRateBp = nullInt(in.AnnualRateBp)
		}
	}
	if accountType.IsFixedAsset() {
		if err := fillFixedAsset(&params, in, accountType); err != nil {
			return params, err
		}
	}
	return params, nil
}

// fillFixedAsset checks a fixed asset's depreciation parameters and adds them
// to params.
func fillFixedAsset(params *sqlcdb.CreateAccountParams, in AccountInput, accountType AccountType) error {
	price := in.PurchasePrice
	if price == "" && in.BaseValue != "" {
		price = in.BaseValue
	}
	if price == "" {
		return errors.New("请输入购入价格")
	}
	centsValue, err := money.Parse(price)
	if err != nil {
		return fmt.Errorf("购入价格：%w", err)
	}
	if centsValue < 0 {
		return errors.New("购入价格不能为负数")
	}
	purchasePeriod := in.PurchasePeriod
	if purchasePeriod == "" {
		purchasePeriod = in.StartPeriod
	}
	if _, err := fx.RequestDate(purchasePeriod, timeNow()); err != nil {
		purchasePeriod = in.StartPeriod
	}
	method := DepreciationMethod(in.DepreciationMethod)
	rateBp := in.DepreciationRateBp
	if !method.Valid() {
		method, rateBp = DefaultMethod(accountType)
	}
	if rateBp < 0 || rateBp > 10000 {
		return errors.New("年折旧率应在 0–100% 之间")
	}
	params.PurchasePrice = nullInt(centsValue)
	params.PurchasePeriod = nullString(purchasePeriod)
	params.DepreciationMethod = nullString(string(method))
	params.DepreciationRateBp = nullInt(rateBp)
	params.BaseValue = nullInt(centsValue)
	params.BasePeriod = nullString(purchasePeriod)
	return nil
}
