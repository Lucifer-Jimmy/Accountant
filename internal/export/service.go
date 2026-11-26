// Package export writes the app's key data as CSV files into an export folder
// next to the program, so it can be opened in Excel or kept outside the app.
// Every figure comes from the same services the pages read, so an export never
// disagrees with what the screen shows.
package export

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"accountant/internal/allocation"
	"accountant/internal/ledger"
	"accountant/internal/store"
	"accountant/internal/weekly"
)

// bom makes Excel read the file as UTF-8 without asking.
var bom = []byte{0xEF, 0xBB, 0xBF}

// Service writes the CSV export. Wails binds its exported methods.
type Service struct {
	st      *store.Store
	ledger  *ledger.Service
	alloc   *allocation.Service
	weekly  *weekly.Service
	paths   store.Paths
	openDir func(string) error
	now     func() time.Time
}

// Result says where an export went and what it wrote, so the page can tell the
// user without guessing.
type Result struct {
	Dir   string   `json:"dir"`
	Files []string `json:"files"` // file names, in the order they were written
}

// NewService wires the export to the services whose data it writes. openDir
// opens a folder in Explorer; it may be nil in tests.
func NewService(st *store.Store, paths store.Paths, monthly *ledger.Service, alloc *allocation.Service, wk *weekly.Service, openDir func(string) error) *Service {
	if openDir == nil {
		openDir = func(string) error { return nil }
	}
	return &Service{st: st, ledger: monthly, alloc: alloc, weekly: wk, paths: paths, openDir: openDir, now: time.Now}
}

// Export writes every file into a new timestamped folder under export\ and
// returns that folder. It never overwrites an earlier export. When any data
// cannot be read or written, it removes the folder and returns the error, so a
// partial export is never left looking complete.
func (s *Service) Export(ctx context.Context) (Result, error) {
	if err := os.MkdirAll(s.paths.ExportDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("无法创建导出文件夹：%w", err)
	}
	dir := filepath.Join(s.paths.ExportDir, "accountant-export-"+s.now().Format("20060102-150405"))
	// Mkdir rather than MkdirAll: an existing folder of this name is an export
	// from the same second, and it must not be overwritten or removed.
	if err := os.Mkdir(dir, 0o755); err != nil {
		return Result{}, fmt.Errorf("无法创建导出文件夹：%w", err)
	}
	result, err := s.writeAll(ctx, dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return Result{}, err
	}
	return result, nil
}

// writeAll reads each file's rows and writes the file into dir, in a fixed
// order. It stops at the first error.
func (s *Service) writeAll(ctx context.Context, dir string) (Result, error) {
	files := []struct {
		name string
		head []string
		rows func(context.Context) ([][]string, error)
	}{
		{"账户.csv", accountHead, s.accountRows},
		{"月度记录.csv", balanceHead, s.balanceRows},
		{"每月汇总.csv", summaryHead, s.summaryRows},
		{"配置目标.csv", targetHead, s.targetRows},
		{"配置现状.csv", positionHead, s.positionRows},
		{"投资记账账户.csv", ledgerAccountHead, s.ledgerAccountRows},
		{"投资记账每周.csv", ledgerEntryHead, s.ledgerEntryRows},
	}
	result := Result{Dir: dir, Files: []string{}}
	for _, file := range files {
		rows, err := file.rows(ctx)
		if err != nil {
			return Result{}, fmt.Errorf("导出 %s 失败：%w", file.name, err)
		}
		if err := writeCSV(filepath.Join(dir, file.name), file.head, rows); err != nil {
			return Result{}, fmt.Errorf("无法写入 %s：%w", file.name, err)
		}
		result.Files = append(result.Files, file.name)
	}
	return result, nil
}

// OpenFolder opens the export folder in Explorer.
func (s *Service) OpenFolder() error {
	return s.openDir(s.paths.ExportDir)
}

// Folder is the folder exports go into, shown on the settings page.
func (s *Service) Folder() string {
	return s.paths.ExportDir
}

// writeCSV writes one file: a UTF-8 byte order mark, the header, then the rows,
// with CRLF line endings so Excel on Windows reads it line by line.
func writeCSV(path string, head []string, rows [][]string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write(bom); err != nil {
		return err
	}
	writer := csv.NewWriter(file)
	writer.UseCRLF = true
	if err := writer.Write(head); err != nil {
		return err
	}
	if err := writer.WriteAll(rows); err != nil {
		return err
	}
	return file.Close()
}

var (
	accountHead       = []string{"编号", "名称", "类型", "类型代码", "大类", "币种", "配置桶", "开户机构", "脱敏卡号", "起始月份", "结束月份", "月净投入", "年利率%", "购入价", "购入月份", "备注"}
	balanceHead       = []string{"月份", "账户", "类型代码", "余额", "币种", "折合人民币", "净投入", "本月收益", "汇率", "余额日期", "来源", "备注"}
	summaryHead       = []string{"月份", "是否完整", "净资产", "总资产", "总资产（不含固定资产）", "总负债", "本月净资产变化", "存下的钱", "投资收益", "折旧", "重估", "汇率变动", "新增账户"}
	targetHead        = []string{"方案", "是否生效", "调仓线%", "配置桶", "目标比例%"}
	positionHead      = []string{"月份", "方案", "配置桶", "当前金额", "当前比例%", "目标比例%", "目标金额", "偏离%", "差额"}
	ledgerAccountHead = []string{"编号", "名称", "投资类型", "币种", "期初金额", "起始日期", "备注"}
	ledgerEntryHead   = []string{"周", "账户", "投资类型", "币种", "转入", "转出", "收益", "备注"}
)

// accountRows lists every account, active or closed.
func (s *Service) accountRows(ctx context.Context) ([][]string, error) {
	accounts, err := s.ledger.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}
	buckets, err := s.bucketNames(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([][]string, 0, len(accounts))
	for _, account := range accounts {
		rows = append(rows, []string{
			fmt.Sprint(account.ID),
			account.Name,
			accountTypeLabel(account.AccountType),
			string(account.AccountType),
			categoryLabel(account.AccountType.Category()),
			account.Currency,
			buckets[account.BucketID],
			account.Institution,
			account.AccountNoMasked,
			string(account.StartPeriod),
			string(account.EndPeriod),
			optionalAmount(account.HasDefaultContribution, account.DefaultContribution),
			optionalPercent(account.HasAnnualRate, account.AnnualRateBp),
			optionalAmount(account.HasPurchasePrice, account.PurchasePrice),
			optionalPeriod(account.HasPurchasePrice, account.PurchasePeriod),
			account.Note,
		})
	}
	return rows, nil
}

// balanceRows lists every saved balance, one row per account and month.
func (s *Service) balanceRows(ctx context.Context) ([][]string, error) {
	series, err := s.ledger.Series(ctx)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, month := range series {
		for _, row := range month.Rows {
			if !row.HasBalance {
				continue
			}
			rows = append(rows, []string{
				string(month.Period),
				row.Account.Name,
				string(row.Account.AccountType),
				amount(row.Balance),
				row.Account.Currency,
				amount(row.BalanceCNY),
				optionalAmount(row.HasNetContribution, row.NetContribution),
				optionalAmount(row.HasEarnings, row.Earnings),
				row.Rate,
				row.AsOf,
				balanceSourceLabel(row.BalanceSource),
				row.Note,
			})
		}
	}
	return rows, nil
}

// summaryRows lists the month's totals and the bridge, one row per month.
func (s *Service) summaryRows(ctx context.Context) ([][]string, error) {
	series, err := s.ledger.Series(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([][]string, 0, len(series))
	for _, month := range series {
		figures := month.Figures
		// Liabilities enter the totals with a negative sign internally; the
		// export writes the amount owed, which is what the header says.
		liabilities := figures.TotalLiabilitiesCNY
		if liabilities < 0 {
			liabilities = -liabilities
		}
		rows = append(rows, []string{
			string(month.Period),
			completeLabel(month.Complete),
			amount(figures.NetWorthCNY),
			amount(figures.AssetTotalCNY),
			amount(figures.AssetTotalExFixedCNY),
			amount(liabilities),
			amount(figures.NetWorthChangeCNY),
			amount(figures.SavingsCNY),
			amount(figures.GainCNY),
			amount(figures.DepreciationCNY),
			amount(figures.RevaluationCNY),
			amount(figures.FxEffectCNY),
			amount(figures.NewlyTrackedCNY),
		})
	}
	return rows, nil
}

// targetRows lists every plan's target ratios.
func (s *Service) targetRows(ctx context.Context) ([][]string, error) {
	plans, err := s.alloc.Plans(ctx)
	if err != nil {
		return nil, err
	}
	names, err := s.bucketNames(ctx)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, plan := range plans {
		for _, target := range plan.Targets {
			rows = append(rows, []string{
				plan.Name,
				activeLabel(plan.IsActive),
				percent(plan.RebalanceBandBp),
				names[target.BucketID],
				percent(target.RatioBp),
			})
		}
	}
	return rows, nil
}

// positionRows reads the newest month against the active plan: what each
// bucket holds, what it should hold and the money between the two. With no
// month recorded yet the file has only its header.
func (s *Service) positionRows(ctx context.Context) ([][]string, error) {
	series, err := s.ledger.Series(ctx)
	if err != nil {
		return nil, err
	}
	if len(series) == 0 {
		return nil, nil
	}
	current, err := s.alloc.Report(ctx, series[len(series)-1].Period)
	if err != nil {
		return nil, err
	}
	rows := make([][]string, 0, len(current.Positions))
	for _, position := range current.Positions {
		rows = append(rows, []string{
			string(current.Period),
			current.Plan.Name,
			position.Name,
			amount(position.CurrentCNY),
			percent(currentRatio(position)),
			percent(position.TargetRatioBp),
			amount(position.TargetCNY),
			percent(position.DriftBp),
			amount(position.GapCNY),
		})
	}
	return rows, nil
}

// ledgerAccountRows lists the weekly ledger's own accounts.
func (s *Service) ledgerAccountRows(ctx context.Context) ([][]string, error) {
	accounts, err := s.weekly.LedgerAccounts(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([][]string, 0, len(accounts))
	for _, account := range accounts {
		note := account.Note
		if account.Archived {
			note = strings.TrimSpace(note + "（已归档）")
		}
		rows = append(rows, []string{
			fmt.Sprint(account.ID),
			account.Name,
			ledgerTypeLabel(account.LedgerType),
			account.Currency,
			amount(account.OpeningAmount),
			account.OpeningDate,
			note,
		})
	}
	return rows, nil
}

// ledgerEntryRows lists every weekly entry, in account order and by week.
func (s *Service) ledgerEntryRows(ctx context.Context) ([][]string, error) {
	accounts, err := s.weekly.LedgerAccounts(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]weekly.Account, len(accounts))
	for _, account := range accounts {
		byID[account.ID] = account
	}
	entries, err := s.weekly.AllEntries(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([][]string, 0, len(entries))
	for _, entry := range entries {
		account := byID[entry.LedgerAccountID]
		rows = append(rows, []string{
			string(entry.Week),
			account.Name,
			ledgerTypeLabel(account.LedgerType),
			account.Currency,
			amount(entry.Inflow),
			amount(entry.Outflow),
			amount(entry.Gain),
			entry.Note,
		})
	}
	return rows, nil
}

// bucketNames returns bucket id → name.
func (s *Service) bucketNames(ctx context.Context) (map[int64]string, error) {
	buckets, err := s.alloc.Buckets(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[int64]string, len(buckets))
	for _, bucket := range buckets {
		names[bucket.ID] = bucket.Name
	}
	return names, nil
}

// currentRatio is the share of the base a bucket holds. Position carries the
// drift against the target, so the current share is the two added together.
func currentRatio(position allocation.Position) int64 {
	return position.DriftBp + position.TargetRatioBp
}

// amount writes an amount in the account's currency as yuan with two decimals.
func amount(cents int64) string {
	return decimal.New(cents, -2).StringFixed(2)
}

// percent writes basis points as a percentage with two decimals.
func percent(bp int64) string {
	return decimal.New(bp, -2).StringFixed(2)
}

// optionalAmount writes an amount, or "" when the field was not filled in.
func optionalAmount(has bool, cents int64) string {
	if !has {
		return ""
	}
	return amount(cents)
}

// optionalPercent writes a rate, or "" when it was not filled in.
func optionalPercent(has bool, bp int64) string {
	if !has {
		return ""
	}
	return percent(bp)
}

// optionalPeriod writes a period, or "" when it was not filled in.
func optionalPeriod(has bool, period string) string {
	if !has {
		return ""
	}
	return period
}

// completeLabel says whether a month finished entering.
func completeLabel(complete bool) string {
	if complete {
		return "完整"
	}
	return "未完成"
}

// activeLabel says whether a plan is the active one.
func activeLabel(active bool) string {
	if active {
		return "生效"
	}
	return ""
}

// balanceSourceLabel names where a balance came from.
func balanceSourceLabel(source ledger.BalanceSource) string {
	switch source {
	case ledger.BalanceSourceManual:
		return "手填"
	case ledger.BalanceSourceDepreciation:
		return "自动折旧"
	case ledger.BalanceSourceRevaluation:
		return "重估"
	case ledger.BalanceSourceDisposal:
		return "处置"
	default:
		return string(source)
	}
}
