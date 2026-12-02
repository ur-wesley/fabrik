//go:build windows && !headless

package main

import (
	"sync"
	"syscall"
	"unsafe"

	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

//nolint:gochecknoglobals // Windows lazy DLL handles are process-wide by design; loading once avoids handle leaks.
var (
	shell32                                     = syscall.NewLazyDLL("shell32.dll")
	procSetCurrentProcessExplicitAppUserModelID = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	user32                                      = syscall.NewLazyDLL("user32.dll")
	procSetClassLongPtrW                        = user32.NewProc("SetClassLongPtrW")
)

const (
	gclpHIcon   = -14
	gclpHIconSm = -34
)

func initPlatformAppIcon() {
	idPtr, err := syscall.UTF16PtrFromString(desktop.DefaultAppName)
	if err == nil {
		//nolint:errcheck // best-effort: taskbar identity; failures keep the default icon behavior.
		// Audited: UTF16PtrFromString keeps idPtr alive through the syscall; standard W32 string passing.
		_, _, _ = procSetCurrentProcessExplicitAppUserModelID.Call(uintptr(unsafe.Pointer(idPtr))) //nolint:gosec
	}
}

func applyPlatformWindowIcon(win *application.WebviewWindow, iconBytes []byte) {
	if win == nil {
		return
	}

	var once sync.Once
	apply := func() {
		native := win.NativeWindow()
		if native == nil {
			return
		}
		once.Do(func() {
			hwnd := w32.HWND(native)
			bigIcon, iconErr := w32.CreateLargeHIconFromImage(iconBytes)
			if iconErr != nil {
				bigIcon = 0
			}
			if bigIcon == 0 {
				bigIcon, iconErr = application.NewIconFromResource(w32.GetModuleHandle(""), uint16(3))
				if iconErr != nil {
					bigIcon = 0
				}
			}
			smallIcon, iconErr := w32.CreateSmallHIconFromImage(iconBytes)
			if iconErr != nil {
				smallIcon = 0
			}
			if smallIcon == 0 {
				smallIcon = bigIcon
			}

			if bigIcon != 0 {
				w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_BIG, bigIcon)
				index := gclpHIcon
				//nolint:errcheck // best-effort: class icon slot; WM_SETICON above already applied it.
				_, _, _ = procSetClassLongPtrW.Call(hwnd, uintptr(index), bigIcon)
			}
			if smallIcon != 0 {
				w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_SMALL, smallIcon)
				index := gclpHIconSm
				//nolint:errcheck // best-effort: class icon slot; WM_SETICON above already applied it.
				_, _, _ = procSetClassLongPtrW.Call(hwnd, uintptr(index), smallIcon)
			}
		})
	}

	apply()
	win.OnWindowEvent(events.Common.WindowShow, func(_ *application.WindowEvent) {
		apply()
	})
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(_ *application.WindowEvent) {
		apply()
	})
}
