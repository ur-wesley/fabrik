//go:build !headless

package main

import "github.com/ur-wesley/fabrik/cli/canvasapi"

// ListNotifications returns newest-first persisted in-app notifications from canvas.db.
func (s *DesktopService) ListNotifications(limit int) ([]canvasapi.CanvasNotification, error) {
	items, err := sliceResult(canvasapi.ListNotifications(limit))
	if err != nil {
		return items, err
	}
	s.syncNotificationBadge()
	return items, nil
}

// CreateNotification inserts and returns a persisted in-app notification in canvas.db.
func (s *DesktopService) CreateNotification(
	in canvasapi.CanvasNotificationInput,
) (*canvasapi.CanvasNotification, error) {
	created, err := derefResult(canvasapi.CreateNotification(in))
	if err != nil {
		return created, err
	}
	s.syncNotificationBadge()
	return created, nil
}

// MarkNotificationRead marks one persisted notification as read.
func (s *DesktopService) MarkNotificationRead(id string) error {
	if err := canvasapi.MarkNotificationRead(id); err != nil {
		return err
	}
	s.syncNotificationBadge()
	return nil
}

// MarkAllNotificationsRead marks all unread persisted notifications as read and clears the
// OS dock/taskbar badge and delivered OS notifications.
func (s *DesktopService) MarkAllNotificationsRead() error {
	if err := canvasapi.MarkAllNotificationsRead(); err != nil {
		return err
	}
	s.clearNotificationBadge()
	return nil
}

// MarkNotificationsReadByScope marks unread notifications matching a session, terminal, or source+repo as read.
func (s *DesktopService) MarkNotificationsReadByScope(scope canvasapi.CanvasNotificationScope) error {
	if err := canvasapi.MarkNotificationsReadByScope(scope); err != nil {
		return err
	}
	s.syncNotificationBadge()
	return nil
}

// ResolveNotificationByDedupeKey marks unresolved notifications matching dedupeKey as resolved and read.
func (s *DesktopService) ResolveNotificationByDedupeKey(dedupeKey string) error {
	if err := canvasapi.ResolveNotificationByDedupeKey(dedupeKey); err != nil {
		return err
	}
	s.syncNotificationBadge()
	return nil
}

// DismissNotification deletes one notification from canvas.db.
func (s *DesktopService) DismissNotification(id string) error {
	if err := canvasapi.DismissNotification(id); err != nil {
		return err
	}
	s.syncNotificationBadge()
	return nil
}

// ClearNotifications deletes all persisted notifications from canvas.db and clears the
// OS dock/taskbar badge and delivered OS notifications.
func (s *DesktopService) ClearNotifications() error {
	if err := canvasapi.ClearNotifications(); err != nil {
		return err
	}
	s.clearNotificationBadge()
	return nil
}

// syncNotificationBadge mirrors the persisted unread count onto the OS dock/taskbar badge.
// Best-effort: a canvas or dock failure never fails the notification RPC itself.
func (s *DesktopService) syncNotificationBadge() {
	if s == nil || s.notifier == nil {
		return
	}
	count, err := canvasapi.CountUnreadNotifications()
	if err != nil {
		return
	}
	s.notifier.SyncBadgeCount(count)
}

// clearNotificationBadge removes the OS badge and delivered notifications unconditionally, so
// read-all and clear-all always take the OS-side indicator down even when the count is stale.
func (s *DesktopService) clearNotificationBadge() {
	if s == nil || s.notifier == nil {
		return
	}
	s.notifier.ClearBadgeAndDelivered()
}
