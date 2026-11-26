//go:build !windows

package app

import (
	"fmt"
	"os"
)

// showErrorBox prints the error. The app only targets Windows; this keeps the
// package building elsewhere.
func showErrorBox(title, message string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)
}
