//go:build !headless

package main

import (
	"embed"
	"log"
	"os"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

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
	dir, dirErr := serverDir()
	bootEngine(dir, dirErr, appHost.acquireEngine, appHost.startEngine, appHost.Share.autoStart)

	notifier := notifications.New()
	// The dock service owns the OS dock/taskbar badge; registering it lets the notifier mirror
	// unread notifications onto the app icon and clear them when everything is marked read.
	dockSvc := dock.New()
	services := append(
		appHost.Services(),
		application.NewService(notifier),
		application.NewService(dockSvc),
	)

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
			Handler: application.AssetFileServerFS(newEmbeddedAssetFS(assets)),
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: webviewDataDir,
		},
		// A second launch (for example from a fabrik:// link) hands its arguments to this instance and exits.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: singleInstanceID,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				if link, ok := extractDeepLink(data.Args); ok {
					appHost.handleDeepLink(link)
					return
				}
				appHost.showMainWindow()
			},
		},
	})

	win := app.Window.NewWithOptions(mainWindowOptions())
	applyPlatformWindowIcon(win, appIcon)
	installPlatformDropTarget(win)
	appHost.BindRuntime(app, win, notifier, newPlatformDockBadgeService(win, dockSvc), appIcon)
	setupTray(app, win, appHost.Share, appIcon)
	appHost.registerDeepLinks(app, os.Args[1:])

	return app.Run()
}

// bootEngine starts the engine when this GUI may own it. Without a server directory there is no
// engine lock, so the engine still starts (fail-open, as before sharing existed) but the GUI
// skips sharing. With a directory, the engine starts and sharing resumes only when the lock is
// taken.
func bootEngine(dir string, dirErr error, acquire func(string) bool, startEngine, autoStart func()) {
	if dirErr != nil {
		log.Printf("degraded mode: no engine lock or sharing: %v", dirErr)
		startEngine()
		return
	}
	if acquire(dir) {
		startEngine()
		autoStart()
	}
}
