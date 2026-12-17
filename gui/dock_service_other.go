//go:build !windows && !headless

package main

import (
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

// newPlatformDockService returns Wails' dock service on non-Windows platforms,
// where it owns the OS dock badge and its startup is a no-op.
func newPlatformDockService() (desktop.DockBadgeService, []application.Service) {
	svc := dock.New()
	return svc, []application.Service{application.NewService(svc)}
}
