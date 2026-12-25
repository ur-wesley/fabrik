//go:build !headless

package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

// mainWindowOptions returns the configuration for the primary Fabrik desktop window.
func mainWindowOptions(hidden bool) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Title:          "Fabrik",
		Width:          1280,
		Height:         800,
		MinWidth:       540,
		MinHeight:      360,
		URL:            "/",
		Hidden:         hidden,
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
	if err := runEntry(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	initPlatformAppIcon()
	// Best-effort install record so `fabrik` CLI commands can find this desktop GUI.
	exe, exeErr := os.Executable()
	if exeErr != nil || strings.TrimSpace(exe) == "" {
		exe = ""
		if abs, err := filepath.Abs(os.Args[0]); err == nil {
			exe = abs
		} else {
			exe = os.Args[0]
		}
	}
	_ = canvasapi.WriteGUIInstallRecord(exe, os.Getenv("APPIMAGE"), GetAppVersion())
	background := hasBackgroundFlag(os.Args[1:])

	appHost := NewApp(nil)
	if background {
		appHost.backgroundMode.Store(true)
	}
	defer appHost.Shutdown()
	dir, dirErr := serverDir()
	bootEngine(dir, dirErr, appHost.acquireEngine, appHost.startEngine, appHost.Share.autoStart)

	notifier := notifications.New()
	// The platform dock service owns the OS dock/taskbar badge; wiring it lets the notifier
	// mirror unread notifications onto the app icon and clear them when everything is marked
	// read. On Windows the Wails dock service is skipped because its startup aborts the app
	// when the shell lacks ITaskbarList3; windowsTaskbarBadgeService handles badges instead.
	dockSvc, dockServices := newPlatformDockService()
	services := append(
		appHost.Services(),
		application.NewService(notifier),
	)
	services = append(services, dockServices...)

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
				if hasBackgroundFlag(data.Args) {
					// A background relaunch (e.g. from the CLI) must not pop the window.
					return
				}
				appHost.showMainWindow()
			},
		},
	})

	win := app.Window.NewWithOptions(mainWindowOptions(background))
	applyPlatformWindowIcon(win, appIcon)
	installPlatformDropTarget(win)
	appHost.BindRuntime(app, win, notifier, newPlatformDockBadgeService(win, dockSvc), appIcon)
	setupTray(app, win, appHost.Share, appIcon, appHost)
	appHost.registerDeepLinks(app, os.Args[1:])

	return app.Run()
}

// hasBackgroundFlag reports whether argv asks the GUI to start hidden in the tray. Unknown Wails/OS flags such as
// -psn_* are ignored.
func hasBackgroundFlag(args []string) bool {
	for _, arg := range args {
		a := strings.TrimSpace(arg)
		switch a {
		case "--background", "--hidden", "-background", "-hidden":
			return true
		}
		for _, name := range []string{"--background=", "--hidden="} {
			if strings.HasPrefix(a, name) {
				v := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(a, name)))
				if v == "" || v == "1" || v == "true" {
					return true
				}
			}
		}
	}
	return false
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
