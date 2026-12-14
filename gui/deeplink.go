//go:build !headless

package main

import (
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	wailsevents "github.com/wailsapp/wails/v3/pkg/events"
)

const (
	// singleInstanceID is the Wails single-instance lock name. A second launch with a fabrik:// link hands the link
	// to this process instead of starting a second app.
	singleInstanceID = "io.fabrik.gui"
	// deepLinkScheme is the custom URL scheme this app registers (NSIS, Info.plist, desktop file).
	deepLinkScheme = "fabrik"
	// maxDeepLinkLen bounds a link. A longer argument is not a link we accept.
	maxDeepLinkLen = 2048
	// deepLinkDedupe is how long an identical link is treated as a repeat of the one already handled.
	deepLinkDedupe = 2 * time.Second
	// deepLinkOpenEvent is emitted to the frontend for each accepted link.
	deepLinkOpenEvent = "deeplink:open"
)

// deepLinkOpenPayload is the deeplink:open event body.
type deepLinkOpenPayload struct {
	URL string `json:"url"`
}

// extractDeepLink returns the first argument that is a fabrik:// link. The scheme matches case-insensitively and
// surrounding whitespace is trimmed. A link over maxDeepLinkLen is skipped and the scan continues.
func extractDeepLink(args []string) (string, bool) {
	prefix := deepLinkScheme + "://"
	for _, arg := range args {
		link := strings.TrimSpace(arg)
		if len(link) < len(prefix) || !strings.EqualFold(link[:len(prefix)], prefix) {
			continue
		}
		if len(link) > maxDeepLinkLen {
			continue
		}
		return link, true
	}
	return "", false
}

// deepLinkQueue delivers each accepted link exactly once. Before the frontend takes the queue (takeReady), a link is
// only queued and read back by takeReady. After that, a link is only emitted live as deeplink:open. An identical
// link within deepLinkDedupe of the last one is dropped. Nothing is both queued and emitted.
type deepLinkQueue struct {
	mu      sync.Mutex
	ready   bool
	pending []string
	lastRaw string
	lastAt  time.Time
	now     func() time.Time
	// focus shows and focuses the main window. Nil until the window is bound.
	focus func()
}

func newDeepLinkQueue() *deepLinkQueue {
	return &deepLinkQueue{now: time.Now}
}

// accept records raw. fresh is false for a repeat within the dedupe window. emitNow is true when the frontend is
// ready, in which case the caller emits the link live instead of leaving it queued.
func (q *deepLinkQueue) accept(raw string) (fresh, emitNow bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := q.now()
	if raw == q.lastRaw && now.Sub(q.lastAt) < deepLinkDedupe {
		return false, false
	}
	q.lastRaw, q.lastAt = raw, now
	if q.ready {
		return true, true
	}
	q.pending = append(q.pending, raw)
	return true, false
}

// takeReady returns the queued links in arrival order and clears the queue. The first call marks the frontend ready.
func (q *deepLinkQueue) takeReady() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.ready = true
	out := q.pending
	q.pending = nil
	if out == nil {
		out = []string{}
	}
	return out
}

// handleDeepLink shows the main window and delivers raw to the frontend: queued before it is ready, emitted after.
// The frontend pairs nothing by itself: a pair link only opens the add form, and the user clicks Pair. A nil queue
// (an App built without one) has no ready state to wait for, so the link is emitted directly.
func (a *App) handleDeepLink(raw string) {
	a.showMainWindow()
	emitNow := true
	if a.deepLinks != nil {
		var fresh bool
		fresh, emitNow = a.deepLinks.accept(raw)
		if !fresh {
			return
		}
	}
	if emitNow && a.emit != nil {
		a.emit.Emit(deepLinkOpenEvent, deepLinkOpenPayload{URL: raw})
	}
}

// showMainWindow brings the main window forward, including from the tray. A nil queue has no window to show.
// It clears background mode and remembers a focus request made before BindRuntime wires the window.
func (a *App) showMainWindow() {
	if a == nil {
		return
	}
	a.backgroundMode.Store(false)
	var f func()
	if a.deepLinks != nil {
		f = a.deepLinks.focusFn()
	}
	if f == nil && a.openChats != nil {
		f = a.openChats.focusFn()
	}
	if f != nil {
		f()
		return
	}
	if a.deepLinks != nil || a.openChats != nil {
		a.pendingFocus.Store(true)
	}
}

// applyPendingFocus focuses the window for a show request that arrived before BindRuntime wired it.
func (a *App) applyPendingFocus(focus func()) {
	if a == nil || focus == nil {
		return
	}
	if a.pendingFocus.Swap(false) {
		focus()
	}
}

// focusFn reads focus under the queue lock, because BindRuntime sets it after the app is built.
func (q *deepLinkQueue) focusFn() func() {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.focus
}

// setFocus installs the window focus callback.
func (q *deepLinkQueue) setFocus(f func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.focus = f
}

// registerDeepLinks wires the two ways a link reaches a running app besides a second launch: macOS
// ApplicationLaunchedWithUrl, and a cold start whose arguments carry the link. The cold start check waits for the
// started event so the window exists. A link delivered twice (argv and the URL event on Windows) is dropped by the
// queue's dedupe.
func (a *App) registerDeepLinks(app *application.App, argv []string) {
	app.Event.OnApplicationEvent(wailsevents.Common.ApplicationLaunchedWithUrl, func(ev *application.ApplicationEvent) {
		if link, ok := extractDeepLink([]string{ev.Context().URL()}); ok {
			a.handleDeepLink(link)
		}
	})
	app.Event.OnApplicationEvent(wailsevents.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if link, ok := extractDeepLink(argv); ok {
			a.handleDeepLink(link)
		}
	})
}
