package store

import (
	"fmt"
	"os"
	"path/filepath"
)

// Names of the folders and files kept next to accountant.exe.
const (
	DataDirName   = "data"
	BackupDirName = "backup"
	ExportDirName = "export"
	CacheDirName  = "cache"
	DBFileName    = "accountant.db"
	LogFileName   = "accountant.log"
)

// Paths is the portable folder layout:
//
//	<Root>\accountant.exe
//	<Root>\data\accountant.db
//	<Root>\data\accountant.log
//	<Root>\backup\accountant-YYYYMMDD-HHMMSS-<manual|auto>.db
//	<Root>\export\accountant-export-YYYYMMDD-HHMMSS\   CSV exports
//	<Root>\cache\   WebView2's browser profile (cache only, safe to delete)
type Paths struct {
	Root      string
	DataDir   string
	BackupDir string
	ExportDir string
	CacheDir  string
	DBFile    string
	LogFile   string
}

// NewPaths returns the layout under root.
func NewPaths(root string) Paths {
	data := filepath.Join(root, DataDirName)
	return Paths{
		Root:      root,
		DataDir:   data,
		BackupDir: filepath.Join(root, BackupDirName),
		ExportDir: filepath.Join(root, ExportDirName),
		CacheDir:  filepath.Join(root, CacheDirName),
		DBFile:    filepath.Join(data, DBFileName),
		LogFile:   filepath.Join(data, LogFileName),
	}
}

// ExecutableDir returns the folder that contains the running program.
//
// The data folders are always found next to the program, never through the
// current working directory: Windows starts a program with a different
// working directory depending on whether it was double-clicked, opened from a
// shortcut or run from a terminal.
func ExecutableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe), nil
}

// NotWritableError reports that a data folder cannot be created or written,
// typically because the program was placed under C:\Program Files.
type NotWritableError struct {
	Dir string
	Err error
}

func (e *NotWritableError) Error() string {
	return fmt.Sprintf("folder %s is not writable: %v", e.Dir, e.Err)
}

func (e *NotWritableError) Unwrap() error { return e.Err }

// Ensure creates data\, backup\ and cache\ if needed and checks that all three
// are writable.
func (p Paths) Ensure() error {
	for _, dir := range []string{p.DataDir, p.BackupDir, p.ExportDir, p.CacheDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return &NotWritableError{Dir: dir, Err: err}
		}
		// MkdirAll succeeds for a folder that already exists even when we may
		// not write into it, so prove it with a real file.
		probe, err := os.CreateTemp(dir, ".write-test-*")
		if err != nil {
			return &NotWritableError{Dir: dir, Err: err}
		}
		name := probe.Name()
		_ = probe.Close()
		_ = os.Remove(name)
	}
	return nil
}
