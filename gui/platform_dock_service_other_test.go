//go:build !windows && !headless

package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

func TestPlatformDockServiceEnabledOnNonWindows(t *testing.T) {
	svc, services := newPlatformDockService()
	if svc == nil {
		t.Fatal("newPlatformDockService() badge service = nil, want Wails dock service")
	}
	if len(services) != 1 {
		t.Fatalf("newPlatformDockService() registered %d Wails services, want 1", len(services))
	}
	if _, ok := services[0].Instance().(*dock.DockService); !ok {
		t.Fatalf("registered service = %T, want *dock.DockService", services[0].Instance())
	}
}
