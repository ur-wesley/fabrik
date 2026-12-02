//go:build darwin && !headless

package desktop

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

type platformDelivery struct {
	lastBackend atomic.Value
}

func initPlatformDelivery(_ string, _ []byte) (*platformDelivery, string) {
	p := &platformDelivery{}
	p.lastBackend.Store("wails-macos")
	return p, ""
}

func (p *platformDelivery) shutdown() {}

func (p *platformDelivery) send(
	svc *notifications.NotificationService,
	_ string,
	_ string,
	req NotificationRequest,
	opts notifications.NotificationOptions,
) (bool, error) {
	if svc != nil {
		if authorized, err := svc.CheckNotificationAuthorization(); err == nil && !authorized {
			_, _ = svc.RequestNotificationAuthorization()
		}
		if err := svc.SendNotification(opts); err == nil {
			p.lastBackend.Store("wails-macos")
			return true, nil
		} else if !isMacOSUnbundledError(err) {
			return false, err
		}
	}

	if err := sendMacOSAScriptNotification(req); err != nil {
		return false, err
	}
	p.lastBackend.Store("macos-osascript")
	return true, nil
}

func (p *platformDelivery) status(svc *notifications.NotificationService, _ string) OSNotificationStatus {
	backend, _ := p.lastBackend.Load().(string)
	if backend == "" {
		backend = "wails-macos"
	}

	if svc == nil {
		return OSNotificationStatus{
			Available:  true,
			Authorized: true,
			Platform:   runtime.GOOS,
			Backend:    "macos-osascript",
			Detail:     "Using osascript fallback (Wails NotificationService unavailable).",
		}
	}

	authorized, err := svc.CheckNotificationAuthorization()
	if err != nil {
		if isMacOSUnbundledError(err) {
			return OSNotificationStatus{
				Available:  true,
				Authorized: true,
				Platform:   runtime.GOOS,
				Backend:    "macos-osascript",
				Detail:     "Unbundled dev build: using macOS osascript fallback.",
			}
		}
		return OSNotificationStatus{
			Available:      true,
			Authorized:     false,
			CanRequestAuth: true,
			Platform:       runtime.GOOS,
			Backend:        backend,
			Detail:         err.Error(),
		}
	}

	detail := "macOS notifications ready."
	if !authorized {
		detail = "Permission needed in macOS Notification Center."
	}
	return OSNotificationStatus{
		Available:      true,
		Authorized:     authorized,
		CanRequestAuth: !authorized,
		Platform:       runtime.GOOS,
		Backend:        backend,
		Detail:         detail,
	}
}

func (p *platformDelivery) requestPermission(
	svc *notifications.NotificationService,
	appName string,
) (OSNotificationStatus, error) {
	if svc != nil {
		if _, err := svc.RequestNotificationAuthorization(); err != nil && !isMacOSUnbundledError(err) {
			return p.status(svc, appName), err
		}
	}
	return p.status(svc, appName), nil
}

func openPlatformNotificationSettings() error {
	return exec.Command(
		"open",
		"x-apple.systempreferences:com.apple.Notifications-Settings.extension",
	).Start()
}

func isMacOSUnbundledError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "bundle identifier") || strings.Contains(msg, "not available")
}

func sendMacOSAScriptNotification(req NotificationRequest) error {
	title := escapeAppleScriptString(strings.TrimSpace(req.Title))
	if title == "" {
		title = DefaultAppName
	}
	body := escapeAppleScriptString(strings.TrimSpace(req.Body))
	subtitle := escapeAppleScriptString(strings.TrimSpace(req.Subtitle))

	var b strings.Builder
	fmt.Fprintf(&b, `display notification "%s" with title "%s"`, body, title)
	if subtitle != "" {
		fmt.Fprintf(&b, ` subtitle "%s"`, subtitle)
	}
	if !req.Silent {
		b.WriteString(` sound name "default"`)
	}
	return exec.Command("osascript", "-e", b.String()).Run()
}

func escapeAppleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}
