//go:build !headless

package main

import "github.com/ur-wesley/fabrik/cli/canvasapi"

// ListNotifications returns newest-first persisted in-app notifications from canvas.db.
func (s *DesktopService) ListNotifications(limit int) ([]canvasapi.CanvasNotification, error) {
	return sliceResult(canvasapi.ListNotifications(limit))
}

// CreateNotification inserts and returns a persisted in-app notification in canvas.db.
func (s *DesktopService) CreateNotification(
	in canvasapi.CanvasNotificationInput,
) (*canvasapi.CanvasNotification, error) {
	return derefResult(canvasapi.CreateNotification(in))
}

// MarkNotificationRead marks one persisted notification as read.
func (s *DesktopService) MarkNotificationRead(id string) error {
	return canvasapi.MarkNotificationRead(id)
}

// MarkAllNotificationsRead marks all unread persisted notifications as read.
func (s *DesktopService) MarkAllNotificationsRead() error {
	return canvasapi.MarkAllNotificationsRead()
}

// MarkNotificationsReadByScope marks unread notifications matching a session, terminal, or source+repo as read.
func (s *DesktopService) MarkNotificationsReadByScope(scope canvasapi.CanvasNotificationScope) error {
	return canvasapi.MarkNotificationsReadByScope(scope)
}

// ResolveNotificationByDedupeKey marks unresolved notifications matching dedupeKey as resolved and read.
func (s *DesktopService) ResolveNotificationByDedupeKey(dedupeKey string) error {
	return canvasapi.ResolveNotificationByDedupeKey(dedupeKey)
}

// DismissNotification deletes one notification from canvas.db.
func (s *DesktopService) DismissNotification(id string) error {
	return canvasapi.DismissNotification(id)
}

// ClearNotifications deletes all persisted notifications from canvas.db.
func (s *DesktopService) ClearNotifications() error {
	return canvasapi.ClearNotifications()
}
