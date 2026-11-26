package app

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestStdLogWriter(t *testing.T) {
	var logged bytes.Buffer
	var dialogs []string
	w := &stdLogWriter{
		logger:    slog.New(slog.NewTextHandler(&logged, nil)),
		showError: func(title, message string) { dialogs = append(dialogs, title+"|"+message) },
	}

	if _, err := w.Write([]byte("[WebView2] Environment created successfully\n")); err != nil {
		t.Fatal(err)
	}
	if len(dialogs) != 0 {
		t.Fatalf("an ordinary line opened a dialog: %v", dialogs)
	}
	if !strings.Contains(logged.String(), "level=INFO") {
		t.Errorf("ordinary line not logged at Info: %q", logged.String())
	}

	failure := "[WebView2 Error] error creating controller with 80080005: Server execution failed\n"
	for range 2 {
		if _, err := w.Write([]byte(failure)); err != nil {
			t.Fatal(err)
		}
	}
	if len(dialogs) != 1 {
		t.Fatalf("got %d dialogs for a repeated failure, want 1", len(dialogs))
	}
	want := errorBoxTitle + "|界面组件（WebView2）启动失败，程序无法继续运行。\n\n详细信息：error creating controller with 80080005: Server execution failed"
	if dialogs[0] != want {
		t.Errorf("dialog = %q, want %q", dialogs[0], want)
	}
	if !strings.Contains(logged.String(), "level=ERROR") {
		t.Errorf("failure not logged at Error: %q", logged.String())
	}
}
