package app

import (
	"io"
	"log"
	"log/slog"
	"os"
	"strings"
	"sync"
)

// maxLogBytes is the size at which the log is started afresh; the previous
// log is kept as accountant.log.1.
const maxLogBytes = 1 << 20

// newLoggers writes to data\accountant.log, and also to stderr, which is only
// visible in development builds (release builds have no console).
//
// The app logs at Info. Wails gets its own logger at Warn, because it logs
// every asset request at Info and would bury the app's own messages.
func newLoggers(path string) (appLogger, wailsLogger *slog.Logger, closeLog func()) {
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxLogBytes {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		stderr := slog.New(slog.NewTextHandler(os.Stderr, nil))
		return stderr, stderr, func() {}
	}
	// The file comes first: MultiWriter stops at the first failing writer, and
	// stderr fails in release builds. The lock keeps lines from the two
	// loggers from interleaving.
	w := &lockedWriter{w: io.MultiWriter(f, os.Stderr)}
	appLogger = slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
	wailsLogger = slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelWarn}))
	return appLogger, wailsLogger, func() { _ = f.Close() }
}

// lockedWriter serialises writes from several loggers to one writer.
type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// webView2ErrorMarker starts the line that Wails' WebView2 library writes
// through Go's standard log package when WebView2 cannot start, just before it
// exits the process with os.Exit(1).
const webView2ErrorMarker = "[WebView2 Error]"

// routeStdLog sends the output of Go's standard log package to the app log.
//
// A WebView2 start-up failure never reaches Wails' ErrorHandler: the library
// resets the callback while cleaning up the failed start and only writes to the
// standard log before exiting. Watching that log is the only way to tell the
// user. Recheck after every Wails upgrade.
func routeStdLog(logger *slog.Logger) {
	log.SetFlags(0)
	log.SetOutput(&stdLogWriter{logger: logger, showError: showErrorBox})
}

// stdLogWriter turns standard-log lines into app-log records and reports a
// WebView2 start-up failure to the user once.
type stdLogWriter struct {
	logger    *slog.Logger
	showError func(title, message string)
	once      sync.Once
}

func (w *stdLogWriter) Write(p []byte) (int, error) {
	msg := strings.TrimRight(string(p), "\r\n")
	i := strings.Index(msg, webView2ErrorMarker)
	if i < 0 {
		w.logger.Info("log", "message", msg)
		return len(p), nil
	}
	w.logger.Error("WebView2 failed to start", "detail", msg)
	// The dialog blocks until it is closed, which holds off the library's exit
	// until the user has seen it.
	w.once.Do(func() {
		detail := strings.TrimSpace(msg[i+len(webView2ErrorMarker):])
		w.showError(errorBoxTitle, "界面组件（WebView2）启动失败，程序无法继续运行。\n\n详细信息："+detail)
	})
	return len(p), nil
}
