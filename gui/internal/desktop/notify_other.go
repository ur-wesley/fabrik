//go:build !windows && !darwin && !linux && !headless

package desktop

import (
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

type platformDelivery struct{}

func initPlatformDelivery(_ string, _ []byte) (*platformDelivery, string) {
	return &platformDelivery{}, ""
}

func (p *platformDelivery) shutdown() {}

func (p *platformDelivery) send(
	svc *notifications.NotificationService,
	_ string,
	_ string,
	_ NotificationRequest,
	opts notifications.NotificationOptions,
) (bool, error) {
	if svc == nil {
		return false, nil
	}
	if err := svc.SendNotification(opts); err != nil {
		return false, err
	}
	return true, nil
}

func (p *platformDelivery) status(svc *notifications.NotificationService, _ string) OSNotificationStatus {
	return OSNotificationStatus{
		Available:  svc != nil,
		Authorized: svc != nil,
		Platform:   runtime.GOOS,
		Backend:    "wails",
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
