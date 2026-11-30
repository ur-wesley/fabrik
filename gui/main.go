package main

import (
	"embed"
	"encoding/json"
	"log"
	"strings"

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

func main() {
	initPlatformAppIcon()
	appHost := NewApp(nil)
	defer appHost.Shutdown()
	_, _ = appHost.Scheduler.RecoverOrphans()

	notifier := notifications.New()
	services := append(appHost.Services(), application.NewService(notifier))

	app := application.New(application.Options{
		Name:        "Fabrik",
		Description: "Fabrik Desktop GUI — Kanban, Memory, and Code Lookup",
		Icon:        appIcon,
		Services:    services,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "Fabrik",
		Width:          1280,
		Height:         800,
		MinWidth:       540,
		MinHeight:      360,
		URL:            "/",
		Frameless:      true,
		EnableFileDrop: true,
	})
	applyPlatformWindowIcon(win, appIcon)
	appHost.BindRuntime(app, win, notifier)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
