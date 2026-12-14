//go:build !headless

package main

import (
	"log"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	wailsevents "github.com/wailsapp/wails/v3/pkg/events"
)

// setupTray adds the system tray icon and menu, and makes closing the main
// window hide it while sharing is running. Every quit path exits.
//
// Quit paths (Wails v3.1.0):
//   - Tray "Quit Fabrik" calls app.Quit.
//   - Windows WM_ENDSESSION (logoff, shutdown) and WM_CLOSE on Wails' hidden
//     main-thread window call globalApplication.Quit, which runs destroy.
//   - destroy runs the App.OnShutdown tasks, then calls window.Close() on
//     every window. Window.Close emits WindowClosing, so the hook below sees it.
//
// The quitting flag is set from an OnShutdown task, which runs before those
// window closes. Options.ShouldQuit is only consulted on macOS in v3.1.0, and
// Windows has no WM_QUERYENDSESSION handler, so there is no end-session veto to
// implement here.
//
// Wails APIs used: app.SystemTray.New, SystemTray.SetIcon/SetTooltip/SetMenu/OnClick,
// application.NewMenu, Menu.Add/AddCheckbox/AddSeparator/Update,
// MenuItem.OnClick/SetChecked, application.InvokeAsync, app.OnShutdown, app.Quit,
// WebviewWindow.RegisterHook with events.Common.WindowClosing,
// WindowEvent.Cancel, WebviewWindow.Show/Hide/Focus/UnMinimise.
func setupTray(app *application.App, win *application.WebviewWindow, share *ShareService, icon []byte, host *App) {
	var quitting atomic.Bool
	app.OnShutdown(func() { quitting.Store(true) })

	showWindow := func() {
		if host != nil {
			host.backgroundMode.Store(false)
		}
		win.UnMinimise()
		win.Show()
		win.Focus()
	}

	menu := application.NewMenu()
	menu.Add("Open Fabrik").OnClick(func(*application.Context) {
		showWindow()
	})
	// The checkbox toggles itself on click; the state listener resyncs it
	// with the real server state, which also covers failed toggles.
	shareItem := menu.AddCheckbox("Share this machine", share.running())
	shareItem.OnClick(func(*application.Context) {
		if _, err := share.SetSharing(!share.running(), ""); err != nil {
			log.Printf("tray: share this machine: %v", err)
		}
	})
	menu.AddSeparator()
	menu.Add("Quit Fabrik").OnClick(func(*application.Context) {
		quitting.Store(true)
		app.Quit()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(icon)
	tray.SetTooltip("Fabrik")
	tray.SetMenu(menu)
	tray.OnClick(showWindow)

	// Listeners run on the goroutine that changed the state, so menu updates
	// are marshalled onto the main thread.
	share.onChange(func(st ShareState) {
		application.InvokeAsync(func() {
			shareItem.SetChecked(st.Running)
			menu.Update()
		})
	})

	win.RegisterHook(wailsevents.Common.WindowClosing, func(ev *application.WindowEvent) {
		if quitting.Load() {
			return
		}
		// Keep the app alive in the tray while sharing is running or after a background launch.
		if !share.running() && (host == nil || !host.backgroundMode.Load()) {
			return
		}
		win.Hide()
		ev.Cancel()
	})
}
