package desktop

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// EventNotificationClicked is emitted when a user clicks a desktop notification.
const EventNotificationClicked = "fabrik-notification-clicked"

// NotificationRequest describes a native OS toast/banner notification.
type NotificationRequest struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Body     string `json:"body,omitempty"`
	ThreadID string `json:"thread_id,omitempty"`
	Screen   string `json:"screen,omitempty"`
	Silent   bool   `json:"silent"`
}

// NotificationClickEvent is emitted when the user clicks an OS notification banner.
type NotificationClickEvent struct {
	ID       string `json:"id"`
	Screen   string `json:"screen,omitempty"`
	ThreadID string `json:"thread_id,omitempty"`
}

// Notifier dispatches OS notifications and emits click events safely across goroutines.
type Notifier struct {
	emit        events.Emitter
	service     *notifications.NotificationService
	focusWindow func()
	mu          sync.RWMutex
}

// NewNotifier constructs a Notifier emitting click events to emit.
func NewNotifier(emit events.Emitter) *Notifier {
	if emit == nil {
		emit = events.Nop()
	}
	return &Notifier{emit: emit}
}

// AttachRuntime binds the Wails notification service and main window focus callback.
func (n *Notifier) AttachRuntime(svc *notifications.NotificationService, focusWindow func()) {
	n.mu.Lock()
	n.service = svc
	n.focusWindow = focusWindow
	n.mu.Unlock()
}

// HandleResponse focuses the window and emits EventNotificationClicked when clicked.
func (n *Notifier) HandleResponse(result notifications.NotificationResult) {
	if result.Error != nil {
		return
	}
	n.mu.RLock()
	focus := n.focusWindow
	n.mu.RUnlock()
	if focus != nil {
		focus()
	}
	n.emit.Emit(EventNotificationClicked, extractClickEvent(result.Response))
}

// NotifyOS dispatches a native OS notification through Wails NotificationService.
// Returns false without error when no runtime service is attached (e.g. headless/tests).
func (n *Notifier) NotifyOS(req NotificationRequest) (bool, error) {
	n.mu.RLock()
	svc := n.service
	n.mu.RUnlock()
	if svc == nil {
		return false, nil
	}
	opts := buildNotificationOptions(req)
	if authorized, err := svc.CheckNotificationAuthorization(); err == nil && !authorized {
		if _, reqErr := svc.RequestNotificationAuthorization(); reqErr != nil {
			// Best-effort: SendNotification below will surface auth failures.
			_ = reqErr
		}
	}
	if err := svc.SendNotification(opts); err != nil {
		return false, err
	}
	return true, nil
}

func buildNotificationOptions(req NotificationRequest) notifications.NotificationOptions {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = fmt.Sprintf("fabrik-%d", time.Now().UnixNano())
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Fabrik"
	}
	data := map[string]any{}
	if screen := strings.TrimSpace(req.Screen); screen != "" {
		data["screen"] = screen
	}
	if threadID := strings.TrimSpace(req.ThreadID); threadID != "" {
		data["thread_id"] = threadID
	}
	var sound *notifications.NotificationSound
	if req.Silent {
		sound = &notifications.NotificationSound{Silent: true}
	}
	return notifications.NotificationOptions{
		ID:       id,
		Title:    title,
		Subtitle: strings.TrimSpace(req.Subtitle),
		Body:     strings.TrimSpace(req.Body),
		ThreadID: strings.TrimSpace(req.ThreadID),
		Sound:    sound,
		Data:     data,
	}
}

func extractClickEvent(resp notifications.NotificationResponse) NotificationClickEvent {
	ev := NotificationClickEvent{ID: resp.ID}
	if resp.UserInfo == nil {
		return ev
	}
	if rawScreen, ok := resp.UserInfo["screen"].(string); ok {
		ev.Screen = rawScreen
	}
	if rawThread, ok := resp.UserInfo["thread_id"].(string); ok {
		ev.ThreadID = rawThread
	}
	return ev
}
