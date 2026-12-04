//go:build windows && !headless

package desktop

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"

	"github.com/wailsapp/wails/v3/pkg/services/notifications"
	"golang.org/x/sys/windows/registry"
)

const (
	winAUMIDRootPath     = `Software\Classes\AppUserModelId\`
	winNotifSettingsRoot = `Software\Microsoft\Windows\CurrentVersion\Notifications\Settings\`
	winPushNotifPath     = `Software\Microsoft\Windows\CurrentVersion\PushNotifications`
	winWorkerTimeout     = 5 * time.Second
	winBackendPrimary    = "wails-winrt"
	winBackendFallback   = "windows-powershell"
)

type winNotifyJob struct {
	svc  *notifications.NotificationService
	opts notifications.NotificationOptions
	done chan error
}

type platformDelivery struct {
	jobs        chan winNotifyJob
	stopOnce    sync.Once
	stopCh      chan struct{}
	lastBackend atomic.Value
}

func initPlatformDelivery(appName string, appIconPNG []byte) (*platformDelivery, string) {
	iconPath, _ := stageToastIcon(windowsToastIconDir(), appIconPNG)
	// Best-effort: toast delivery still works or falls back if registry keys cannot be written.
	_ = ensureWindowsToastIdentity(appName, iconPath)

	p := &platformDelivery{
		jobs:   make(chan winNotifyJob, 16),
		stopCh: make(chan struct{}),
	}
	p.lastBackend.Store(winBackendPrimary)
	go p.runMTAWorker()
	return p, iconPath
}

func (p *platformDelivery) runMTAWorker() {
	// Pin this goroutine to one OS thread so go-toast/v2's one-shot RoInitialize(MTA)
	// and subsequent WinRT ToastNotifier COM calls never race across STA/uninitialized threads.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	for {
		select {
		case <-p.stopCh:
			return
		case job, ok := <-p.jobs:
			if !ok {
				return
			}
			var err error
			if job.svc != nil {
				err = job.svc.SendNotification(job.opts)
			}
			job.done <- err
		}
	}
}

func (p *platformDelivery) shutdown() {
	p.stopOnce.Do(func() {
		close(p.stopCh)
	})
}

func (p *platformDelivery) send(
	svc *notifications.NotificationService,
	appName string,
	iconPath string,
	req NotificationRequest,
	opts notifications.NotificationOptions,
) (bool, error) {
	if svc == nil {
		return false, nil
	}

	err := p.sendOnWorker(svc, opts)
	if err == nil {
		p.lastBackend.Store(winBackendPrimary)
		return true, nil
	}

	if psErr := sendWindowsPowerShellToast(appName, iconPath, req); psErr == nil {
		p.lastBackend.Store(winBackendFallback)
		return true, nil
	} else {
		return false, fmt.Errorf("winrt toast failed (%w); powershell fallback failed (%w)", err, psErr)
	}
}

func (p *platformDelivery) sendOnWorker(
	svc *notifications.NotificationService,
	opts notifications.NotificationOptions,
) error {
	job := winNotifyJob{
		svc:  svc,
		opts: opts,
		done: make(chan error, 1),
	}
	select {
	case <-p.stopCh:
		return errors.New("notification worker stopped")
	case p.jobs <- job:
	case <-time.After(winWorkerTimeout):
		return errors.New("notification worker queue timed out")
	}

	select {
	case err := <-job.done:
		return err
	case <-p.stopCh:
		return errors.New("notification worker stopped")
	case <-time.After(winWorkerTimeout):
		return errors.New("notification delivery timed out")
	}
}

func (p *platformDelivery) status(svc *notifications.NotificationService, appName string) OSNotificationStatus {
	backend, _ := p.lastBackend.Load().(string)
	if backend == "" {
		backend = winBackendPrimary
	}
	return inspectWindowsNotificationStatus(appName, svc != nil, backend)
}

func (p *platformDelivery) requestPermission(
	svc *notifications.NotificationService,
	appName string,
) (OSNotificationStatus, error) {
	return p.status(svc, appName), nil
}

func openPlatformNotificationSettings() error {
	cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "ms-settings:notifications")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func windowsToastIconDir() string {
	if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
		return filepath.Join(local, "io.w4y.fabrik")
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" {
		return filepath.Join(cacheDir, "io.w4y.fabrik")
	}
	return filepath.Join(os.TempDir(), "io.w4y.fabrik")
}

func ensureWindowsToastIdentity(appName, iconPath string) error {
	cleanApp := strings.TrimSpace(appName)
	if cleanApp == "" {
		cleanApp = DefaultAppName
	}

	aumidKey, _, err := registry.CreateKey(
		registry.CURRENT_USER,
		winAUMIDRootPath+cleanApp,
		registry.SET_VALUE|registry.QUERY_VALUE,
	)
	if err != nil {
		return err
	}
	defer aumidKey.Close()

	_ = aumidKey.SetStringValue("DisplayName", cleanApp)
	_ = aumidKey.SetStringValue("IconBackgroundColor", "0")
	_ = aumidKey.SetDWordValue("ShowInActionCenter", 1)
	if cleanIcon := strings.TrimSpace(iconPath); cleanIcon != "" {
		_ = aumidKey.SetStringValue("IconUri", cleanIcon)
	}

	settingsKey, _, err := registry.CreateKey(
		registry.CURRENT_USER,
		winNotifSettingsRoot+cleanApp,
		registry.SET_VALUE|registry.QUERY_VALUE,
	)
	if err != nil {
		return err
	}
	defer settingsKey.Close()

	_ = settingsKey.SetDWordValue("ShowInActionCenter", 1)
	if _, _, readErr := settingsKey.GetIntegerValue("Enabled"); errors.Is(readErr, registry.ErrNotExist) {
		// Provision Enabled=1 only when absent so explicit user mute in Windows Settings is preserved.
		_ = settingsKey.SetDWordValue("Enabled", 1)
	}
	return nil
}

func inspectWindowsNotificationStatus(appName string, hasService bool, backend string) OSNotificationStatus {
	cleanApp := strings.TrimSpace(appName)
	if cleanApp == "" {
		cleanApp = DefaultAppName
	}

	st := OSNotificationStatus{
		Available:  hasService,
		Authorized: hasService,
		Platform:   runtime.GOOS,
		Backend:    backend,
		Detail:     "Windows Toast notifications ready.",
	}
	if !hasService {
		st.Backend = "unavailable"
		st.Detail = "Windows notification service is not initialized."
		return st
	}

	if globalEnabled, ok := readRegistryDWORD(registry.CURRENT_USER, winPushNotifPath, "ToastEnabled"); ok && globalEnabled == 0 {
		st.MutedByOS = true
		st.Detail = "Windows notifications are disabled globally in System > Notifications."
		return st
	}

	if appEnabled, ok := readRegistryDWORD(registry.CURRENT_USER, winNotifSettingsRoot+cleanApp, "Enabled"); ok && appEnabled == 0 {
		st.MutedByOS = true
		st.Detail = fmt.Sprintf("Notifications for %s are turned off in Windows Settings.", cleanApp)
		return st
	}

	return st
}

func readRegistryDWORD(root registry.Key, path, name string) (uint64, bool) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer key.Close()
	val, _, err := key.GetIntegerValue(name)
	if err != nil {
		return 0, false
	}
	return val, true
}

type winFallbackToastDoc struct {
	XMLName  xml.Name             `xml:"toast"`
	Duration string               `xml:"duration,attr,omitempty"`
	Visual   winFallbackToastVis  `xml:"visual"`
	Audio    *winFallbackToastAud `xml:"audio,omitempty"`
}

type winFallbackToastVis struct {
	Binding winFallbackToastBind `xml:"binding"`
}

type winFallbackToastBind struct {
	Template string                 `xml:"template,attr"`
	Texts    []winFallbackToastText `xml:"text"`
	Images   []winFallbackToastImg  `xml:"image,omitempty"`
}

type winFallbackToastText struct {
	HintMaxLines string `xml:"hint-maxLines,attr,omitempty"`
	Value        string `xml:",chardata"`
}

type winFallbackToastImg struct {
	Placement string `xml:"placement,attr,omitempty"`
	HintCrop  string `xml:"hint-crop,attr,omitempty"`
	Src       string `xml:"src,attr"`
}

type winFallbackToastAud struct {
	Silent string `xml:"silent,attr,omitempty"`
}

func buildWindowsFallbackToastXML(req NotificationRequest, iconPath string) (string, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = DefaultAppName
	}
	subtitle := strings.TrimSpace(req.Subtitle)
	body := strings.TrimSpace(req.Body)
	if subtitle != "" {
		if body != "" {
			body = subtitle + "\n" + body
		} else {
			body = subtitle
		}
	}

	texts := []winFallbackToastText{
		{HintMaxLines: "1", Value: title},
	}
	if body != "" {
		texts = append(texts, winFallbackToastText{Value: body})
	}

	var images []winFallbackToastImg
	if cleanIcon := strings.TrimSpace(iconPath); cleanIcon != "" {
		images = append(images, winFallbackToastImg{
			Placement: "appLogoOverride",
			HintCrop:  "circle",
			Src:       "file:///" + filepath.ToSlash(cleanIcon),
		})
	}

	var audio *winFallbackToastAud
	if req.Silent {
		audio = &winFallbackToastAud{Silent: "true"}
	}

	doc := winFallbackToastDoc{
		Duration: "short",
		Visual: winFallbackToastVis{
			Binding: winFallbackToastBind{
				Template: "ToastGeneric",
				Texts:    texts,
				Images:   images,
			},
		},
		Audio: audio,
	}

	raw, err := xml.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func sendWindowsPowerShellToast(appName, iconPath string, req NotificationRequest) error {
	xmlDoc, err := buildWindowsFallbackToastXML(req, iconPath)
	if err != nil {
		return err
	}

	cleanApp := strings.TrimSpace(appName)
	if cleanApp == "" {
		cleanApp = DefaultAppName
	}
	escapedApp := strings.ReplaceAll(cleanApp, "'", "''")
	b64XML := base64.StdEncoding.EncodeToString([]byte(xmlDoc))

	script := fmt.Sprintf(
		"$ErrorActionPreference = 'Stop'; "+
			"[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null; "+
			"[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null; "+
			"$xml = New-Object Windows.Data.Xml.Dom.XmlDocument; "+
			"$xml.LoadXml([System.Text.Encoding]::UTF8.GetString([System.Convert]::FromBase64String('%s'))); "+
			"$toast = [Windows.UI.Notifications.ToastNotification]::new($xml); "+
			"[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('%s').Show($toast)",
		b64XML,
		escapedApp,
	)

	encoded := encodePowerShellUTF16LE(script)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext( //nolint:gosec // fixed powershell binary with base64-encoded toast script
		ctx,
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-WindowStyle", "Hidden",
		"-EncodedCommand", encoded,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		return fmt.Errorf("%w: %s", runErr, strings.TrimSpace(string(out)))
	}
	return nil
}

func encodePowerShellUTF16LE(script string) string {
	units := utf16.Encode([]rune(script))
	buf := make([]byte, len(units)*2)
	for i, u := range units {
		buf[2*i] = byte(u)
		buf[2*i+1] = byte(u >> 8)
	}
	return base64.StdEncoding.EncodeToString(buf)
}
