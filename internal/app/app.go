// Package app wires the application together: it resolves the portable folder
// layout, sets up logging and error reporting, enforces a single instance,
// opens the database, registers the services and opens the main window.
package app

import (
	"context"
	"io/fs"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"accountant/internal/allocation"
	"accountant/internal/export"
	"accountant/internal/fx"
	"accountant/internal/ledger"
	"accountant/internal/report"
	"accountant/internal/store"
	"accountant/internal/weekly"
)

// Run starts the application and returns when it quits. assets holds the
// built frontend. A failure at startup is shown to the user and ends the
// process.
func Run(assets fs.FS) {
	root, err := store.ExecutableDir()
	if err != nil {
		fatal(nil, "无法确定程序所在的文件夹。", err)
	}
	paths := store.NewPaths(root)
	if err := paths.Ensure(); err != nil {
		fatal(nil, "无法在程序所在的文件夹中保存数据：\n"+root+
			"\n\n请把 accountant.exe 放到一个可以写入的文件夹（例如 D:\\Accountant）后再运行，"+
			"不要放在 C:\\Program Files 下面。", err)
	}

	logger, wailsLogger, closeLog := newLoggers(paths.LogFile)
	defer closeLog()
	routeStdLog(logger)
	logger.Info("starting", "root", root)

	var mainWindow atomic.Pointer[application.WebviewWindow]

	// application.New performs the single-instance check. A second launch of
	// this copy hands over to the running one and exits inside New, before it
	// touches the database.
	wailsApp := application.New(application.Options{
		Name:         "accountant",
		Description:  "个人财务管理",
		Logger:       wailsLogger,
		ErrorHandler: wailsErrorHandler(logger),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Windows: application.WindowsOptions{
			// WebView2's browser profile lives in cache\ next to the program,
			// not in %APPDATA%: the app stays portable, and copies in different
			// folders never share a profile.
			WebviewUserDataPath:   paths.CacheDir,
			AdditionalBrowserArgs: debugBrowserArgs(),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instanceID(root),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if w := mainWindow.Load(); w != nil {
					w.UnMinimise()
					w.Show()
					w.Focus()
				}
			},
		},
	})

	st, err := store.Open(context.Background(), paths, logger)
	if err != nil {
		fatal(logger, "无法打开数据库：\n"+paths.DBFile, err)
	}
	defer st.Close()

	// Wails stops services in reverse registration order, so the database
	// closer is registered first and closes the database after every service
	// that uses it has stopped.
	wailsApp.RegisterService(application.NewService(&dbCloser{st: st}))
	wailsApp.RegisterService(application.NewService(store.NewSettingsService(st)))
	ledgerService := ledger.NewService(st, func(period fx.Period) {
		wailsApp.Event.Emit(EventLedgerChanged, string(period))
	})
	backupService := store.NewBackupService(st,
		func(dir string) error { return wailsApp.Env.OpenFileManager(dir, false) },
		func() { wailsApp.Event.Emit(EventLedgerChanged, "") },
	)
	wailsApp.RegisterService(application.NewService(ledgerService))
	wailsApp.RegisterService(application.NewService(report.NewService(ledgerService)))
	allocationService := allocation.NewService(st, ledgerService)
	wailsApp.RegisterService(application.NewService(allocationService))
	// The weekly investment ledger is a separate line from the monthly records;
	// it shares no table with them and never writes one.
	weeklyService := weekly.NewService(st, func() {
		wailsApp.Event.Emit(EventLedgerChanged, "")
	})
	wailsApp.RegisterService(application.NewService(weeklyService))
	wailsApp.RegisterService(application.NewService(fx.NewService(st, fx.NewFrankfurter(), func(period fx.Period) {
		wailsApp.Event.Emit(EventLedgerChanged, string(period))
	})))
	wailsApp.RegisterService(application.NewService(backupService))
	// The CSV export reads the same services the pages do and writes only into
	// export\; it changes no data.
	wailsApp.RegisterService(application.NewService(export.NewService(st, paths, ledgerService, allocationService, weeklyService,
		func(dir string) error { return wailsApp.Env.OpenFileManager(dir, false) },
	)))

	mainWindow.Store(wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "个人财务",
		Width:            1280,
		Height:           820,
		MinWidth:         1024,
		MinHeight:        640,
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
		// WebView2's own right-click menu (Back, Print, Save as, Emoji,
		// spelling) gives the window away as a web page. Release builds turn
		// it off; the frontend draws a cut/copy/paste menu for text instead
		// (frontend/src/components/edit-context-menu.tsx). Development builds
		// keep it, so Shift+right-click still offers "Inspect".
		//
		// Wails v3.1.0 already turns off the rest of the browser: the link
		// status bar, browser shortcuts (find, print, reload, zoom keys),
		// swipe navigation and Ctrl+wheel zoom. frontend/src/lib/desktop.ts
		// covers what it leaves on.
		DefaultContextMenuDisabled: true,
		Windows: application.WindowsWindow{
			// Autofill would keep what the user types in cache\. Both are off
			// by default in Wails v3.1.0; stated here so they stay off.
			GeneralAutofillEnabled:  false,
			PasswordAutosaveEnabled: false,
		},
	}))

	if err := wailsApp.Run(); err != nil {
		fatal(logger, "程序运行时出错。", err)
	}
	logger.Info("stopped")
}

// dbCloser closes the database when the app shuts down, so SQLite merges the
// WAL and leaves a single complete accountant.db behind.
type dbCloser struct{ st *store.Store }

// ServiceShutdown implements application.ServiceShutdown.
func (c *dbCloser) ServiceShutdown() error { return c.st.Close() }
