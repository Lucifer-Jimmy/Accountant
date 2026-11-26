//go:build !production

package app

import (
	"os"
	"strconv"
)

// debugBrowserArgs lets development builds expose WebView2's DevTools protocol
// on 127.0.0.1 for automated UI checks: set ACCOUNTANT_DEBUG_PORT (e.g. 9333)
// before starting. Release builds (-tags production) do not contain this.
//
// WebView2 ignores the WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS environment
// variable here, because Wails always passes browser arguments of its own.
func debugBrowserArgs() []string {
	port, err := strconv.Atoi(os.Getenv("ACCOUNTANT_DEBUG_PORT"))
	if err != nil || port <= 0 || port > 65535 {
		return nil
	}
	return []string{"--remote-debugging-port=" + strconv.Itoa(port)}
}
