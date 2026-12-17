//go:build windows && !headless

package main

import (
	"errors"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

func TestPlatformDockServiceDisabledOnWindows(t *testing.T) {
	svc, services := newPlatformDockService()
	if svc != nil {
		t.Fatalf("newPlatformDockService() badge service = %T, want nil on Windows", svc)
	}
	if len(services) != 0 {
		t.Fatalf("newPlatformDockService() registered %d Wails services, want 0 on Windows", len(services))
	}
}

func TestWindowsTaskbarBadgeServiceDegradesWhenTaskbarListUnavailable(t *testing.T) {
	original := newTaskbarList3
	defer func() { newTaskbarList3 = original }()

	calls := 0
	newTaskbarList3 = func() (*w32.ITaskbarList3, error) {
		calls++
		return nil, errors.New("E_NOTIMPL")
	}

	svc := &windowsTaskbarBadgeService{lastSize: -1}
	if _, err := svc.ensureTaskbar(); err == nil {
		t.Fatal("first ensureTaskbar() = nil error, want failure")
	}
	if svc.taskbar != nil {
		t.Fatalf("taskbar = %v, want nil after failed init", svc.taskbar)
	}
	if !svc.taskbarUnavailable {
		t.Fatal("taskbarUnavailable = false, want true after failed init")
	}

	if _, err := svc.ensureTaskbar(); err == nil {
		t.Fatal("second ensureTaskbar() = nil error, want cached failure")
	}
	if calls != 1 {
		t.Fatalf("NewTaskbarList3 called %d times, want 1 (no retry loop)", calls)
	}
}
