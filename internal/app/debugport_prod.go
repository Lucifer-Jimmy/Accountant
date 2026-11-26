//go:build production

package app

// debugBrowserArgs is empty in release builds: they never open a debugging port.
func debugBrowserArgs() []string { return nil }
