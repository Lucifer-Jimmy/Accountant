package store

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"accountant/internal/store/sqlcdb"
)

var quietLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// tempPaths creates an empty program folder with its subfolders.
func tempPaths(t *testing.T) Paths {
	t.Helper()
	paths := NewPaths(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	return paths
}

// openTemp opens a fresh store in a temporary program folder.
func openTemp(t *testing.T) (*Store, Paths) {
	t.Helper()
	paths := tempPaths(t)
	st, err := Open(context.Background(), paths, quietLogger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, paths
}

// addSetting writes one row, so tests can prove that data survives a backup,
// a close or a restore.
func addSetting(t *testing.T, st *Store, key, value string) {
	t.Helper()
	if err := st.Queries().UpsertSetting(context.Background(), sqlcdb.UpsertSettingParams{Key: key, Value: value}); err != nil {
		t.Fatal(err)
	}
}

// countSettings counts rows in a database file without modifying it.
func countSettings(t *testing.T, dbFile string) int {
	t.Helper()
	db, err := sql.Open("sqlite", dbFile+"?_pragma=query_only(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM settings").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestNewPaths(t *testing.T) {
	root := filepath.Join("D:", "Accountant")
	got := NewPaths(root)
	want := Paths{
		Root:      root,
		DataDir:   filepath.Join(root, "data"),
		BackupDir: filepath.Join(root, "backup"),
		ExportDir: filepath.Join(root, "export"),
		CacheDir:  filepath.Join(root, "cache"),
		DBFile:    filepath.Join(root, "data", "accountant.db"),
		LogFile:   filepath.Join(root, "data", "accountant.log"),
	}
	if got != want {
		t.Errorf("NewPaths(%q) = %+v, want %+v", root, got, want)
	}
}

func TestEnsureCreatesFoldersAndLeavesNoProbeFiles(t *testing.T) {
	paths := NewPaths(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{paths.DataDir, paths.BackupDir, paths.ExportDir, paths.CacheDir} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		if len(entries) != 0 {
			t.Errorf("%s contains %d leftover files", dir, len(entries))
		}
	}
	if err := paths.Ensure(); err != nil {
		t.Errorf("second Ensure: %v", err)
	}
}

func TestEnsureReportsUnwritableFolder(t *testing.T) {
	root := t.TempDir()
	// A file where the data folder belongs makes the folder impossible to create.
	if err := os.WriteFile(filepath.Join(root, DataDirName), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := NewPaths(root).Ensure()
	var notWritable *NotWritableError
	if !errors.As(err, &notWritable) {
		t.Fatalf("Ensure() = %v, want *NotWritableError", err)
	}
}

func TestOpenConfiguresConnection(t *testing.T) {
	st, _ := openTemp(t)
	ctx := context.Background()
	checks := []struct {
		pragma string
		want   string
	}{
		{"foreign_keys", "1"},
		{"journal_mode", "wal"},
		{"busy_timeout", "5000"},
	}
	for _, c := range checks {
		var got string
		if err := st.DB().QueryRowContext(ctx, "PRAGMA "+c.pragma).Scan(&got); err != nil {
			t.Fatalf("PRAGMA %s: %v", c.pragma, err)
		}
		if got != c.want {
			t.Errorf("PRAGMA %s = %q, want %q", c.pragma, got, c.want)
		}
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	st, _ := openTemp(t)
	ctx := context.Background()
	if _, err := st.DB().ExecContext(ctx,
		`CREATE TABLE parent (id INTEGER PRIMARY KEY);
		 CREATE TABLE child (parent_id INTEGER REFERENCES parent(id));`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().ExecContext(ctx, `INSERT INTO child (parent_id) VALUES (42)`); err == nil {
		t.Fatal("insert referencing a missing parent succeeded: foreign keys are not enforced")
	}
}

func TestReopenAppliesNothingAndMakesNoBackup(t *testing.T) {
	paths := NewPaths(t.TempDir())
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	first, err := Open(context.Background(), paths, quietLogger)
	if err != nil {
		t.Fatal(err)
	}
	addSetting(t, first, "a", "1")
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(context.Background(), paths, quietLogger)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	backups, err := second.ListBackups()
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 0 {
		t.Errorf("reopening without schema changes wrote %d backups", len(backups))
	}
}

// A database written by a newer program may hold tables this one does not
// know; opening it anyway would let this version misread or damage it.
func TestOpenRefusesDatabaseFromNewerProgram(t *testing.T) {
	paths := tempPaths(t)
	ctx := context.Background()
	st, err := Open(ctx, paths, quietLogger)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	markWrittenByNewerProgram(t, paths.DBFile)

	st, err = Open(ctx, paths, quietLogger)
	if err == nil {
		_ = st.Close()
		t.Fatal("Open accepted a database written by a newer program")
	}
	var newer *NewerSchemaError
	if !errors.As(err, &newer) || newer.Version != 99 {
		t.Errorf("Open = %v, want *NewerSchemaError for version 99", err)
	}
}

func TestCloseLeavesOneCompleteFile(t *testing.T) {
	st, paths := openTemp(t)
	addSetting(t, st, "a", "1")
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(paths.DBFile + suffix); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s still exists after Close (stat error: %v)", filepath.Base(paths.DBFile+suffix), err)
		}
	}
	if n := countSettings(t, paths.DBFile); n != 1 {
		t.Errorf("after Close the file holds %d entries, want 1", n)
	}
	if err := st.Close(); err != nil {
		t.Errorf("second Close: %v", err)
	}
}
