package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"testing/fstest"
	"time"

	"github.com/pressly/goose/v3"
)

func fixedClock(t time.Time) func() time.Time { return func() time.Time { return t } }

func TestBackupCopiesLiveDataIncludingWAL(t *testing.T) {
	st, paths := openTemp(t)
	st.now = fixedClock(time.Date(2026, 11, 7, 15, 30, 12, 0, time.Local))
	addSetting(t, st, "a", "1")
	addSetting(t, st, "b", "2")

	// The rows are still in the -wal file, not yet in accountant.db: exactly
	// the case where copying the .db file by hand would lose them.
	if fi, err := os.Stat(paths.DBFile + "-wal"); err != nil || fi.Size() == 0 {
		t.Fatalf("expected a non-empty WAL before the backup (size err: %v)", err)
	}

	info, err := st.Backup(context.Background(), BackupKindManual)
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "accountant-20261107-153012-manual.db" {
		t.Errorf("Name = %q", info.Name)
	}
	if info.Kind != "manual" || info.CreatedAt != "2026-11-07 15:30:12" || info.Size <= 0 {
		t.Errorf("info = %+v", info)
	}
	if n := countSettings(t, filepath.Join(paths.BackupDir, info.Name)); n != 2 {
		t.Errorf("backup holds %d entries, want 2", n)
	}
}

func TestBackupNamesDoNotCollide(t *testing.T) {
	st, _ := openTemp(t)
	st.now = fixedClock(time.Date(2026, 11, 7, 9, 0, 0, 0, time.Local))
	ctx := context.Background()
	want := []string{
		"accountant-20261107-090000-manual.db",
		"accountant-20261107-090000-manual-2.db",
		"accountant-20261107-090000-manual-3.db",
	}
	for _, w := range want {
		info, err := st.Backup(ctx, BackupKindManual)
		if err != nil {
			t.Fatal(err)
		}
		if info.Name != w {
			t.Errorf("Name = %q, want %q", info.Name, w)
		}
	}
}

func TestListBackups(t *testing.T) {
	st, paths := openTemp(t)
	ctx := context.Background()
	st.now = fixedClock(time.Date(2026, 10, 31, 23, 59, 59, 0, time.Local))
	if _, err := st.Backup(ctx, BackupKindAuto); err != nil {
		t.Fatal(err)
	}
	st.now = fixedClock(time.Date(2026, 11, 7, 8, 0, 0, 0, time.Local))
	if _, err := st.Backup(ctx, BackupKindManual); err != nil {
		t.Fatal(err)
	}
	// Files that are not backups are ignored.
	for _, name := range []string{"notes.txt", "accountant.db", "accountant-2026-manual.db"} {
		if err := os.WriteFile(filepath.Join(paths.BackupDir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(paths.BackupDir, "accountant-20261201-000000-manual.db"), 0o755); err != nil {
		t.Fatal(err)
	}

	list, err := st.ListBackups()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("ListBackups returned %d items, want 2: %+v", len(list), list)
	}
	if list[0].Kind != "manual" || list[0].CreatedAt != "2026-11-07 08:00:00" {
		t.Errorf("newest = %+v", list[0])
	}
	if list[1].Kind != "auto" || list[1].CreatedAt != "2026-10-31 23:59:59" {
		t.Errorf("oldest = %+v", list[1])
	}
}

func TestListBackupsWithoutFolder(t *testing.T) {
	st, paths := openTemp(t)
	if err := os.RemoveAll(paths.BackupDir); err != nil {
		t.Fatal(err)
	}
	list, err := st.ListBackups()
	if err != nil || list == nil || len(list) != 0 {
		t.Errorf("ListBackups() = %v, %v; want empty list", list, err)
	}
}

func TestMigrationOfExistingDatabaseBacksUpFirst(t *testing.T) {
	st, paths := openTemp(t)
	addSetting(t, st, "a", "1")

	// Every embedded migration, plus one more: the store is already at the
	// newest real version, so only the extra one is pending.
	next := fstest.MapFS{
		"00099_extra.sql": {Data: []byte("-- +goose Up\nCREATE TABLE extra (id INTEGER PRIMARY KEY);\n-- +goose Down\nDROP TABLE extra;\n")},
	}
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		data, err := migrationFS.ReadFile("migrations/" + entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		next[entry.Name()] = &fstest.MapFile{Data: data}
	}
	if err := st.migrateLive(context.Background(), next); err != nil {
		t.Fatal(err)
	}

	list, err := st.ListBackups()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Kind != "auto" {
		t.Fatalf("backups after migration = %+v, want one auto backup", list)
	}
	// The backup holds the data as it was before the migration…
	if n := countSettings(t, filepath.Join(paths.BackupDir, list[0].Name)); n != 1 {
		t.Errorf("backup holds %d entries, want 1", n)
	}
	// …and the live database has the new table.
	if _, err := st.DB().Exec("INSERT INTO extra (id) VALUES (1)"); err != nil {
		t.Errorf("migration 00099 was not applied: %v", err)
	}
}

// A database left at schema version 2, from before the migrations were merged
// into one, is newer than this program and is refused rather than opened with
// a shape it does not expect.
func TestOpenRefusesDatabaseFromTheOlderLayout(t *testing.T) {
	paths := tempPaths(t)
	ctx := context.Background()
	writeSchemaDatabase(t, paths.DBFile)
	// An older program recorded a version 2 that no longer exists.
	execOnFile(t, paths.DBFile, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (2, 1)")

	st, err := Open(ctx, paths, quietLogger)
	if err == nil {
		_ = st.Close()
		t.Fatal("Open accepted a database from the older layout")
	}
	var newer *NewerSchemaError
	if !errors.As(err, &newer) || newer.Version != 2 || newer.Newest != 1 {
		t.Errorf("Open = %v, want *NewerSchemaError (version 2, newest 1)", err)
	}
}

// Restoring the oldest automatic backup while backup\ is at its limit used to
// delete that very file: the backup made before the restore pruned it first.
func TestRestoreKeepsTheBackupItRestores(t *testing.T) {
	st, paths := openTemp(t)
	ctx := context.Background()
	addSetting(t, st, SettingAutoBackupKeep, "3")
	for day := 1; day <= 3; day++ {
		st.now = fixedClock(time.Date(2026, 11, day, 9, 0, 0, 0, time.Local))
		addSetting(t, st, "day", strconv.Itoa(day))
		if _, err := st.Backup(ctx, BackupKindAuto); err != nil {
			t.Fatal(err)
		}
	}
	st.now = fixedClock(time.Date(2026, 11, 4, 9, 0, 0, 0, time.Local))
	oldest := "accountant-20261101-090000-auto.db"

	if err := restoreWithin(t, st, oldest); err != nil {
		t.Fatalf("Restore(%s): %v", oldest, err)
	}
	if _, err := os.Stat(filepath.Join(paths.BackupDir, oldest)); err != nil {
		t.Errorf("the backup that was restored is gone: %v", err)
	}
	if day, err := st.Queries().GetSetting(ctx, "day"); err != nil || day != "1" {
		t.Errorf("after the restore day = %q (err %v), want \"1\" from the oldest backup", day, err)
	}
}

// A restore that fails part-way changes nothing: the live database keeps its
// data and stays usable, and no half-prepared file is left in data\.
func TestFailedRestoreLeavesLiveDatabaseAsItWas(t *testing.T) {
	ctx := context.Background()
	paths := tempPaths(t)
	st, err := Open(ctx, paths, quietLogger)
	if err != nil {
		t.Fatal(err)
	}
	addSetting(t, st, "live", "1")
	name := "accountant-20261111-113333-auto.db"
	backup := filepath.Join(paths.BackupDir, name)
	// A file that is not a database cannot be prepared for the swap.
	if err := os.WriteFile(backup, []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}

	err = restoreWithin(t, st, name)
	t.Cleanup(func() { _ = st.Close() })
	if err == nil {
		t.Fatal("restoring a file that is not a database succeeded")
	}
	if value, err := st.Queries().GetSetting(ctx, "live"); err != nil || value != "1" {
		t.Errorf("live data after the failed restore = %q (err %v), want \"1\"", value, err)
	}
	addSetting(t, st, "after", "1") // still writable
	assertOnlyDatabaseFiles(t, paths)
}

// A backup written by a newer program is refused, and the live data stays.
func TestRestoreRefusesBackupFromNewerProgram(t *testing.T) {
	st, paths := openTemp(t)
	ctx := context.Background()
	addSetting(t, st, "live", "1")
	info, err := st.Backup(ctx, BackupKindManual)
	if err != nil {
		t.Fatal(err)
	}
	markWrittenByNewerProgram(t, filepath.Join(paths.BackupDir, info.Name))
	addSetting(t, st, "live", "2")

	_, err = st.Restore(ctx, info.Name)
	var newer *NewerSchemaError
	if !errors.As(err, &newer) {
		t.Fatalf("Restore of a newer backup = %v, want *NewerSchemaError", err)
	}
	if value, err := st.Queries().GetSetting(ctx, "live"); err != nil || value != "2" {
		t.Errorf("live data after the refused restore = %q (err %v), want \"2\"", value, err)
	}
	assertOnlyDatabaseFiles(t, paths)
}

// Restoring a backup of the current schema puts its data back, and the data
// it replaces goes into an automatic backup first.
func TestRestoreReplacesLiveData(t *testing.T) {
	st, paths := openTemp(t)
	ctx := context.Background()
	addSetting(t, st, "a", "old")
	st.now = fixedClock(time.Date(2026, 11, 1, 9, 0, 0, 0, time.Local))
	info, err := st.Backup(ctx, BackupKindManual)
	if err != nil {
		t.Fatal(err)
	}
	addSetting(t, st, "a", "new")
	st.now = fixedClock(time.Date(2026, 11, 2, 9, 0, 0, 0, time.Local))

	if err := restoreWithin(t, st, info.Name); err != nil {
		t.Fatalf("Restore(%s): %v", info.Name, err)
	}
	if value, err := st.Queries().GetSetting(ctx, "a"); err != nil || value != "old" {
		t.Errorf("after the restore a = %q (err %v), want \"old\"", value, err)
	}
	before := filepath.Join(paths.BackupDir, "accountant-20261102-090000-auto.db")
	if got := settingIn(t, before, "a"); got != "new" {
		t.Errorf("the backup made before the restore holds a = %q, want \"new\"", got)
	}
}

// If the prepared file cannot be moved into place, the live database is
// reopened exactly as it was.
func TestSwapThatCannotReplaceTheFileReopensLiveDatabase(t *testing.T) {
	st, paths := openTemp(t)
	ctx := context.Background()
	addSetting(t, st, "live", "1")
	before, err := st.Backup(ctx, BackupKindAuto)
	if err != nil {
		t.Fatal(err)
	}

	err = st.swapIn(ctx, filepath.Join(paths.DataDir, "missing.db"), filepath.Join(paths.BackupDir, before.Name))
	if err == nil {
		t.Fatal("swapping in a file that does not exist succeeded")
	}
	if value, err := st.Queries().GetSetting(ctx, "live"); err != nil || value != "1" {
		t.Errorf("live data after the failed swap = %q (err %v), want \"1\"", value, err)
	}
	addSetting(t, st, "after", "1") // still writable
}

// If the file moved into place cannot be opened, the database from before the
// restore is put back from the backup made just before, and reopened.
func TestSwapThatCannotOpenTheNewFilePutsTheOldOneBack(t *testing.T) {
	st, paths := openTemp(t)
	ctx := context.Background()
	addSetting(t, st, "live", "1")
	before, err := st.Backup(ctx, BackupKindAuto)
	if err != nil {
		t.Fatal(err)
	}
	staged := paths.DBFile + restoringSuffix
	if err := os.WriteFile(staged, []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}

	err = st.swapIn(ctx, staged, filepath.Join(paths.BackupDir, before.Name))
	if err == nil {
		t.Fatal("swapping in a file that is not a database succeeded")
	}
	if value, err := st.Queries().GetSetting(ctx, "live"); err != nil || value != "1" {
		t.Errorf("data after the failed swap = %q (err %v), want \"1\" from the backup", value, err)
	}
	addSetting(t, st, "after", "1") // still writable
}

// The day's first automatic backup is written once; the next day gets another.
func TestBackupOnceADay(t *testing.T) {
	st, _ := openTemp(t)
	ctx := context.Background()
	st.now = fixedClock(time.Date(2026, 11, 16, 9, 0, 0, 0, time.Local))
	for i := 0; i < 2; i++ {
		if err := st.BackupOnceADay(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := autoBackupCount(t, st); n != 1 {
		t.Errorf("after two calls on one day: %d automatic backups, want 1", n)
	}
	st.now = fixedClock(time.Date(2026, 11, 17, 9, 0, 0, 0, time.Local))
	if err := st.BackupOnceADay(ctx); err != nil {
		t.Fatal(err)
	}
	if n := autoBackupCount(t, st); n != 2 {
		t.Errorf("on the next day: %d automatic backups, want 2", n)
	}
}

// writeSchemaDatabase creates a database with the current schema and a little
// data: two accounts and three balances.
func writeSchemaDatabase(t *testing.T, dbFile string) {
	t.Helper()
	ctx := context.Background()
	first, err := migrationFS.ReadFile("migrations/00001_initial_schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(ctx, dbFile)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db,
		fstest.MapFS{"00001_initial_schema.sql": {Data: first}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO accounts (id, name, account_type, start_period, bucket_id) VALUES
			(1, '借记卡', 'bank_current', '2026-10', 1),
			(2, 'ETF', 'fund', '2026-10', 3);
		INSERT INTO monthly_balances (period, account_id, balance, net_contribution, balance_source) VALUES
			('2026-10', 1, 2000000, NULL, 'manual'),
			('2026-10', 2, 5000000, 0, 'manual'),
			('2026-11', 2, 5620000, 500000, 'revaluation');`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

// markWrittenByNewerProgram records a schema version this program does not
// have, as a newer program would.
func markWrittenByNewerProgram(t *testing.T, dbFile string) {
	t.Helper()
	execOnFile(t, dbFile, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (99, 1)")
}

// execOnFile runs one statement on a closed database file.
func execOnFile(t *testing.T, dbFile, statement string) {
	t.Helper()
	db, err := sql.Open("sqlite", dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(statement); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// settingIn reads one setting from a database file without modifying it.
func settingIn(t *testing.T, dbFile, key string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dbFile+"?_pragma=query_only(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var value string
	if err := db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&value); err != nil {
		t.Fatalf("setting %q in %s: %v", key, filepath.Base(dbFile), err)
	}
	return value
}

// restoreWithin runs Restore and fails the test if it has not returned after
// ten seconds, which means it is waiting on the store's own lock. The stuck
// store is never closed, so a deadlock fails this test without hanging the run.
func restoreWithin(t *testing.T, st *Store, name string) error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := st.Restore(context.Background(), name)
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Second):
		t.Fatalf("Restore(%s) has not returned after 10 s: it is waiting on the store's lock", name)
		return nil
	}
}

// autoBackupCount counts the automatic backups in backup\.
func autoBackupCount(t *testing.T, st *Store) int {
	t.Helper()
	list, err := st.ListBackups()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, info := range list {
		if info.Kind == string(BackupKindAuto) {
			n++
		}
	}
	return n
}

// assertOnlyDatabaseFiles fails when data\ holds anything besides the live
// database and its -wal and -shm files, such as a half-prepared restore.
func assertOnlyDatabaseFiles(t *testing.T, paths Paths) {
	t.Helper()
	entries, err := os.ReadDir(paths.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Base(paths.DBFile)
	for _, entry := range entries {
		switch entry.Name() {
		case base, base + "-wal", base + "-shm":
		default:
			t.Errorf("unexpected file left in data\\: %s", entry.Name())
		}
	}
}
