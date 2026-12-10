package canvasapi

import "github.com/ur-wesley/fabrik/cli/internal/canvasstore"

// Public notification aliases mirroring canvasstore structs for Wails bindings.
type (
	CanvasNotification      = canvasstore.Notification
	CanvasNotificationInput = canvasstore.NotificationInput
	CanvasNotificationScope = canvasstore.NotificationScope
)

// ListNotifications returns newest-first persisted notifications from canvas.db.
func ListNotifications(limit int) ([]CanvasNotification, error) {
	return canvasstore.ListNotifications(background(), limit)
}

// CreateNotification inserts and persists a notification in canvas.db.
func CreateNotification(in CanvasNotificationInput) (CanvasNotification, error) {
	return canvasstore.CreateNotification(background(), in)
}

// CountUnreadNotifications returns the number of unread persisted notifications.
func CountUnreadNotifications() (int, error) {
	return canvasstore.CountUnreadNotifications(background())
}

// MarkNotificationRead marks one notification as read.
func MarkNotificationRead(id string) error {
	return canvasstore.MarkNotificationRead(background(), id)
}

// MarkAllNotificationsRead marks all notifications as read.
func MarkAllNotificationsRead() error {
	return canvasstore.MarkAllNotificationsRead(background())
}

// MarkNotificationsReadByScope marks unread notifications matching a session, terminal, or source+repo as read.
func MarkNotificationsReadByScope(scope CanvasNotificationScope) error {
	return canvasstore.MarkNotificationsReadByScope(background(), scope)
}

// ResolveNotificationByDedupeKey marks unresolved notifications matching dedupeKey as resolved and read.
func ResolveNotificationByDedupeKey(dedupeKey string) error {
	return canvasstore.ResolveNotificationByDedupeKey(background(), dedupeKey)
}

// DismissNotification removes a single notification from canvas.db.
func DismissNotification(id string) error {
	return canvasstore.DismissNotification(background(), id)
}

// ClearNotifications removes all stored notifications from canvas.db.
func ClearNotifications() error {
	return canvasstore.ClearNotifications(background())
}
