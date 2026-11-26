package store

import (
	"context"
	"fmt"
)

// BackupService is the frontend's entry point for data management. Wails binds
// its exported methods; errors are in Chinese because the UI shows them as
// they are.
type BackupService struct {
	st           *Store
	openFolder   func(dir string) error
	afterRestore func()
}

// Locations tells the user where their data is kept.
type Locations struct {
	DataFile  string `json:"dataFile"`
	BackupDir string `json:"backupDir"`
}

// NewBackupService wires the service to a store. openFolder shows a folder in
// the system file manager, and afterRestore runs after a restore so open views
// reload; both are injected so this package does not depend on Wails.
func NewBackupService(st *Store, openFolder func(dir string) error, afterRestore func()) *BackupService {
	return &BackupService{st: st, openFolder: openFolder, afterRestore: afterRestore}
}

// Restore replaces the live database with a backup and keeps running.
func (b *BackupService) Restore(ctx context.Context, name string) error {
	if _, err := b.st.Restore(ctx, name); err != nil {
		return err
	}
	if b.afterRestore != nil {
		b.afterRestore()
	}
	return nil
}

// BackupNow writes a manual backup.
func (b *BackupService) BackupNow(ctx context.Context) (BackupInfo, error) {
	return b.st.Backup(ctx, BackupKindManual)
}

// ListBackups returns the files in backup\, newest first.
func (b *BackupService) ListBackups() ([]BackupInfo, error) {
	return b.st.ListBackups()
}

// OpenBackupFolder opens backup\ in Explorer, so the user can copy backups elsewhere.
func (b *BackupService) OpenBackupFolder() error {
	if err := b.openFolder(b.st.paths.BackupDir); err != nil {
		return fmt.Errorf("无法打开备份文件夹：%w", err)
	}
	return nil
}

// Locations returns the database file and the backup folder.
func (b *BackupService) Locations() Locations {
	return Locations{DataFile: b.st.paths.DBFile, BackupDir: b.st.paths.BackupDir}
}
