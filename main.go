package main

import (
	"embed"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"

	"clip-publisher/internal/applog"
	"clip-publisher/internal/config"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	log, closer := openLog()
	defer closer.Close()
	app := NewApp(log)
	err := wails.Run(&options.App{
		Title:     "Clip Publisher",
		Width:     1320,
		Height:    860,
		MinWidth:  1024,
		MinHeight: 680,
		AssetServer: &assetserver.Options{
			Assets: assets,
			// Middleware (not Handler): in `wails dev` every request is proxied to Vite and Handler
			// is never consulted, so /media/* must be intercepted before that.
			Middleware: app.mediaMiddleware,
		},
		// Transparent window + translucent webview = native sidebar vibrancy; the CSS paints the
		// content area opaque.
		BackgroundColour: &options.RGBA{R: 0, G: 0, B: 0, A: 0},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			Appearance:           mac.DefaultAppearance, // follow System Settings light/dark
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			About: &mac.AboutInfo{
				Title:   "Clip Publisher",
				Message: "Quản lý và tạo short video lịch sử.",
			},
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "clip-publisher-6fe7430",
		},
		Bind:               []interface{}{app},
		Logger:             applog.Wails{L: log},
		LogLevel:           logger.INFO,
		LogLevelProduction: logger.WARNING,
	})
	if err != nil {
		log.Error("wails", "error", err)
		println("Error:", err.Error())
	}
}

// openLog opens <workspace>/logs/app.log (the workspace is fixed in this version); without it the
// app still runs, logging nowhere.
func openLog() (*slog.Logger, io.Closer) {
	home, _ := os.UserHomeDir()
	ws := config.Defaults(home, exec.LookPath).Workspace
	log, closer, err := applog.New(filepath.Join(ws, "logs"))
	if err != nil {
		println("log:", err.Error())
		return applog.Discard(), io.NopCloser(nil)
	}
	slog.SetDefault(log)
	return log, closer
}
