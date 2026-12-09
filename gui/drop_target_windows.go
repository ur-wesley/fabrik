//go:build windows && !headless

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// Windows OLE IDropTarget for the Quick Reach Dropzone.
//
// WebView2 composition hosting uses ICoreWebView2CompositionController without a
// child HWND and does not call OleInitialize/RegisterDragDrop on the parent
// HWND, so external Explorer/desktop drags never reach DOM events. This file
// registers a pure-Go IDropTarget on the top-level HWND and forwards
// enter/over/leave/drop to window.__fabrikNativeDrag(phase, physX, physY, items).

var (
	modOle32               = syscall.NewLazyDLL("ole32.dll")
	procOleInitialize      = modOle32.NewProc("OleInitialize")
	procRegisterDragDrop   = modOle32.NewProc("RegisterDragDrop")
	procRevokeDragDrop     = modOle32.NewProc("RevokeDragDrop")
	procReleaseStgMedium   = modOle32.NewProc("ReleaseStgMedium")
	iidDropTargetGUID      = w32.NewGUID("{00000122-0000-0000-C000-000000000046}")
	dropVtblOnce           sync.Once
	globalDropVtbl         *dropTargetVtbl
	dropMu                 sync.Mutex
	registeredDropHWND     = map[w32.HWND]bool{}
	liveDropTargets        = map[w32.HWND]*fabrikDropTarget{}
	liveDropTargetsByPtr   = map[uintptr]*fabrikDropTarget{}
)

const (
	dropEffectNone    uint32 = 0
	dropEffectCopy    uint32 = 1
	dvaspectContent   uint32 = 1
	hresultOK                = 0
	hresultNoInterface       = 0x80004002
)

type dropTargetVtbl struct {
	queryInterface uintptr
	addRef         uintptr
	release        uintptr
	dragEnter      uintptr
	dragOver       uintptr
	dragLeave      uintptr
	drop           uintptr
}

// fabrikDropTarget is the COM object. It must start with the vtable pointer.
type fabrikDropTarget struct {
	vtbl     *dropTargetVtbl
	refCount int32
	hwnd     w32.HWND
	win      *application.WebviewWindow
	pinner   runtime.Pinner
	mu       sync.Mutex
	accepted bool
	lastOver time.Time
	lastX    int
	lastY    int
}

func (t *fabrikDropTarget) selfPtr() uintptr {
	return uintptr(unsafe.Pointer(t))
}

func getDropVtbl() *dropTargetVtbl {
	dropVtblOnce.Do(func() {
		globalDropVtbl = &dropTargetVtbl{
			queryInterface: syscall.NewCallback(dropTargetQueryInterface),
			addRef:         syscall.NewCallback(dropTargetAddRef),
			release:        syscall.NewCallback(dropTargetRelease),
			dragEnter:      syscall.NewCallback(dropTargetDragEnter),
			dragOver:       syscall.NewCallback(dropTargetDragOver),
			dragLeave:      syscall.NewCallback(dropTargetDragLeave),
			drop:           syscall.NewCallback(dropTargetDrop),
		}
	})
	return globalDropVtbl
}

func lookupDropTarget(this uintptr) *fabrikDropTarget {
	dropMu.Lock()
	defer dropMu.Unlock()
	if t, ok := liveDropTargetsByPtr[this]; ok {
		return t
	}
	return nil
}

// unpackPointL splits a packed POINTL (low DWORD = x, high DWORD = y).
func unpackPointL(pt uintptr) (int32, int32) {
	x := int32(uint32(pt))
	y := int32(uint32(pt >> 32))
	return x, y
}

// isDropURL reports whether s is a URL we preserve verbatim.
func isDropURL(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:")
}

// extractDropTextLines keeps valid http://, https://, mailto: URLs or existing
// filesystem paths, dropping prose lines.
func extractDropTextLines(s string) []string {
	// Normalize line endings, then split.
	normalized := strings.ReplaceAll(s, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	var out []string
	for _, line := range strings.Split(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		// Strip surrounding quotes for the existence probe, but keep the
		// unquoted form when it is what exists on disk.
		candidate := strings.Trim(trimmed, `"'`)
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if isDropURL(candidate) {
			out = append(out, candidate)
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			out = append(out, candidate)
			continue
		}
	}
	return out
}

// shouldThrottleDragOver reports whether a DragOver notification should be
// suppressed: only when <30ms elapsed AND movement is <4px.
func shouldThrottleDragOver(last time.Time, lastX, lastY int, now time.Time, x, y int) bool {
	if last.IsZero() {
		return false
	}
	if now.Sub(last) >= 30*time.Millisecond {
		return false
	}
	dx := x - lastX
	if dx < 0 {
		dx = -dx
	}
	dy := y - lastY
	if dy < 0 {
		dy = -dy
	}
	if dx >= 4 || dy >= 4 {
		return false
	}
	return true
}

func newDropFormatEtc(cf uint16) w32.FORMATETC {
	return w32.FORMATETC{
		CfFormat: cf,
		DwAspect: dvaspectContent,
		Lindex:   -1,
		Tymed:    w32.TYMED_HGLOBAL,
	}
}

func comQueryGetData(dataObj *w32.IDataObject, fmtETC *w32.FORMATETC) bool {
	if dataObj == nil || dataObj.Vtbl == nil {
		return false
	}
	hr, _, _ := dataObj.Vtbl.QueryGetData.Call(
		uintptr(unsafe.Pointer(dataObj)),
		uintptr(unsafe.Pointer(fmtETC)),
	)
	return uint32(hr) == hresultOK
}

func comGetData(dataObj *w32.IDataObject, fmtETC *w32.FORMATETC, medium *w32.STGMEDIUM) bool {
	if dataObj == nil || dataObj.Vtbl == nil {
		return false
	}
	hr, _, _ := dataObj.Vtbl.GetData.Call(
		uintptr(unsafe.Pointer(dataObj)),
		uintptr(unsafe.Pointer(fmtETC)),
		uintptr(unsafe.Pointer(medium)),
	)
	return uint32(hr) == hresultOK
}

func dropDataSupported(dataObj *w32.IDataObject) bool {
	if dataObj == nil {
		return false
	}
	for _, cf := range []uint16{w32.CF_HDROP, w32.CF_UNICODETEXT} {
		fmtETC := newDropFormatEtc(cf)
		if comQueryGetData(dataObj, &fmtETC) {
			return true
		}
	}
	return false
}

func releaseStgMedium(medium *w32.STGMEDIUM) {
	if medium == nil {
		return
	}
	//nolint:errcheck // best-effort: releasing the medium must not fail the drop.
	_, _, _ = procReleaseStgMedium.Call(uintptr(unsafe.Pointer(medium)))
}

func extractHDropFiles(dataObj *w32.IDataObject) []string {
	if dataObj == nil {
		return nil
	}
	fmtETC := newDropFormatEtc(w32.CF_HDROP)
	var medium w32.STGMEDIUM
	if !comGetData(dataObj, &fmtETC, &medium) {
		return nil
	}
	defer releaseStgMedium(&medium)
	if medium.Tymed != w32.TYMED_HGLOBAL {
		return nil
	}
	hdrop := w32.HDROP(medium.Union)
	_, count := w32.DragQueryFile(hdrop, 0xFFFFFFFF)
	var out []string
	for i := uint(0); i < count; i++ {
		name, _ := w32.DragQueryFile(hdrop, i)
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

func extractUnicodeTextItems(dataObj *w32.IDataObject) []string {
	if dataObj == nil {
		return nil
	}
	fmtETC := newDropFormatEtc(w32.CF_UNICODETEXT)
	var medium w32.STGMEDIUM
	if !comGetData(dataObj, &fmtETC, &medium) {
		return nil
	}
	defer releaseStgMedium(&medium)
	if medium.Tymed != w32.TYMED_HGLOBAL {
		return nil
	}
	hmem := w32.HGLOBAL(medium.Union)
	ptr := w32.GlobalLock(hmem)
	if ptr == nil {
		return nil
	}
	defer w32.GlobalUnlock(hmem)
	s := windows.UTF16PtrToString((*uint16)(ptr))
	return extractDropTextLines(s)
}

func extractDropItems(dataObj *w32.IDataObject) []string {
	if files := extractHDropFiles(dataObj); len(files) > 0 {
		return files
	}
	return extractUnicodeTextItems(dataObj)
}

func clientCoords(hwnd w32.HWND, x, y int32) (int, int) {
	cx, cy, ok := w32.ScreenToClient(hwnd, int(x), int(y))
	if !ok {
		return int(x), int(y)
	}
	return cx, cy
}

// COM callbacks (syscall.NewCallback, scalar uintptr args).

func dropTargetQueryInterface(this unsafe.Pointer, riid *w32.GUID, ppvObject *uintptr) uintptr {
	if ppvObject == nil {
		return uintptr(hresultNoInterface)
	}
	if riid == nil {
		*ppvObject = 0
		return uintptr(hresultNoInterface)
	}
	matched := w32.IsEqualGUID(riid, w32.IID_IUnknown)
	if !matched && iidDropTargetGUID != nil {
		matched = w32.IsEqualGUID(riid, iidDropTargetGUID)
	}
	if !matched {
		*ppvObject = 0
		return uintptr(hresultNoInterface)
	}
	dropTargetAddRef(this)
	*ppvObject = uintptr(this)
	return uintptr(hresultOK)
}

func dropTargetAddRef(this unsafe.Pointer) uintptr {
	t := lookupDropTarget(uintptr(this))
	if t == nil {
		return 1
	}
	v := atomic.AddInt32(&t.refCount, 1)
	return uintptr(v)
}

func dropTargetRelease(this unsafe.Pointer) uintptr {
	t := lookupDropTarget(uintptr(this))
	if t == nil {
		return 0
	}
	v := atomic.AddInt32(&t.refCount, -1)
	return uintptr(v)
}

func dropTargetDragEnter(this unsafe.Pointer, dataObj *w32.IDataObject, grfKeyState uintptr, pt uintptr, pdwEffect *uint32) uintptr {
	if pdwEffect == nil {
		return uintptr(hresultOK)
	}
	t := lookupDropTarget(uintptr(this))
	if t == nil || dataObj == nil {
		*pdwEffect = dropEffectNone
		return uintptr(hresultOK)
	}
	supported := dropDataSupported(dataObj)
	x, y := unpackPointL(pt)
	cx, cy := clientCoords(t.hwnd, x, y)
	t.mu.Lock()
	t.accepted = supported
	t.mu.Unlock()
	if supported {
		*pdwEffect = dropEffectCopy
	} else {
		*pdwEffect = dropEffectNone
	}
	if supported && t.win != nil {
		t.mu.Lock()
		t.lastOver = time.Now()
		t.lastX, t.lastY = cx, cy
		t.mu.Unlock()
		js := fmt.Sprintf(`window.__fabrikNativeDrag && window.__fabrikNativeDrag("enter", %d, %d);`, cx, cy)
		t.win.ExecJS(js)
	}
	return uintptr(hresultOK)
}

func dropTargetDragOver(this unsafe.Pointer, grfKeyState uintptr, pt uintptr, pdwEffect *uint32) uintptr {
	if pdwEffect == nil {
		return uintptr(hresultOK)
	}
	t := lookupDropTarget(uintptr(this))
	if t == nil {
		*pdwEffect = dropEffectNone
		return uintptr(hresultOK)
	}
	t.mu.Lock()
	accepted := t.accepted
	last := t.lastOver
	lx, ly := t.lastX, t.lastY
	t.mu.Unlock()
	x, y := unpackPointL(pt)
	cx, cy := clientCoords(t.hwnd, x, y)
	if !accepted {
		*pdwEffect = dropEffectNone
		return uintptr(hresultOK)
	}
	*pdwEffect = dropEffectCopy
	now := time.Now()
	if shouldThrottleDragOver(last, lx, ly, now, cx, cy) {
		return uintptr(hresultOK)
	}
	t.mu.Lock()
	t.lastOver = now
	t.lastX, t.lastY = cx, cy
	t.mu.Unlock()
	if t.win != nil {
		js := fmt.Sprintf(`window.__fabrikNativeDrag && window.__fabrikNativeDrag("over", %d, %d);`, cx, cy)
		t.win.ExecJS(js)
	}
	return uintptr(hresultOK)
}

func dropTargetDragLeave(this unsafe.Pointer) uintptr {
	t := lookupDropTarget(uintptr(this))
	if t != nil {
		t.mu.Lock()
		t.accepted = false
		t.mu.Unlock()
		if t.win != nil {
			t.win.ExecJS(`window.__fabrikNativeDrag && window.__fabrikNativeDrag("leave", 0, 0);`)
		}
	}
	return uintptr(hresultOK)
}

func dropTargetDrop(this unsafe.Pointer, dataObj *w32.IDataObject, grfKeyState uintptr, pt uintptr, pdwEffect *uint32) uintptr {
	t := lookupDropTarget(uintptr(this))
	var items []string
	if t != nil && dataObj != nil {
		items = extractDropItems(dataObj)
	}
	if items == nil {
		items = []string{}
	}
	var cx, cy int
	if t != nil {
		x, y := unpackPointL(pt)
		cx, cy = clientCoords(t.hwnd, x, y)
	}
	if pdwEffect != nil {
		if len(items) > 0 {
			*pdwEffect = dropEffectCopy
		} else {
			*pdwEffect = dropEffectNone
		}
	}
	if t != nil {
		t.mu.Lock()
		t.accepted = false
		t.lastOver = time.Time{}
		t.mu.Unlock()
		if t.win != nil {
			payload, _ := json.Marshal(items)
			js := fmt.Sprintf(`(function(items,x,y){if(window.__fabrikNativeDrag){window.__fabrikNativeDrag("drop",x,y,items);}else if(window._wails&&window._wails.handlePlatformFileDrop){var s=window.devicePixelRatio||1;window._wails.handlePlatformFileDrop(items,Math.round(x/s),Math.round(y/s));}})(%s, %d, %d);`, string(payload), cx, cy)
			t.win.ExecJS(js)
		}
	}
	return uintptr(hresultOK)
}

func oleInitializeOnce() {
	// Allow S_OK (0) and S_FALSE (1): COM already initialized on this thread.
	//nolint:errcheck // best-effort: drag-drop still attempted when OleInitialize reports AlreadyInitialized.
	ret, _, _ := procOleInitialize.Call(0)
	_ = ret
}

func registerDragDropHWND(hwnd w32.HWND, target *fabrikDropTarget) error {
	hr, _, _ := procRegisterDragDrop.Call(uintptr(hwnd), target.selfPtr())
	if hr != uintptr(hresultOK) {
		return syscall.Errno(hr)
	}
	return nil
}

func revokeDragDropHWND(hwnd w32.HWND) error {
	hr, _, _ := procRevokeDragDrop.Call(uintptr(hwnd))
	if hr != uintptr(hresultOK) {
		return syscall.Errno(hr)
	}
	return nil
}

func installPlatformDropTarget(win *application.WebviewWindow) {
	if win == nil {
		return
	}
	tryRegister := func() {
		native := win.NativeWindow()
		if native == nil {
			return
		}
		hwnd := w32.HWND(native)
		if hwnd == 0 {
			return
		}
		dropMu.Lock()
		if registeredDropHWND[hwnd] {
			dropMu.Unlock()
			return
		}
		dropMu.Unlock()
		application.InvokeSync(func() {
			dropMu.Lock()
			if registeredDropHWND[hwnd] {
				dropMu.Unlock()
				return
			}
			dropMu.Unlock()
			oleInitializeOnce()
			vtbl := getDropVtbl()
			target := &fabrikDropTarget{
				vtbl:     vtbl,
				refCount: 1,
				hwnd:     hwnd,
				win:      win,
			}
			target.pinner.Pin(vtbl)
			target.pinner.Pin(target)
			if err := registerDragDropHWND(hwnd, target); err != nil {
				target.pinner.Unpin()
				return
			}
			dropMu.Lock()
			registeredDropHWND[hwnd] = true
			liveDropTargets[hwnd] = target
			liveDropTargetsByPtr[target.selfPtr()] = target
			dropMu.Unlock()
		})
	}
	revoke := func() {
		native := win.NativeWindow()
		if native == nil {
			return
		}
		hwnd := w32.HWND(native)
		if hwnd == 0 {
			return
		}
		dropMu.Lock()
		if !registeredDropHWND[hwnd] {
			dropMu.Unlock()
			return
		}
		dropMu.Unlock()
		application.InvokeSync(func() {
			//nolint:errcheck // best-effort: window is closing; nothing to report.
			_ = revokeDragDropHWND(hwnd)
			dropMu.Lock()
			if t, ok := liveDropTargets[hwnd]; ok {
				delete(liveDropTargetsByPtr, t.selfPtr())
				delete(liveDropTargets, hwnd)
				t.pinner.Unpin()
			}
			delete(registeredDropHWND, hwnd)
			dropMu.Unlock()
		})
	}
	win.OnWindowEvent(events.Common.WindowShow, func(_ *application.WindowEvent) {
		tryRegister()
	})
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(_ *application.WindowEvent) {
		tryRegister()
	})
	win.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(_ *application.WindowEvent) {
		tryRegister()
	})
	win.OnWindowEvent(events.Common.WindowClosing, func(_ *application.WindowEvent) {
		revoke()
	})
	tryRegister()
}
