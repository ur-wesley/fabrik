//go:build linux && !headless

package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

type platformDelivery struct {
	lastBackend atomic.Value
}

func initPlatformDelivery(_ string, appIconPNG []byte) (*platformDelivery, string) {
	iconPath, _ := stageToastIcon(linuxToastIconDir(), appIconPNG)
	p := &platformDelivery{}
	p.lastBackend.Store("wails-dbus")
	return p, iconPath
}

func (p *platformDelivery) shutdown() {}

func (p *platformDelivery) send(
	svc *notifications.NotificationService,
	appName string,
	iconPath string,
	req NotificationRequest,
	opts notifications.NotificationOptions,
) (bool, error) {
	if svc != nil {
		if err := svc.SendNotification(opts); err == nil {
			p.lastBackend.Store("wails-dbus")
			return true, nil
		} else if sendErr := sendLinuxNotifySend(appName, iconPath, req); sendErr == nil {
			p.lastBackend.Store("linux-notify-send")
			return true, nil
		} else {
			return false, fmt.Errorf("dbus notification failed (%w); notify-send fallback failed (%w)", err, sendErr)
		}
	}

	if err := sendLinuxNotifySend(appName, iconPath, req); err != nil {
		return false, err
	}
	p.lastBackend.Store("linux-notify-send")
	return true, nil
}

func (p *platformDelivery) status(svc *notifications.NotificationService, _ string) OSNotificationStatus {
	backend, _ := p.lastBackend.Load().(string)
	if backend == "" {
		backend = "wails-dbus"
	}
	if svc != nil {
		return OSNotificationStatus{
			Available:  true,
			Authorized: true,
			Platform:   runtime.GOOS,
			Backend:    backend,
			Detail:     "Linux desktop notifications (D-Bus) ready.",
		}
	}
	if _, err := exec.LookPath("notify-send"); err == nil {
		return OSNotificationStatus{
			Available:  true,
			Authorized: true,
			Platform:   runtime.GOOS,
			Backend:    "linux-notify-send",
			Detail:     "Using notify-send fallback.",
		}
	}
	return OSNotificationStatus{
		Available: false,
		Platform:  runtime.GOOS,
		Backend:   "unavailable",
		Detail:    "No D-Bus notification service or notify-send binary found.",
	}
}

func (p *platformDelivery) requestPermission(
	svc *notifications.NotificationService,
	appName string,
) (OSNotificationStatus, error) {
	return p.status(svc, appName), nil
}

func openPlatformNotificationSettings() error {
	return nil
}

func linuxToastIconDir() string {
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" {
		return filepath.Join(cacheDir, "io.w4y.fabrik")
	}
	return filepath.Join(os.TempDir(), "io.w4y.fabrik")
}

func sendLinuxNotifySend(appName, iconPath string, req NotificationRequest) error {
	bin, err := exec.LookPath("notify-send")
	if err != nil {
		return err
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = DefaultAppName
	}
	body := strings.TrimSpace(req.Body)
	if sub := strings.TrimSpace(req.Subtitle); sub != "" {
		if body != "" {
			body = sub + "\n" + body
		} else {
			body = sub
		}
	}
	args := []string{"--app-name", appName}
	if strings.TrimSpace(iconPath) != "" {
		args = append(args, "--icon", iconPath)
	}
	args = append(args, title)
	if body != "" {
		args = append(args, body)
	}
	return exec.Command(bin, args...).Run()
}
