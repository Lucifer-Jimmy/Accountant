package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"accountant/internal/store/sqlcdb"
)

// BackupKind tells manual backups (kept until the user deletes them) from
// automatic ones (pruned to the newest N). Spec 9.5.
type BackupKind string

// The two kinds of backup.
const (
	BackupKindManual BackupKind = "manual" // made by the user; kept until the user deletes it
	BackupKindAuto   BackupKind = "auto"   // made by the app; only the newest N are kept
)

// BackupInfo describes one file in backup\. It crosses into the frontend, so it
// only uses strings and int64.
type BackupInfo struct {
	Name      string `json:"name"`      // file name, e.g. accountant-20261107-153012-manual.db
	Kind      string `json:"kind"`      // "manual" or "auto"
	CreatedAt string `json:"createdAt"` // local time, "2006-01-02 15:04:05"
	Size      int64  `json:"size"`      // bytes
}

const backupStampLayout = "20060102-150405"

var backupNamePattern = regexp.MustCompile(`^accountant-(\d{8}-\d{6})-(manual|auto)(?:-\d+)?\.db$`)

// Backup writes a copy of the live database into backup\ and verifies it.
//
// VACUUM INTO produces a consistent snapshot even while the app is running,
// including changes that are still in the -wal file; copying accountant.db
// directly could miss those. The new file is then opened and checked, and a
// copy that fails the check is deleted rather than left to be trusted later.
func (s *Store) Backup(ctx context.Context, kind BackupKind) (BackupInfo, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.writeBackup(ctx, kind)
}

// writeBackup does the work of Backup for callers that already hold the
// store's lock, or are its only user. Pruning after an automatic backup never
// deletes the files named in keep.
func (s *Store) writeBackup(ctx context.Context, kind BackupKind, keep ...string) (BackupInfo, error) {
	if err := os.MkdirAll(s.paths.BackupDir, 0o755); err != nil {
		return BackupInfo{}, fmt.Errorf("无法创建备份文件夹：%w", err)
	}
	path, err := s.newBackupPath(kind)
	if err != nil {
		return BackupInfo{}, err
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		_ = os.Remove(path)
		return BackupInfo{}, fmt.Errorf("备份失败：%w", err)
	}
	if err := checkDatabaseFile(ctx, path); err != nil {
		_ = os.Remove(path)
		return BackupInfo{}, fmt.Errorf("备份文件校验未通过，已删除：%w", err)
	}
	info, err := backupInfoFor(path)
	if err != nil {
		return BackupInfo{}, err
	}
	s.log.Info("backup written", "file", info.Name, "bytes", info.Size)
	if kind == BackupKindAuto {
		s.pruneAutoBackups(ctx, keep)
	}
	return info, nil
}

// SettingAutoBackupKeep is the settings key holding how many automatic
// backups to keep.
const SettingAutoBackupKeep = "auto_backup_keep"

// DefaultAutoBackupKeep applies while the setting is missing or unreadable.
const DefaultAutoBackupKeep = 12

// autoBackupKeep returns how many automatic backups to keep. The settings page
// accepts 1 to 999; a 0 saved by an earlier version still keeps every
// automatic backup, as it did then. The caller holds the store's lock.
func (s *Store) autoBackupKeep(ctx context.Context) int {
	value, err := s.q.GetSetting(ctx, SettingAutoBackupKeep)
	if err != nil {
		return DefaultAutoBackupKeep
	}
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < 0 {
		return DefaultAutoBackupKeep
	}
	return n
}

// pruneAutoBackups deletes the oldest automatic backups beyond the configured
// number, except the files named in keep. Manual backups are never deleted.
// The caller holds the store's lock.
func (s *Store) pruneAutoBackups(ctx context.Context, keep []string) {
	limit := s.autoBackupKeep(ctx)
	if limit <= 0 {
		return
	}
	list, err := s.ListBackups()
	if err != nil {
		s.log.Warn("could not list backups for pruning", "error", err)
		return
	}
	automatic := 0
	for _, info := range list {
		if info.Kind != string(BackupKindAuto) {
			continue
		}
		automatic++
		if automatic <= limit || slices.Contains(keep, info.Name) {
			continue
		}
		path := filepath.Join(s.paths.BackupDir, info.Name)
		if err := os.Remove(path); err != nil {
			s.log.Warn("could not delete an old automatic backup", "file", info.Name, "error", err)
			continue
		}
		s.log.Info("old automatic backup deleted", "file", info.Name)
	}
}

// Restore replaces the live database with a backup file and keeps the app
// running.
//
// The backup is first copied next to the live database and brought up to the
// current schema there, so a backup that cannot be used is refused before
// anything changes, and the file in backup\ stays exactly as it was. Then,
// behind the store's write lock, the current database is backed up, closed,
// replaced by the prepared copy and reopened. Whatever happens, the store ends
// with a working database: the restored one, or the one it had before.
func (s *Store) Restore(ctx context.Context, name string) (BackupInfo, error) {
	if filepath.Base(name) != name {
		return BackupInfo{}, errors.New("备份文件名不正确")
	}
	if _, ok := parseBackupName(name); !ok {
		return BackupInfo{}, fmt.Errorf("不是备份文件：%s", name)
	}
	source := filepath.Join(s.paths.BackupDir, name)
	info, err := backupInfoFor(source)
	if err != nil {
		return BackupInfo{}, fmt.Errorf("无法读取备份文件：%w", err)
	}
	staged := s.paths.DBFile + restoringSuffix
	// Whatever happens below, no prepared copy is left in data\.
	defer removeDatabaseFiles(staged)
	if err := s.prepareRestore(ctx, source, staged); err != nil {
		return BackupInfo{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	before, err := s.writeBackup(ctx, BackupKindAuto, name)
	if err != nil {
		return BackupInfo{}, fmt.Errorf("恢复前无法备份当前数据：%w", err)
	}
	s.log.Info("restoring backup", "file", name, "current", before.Name)
	if err := s.swapIn(ctx, staged, filepath.Join(s.paths.BackupDir, before.Name)); err != nil {
		return BackupInfo{}, err
	}
	s.log.Info("backup restored", "file", name)
	return info, nil
}

// restoringSuffix names the prepared copy of a backup that waits next to the
// live database during a restore: data\accountant.db.restoring.
const restoringSuffix = ".restoring"

// prepareRestore copies a backup next to the live database and brings the copy
// up to the current schema without touching the live database. A backup made
// by a newer program is refused here. The file in backup\ stays as it was: it
// already is the copy from before the upgrade, so no other backup is needed.
func (s *Store) prepareRestore(ctx context.Context, source, staged string) error {
	removeDatabaseFiles(staged) // left over from an interrupted restore
	if err := copyFile(source, staged); err != nil {
		return err
	}
	db, err := openDB(ctx, staged)
	if err != nil {
		return fmt.Errorf("备份文件无法打开：%w", err)
	}
	migrations, err := embeddedMigrations()
	if err == nil {
		err = migrate(ctx, db, migrations, s.log, nil)
	}
	if closeErr := db.Close(); err == nil && closeErr != nil {
		err = closeErr
	}
	var newer *NewerSchemaError
	switch {
	case errors.As(err, &newer):
		return fmt.Errorf("无法恢复这个备份：%w", err)
	case err != nil:
		return fmt.Errorf("备份无法升级到当前版本：%w", err)
	}
	if err := checkDatabaseFile(ctx, staged); err != nil {
		return fmt.Errorf("备份文件校验未通过：%w", err)
	}
	// Closing the last connection merges the WAL into the file. A -wal left
	// behind would hold part of the upgrade, which the swap would then lose.
	if fi, err := os.Stat(staged + "-wal"); err == nil && fi.Size() > 0 {
		return errors.New("备份升级后没有完整写入，请重试")
	}
	return nil
}

// swapIn replaces the live database with the prepared file and reopens it. The
// caller holds the write lock. If the new file cannot be put in place or
// opened, the database from before comes back (from fallback, the backup made
// just before) and is reopened, so the store is never left without one.
func (s *Store) swapIn(ctx context.Context, staged, fallback string) error {
	if err := s.release(); err != nil {
		s.log.Warn("closing the database for a restore", "error", err)
	}
	swapErr := replaceLiveFile(staged, s.paths.DBFile)
	if swapErr == nil {
		if swapErr = s.openLive(ctx); swapErr == nil {
			return nil
		}
		_ = s.release()
		if err := copyOver(fallback, s.paths.DBFile); err != nil {
			s.log.Error("could not put the database back after a failed restore", "error", err)
		}
	}
	if err := s.openLive(ctx); err != nil {
		return fmt.Errorf("恢复失败，原来的数据库也无法重新打开，请重新启动程序（恢复前的数据在 backup\\%s）：%w",
			filepath.Base(fallback), err)
	}
	return fmt.Errorf("恢复失败，数据保持恢复前的状态：%w", swapErr)
}

// replaceLiveFile moves the prepared file over the closed live database. The
// live database's -wal and -shm go first: SQLite would apply a -wal left over
// from the old database to the new file.
func replaceLiveFile(staged, live string) error {
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(live + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("无法删除 %s：%w", filepath.Base(live+suffix), err)
		}
	}
	if err := os.Rename(staged, live); err != nil {
		return fmt.Errorf("无法替换数据库文件：%w", err)
	}
	return nil
}

// removeDatabaseFiles deletes a database file and its -wal and -shm, if any.
func removeDatabaseFiles(path string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(path + suffix)
	}
}

// copyFile writes a copy of source to target and flushes it to disk.
func copyFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("无法读取备份文件：%w", err)
	}
	defer in.Close()
	out, err := os.Create(target)
	if err != nil {
		return fmt.Errorf("无法写入数据库文件：%w", err)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(target)
		return fmt.Errorf("复制失败：%w", err)
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(target)
		return fmt.Errorf("写入失败：%w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(target)
		return fmt.Errorf("写入失败：%w", err)
	}
	return nil
}

// copyOver replaces target with the contents of source. The copy is written to
// a temporary file first and renamed into place, so an interrupted copy never
// leaves a half-written database behind.
func copyOver(source, target string) error {
	tmp := target + ".tmp"
	if err := copyFile(source, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("无法替换数据库文件：%w", err)
	}
	return nil
}

// ListBackups returns the backups in backup\, newest first.
func (s *Store) ListBackups() ([]BackupInfo, error) {
	entries, err := os.ReadDir(s.paths.BackupDir)
	if errors.Is(err, fs.ErrNotExist) {
		return []BackupInfo{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("无法读取备份文件夹：%w", err)
	}
	list := []BackupInfo{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, ok := parseBackupName(e.Name())
		if !ok {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue // removed while we were listing
		}
		info.Size = fi.Size()
		list = append(list, info)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].CreatedAt != list[j].CreatedAt {
			return list[i].CreatedAt > list[j].CreatedAt
		}
		return list[i].Name > list[j].Name
	})
	return list, nil
}

// newBackupPath picks accountant-<stamp>-<kind>.db, adding -2, -3 … when
// several backups land in the same second.
func (s *Store) newBackupPath(kind BackupKind) (string, error) {
	base := fmt.Sprintf("accountant-%s-%s", s.now().Format(backupStampLayout), kind)
	for i := 1; i <= 99; i++ {
		name := base + ".db"
		if i > 1 {
			name = fmt.Sprintf("%s-%d.db", base, i)
		}
		path := filepath.Join(s.paths.BackupDir, name)
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return path, nil
		}
	}
	return "", errors.New("备份失败：同一秒内的备份过多，请稍后再试")
}

func parseBackupName(name string) (BackupInfo, bool) {
	m := backupNamePattern.FindStringSubmatch(name)
	if m == nil {
		return BackupInfo{}, false
	}
	t, err := time.ParseInLocation(backupStampLayout, m[1], time.Local)
	if err != nil {
		return BackupInfo{}, false
	}
	return BackupInfo{Name: name, Kind: m[2], CreatedAt: t.Format("2006-01-02 15:04:05")}, true
}

func backupInfoFor(path string) (BackupInfo, error) {
	info, ok := parseBackupName(filepath.Base(path))
	if !ok {
		return BackupInfo{}, fmt.Errorf("unexpected backup name %q", path)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return BackupInfo{}, err
	}
	info.Size = fi.Size()
	return info, nil
}

// checkDatabaseFile opens a database file without writing to it and runs
// SQLite's quick integrity check.
func checkDatabaseFile(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", path+"?_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("quick_check: %s", result)
	}
	return nil
}

// SettingLastDailyBackup records the date of the last automatic backup taken
// before a day's first change.
const SettingLastDailyBackup = "last_daily_backup"

// BackupOnceADay writes an automatic backup before the day's first change, so
// the state before that day's changes can be restored. A failure is logged and
// returned, but the caller saves the change anyway: the user's data matters
// more than the backup file.
func (s *Store) BackupOnceADay(ctx context.Context) error {
	today := s.now().Format("2006-01-02")
	last, err := s.Queries().GetSetting(ctx, SettingLastDailyBackup)
	if err == nil && strings.TrimSpace(last) == today {
		return nil
	}
	if _, err := s.Backup(ctx, BackupKindAuto); err != nil {
		s.log.Warn("daily backup failed; the change is saved without it", "error", err)
		return err
	}
	if err := s.Queries().UpsertSetting(ctx, sqlcdb.UpsertSettingParams{
		Key:   SettingLastDailyBackup,
		Value: today,
	}); err != nil {
		s.log.Warn("could not record the daily backup date", "error", err)
	}
	return nil
}
