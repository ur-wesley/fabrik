//go:build windows && !headless

package main

import (
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// newPlatformDockService returns the OS dock/taskbar badge backend and the Wails
// services that must be registered for it. On Windows the Wails dock service is
// deliberately not registered: its Startup calls w32.NewTaskbarList3() and
// aborts the whole app when ITaskbarList3 is unavailable. windowsTaskbarBadgeService
// owns taskbar badges directly instead and degrades gracefully in that case.
func newPlatformDockService() (desktop.DockBadgeService, []application.Service) {
	return nil, nil
}
