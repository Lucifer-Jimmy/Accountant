package app

import (
	"errors"
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// errorBoxTitle is the caption of every error dialog: the app's name.
const errorBoxTitle = "个人财务"

// fatal logs an error, tells the user and exits. Release builds have no
// console, so without the dialog a failure would look like the program
// silently not opening.
func fatal(logger *slog.Logger, message string, err error) {
	if logger != nil {
		logger.Error(message, "error", err)
	}
	showErrorBox(errorBoxTitle, message+"\n\n详细信息："+err.Error())
	os.Exit(1)
}

// wailsErrorHandler receives every error Wails reports and logs it. Wails'
// fatal errors (*application.FatalError, which includes panics) end the
// program as soon as this handler returns, so the user is also told about them
// in a dialog. Everything else is only logged, so a minor glitch never pops up
// a dialog. Without this handler fatal errors go to a console that release
// builds do not have, and the program simply disappears.
func wailsErrorHandler(logger *slog.Logger) func(error) {
	return func(err error) {
		var fatalErr *application.FatalError
		if errors.As(err, &fatalErr) {
			// Unwrap drops the multi-line "FATAL" banner Wails adds around the message.
			logger.Error("fatal error", "error", fatalErr.Unwrap())
			showErrorBox(errorBoxTitle, "程序遇到无法继续的错误，即将退出。\n\n详细信息："+fatalErr.Unwrap().Error())
			return
		}
		logger.Error("error reported by Wails", "error", err)
	}
}
