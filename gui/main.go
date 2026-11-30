package main

import (
	"embed"
	"encoding/json"
	"log"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed frontend/package.json
var frontendPkgJSON []byte

//go:embed build/appicon.png
var appIcon []byte

// AppVersion may be stamped via -ldflags "-X main.AppVersion=..." at release time.
//nolint:gochecknoglobals // ldflags-injected version string; empty means dev build.
var AppVersion = ""

// GetAppVersion returns the stamped GUI version, else frontend/package.json version, else "dev".
func GetAppVersion() string {
	if v := strings.TrimPrefix(strings.TrimSpace(AppVersion), "v"); v != "" {
		return v
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(frontendPkgJSON, &pkg); err == nil {
		if v := strings.TrimPrefix(strings.TrimSpace(pkg.Version), "v"); v != "" {
			return v
		}
	}
	return "dev"
}

// mainWindowOptions returns the configuration for the primary Fabrik desktop window.
func mainWindowOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:          "Fabrik",
		Width:          1280,
		Height:         800,
		MinWidth:       540,
		MinHeight:      360,
		URL:            "/",
		Frameless:      true,
		EnableFileDrop: true,
		Windows: application.WindowsWindow{
			// Composition hosting routes WM_NCHITTEST natively through Wails'
			// resizeBorderHitTest and wails-nc-* regions instead of the narrower
			// JS mousemove edge detection that misses the right border.
			WebView2CompositionHosting: true,
		},
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	initPlatformAppIcon()
	appHost := NewApp(nil)
	defer appHost.Shutdown()
	//nolint:errcheck // best-effort: orphan recovery at startup; failures surface when jobs are listed.
	_, _ = appHost.Scheduler.RecoverOrphans()

	notifier := notifications.New()
	services := append(appHost.Services(), application.NewService(notifier))

	webviewDataDir, dataDirErr := canvasapi.WebView2DataDir()
	if dataDirErr != nil {
		webviewDataDir = ""
	}
	app := application.New(application.Options{
		Name:        "Fabrik",
		Description: "Fabrik Desktop GUI — Kanban, Memory, and Code Lookup",
		Icon:        appIcon,
		Services:    services,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: webviewDataDir,
		},
	})

	win := app.Window.NewWithOptions(mainWindowOptions())
	applyPlatformWindowIcon(win, appIcon)
	appHost.BindRuntime(app, win, notifier)

	return app.Run()
}
