//go:build !headless

package main

import (
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

type focusEvent struct {
	name string
	data any
}

type focusEventRecorder struct {
	mu     sync.Mutex
	events []focusEvent
}

func (r *focusEventRecorder) Emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, focusEvent{name: name, data: data})
}

func (r *focusEventRecorder) focusEvents() []bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]bool, 0, len(r.events))
	for _, ev := range r.events {
		if ev.name != EventNameWindowFocusChanged {
			continue
		}
		payload, ok := ev.data.(map[string]bool)
		if !ok {
			continue
		}
		out = append(out, payload["focused"])
	}
	return out
}

func (r *focusEventRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = nil
}

type focusBadgeRecorder struct {
	mu      sync.Mutex
	labels  []string
	removes int
}

func (b *focusBadgeRecorder) SetBadge(label string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.labels = append(b.labels, label)
	return nil
}

func (b *focusBadgeRecorder) RemoveBadge() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.removes++
	return nil
}

func (b *focusBadgeRecorder) state() (labels []string, removes int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.labels...), b.removes
}

func newWindowFocusTestApp(t *testing.T, badge desktop.DockBadgeService) (*App, *focusEventRecorder) {
	t.Helper()
	rec := &focusEventRecorder{}
	notifier := desktop.NewNotifier(nil)
	notifier.AttachBadgeServices(badge, nil)
	svc := newDesktopService(notifier, "test", events.NewHub(rec))
	a := &App{Desktop: svc, notifier: notifier, emit: events.NewHub(rec)}
	return a, rec
}

func waitForFocusCondition(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for condition")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWindowFocusLostWhileForegroundDoesNotBlur(t *testing.T) {
	a, rec := newWindowFocusTestApp(t, &focusBadgeRecorder{})
	if !a.Desktop.IsWindowFocused() {
		t.Fatal("fresh DesktopService should start focused")
	}

	// Windows WM_KILLFOCUS fires when focus moves into WebView2 while the window
	// is still foreground; it must not flip focus to false or emit a blur.
	a.handleWindowLostFocus(func() bool { return true })

	if !a.Desktop.IsWindowFocused() {
		t.Fatal("lost-focus while IsFocused() is true must keep window focused")
	}
	if got := rec.focusEvents(); len(got) != 0 {
		t.Fatalf("focus events = %v, want none", got)
	}
}

func TestWindowFocusLostWhenUnfocusedEmitsBlur(t *testing.T) {
	a, rec := newWindowFocusTestApp(t, &focusBadgeRecorder{})

	a.handleWindowLostFocus(func() bool { return false })

	if a.Desktop.IsWindowFocused() {
		t.Fatal("genuine lost-focus must set window unfocused")
	}
	got := rec.focusEvents()
	if len(got) != 1 || got[0] != false {
		t.Fatalf("focus events = %v, want [false]", got)
	}
}

func TestWindowFocusRefocusEmitsFocusAndReconcilesBadge(t *testing.T) {
	useTempCanvasDir(t)
	badge := &focusBadgeRecorder{}
	a, rec := newWindowFocusTestApp(t, badge)

	if _, err := canvasapi.CreateNotification(canvasapi.CanvasNotificationInput{
		Kind:   "taskDone",
		Source: "queue",
		Title:  "Build finished",
		Screen: "tracker",
	}); err != nil {
		t.Fatalf("create notification: %v", err)
	}
	if _, err := canvasapi.CreateNotification(canvasapi.CanvasNotificationInput{
		Kind:   "taskDone",
		Source: "queue",
		Title:  "Second build",
		Screen: "tracker",
	}); err != nil {
		t.Fatalf("create notification: %v", err)
	}

	a.applyWindowFocus(false)
	if a.Desktop.IsWindowFocused() {
		t.Fatal("expected unfocused after blur")
	}
	rec.reset()

	a.applyWindowFocus(true)
	if !a.Desktop.IsWindowFocused() {
		t.Fatal("expected focused after refocus")
	}
	if got := rec.focusEvents(); len(got) != 1 || got[0] != true {
		t.Fatalf("focus events = %v, want [true]", got)
	}

	waitForFocusCondition(t, func() bool {
		labels, _ := badge.state()
		return len(labels) > 0 && labels[len(labels)-1] == "2"
	})

	// With no unread rows left, refocus must remove a stale OS badge.
	if err := canvasapi.MarkAllNotificationsRead(); err != nil {
		t.Fatalf("mark all read: %v", err)
	}
	a.applyWindowFocus(false)
	a.applyWindowFocus(true)

	waitForFocusCondition(t, func() bool {
		_, removes := badge.state()
		return removes > 0
	})
}
