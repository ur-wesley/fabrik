//go:build !headless

package desktop

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// DefaultAppName is the unified Windows AUMID and fallback display name for desktop notifications.
const DefaultAppName = "Fabrik"

// maxBadgeCount is the highest unread count rendered verbatim in the dock/taskbar badge.
const maxBadgeCount = 99

// DockBadgeService sets and removes the OS dock/taskbar app icon badge.
type DockBadgeService interface {
	SetBadge(label string) error
	RemoveBadge() error
}

// DeliveredNotificationCleaner clears already-delivered OS notification banners.
type DeliveredNotificationCleaner interface {
	RemoveAllDeliveredNotifications() error
}

// NotificationRequest describes a native OS toast/banner notification.
type NotificationRequest struct {
	ID                string `json:"id"`
	Title             string `json:"title"`
	Subtitle          string `json:"subtitle,omitempty"`
	Body              string `json:"body,omitempty"`
	ThreadID          string `json:"thread_id,omitempty"`
	Screen            string `json:"screen,omitempty"`
	Source            string `json:"source,omitempty"`
	RepoPath          string `json:"repo_path,omitempty"`
	BoardID           string `json:"board_id,omitempty"`
	SessionID         string `json:"session_id,omitempty"`
	JobID             string `json:"job_id,omitempty"`
	RunID             string `json:"run_id,omitempty"`
	FlowSlug          string `json:"flow_slug,omitempty"`
	TerminalSessionID string `json:"terminal_session_id,omitempty"`
	DedupeKey         string `json:"dedupe_key,omitempty"`
	Silent            bool   `json:"silent"`
}

// NotificationClickEvent is emitted when the user clicks an OS notification banner.
type NotificationClickEvent struct {
	ID                string `json:"id"`
	Screen            string `json:"screen,omitempty"`
	ThreadID          string `json:"thread_id,omitempty"`
	Source            string `json:"source,omitempty"`
	RepoPath          string `json:"repo_path,omitempty"`
	BoardID           string `json:"board_id,omitempty"`
	SessionID         string `json:"session_id,omitempty"`
	JobID             string `json:"job_id,omitempty"`
	RunID             string `json:"run_id,omitempty"`
	FlowSlug          string `json:"flow_slug,omitempty"`
	TerminalSessionID string `json:"terminal_session_id,omitempty"`
	DedupeKey         string `json:"dedupe_key,omitempty"`
}

// OSNotificationStatus reports native desktop notification readiness and permissions.
type OSNotificationStatus struct {
	Available      bool   `json:"available"`
	Authorized     bool   `json:"authorized"`
	CanRequestAuth bool   `json:"can_request_auth"`
	MutedByOS      bool   `json:"muted_by_os"`
	Platform       string `json:"platform"`
	Backend        string `json:"backend"`
	Detail         string `json:"detail,omitempty"`
}

// Notifier dispatches OS notifications and emits click events safely across goroutines.
type Notifier struct {
	emit            events.Emitter
	service         *notifications.NotificationService
	dock            DockBadgeService
	delivered       DeliveredNotificationCleaner
	focusWindow     func()
	appName         string
	iconPath        string
	runtimeAttached bool
	platform        *platformDelivery
	mu              sync.RWMutex
}

// NewNotifier constructs a Notifier emitting click events to emit.
func NewNotifier(emit events.Emitter) *Notifier {
	if emit == nil {
		emit = events.Nop()
	}
	return &Notifier{
		emit:    emit,
		appName: DefaultAppName,
	}
}

// AttachRuntime binds the Wails notification and dock services, focus callback, app identity, and icon PNG bytes.
func (n *Notifier) AttachRuntime(
	svc *notifications.NotificationService,
	dockSvc DockBadgeService,
	focusWindow func(),
	appName string,
	appIconPNG []byte,
) {
	cleanName := strings.TrimSpace(appName)
	if cleanName == "" {
		cleanName = DefaultAppName
	}

	n.mu.Lock()
	oldPlatform := n.platform
	n.service = svc
	n.focusWindow = focusWindow
	n.appName = cleanName
	n.runtimeAttached = true
	n.platform = nil
	n.mu.Unlock()

	var delivered DeliveredNotificationCleaner
	if svc != nil {
		delivered = svc
	}
	n.AttachBadgeServices(dockSvc, delivered)

	if oldPlatform != nil {
		oldPlatform.shutdown()
	}

	plat, iconPath := initPlatformDelivery(cleanName, appIconPNG)

	n.mu.Lock()
	n.iconPath = iconPath
	n.platform = plat
	n.mu.Unlock()
}

// AttachBadgeServices wires the OS dock/taskbar badge and delivered-notification services.
// nil disables that side. Safe to call while other goroutines notify or sync the badge.
func (n *Notifier) AttachBadgeServices(dockSvc DockBadgeService, delivered DeliveredNotificationCleaner) {
	n.mu.Lock()
	n.dock = dockSvc
	n.delivered = delivered
	n.mu.Unlock()
}

// SyncBadgeCount mirrors unread onto the OS dock/taskbar badge. A count of zero removes the
// badge and every delivered OS notification, so "mark all read" clears banners too.
// Best-effort and nil-safe: it returns early when no runtime is attached.
func (n *Notifier) SyncBadgeCount(unread int) {
	if unread <= 0 {
		n.ClearBadgeAndDelivered()
		return
	}
	dockSvc := n.badgeServices()
	if dockSvc == nil {
		return
	}
	//nolint:errcheck // best-effort: a missing dock/badge backend must not fail RPC handlers.
	_ = dockSvc.SetBadge(badgeLabel(unread))
}

// ClearBadgeAndDelivered unconditionally removes the OS dock/taskbar badge and every delivered
// OS notification. Best-effort and nil-safe, so read-all and clear-all always take effect.
func (n *Notifier) ClearBadgeAndDelivered() {
	dockSvc := n.badgeServices()
	delivered := n.deliveredCleaner()
	if dockSvc != nil {
		//nolint:errcheck // best-effort: a missing dock backend must not fail RPC handlers.
		_ = dockSvc.RemoveBadge()
	}
	if delivered != nil {
		//nolint:errcheck // best-effort: an unavailable notification centre must not fail RPC handlers.
		_ = delivered.RemoveAllDeliveredNotifications()
	}
}

// badgeServices reads the dock service without holding the lock across the call into it:
// macOS marshals onto the main queue, so a held lock could deadlock other goroutines.
func (n *Notifier) badgeServices() DockBadgeService {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.dock
}

func (n *Notifier) deliveredCleaner() DeliveredNotificationCleaner {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.delivered
}

// badgeLabel renders unread as a badge label, capping the label at "99+".
func badgeLabel(unread int) string {
	if unread > maxBadgeCount {
		return strconv.Itoa(maxBadgeCount) + "+"
	}
	return strconv.Itoa(unread)
}

// Shutdown releases any platform-specific notification workers.
func (n *Notifier) Shutdown() {
	n.mu.Lock()
	plat := n.platform
	n.platform = nil
	n.mu.Unlock()

	if plat != nil {
		plat.shutdown()
	}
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

// NotifyOS dispatches a native OS notification through Wails NotificationService or its platform fallback.
// Returns false without error when no runtime is attached (e.g. headless/tests).
func (n *Notifier) NotifyOS(req NotificationRequest) (bool, error) {
	n.mu.RLock()
	svc := n.service
	attached := n.runtimeAttached
	appName := n.appName
	iconPath := n.iconPath
	plat := n.platform
	n.mu.RUnlock()

	if !attached && svc == nil {
		return false, nil
	}

	opts := buildNotificationOptionsForPlatform(req, runtime.GOOS, iconPath)
	if plat != nil {
		return plat.send(svc, appName, iconPath, req, opts)
	}
	if svc == nil {
		return false, nil
	}
	if err := svc.SendNotification(opts); err != nil {
		return false, err
	}
	return true, nil
}

// Status returns the current OS notification availability, authorization, and mute state.
func (n *Notifier) Status() OSNotificationStatus {
	n.mu.RLock()
	svc := n.service
	attached := n.runtimeAttached
	appName := n.appName
	plat := n.platform
	n.mu.RUnlock()

	if !attached && svc == nil {
		return OSNotificationStatus{
			Available: false,
			Platform:  runtime.GOOS,
			Backend:   "unavailable",
			Detail:    "Desktop runtime is not attached.",
		}
	}
	if plat != nil {
		return plat.status(svc, appName)
	}
	return OSNotificationStatus{
		Available:  svc != nil,
		Authorized: svc != nil,
		Platform:   runtime.GOOS,
		Backend:    "wails",
	}
}

// RequestPermission prompts the OS for notification permission when supported and returns the updated status.
func (n *Notifier) RequestPermission() (OSNotificationStatus, error) {
	n.mu.RLock()
	svc := n.service
	appName := n.appName
	plat := n.platform
	n.mu.RUnlock()

	if plat != nil {
		return plat.requestPermission(svc, appName)
	}
	if svc != nil {
		if _, err := svc.RequestNotificationAuthorization(); err != nil {
			return n.Status(), err
		}
	}
	return n.Status(), nil
}

// OpenOSSettings opens the OS notification settings pane when supported.
func (n *Notifier) OpenOSSettings() error {
	return openPlatformNotificationSettings()
}

func buildNotificationOptions(req NotificationRequest) notifications.NotificationOptions {
	return buildNotificationOptionsForPlatform(req, runtime.GOOS, "")
}

func buildNotificationOptionsForPlatform(
	req NotificationRequest,
	goos string,
	iconPath string,
) notifications.NotificationOptions {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = fmt.Sprintf("fabrik-%d", time.Now().UnixNano())
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = DefaultAppName
	}
	subtitle := strings.TrimSpace(req.Subtitle)
	body := strings.TrimSpace(req.Body)
	threadID := strings.TrimSpace(req.ThreadID)

	data := buildNotificationDataMap(req, threadID)

	var sound *notifications.NotificationSound
	if req.Silent {
		sound = &notifications.NotificationSound{Silent: true}
	}

	opts := notifications.NotificationOptions{
		ID:       id,
		Title:    title,
		Subtitle: subtitle,
		Body:     body,
		ThreadID: threadID,
		Sound:    sound,
		Data:     data,
	}

	if goos == "windows" {
		// Wails v3.1.0 marshals ThreadID into <header id="..." title="..."/> without
		// the required `arguments` attribute, causing Windows ToastNotificationManager
		// to silently drop the toast. Keep thread_id in Data instead.
		opts.ThreadID = ""
		// Wails v3.1.0 ignores Subtitle on Windows; preserve it as a leading line in Body.
		if subtitle != "" {
			if body != "" {
				opts.Body = subtitle + "\n" + body
			} else {
				opts.Body = subtitle
			}
			opts.Subtitle = ""
		}
	}

	if goos == "linux" && strings.TrimSpace(iconPath) != "" {
		opts.Attachments = []notifications.NotificationAttachment{
			{Path: strings.TrimSpace(iconPath)},
		}
	}

	return opts
}

func buildNotificationDataMap(req NotificationRequest, threadID string) map[string]any {
	data := map[string]any{}
	setIfNonEmpty := func(key, value string) {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			data[key] = trimmed
		}
	}
	setIfNonEmpty("screen", req.Screen)
	setIfNonEmpty("thread_id", threadID)
	setIfNonEmpty("source", req.Source)
	setIfNonEmpty("repo_path", req.RepoPath)
	setIfNonEmpty("board_id", req.BoardID)
	setIfNonEmpty("session_id", req.SessionID)
	setIfNonEmpty("job_id", req.JobID)
	setIfNonEmpty("run_id", req.RunID)
	setIfNonEmpty("flow_slug", req.FlowSlug)
	setIfNonEmpty("terminal_session_id", req.TerminalSessionID)
	setIfNonEmpty("dedupe_key", req.DedupeKey)
	return data
}

func extractClickEvent(resp notifications.NotificationResponse) NotificationClickEvent {
	ev := NotificationClickEvent{ID: resp.ID}
	if resp.UserInfo == nil {
		return ev
	}
	getStr := func(key string) string {
		if val, ok := resp.UserInfo[key].(string); ok {
			return val
		}
		return ""
	}
	ev.Screen = getStr("screen")
	ev.ThreadID = getStr("thread_id")
	ev.Source = getStr("source")
	ev.RepoPath = getStr("repo_path")
	ev.BoardID = getStr("board_id")
	ev.SessionID = getStr("session_id")
	ev.JobID = getStr("job_id")
	ev.RunID = getStr("run_id")
	ev.FlowSlug = getStr("flow_slug")
	ev.TerminalSessionID = getStr("terminal_session_id")
	ev.DedupeKey = getStr("dedupe_key")
	return ev
}

func stageToastIcon(dir string, pngBytes []byte) (string, error) {
	if len(pngBytes) == 0 || strings.TrimSpace(dir) == "" {
		return "", nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(dir, "notification-toast-icon.png")
	if existing, err := os.ReadFile(target); err == nil && bytes.Equal(existing, pngBytes) {
		return target, nil
	}
	if err := os.WriteFile(target, pngBytes, 0o600); err != nil {
		return "", err
	}
	return target, nil
}
