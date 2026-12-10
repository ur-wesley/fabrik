//go:build !headless

package main

import (
	"sync"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
)

// badgeRecorder is a desktop.DockBadgeService that records labels and removals.
type badgeRecorder struct {
	mu      sync.Mutex
	labels  []string
	removes int
}

func (b *badgeRecorder) SetBadge(label string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.labels = append(b.labels, label)
	return nil
}

func (b *badgeRecorder) RemoveBadge() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.removes++
	return nil
}

func (b *badgeRecorder) state() (labels []string, removes int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.labels...), b.removes
}

// deliveredRecorder is a desktop.DeliveredNotificationCleaner counting clears.
type deliveredRecorder struct {
	mu      sync.Mutex
	cleared int
}

func (r *deliveredRecorder) RemoveAllDeliveredNotifications() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cleared++
	return nil
}

func (r *deliveredRecorder) clears() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cleared
}

// newNotificationTestService builds a DesktopService whose notifier points at mock OS services.
func newNotificationTestService(t *testing.T) (*DesktopService, *badgeRecorder, *deliveredRecorder) {
	t.Helper()
	badge := &badgeRecorder{}
	delivered := &deliveredRecorder{}
	notifier := desktop.NewNotifier(nil)
	notifier.AttachBadgeServices(badge, delivered)
	svc := newDesktopService(notifier, "test", nil)
	return svc, badge, delivered
}

func createUnreadNotification(t *testing.T, title string) canvasapi.CanvasNotification {
	t.Helper()
	created, err := canvasapi.CreateNotification(canvasapi.CanvasNotificationInput{
		Kind:   "taskDone",
		Source: "queue",
		Title:  title,
		Screen: "tracker",
	})
	if err != nil {
		t.Fatalf("create notification: %v", err)
	}
	return created
}

func TestDesktopServiceListNotificationsSyncsBadge(t *testing.T) {
	useTempCanvasDir(t)
	svc, badge, delivered := newNotificationTestService(t)

	createUnreadNotification(t, "Build finished")
	createUnreadNotification(t, "Second build")

	if _, err := svc.ListNotifications(100); err != nil {
		t.Fatalf("ListNotifications: %v", err)
	}
	labels, removes := badge.state()
	if len(labels) != 1 || labels[0] != "2" {
		t.Fatalf("badge labels = %v, want [2]", labels)
	}
	if removes != 0 {
		t.Fatalf("RemoveBadge calls = %d, want 0", removes)
	}
	if delivered.clears() != 0 {
		t.Fatalf("delivered clears = %d, want 0", delivered.clears())
	}
}

func TestDesktopServiceMarkAllNotificationsReadClearsBadgeAndDelivered(t *testing.T) {
	useTempCanvasDir(t)
	svc, badge, delivered := newNotificationTestService(t)

	createUnreadNotification(t, "Build finished")
	createUnreadNotification(t, "Second build")
	if _, err := svc.ListNotifications(100); err != nil {
		t.Fatalf("ListNotifications: %v", err)
	}

	if err := svc.MarkAllNotificationsRead(); err != nil {
		t.Fatalf("MarkAllNotificationsRead: %v", err)
	}

	if labels, _ := badge.state(); len(labels) != 1 || labels[0] != "2" {
		t.Fatalf("unexpected badge labels before clear: %v", labels)
	}
	if _, removes := badge.state(); removes != 1 {
		t.Fatalf("RemoveBadge calls = %d, want 1", removes)
	}
	if delivered.clears() != 1 {
		t.Fatalf("delivered clears = %d, want 1", delivered.clears())
	}

	count, err := canvasapi.CountUnreadNotifications()
	if err != nil {
		t.Fatalf("CountUnreadNotifications: %v", err)
	}
	if count != 0 {
		t.Fatalf("unread count = %d, want 0", count)
	}
}

func TestDesktopServiceClearNotificationsClearsBadgeEvenWhenEmpty(t *testing.T) {
	useTempCanvasDir(t)
	svc, badge, delivered := newNotificationTestService(t)

	// No rows at all: a stale OS badge or delivered banner may still be showing.
	if err := svc.ClearNotifications(); err != nil {
		t.Fatalf("ClearNotifications: %v", err)
	}

	if labels, _ := badge.state(); len(labels) != 0 {
		t.Fatalf("expected no SetBadge calls, got %v", labels)
	}
	if _, removes := badge.state(); removes != 1 {
		t.Fatalf("RemoveBadge calls = %d, want 1", removes)
	}
	if delivered.clears() != 1 {
		t.Fatalf("delivered clears = %d, want 1", delivered.clears())
	}
}

func TestDesktopServiceCreateAndDismissSyncBadge(t *testing.T) {
	useTempCanvasDir(t)
	svc, badge, _ := newNotificationTestService(t)

	created, err := svc.CreateNotification(canvasapi.CanvasNotificationInput{
		Kind:   "taskDone",
		Source: "queue",
		Title:  "Build finished",
		Screen: "tracker",
	})
	if err != nil || created == nil {
		t.Fatalf("CreateNotification = (%v, %v)", created, err)
	}
	if labels, _ := badge.state(); len(labels) != 1 || labels[0] != "1" {
		t.Fatalf("badge after create = %v, want [1]", labels)
	}

	if err := svc.DismissNotification(created.ID); err != nil {
		t.Fatalf("DismissNotification: %v", err)
	}
	if _, removes := badge.state(); removes != 1 {
		t.Fatalf("RemoveBadge calls = %d, want 1", removes)
	}
}

func TestDesktopServiceMarkNotificationReadSyncsBadge(t *testing.T) {
	useTempCanvasDir(t)
	svc, badge, delivered := newNotificationTestService(t)

	first := createUnreadNotification(t, "Build finished")
	createUnreadNotification(t, "Second build")
	if _, err := svc.ListNotifications(100); err != nil {
		t.Fatalf("ListNotifications: %v", err)
	}

	if err := svc.MarkNotificationRead(first.ID); err != nil {
		t.Fatalf("MarkNotificationRead: %v", err)
	}
	labels, removes := badge.state()
	if len(labels) != 2 || labels[1] != "1" {
		t.Fatalf("badge labels = %v, want trailing 1", labels)
	}
	if removes != 0 || delivered.clears() != 0 {
		t.Fatalf("partially-read notifications must keep the badge: removes=%d clears=%d", removes, delivered.clears())
	}
}

func TestDesktopServiceScopeAndDedupeSyncBadge(t *testing.T) {
	useTempCanvasDir(t)
	svc, badge, delivered := newNotificationTestService(t)

	question, err := svc.CreateNotification(canvasapi.CanvasNotificationInput{
		DedupeKey: "question:q-1",
		Kind:      "inputRequired",
		Source:    "chat",
		Title:     "Input required",
		Screen:    "chats",
		SessionID: "sess-1",
	})
	if err != nil || question == nil {
		t.Fatalf("CreateNotification = (%v, %v)", question, err)
	}
	if err := svc.MarkNotificationsReadByScope(canvasapi.CanvasNotificationScope{SessionID: "sess-1"}); err != nil {
		t.Fatalf("MarkNotificationsReadByScope: %v", err)
	}
	// Nothing unread left: the badge is removed rather than set to "0".
	if _, removes := badge.state(); removes != 1 {
		t.Fatalf("RemoveBadge calls after scope read = %d, want 1", removes)
	}
	if delivered.clears() != 1 {
		t.Fatalf("delivered clears after scope read = %d, want 1", delivered.clears())
	}

	second, err := svc.CreateNotification(canvasapi.CanvasNotificationInput{
		DedupeKey: "queue:j-1:done",
		Kind:      "taskDone",
		Source:    "queue",
		Title:     "Build finished",
		Screen:    "tracker",
		JobID:     "j-1",
	})
	if err != nil || second == nil {
		t.Fatalf("CreateNotification = (%v, %v)", second, err)
	}
	if labels, _ := badge.state(); len(labels) != 2 || labels[1] != "1" {
		t.Fatalf("badge labels after second create = %v, want trailing 1", labels)
	}
	if err := svc.ResolveNotificationByDedupeKey("queue:j-1:done"); err != nil {
		t.Fatalf("ResolveNotificationByDedupeKey: %v", err)
	}
	if _, removes := badge.state(); removes != 2 {
		t.Fatalf("RemoveBadge calls after dedupe resolve = %d, want 2", removes)
	}
	if delivered.clears() != 2 {
		t.Fatalf("delivered clears after dedupe resolve = %d, want 2", delivered.clears())
	}
}

func TestDesktopServiceNotificationRPCSurvivesMissingNotifier(t *testing.T) {
	useTempCanvasDir(t)
	svc := &DesktopService{}

	// Headless-ish wiring: no notifier attached. Badge sync must be a silent no-op.
	if _, err := svc.ListNotifications(10); err != nil {
		t.Fatalf("ListNotifications: %v", err)
	}
	if _, err := svc.CreateNotification(canvasapi.CanvasNotificationInput{
		Kind:   "taskDone",
		Source: "queue",
		Title:  "Build finished",
	}); err != nil {
		t.Fatalf("CreateNotification: %v", err)
	}
	if err := svc.MarkAllNotificationsRead(); err != nil {
		t.Fatalf("MarkAllNotificationsRead: %v", err)
	}
	if err := svc.ClearNotifications(); err != nil {
		t.Fatalf("ClearNotifications: %v", err)
	}
}
