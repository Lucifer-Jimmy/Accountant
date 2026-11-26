//go:build windows

package app

import "golang.org/x/sys/windows"

// showErrorBox shows a native error dialog. It works before the Wails event
// loop is running, which is when startup errors happen.
func showErrorBox(title, message string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(message)
	_, _ = windows.MessageBox(0, m, t, windows.MB_OK|windows.MB_ICONERROR|windows.MB_SETFOREGROUND|windows.MB_TOPMOST)
}
