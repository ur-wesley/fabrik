//go:build windows

package main

import (
	"sync"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
)

var (
	shell32                                    = syscall.NewLazyDLL("shell32.dll")
	procSetCurrentProcessExplicitAppUserModelID = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	user32                                     = syscall.NewLazyDLL("user32.dll")
	procSetClassLongPtrW                       = user32.NewProc("SetClassLongPtrW")
)

const (
	gclpHIcon   = -14
	gclpHIconSm = -34
)

func initPlatformAppIcon() {
	idPtr, err := syscall.UTF16PtrFromString("io.fabrik.gui.desktop")
	if err == nil {
		_, _, _ = procSetCurrentProcessExplicitAppUserModelID.Call(uintptr(unsafe.Pointer(idPtr)))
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
			hwnd := w32.HWND(uintptr(native))
			bigIcon, _ := w32.CreateLargeHIconFromImage(iconBytes)
			if bigIcon == 0 {
				bigIcon, _ = application.NewIconFromResource(w32.GetModuleHandle(""), uint16(3))
			}
			smallIcon, _ := w32.CreateSmallHIconFromImage(iconBytes)
			if smallIcon == 0 {
				smallIcon = bigIcon
			}

			if bigIcon != 0 {
				w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_BIG, uintptr(bigIcon))
				index := gclpHIcon
				_, _, _ = procSetClassLongPtrW.Call(hwnd, uintptr(index), uintptr(bigIcon))
			}
			if smallIcon != 0 {
				w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_SMALL, uintptr(smallIcon))
				index := gclpHIconSm
				_, _, _ = procSetClassLongPtrW.Call(hwnd, uintptr(index), uintptr(smallIcon))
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
