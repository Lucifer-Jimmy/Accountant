package ledger_test

import (
	"context"
	"os"
	"testing"

	"accountant/internal/ledger"
	"accountant/internal/store"
)

// The first change of the day to accounts or monthly records is preceded by an
// automatic backup, so the state before that day's edits can be restored.
// Later changes on the same day add none.
func TestFirstChangeOfTheDayIsBackedUp(t *testing.T) {
	service, st := newService(t, nil)
	if n := autoBackupCount(t, st); n != 0 {
		t.Fatalf("a new database already has %d automatic backups", n)
	}

	card := createAccount(t, service, ledger.AccountInput{
		Name: "借记卡", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	if n := autoBackupCount(t, st); n != 1 {
		t.Errorf("after the day's first change: %d automatic backups, want 1", n)
	}

	saveMonth(t, service, ledger.MonthInputView{
		Period: "2026-09",
		Rows:   []ledger.RowInput{{AccountID: card.ID, Balance: "100.00"}},
	})
	if n := autoBackupCount(t, st); n != 1 {
		t.Errorf("after a second change on the same day: %d automatic backups, want 1", n)
	}
}

// A backup that cannot be written must not cost the user their change.
func TestChangeIsSavedWhenTheDailyBackupFails(t *testing.T) {
	service, st := newService(t, nil)
	// A file where backup\ belongs makes every backup fail.
	dir := st.Paths().BackupDir
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("not a folder"), 0o644); err != nil {
		t.Fatal(err)
	}

	account, err := service.CreateAccount(context.Background(), ledger.AccountInput{
		Name: "借记卡", AccountType: "bank_current", Currency: "CNY",
		OpeningKind: "existing", StartPeriod: "2026-09",
	})
	if err != nil {
		t.Fatalf("CreateAccount while backups fail: %v", err)
	}
	if _, err := service.GetAccount(context.Background(), account.ID); err != nil {
		t.Errorf("the account was not saved: %v", err)
	}
}

// autoBackupCount counts the automatic backups in backup\.
func autoBackupCount(t *testing.T, st *store.Store) int {
	t.Helper()
	list, err := st.ListBackups()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, info := range list {
		if info.Kind == string(store.BackupKindAuto) {
			n++
		}
	}
	return n
}
