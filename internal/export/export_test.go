package export_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"accountant/internal/allocation"
	"accountant/internal/export"
	"accountant/internal/ledger"
	"accountant/internal/store"
	"accountant/internal/weekly"
)

var quietLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// newExport wires the export to a real store in a temporary folder, so the
// test covers the queries and the written files together.
func newExport(t *testing.T) (*export.Service, store.Paths, *ledger.Service, *weekly.Service, *store.Store) {
	t.Helper()
	paths := store.NewPaths(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), paths, quietLogger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	monthly := ledger.NewService(st, nil)
	alloc := allocation.NewService(st, monthly)
	wk := weekly.NewService(st, func() {})
	return export.NewService(st, paths, monthly, alloc, wk, nil), paths, monthly, wk, st
}

func createAccount(t *testing.T, monthly *ledger.Service, in ledger.AccountInput) ledger.Account {
	t.Helper()
	account, err := monthly.CreateAccount(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateAccount(%q): %v", in.Name, err)
	}
	return account
}

func saveMonth(t *testing.T, monthly *ledger.Service, period string, rows []ledger.RowInput) {
	t.Helper()
	if _, err := monthly.SaveMonth(context.Background(), ledger.MonthInputView{Period: period, Rows: rows}); err != nil {
		t.Fatalf("SaveMonth(%s): %v", period, err)
	}
}

// readCSV checks the UTF-8 BOM and the CRLF line endings, then parses the file.
func readCSV(t *testing.T, path string) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("%s has no UTF-8 BOM; Excel would mis-read the Chinese", filepath.Base(path))
	}
	if !bytes.Contains(data, []byte("\r\n")) {
		t.Fatalf("%s has no CRLF line endings", filepath.Base(path))
	}
	reader := csv.NewReader(strings.NewReader(string(data[3:])))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("%s: %v", filepath.Base(path), err)
	}
	return records
}

// rowWith returns the first record whose first cell equals value.
func rowWith(records [][]string, value string) []string {
	for _, record := range records[1:] {
		if len(record) > 0 && record[0] == value {
			return record
		}
	}
	return nil
}

func TestExportWritesEveryFile(t *testing.T) {
	service, paths, monthly, wk, _ := newExport(t)
	ctx := context.Background()

	cash := createAccount(t, monthly, ledger.AccountInput{
		Name: "招商银行活期", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09", BucketID: 1,
	})
	// A name with a comma and a quote proves the CSV quoting: it must come back
	// unchanged through the reader.
	alipay := createAccount(t, monthly, ledger.AccountInput{
		Name: "测试,账户\"一号\"", AccountType: "alipay", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	fund := createAccount(t, monthly, ledger.AccountInput{
		Name: "沪深300ETF", AccountType: "fund", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09", BucketID: 3,
	})
	card := createAccount(t, monthly, ledger.AccountInput{
		Name: "信用卡", AccountType: "credit_card", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	saveMonth(t, monthly, "2026-09", []ledger.RowInput{
		{AccountID: cash.ID, Balance: "1000.00"},
		{AccountID: alipay.ID, Balance: "200.00"},
		{AccountID: fund.ID, Balance: "5000.00", NetContribution: "0"},
		{AccountID: card.ID, Balance: "100.00"},
	})
	saveMonth(t, monthly, "2026-10", []ledger.RowInput{
		{AccountID: cash.ID, Balance: "1500.00"},
		{AccountID: alipay.ID, Balance: "260.00"},
		{AccountID: fund.ID, Balance: "5100.00", NetContribution: "0"},
		{AccountID: card.ID, Balance: "150.00"},
	})

	ledgerAccount, err := wk.SaveLedgerAccount(ctx, weekly.AccountInput{
		Name: "周记基金", LedgerType: "growth", Currency: "CNY",
		OpeningAmount: "1000.00", OpeningDate: "2026-09-30",
	})
	if err != nil {
		t.Fatalf("SaveLedgerAccount: %v", err)
	}
	if _, err := wk.SaveEntry(ctx, weekly.EntryInput{
		LedgerAccountID: ledgerAccount.ID,
		Week:            "2026-W40",
		Inflow:          "100.00",
		Gain:            "10.00",
	}); err != nil {
		t.Fatalf("SaveEntry: %v", err)
	}

	result, err := service.Export(ctx)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if !strings.HasPrefix(result.Dir, paths.ExportDir) {
		t.Fatalf("export folder = %s, want it under %s", result.Dir, paths.ExportDir)
	}
	if len(result.Files) != 7 {
		t.Fatalf("wrote %d files (%v), want 7", len(result.Files), result.Files)
	}
	for _, name := range result.Files {
		if _, err := os.Stat(filepath.Join(result.Dir, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	// 账户.csv: the type and category are named in Chinese, and the odd name
	// survives the quoting.
	accounts := readCSV(t, filepath.Join(result.Dir, "账户.csv"))
	var found []string
	for _, record := range accounts[1:] {
		if record[1] == "测试,账户\"一号\"" {
			found = record
		}
	}
	if found == nil {
		t.Fatalf("账户.csv has no row for the quoted name: %v", accounts)
	}
	if found[2] != "支付宝" || found[4] != "流动资金" {
		t.Errorf("quoted account = %v, want 支付宝 in 流动资金", found)
	}

	// 月度记录.csv: two months of three accounts.
	balances := readCSV(t, filepath.Join(result.Dir, "月度记录.csv"))
	if len(balances)-1 != 8 {
		t.Fatalf("月度记录.csv has %d data rows, want 8", len(balances)-1)
	}
	if header := balances[0]; header[0] != "月份" || header[1] != "账户" {
		t.Fatalf("balance header = %v", header)
	}
	october := rowWith(balances, "2026-10")
	if october == nil || october[1] != "招商银行活期" || october[3] != "1500.00" || october[5] != "1500.00" {
		t.Fatalf("October cash row = %v, want 1500.00", october)
	}

	// 每月汇总.csv: one row per month, the figures from the bridge.
	summary := readCSV(t, filepath.Join(result.Dir, "每月汇总.csv"))
	if len(summary)-1 != 2 {
		t.Fatalf("每月汇总.csv has %d rows, want 2", len(summary)-1)
	}
	if october := rowWith(summary, "2026-10"); october == nil || october[0] != "2026-10" {
		t.Fatalf("summary October row = %v", october)
	} else if october[5] != "150.00" {
		t.Fatalf("summary liabilities = %s, want the amount owed 150.00", october[5])
	}

	// 配置目标.csv: the three plans, three buckets each.
	targets := readCSV(t, filepath.Join(result.Dir, "配置目标.csv"))
	if len(targets)-1 != 9 {
		t.Fatalf("配置目标.csv has %d rows, want 9", len(targets)-1)
	}
	active := 0
	for _, record := range targets[1:] {
		if record[1] == "生效" {
			active++
			if record[0] != "积极" {
				t.Errorf("active plan = %s, want 积极", record[0])
			}
		}
	}
	if active != 3 {
		t.Errorf("%d active targets, want the three of 积极", active)
	}

	// 配置现状.csv: the newest month against the active plan.
	positions := readCSV(t, filepath.Join(result.Dir, "配置现状.csv"))
	if len(positions)-1 != 3 {
		t.Fatalf("配置现状.csv has %d rows, want 3", len(positions)-1)
	}
	if positions[1][0] != "2026-10" || positions[1][1] != "积极" {
		t.Errorf("position row = %v, want October under 积极", positions[1])
	}

	// 投资记账账户.csv and 投资记账每周.csv.
	ledgerAccounts := readCSV(t, filepath.Join(result.Dir, "投资记账账户.csv"))
	if len(ledgerAccounts)-1 != 1 || ledgerAccounts[1][1] != "周记基金" || ledgerAccounts[1][2] != "成长" {
		t.Fatalf("投资记账账户.csv = %v", ledgerAccounts)
	}
	ledgerEntries := readCSV(t, filepath.Join(result.Dir, "投资记账每周.csv"))
	if len(ledgerEntries)-1 != 1 {
		t.Fatalf("投资记账每周.csv has %d rows, want 1", len(ledgerEntries)-1)
	}
	entry := ledgerEntries[1]
	if entry[0] != "2026-W40" || entry[1] != "周记基金" || entry[4] != "100.00" || entry[6] != "10.00" {
		t.Fatalf("weekly entry = %v, want W40 with 100.00 in and 10.00 gained", entry)
	}
}

// A read that fails stops the export with an error and leaves no folder behind,
// so a broken export is never mistaken for a complete one.
func TestExportFailsWhenDataCannotBeRead(t *testing.T) {
	service, paths, _, _, st := newExport(t)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Export(context.Background()); err == nil {
		t.Fatal("Export succeeded with the database closed")
	}
	entries, err := os.ReadDir(paths.ExportDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("export folder holds %d entries after a failed export, want none", len(entries))
	}
}
