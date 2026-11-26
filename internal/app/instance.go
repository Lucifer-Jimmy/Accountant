package app

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
)

// instanceID keys single-instance mode on the program folder. Launching the
// same copy twice focuses the running window; copies in different folders have
// different databases and may run side by side.
//
// Wails uses the ID in a mutex name and a window class name, so it holds only
// letters, digits and dots.
func instanceID(root string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(root))))
	return "com.accountant.app." + hex.EncodeToString(sum[:8])
}
