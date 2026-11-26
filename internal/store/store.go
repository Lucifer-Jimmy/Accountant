// Package store owns the SQLite database: where it lives, how connections are
// configured, schema migrations, and backups.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // registers the "sqlite" driver (pure Go, no CGO)

	"accountant/internal/store/sqlcdb"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Store is the open database plus the generated queries.
//
// The connection lives behind a guard so the whole store can be swapped in
// place: restoring a backup replaces data\accountant.db and reopens it while
// the app keeps running. Services hold the *Store and read the
// current handle through Queries, DB and WithTx, so they need no restart.
type Store struct {
	paths Paths
	log   *slog.Logger
	now   func() time.Time // replaced in tests to control backup file names

	mu sync.RWMutex
	db *sql.DB
	q  *sqlcdb.Queries

	closeOnce sync.Once
	closeErr  error
}

// NewerSchemaError reports a database written by a newer version of the
// program. Its schema may hold tables and columns this version does not know,
// so it is neither opened nor restored.
type NewerSchemaError struct {
	Version int64 // the database's schema version
	Newest  int64 // the newest schema version this program knows
}

func (e *NewerSchemaError) Error() string {
	return fmt.Sprintf("这份数据由更新版本的程序写入（数据版本 %d，本程序最高支持 %d），请使用新版本的程序打开", e.Version, e.Newest)
}

// DSN builds the modernc.org/sqlite connection string.
//
// It is the plain absolute path, deliberately without a "file:" prefix: with
// the prefix the driver hands the whole string to SQLite as a URI, where "%"
// and "#" in a Windows path are special. Without it the driver opens the path
// as written and applies the _pragma parameters itself on every connection.
func DSN(dbFile string) string {
	return dbFile + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
}

// Open opens (creating if needed) the database at paths.DBFile, checks the
// connection settings and applies pending migrations. A database written by a
// newer version of the program is refused with *NewerSchemaError. If an
// existing database is about to be migrated, an automatic backup is written
// first.
func Open(ctx context.Context, paths Paths, logger *slog.Logger) (*Store, error) {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Store{
		paths: paths,
		log:   logger,
		now:   time.Now,
	}
	for i := 0; i < 3; i++ {
		err := s.openLive(ctx)
		if err == nil {
			return s, nil
		}
		_ = s.release()
		if !isBusy(err) || i == 2 {
			return nil, err
		}
		// Another process (a restore, an antivirus scanner) held the file for
		// a moment; SQLite asks for a short wait rather than a failure.
		time.Sleep(time.Duration(i+1) * 100 * time.Millisecond)
	}
	return s, nil
}

// Queries returns the sqlc-generated queries bound to the current database.
func (s *Store) Queries() *sqlcdb.Queries {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.q
}

// DB returns the current database handle, for statements outside a transaction.
//
// The pool holds exactly one connection. Inside a transaction, run every
// statement on the transaction (WithTx or Queries().WithTx(tx)); a statement
// on DB() would wait forever for the connection the transaction is holding.
func (s *Store) DB() *sql.DB {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.db
}

// WithTx runs fn in a transaction and commits it. A restore waits until the
// transaction finishes, so a swap never lands in the middle of one.
//
// The generated queries bound to the transaction are handed to fn; run every
// statement of the transaction with them.
func (s *Store) WithTx(ctx context.Context, fn func(q *sqlcdb.Queries) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("无法开始数据库事务：%w", err)
	}
	if err := fn(s.q.WithTx(tx)); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("无法提交数据库事务：%w", err)
	}
	return nil
}

// Paths returns the folder layout the store was opened with.
func (s *Store) Paths() Paths { return s.paths }

// Close closes the database. When its last connection closes, SQLite merges
// the WAL into accountant.db and deletes the -wal and -shm files, so a closed
// app leaves one complete file that is safe to copy. Close is idempotent.
func (s *Store) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.closeErr = s.db.Close()
		if s.closeErr == nil {
			s.log.Info("database closed", "file", s.paths.DBFile)
		}
	})
	return s.closeErr
}

// release closes the current connection without marking the store closed. The
// closed handle stays in place, so a call that slips in before the store is
// reopened fails with "database is closed" instead of a nil pointer. Callers
// hold the write lock or are the only user (Open).
func (s *Store) release() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

// openLive opens the database file and brings it up to the current schema,
// backing it up first if it already has one. Callers hold the write lock or
// are the only user (Open).
func (s *Store) openLive(ctx context.Context) error {
	db, err := openDB(ctx, s.paths.DBFile)
	if err != nil {
		return err
	}
	s.db = db
	s.q = sqlcdb.New(db)
	migrations, err := embeddedMigrations()
	if err != nil {
		return err
	}
	return s.migrateLive(ctx, migrations)
}

// isBusy reports a "database is locked" failure, which is worth one retry.
func isBusy(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "database is locked") || strings.Contains(msg, "SQLITE_BUSY")
}

func openDB(ctx context.Context, dbFile string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", DSN(dbFile))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", dbFile, err)
	}
	// One connection for this single-user app: no "database is locked"
	// errors between our own connections, and the pragmas stay in effect.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	if err := verifyPragmas(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("open %s: %w", dbFile, err)
	}
	return db, nil
}

// verifyPragmas refuses to run with a misconfigured connection: without
// foreign_keys SQLite silently ignores every REFERENCES constraint.
func verifyPragmas(ctx context.Context, db *sql.DB) error {
	var foreignKeys int
	if err := db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		return fmt.Errorf("read foreign_keys: %w", err)
	}
	if foreignKeys != 1 {
		return fmt.Errorf("foreign_keys is %d, want 1", foreignKeys)
	}
	var journalMode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		return fmt.Errorf("read journal_mode: %w", err)
	}
	if journalMode != "wal" {
		return fmt.Errorf("journal_mode is %q, want \"wal\"", journalMode)
	}
	return nil
}

// embeddedMigrations returns the migrations built into the program.
func embeddedMigrations() (fs.FS, error) {
	return fs.Sub(migrationFS, "migrations")
}

// migrateLive brings the live database up to the migrations in fsys. Before an
// existing database (one that already has a schema version) is changed, it
// writes an automatic backup. Callers hold the write lock or are the only user.
func (s *Store) migrateLive(ctx context.Context, fsys fs.FS) error {
	return migrate(ctx, s.db, fsys, s.log, func(ctx context.Context, fromVersion int64) error {
		backup, err := s.writeBackup(ctx, BackupKindAuto)
		if err != nil {
			return fmt.Errorf("backup before migration: %w", err)
		}
		s.log.Info("backed up before migration", "file", backup.Name, "fromVersion", fromVersion)
		return nil
	})
}

// migrate brings db up to the migrations in fsys. A database written by a
// newer program is refused with *NewerSchemaError. beforeChange, if set, runs
// before an existing database (one that already has a schema version) is
// changed.
func migrate(ctx context.Context, db *sql.DB, fsys fs.FS, logger *slog.Logger,
	beforeChange func(ctx context.Context, fromVersion int64) error) error {
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, fsys)
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	var newest int64
	if sources := provider.ListSources(); len(sources) > 0 {
		newest = sources[len(sources)-1].Version
	}
	if version > newest {
		return &NewerSchemaError{Version: version, Newest: newest}
	}
	pending, err := provider.HasPending(ctx)
	if err != nil {
		return fmt.Errorf("check migrations: %w", err)
	}
	if !pending {
		return nil
	}
	if version > 0 && beforeChange != nil {
		if err := beforeChange(ctx, version); err != nil {
			return err
		}
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	for _, r := range results {
		logger.Info("migration applied", "version", r.Source.Version, "file", r.Source.Path, "took", r.Duration)
	}
	return nil
}
