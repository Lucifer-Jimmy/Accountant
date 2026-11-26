// Command seed writes a realistic set of test data into an empty data folder,
// so every page has something to show. It is a development aid, not part of the
// app.
//
// It goes through the app's own ledger, fx and weekly services, so balances,
// savings, gains, depreciation and rates are computed exactly as the program
// computes them.
//
//	go run ./tools/seed bin
//
// The argument is the folder that holds data\accountant.db (the folder next to
// accountant.exe). It adds rather than replaces, so a folder that already has
// a database is refused.
package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"accountant/internal/fx"
	"accountant/internal/ledger"
	"accountant/internal/store"
	"accountant/internal/weekly"
)

// seedAccount is one row of the demo portfolio. The balance grows by growth per
// month and swings by wave on top, so the charts have both a trend and noise.
type seedAccount struct {
	name         string
	accountType  string
	currency     string
	bucketID     int64
	institution  string
	contribution string
	base         float64
	growth       float64
	wave         float64
	// fixed assets only: the purchase price and month the depreciation starts
	// from, so the automatic depreciation has something to work with.
	purchasePrice  string
	purchasePeriod string
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "用法：go run ./tools/seed <文件夹>，例如 go run ./tools/seed bin")
		os.Exit(2)
	}
	base, err := filepath.Abs(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	paths := store.NewPaths(base)
	// seed adds rather than replaces, so it only fills a folder with no database.
	if _, err := os.Stat(paths.DBFile); err == nil {
		log.Fatalf("%s 已有数据，seed 只往空文件夹里写；要重新生成，请先移走 %s", base, paths.DataDir)
	}
	if err := paths.Ensure(); err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	st, err := store.Open(ctx, paths, logger)
	if err != nil {
		log.Fatalf("打开数据库：%v", err)
	}
	defer st.Close()

	ledgerSvc := ledger.NewService(st, func(fx.Period) {})
	fxSvc := fx.NewService(st, fx.NewFrankfurter(), func(fx.Period) {})
	weeklySvc := weekly.NewService(st, func() {})

	months := lastMonths(15)
	start := months[0]
	fmt.Println("从", start, "到", months[len(months)-1])

	specs := []seedAccount{
		{name: "招商银行活期", accountType: "bank_current", currency: "CNY", bucketID: 1, institution: "招商银行", base: 3800000, growth: 120000, wave: 40000},
		{name: "工商银行活期", accountType: "bank_current", currency: "CNY", bucketID: 1, institution: "工商银行", base: 2200000, growth: 90000, wave: 30000},
		{name: "支付宝余额宝", accountType: "money_market", currency: "CNY", bucketID: 1, institution: "支付宝", base: 8000000, growth: 150000, wave: 30000},
		{name: "微信零钱通", accountType: "money_market", currency: "CNY", bucketID: 1, institution: "微信", base: 1500000, growth: 60000, wave: 20000},
		{name: "招银理财稳健", accountType: "bank_wealth", currency: "CNY", bucketID: 2, institution: "招商银行", base: 12000000, growth: 260000, wave: 60000},
		{name: "沪深300ETF", accountType: "fund", currency: "CNY", bucketID: 3, institution: "华泰证券", contribution: "3000", base: 5000000, growth: 350000, wave: 220000},
		{name: "标普500 QDII", accountType: "fund", currency: "USD", bucketID: 3, institution: "华泰证券", contribution: "200", base: 1200000, growth: 90000, wave: 60000},
		{name: "腾讯控股", accountType: "stock", currency: "HKD", bucketID: 3, institution: "富途证券", base: 4500000, growth: 150000, wave: 180000},
		{name: "定期存单 3年", accountType: "time_deposit", currency: "CNY", bucketID: 2, institution: "工商银行", base: 20000000},
		{name: "个人养老金账户", accountType: "pension_account", currency: "CNY", institution: "招商银行", base: 1200000, growth: 80000, wave: 15000},
		{name: "公积金", accountType: "housing_fund", currency: "CNY", institution: "住房公积金中心", base: 8600000, growth: 140000, wave: 10000},
		{name: "借给表哥", accountType: "lent_out", currency: "CNY", base: 3000000},
		{name: "自有住房", accountType: "property", currency: "CNY", base: 260000000, purchasePrice: "3200000.00", purchasePeriod: "2019-06"},
		{name: "家里的车", accountType: "vehicle", currency: "CNY", base: 12000000, purchasePrice: "260000.00", purchasePeriod: "2022-03"},
		// Liabilities are recorded as the positive amount owed: a negative
		// balance would be a card paid in advance, money the bank owes.
		{name: "信用卡", accountType: "credit_card", currency: "CNY", institution: "招商银行", base: 260000, growth: 8000, wave: 30000},
		{name: "房贷", accountType: "mortgage", currency: "CNY", institution: "建设银行", base: 98000000, growth: -180000},
	}

	created := make([]ledger.Account, 0, len(specs))
	for _, spec := range specs {
		account, err := ledgerSvc.CreateAccount(ctx, ledger.AccountInput{
			Name:                spec.name,
			AccountType:         spec.accountType,
			Currency:            spec.currency,
			OpeningKind:         "existing",
			StartPeriod:         start,
			BucketID:            spec.bucketID,
			Institution:         spec.institution,
			DefaultContribution: spec.contribution,
			PurchasePrice:       spec.purchasePrice,
			PurchasePeriod:      spec.purchasePeriod,
		})
		if err != nil {
			log.Fatalf("创建账户 %s：%v", spec.name, err)
		}
		created = append(created, account)
	}

	// A rate for every month and currency, so no month is missing one.
	rateStart := map[string]float64{"USD": 7.18, "HKD": 0.92}
	for index, period := range months {
		for currency, base := range rateStart {
			step := 0.012
			if currency == "HKD" {
				step = 0.0006
			}
			rate := base + float64(index)*step
			if err := fxSvc.SetRate(ctx, period, currency, fmt.Sprintf("%.4f", rate)); err != nil {
				log.Fatalf("汇率 %s %s：%v", period, currency, err)
			}
		}
	}

	for index, period := range months {
		rows := make([]ledger.RowInput, 0, len(created))
		for i, account := range created {
			spec := specs[i]
			balance := spec.base + spec.growth*float64(index)
			if index > 0 {
				balance += spec.wave * waveAt(index)
			}
			rows = append(rows, ledger.RowInput{
				AccountID: account.ID,
				Balance:   decimal(balance),
				AsOf:      monthEnd(period),
			})
		}
		view, err := ledgerSvc.SaveMonth(ctx, ledger.MonthInputView{Period: period, Rows: rows})
		if err != nil {
			log.Fatalf("保存 %s：%v", period, err)
		}
		status := "未填完"
		if view.Complete {
			status = "完整"
		}
		fmt.Printf("月份 %s %s\n", period, status)
	}

	weeklySpecs := []struct {
		name, kind, opening string
	}{
		{"沪深300ETF（周记）", "growth", "50000.00"},
		{"债券基金（周记）", "steady", "80000.00"},
		{"货币基金（周记）", "liquid", "20000.00"},
	}
	ids := make([]int64, 0, len(weeklySpecs))
	for _, spec := range weeklySpecs {
		saved, err := weeklySvc.SaveLedgerAccount(ctx, weekly.AccountInput{
			Name:          spec.name,
			LedgerType:    spec.kind,
			Currency:      "CNY",
			OpeningAmount: spec.opening,
			OpeningDate:   monthEnd(months[0]),
		})
		if err != nil {
			log.Fatalf("周记账户 %s：%v", spec.name, err)
		}
		ids = append(ids, saved.ID)
	}

	weeks := lastWeeks(20)
	for w, week := range weeks {
		for a, id := range ids {
			inflow := 0.0
			if w%2 == 0 {
				inflow = float64(2000 + a*800)
			}
			gain := float64(a+1) * (120 + float64(w%5)*45)
			// A week's gain may be negative: a bad week is a smaller closing
			// balance, and the bar chart paints it red.
			if (w+a)%7 == 0 {
				gain = -gain * 1.6
			}
			if _, err := weeklySvc.SaveEntry(ctx, weekly.EntryInput{
				Week:            week,
				LedgerAccountID: id,
				Inflow:          decimal(inflow),
				Outflow:         "0",
				Gain:            decimal(gain),
			}); err != nil {
				log.Fatalf("周记 %s：%v", week, err)
			}
		}
	}

	fmt.Println("周记周数", len(weeks))
	fmt.Println("完成", paths.DBFile)
}

// lastMonths returns the n most recent periods, oldest first, ending with the
// current month.
func lastMonths(n int) []string {
	now := time.Now()
	months := make([]string, n)
	for i := 0; i < n; i++ {
		months[i] = now.AddDate(0, -(n - 1 - i), 0).Format("2006-01")
	}
	return months
}

// lastWeeks returns the n most recent ISO weeks, oldest first.
func lastWeeks(n int) []string {
	weeks := make([]string, n)
	day := time.Now().AddDate(0, 0, -7*(n-1))
	for i := 0; i < n; i++ {
		year, week := day.ISOWeek()
		weeks[i] = fmt.Sprintf("%d-W%02d", year, week)
		day = day.AddDate(0, 0, 7)
	}
	return weeks
}

// monthEnd is the last day of the period, as "YYYY-MM-DD".
func monthEnd(period string) string {
	parsed, err := time.Parse("2006-01", period)
	if err != nil {
		return ""
	}
	last := time.Date(parsed.Year(), parsed.Month()+1, 0, 0, 0, 0, 0, time.Local)
	return last.Format("2006-01-02")
}

// waveAt swings the monthly balance, deterministically but unevenly.
func waveAt(index int) float64 {
	values := []float64{1, -0.6, 0.35, 1.4, -1.1, 0.2, 0.8, -0.4}
	return values[index%len(values)]
}

// decimal formats a yuan amount as the decimal string the API expects.
func decimal(value float64) string {
	text := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", value), "0"), ".")
	if text == "" || text == "-" {
		return "0.00"
	}
	return text
}
