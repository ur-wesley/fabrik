//go:build windows && !headless

package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/wailsapp/wails/v3/pkg/application"
	wailsevents "github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

// windowsTaskbarBadgeService renders clean, DPI-aware taskbar overlay badges on
// the explicit main window HWND. Wails v3's dock service uses
// app.Window.Current(), which returns nil while the window is unfocused or
// hidden in the tray, so badges silently stopped updating. Holding the window
// reference also lets us re-apply on show/runtime-ready/DPI-change and destroy
// every HICON we create.
var (
	// newTaskbarList3 is a package variable so tests can simulate shells where
	// ITaskbarList3.HrInit fails with E_NOTIMPL.
	newTaskbarList3 = w32.NewTaskbarList3

	errTaskbarUnavailable = errors.New("taskbar badge: taskbar list unavailable")
)

type windowsTaskbarBadgeService struct {
	win *application.WebviewWindow

	mu                 sync.Mutex
	taskbar            *w32.ITaskbarList3
	taskbarUnavailable bool
	icon               w32.HICON
	lastText           string
	lastSize           int
	applied            bool
	pending            string
	ready              bool
	closed             bool
}

// newPlatformDockBadgeService replaces the Windows dock badge backend with one
// bound to win's HWND; every other platform keeps the Wails dock service.
func newPlatformDockBadgeService(win *application.WebviewWindow, dockSvc desktop.DockBadgeService) desktop.DockBadgeService {
	if win == nil {
		return dockSvc
	}
	svc := &windowsTaskbarBadgeService{win: win, lastSize: -1}
	win.OnWindowEvent(wailsevents.Common.WindowRuntimeReady, func(_ *application.WindowEvent) {
		svc.markReady()
	})
	win.OnWindowEvent(wailsevents.Common.WindowShow, func(_ *application.WindowEvent) {
		svc.markReady()
	})
	win.OnWindowEvent(wailsevents.Common.WindowDPIChanged, func(_ *application.WindowEvent) {
		svc.reapply()
	})
	win.OnWindowEvent(wailsevents.Common.WindowClosing, func(_ *application.WindowEvent) {
		svc.release()
	})
	return svc
}

// SetBadge renders label at the current window DPI and applies it to the
// taskbar. Empty labels clear the overlay. Before the window runtime is ready
// the label is parked and applied on WindowRuntimeReady/WindowShow.
func (s *windowsTaskbarBadgeService) SetBadge(label string) error {
	label = strings.TrimSpace(label)

	s.mu.Lock()
	s.pending = label
	ready := s.ready && !s.closed
	s.mu.Unlock()

	if !ready {
		return nil
	}
	return s.apply()
}

// RemoveBadge clears the taskbar overlay and destroys the cached HICON.
func (s *windowsTaskbarBadgeService) RemoveBadge() error {
	s.mu.Lock()
	s.pending = ""
	s.applied = false
	ready := s.ready && !s.closed
	s.mu.Unlock()

	if !ready {
		return nil
	}
	return s.apply()
}

// markReady flips the runtime-ready gate and flushes any parked badge. The
// window may have been hidden in the tray, so a cached overlay is not trusted:
// the badge is repainted even when the label did not change.
func (s *windowsTaskbarBadgeService) markReady() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.ready = true
	s.applied = false
	s.lastText = ""
	s.lastSize = -1
	s.mu.Unlock()
	//nolint:errcheck // best-effort: a missing taskbar must never break notifications.
	_ = s.apply()
}

// reapply forces a repaint after the taskbar button is recreated or the window
// scaling changes.
func (s *windowsTaskbarBadgeService) reapply() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.applied = false
	s.lastText = ""
	s.lastSize = -1
	s.mu.Unlock()
	//nolint:errcheck // best-effort: a missing taskbar must never break notifications.
	_ = s.apply()
}

// release clears the overlay, releases the taskbar COM object, and destroys the
// cached icon so shutdown leaks no GDI handles.
func (s *windowsTaskbarBadgeService) release() {
	s.mu.Lock()
	s.closed = true
	s.ready = false
	s.mu.Unlock()

	application.InvokeSync(func() {
		s.mu.Lock()
		taskbar := s.taskbar
		icon := s.icon
		hwnd := s.hwnd()
		s.taskbar = nil
		s.icon = 0
		s.lastText = ""
		s.lastSize = -1
		s.applied = false
		s.mu.Unlock()

		if taskbar != nil {
			if hwnd != 0 && icon != 0 {
				//nolint:errcheck // best-effort: the window is closing anyway.
				_ = taskbar.SetOverlayIcon(hwnd, 0, nil)
			}
			taskbar.Release()
		}
		if icon != 0 {
			w32.DestroyIcon(icon)
		}
	})
}

// apply marshals the badge update onto the Wails main thread, where COM is
// initialized and the taskbar object is safe to call.
func (s *windowsTaskbarBadgeService) apply() error {
	return application.InvokeSyncWithError(s.applyOnMain)
}

// applyOnMain runs on the Wails main thread. It deduplicates identical
// (label, icon size) updates and swaps icons without leaking handles.
func (s *windowsTaskbarBadgeService) applyOnMain() error {
	hwnd := s.hwnd()
	if hwnd == 0 {
		return nil
	}
	size := taskbarBadgeIconSize(hwnd)

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	label := formatTaskbarBadgeLabel(s.pending, size)
	if s.applied && label == s.lastText && size == s.lastSize {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()

	taskbar, err := s.ensureTaskbar()
	if err != nil {
		// Unavailable taskbar APIs (for example E_NOTIMPL from
		// ITaskbarList3.HrInit) are expected on some shells; badge updates are
		// best-effort, so degrade to a no-op instead of failing notifications.
		return nil
	}

	if label == "" {
		return s.clearOnMain(taskbar, hwnd, size)
	}

	img := renderTaskbarBadge(label, size)
	if img == nil {
		return s.clearOnMain(taskbar, hwnd, size)
	}
	icon, err := createTaskbarOverlayIcon(img)
	if err != nil {
		return err
	}
	if err := taskbar.SetOverlayIcon(hwnd, icon, nil); err != nil {
		w32.DestroyIcon(icon)
		return err
	}

	s.mu.Lock()
	previous := s.icon
	s.icon = icon
	s.lastText = label
	s.lastSize = size
	s.applied = true
	s.mu.Unlock()

	if previous != 0 {
		w32.DestroyIcon(previous)
	}
	return nil
}

// clearOnMain removes the overlay icon and destroys the cached HICON.
func (s *windowsTaskbarBadgeService) clearOnMain(taskbar *w32.ITaskbarList3, hwnd w32.HWND, size int) error {
	if err := taskbar.SetOverlayIcon(hwnd, 0, nil); err != nil {
		return err
	}

	s.mu.Lock()
	previous := s.icon
	s.icon = 0
	s.lastText = ""
	s.lastSize = size
	s.applied = true
	s.mu.Unlock()

	if previous != 0 {
		w32.DestroyIcon(previous)
	}
	return nil
}

// ensureTaskbar lazily creates the ITaskbarList3 instance on the main thread.
// A failure (such as E_NOTIMPL from HrInit) is cached so badge updates never
// retry COM initialization on every notification sync.
func (s *windowsTaskbarBadgeService) ensureTaskbar() (*w32.ITaskbarList3, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taskbarUnavailable {
		return nil, errTaskbarUnavailable
	}
	if s.taskbar != nil {
		return s.taskbar, nil
	}
	taskbar, err := newTaskbarList3()
	if err != nil {
		s.taskbarUnavailable = true
		return nil, err
	}
	s.taskbar = taskbar
	return taskbar, nil
}

// hwnd returns the main window handle without going through app.Window.Current().
func (s *windowsTaskbarBadgeService) hwnd() w32.HWND {
	if s.win == nil {
		return 0
	}
	native := s.win.NativeWindow()
	if native == nil {
		return 0
	}
	return w32.HWND(native)
}

// taskbarBadgeIconSize returns the small-icon size Windows uses for this window,
// so SetOverlayIcon performs zero rescaling.
func taskbarBadgeIconSize(hwnd w32.HWND) int {
	dpi := int(w32.GetDpiForWindow(hwnd))
	size := badgeSizeForDPI(dpi)
	if w32.HasGetSystemMetricsForDpiFunc() {
		if metric := w32.GetSystemMetricsForDpi(w32.SM_CXSMICON, uint(dpi)); metric > 0 {
			size = metric
		}
	} else if metric := w32.GetSystemMetrics(w32.SM_CXSMICON); metric > 0 {
		size = metric
	}
	return clampBadgeSize(size)
}

// createTaskbarOverlayIcon encodes the exact-size RGBA badge as PNG and creates
// a native HICON from it. PNG resources keep 32-bit alpha, so antialiased edges
// and corners stay transparent instead of getting a black matte.
func createTaskbarOverlayIcon(img *image.RGBA) (w32.HICON, error) {
	if img == nil {
		return 0, errors.New("taskbar badge: nil image")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return 0, err
	}
	data := buf.Bytes()
	if len(data) == 0 {
		return 0, errors.New("taskbar badge: empty icon data")
	}
	bounds := img.Bounds()
	handle, err := w32.CreateIconFromResourceEx(
		uintptr(unsafe.Pointer(&data[0])),
		uint32(len(data)),
		true,
		0x00030000, // version: icon resource
		bounds.Dx(),
		bounds.Dy(),
		0, // LR_DEFAULTCOLOR: honour the exact size, never rescale
	)
	runtime.KeepAlive(data)
	if err != nil {
		return 0, err
	}
	if handle == 0 {
		return 0, errors.New("taskbar badge: CreateIconFromResourceEx returned no icon")
	}
	return w32.HICON(handle), nil
}
