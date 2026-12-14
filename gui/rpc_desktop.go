//go:build !headless

package main

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/appupdate"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// appUpdateProgressEvent is the Wails event carrying appupdate.State payloads.
const appUpdateProgressEvent = "app-update:progress"

// Type aliases keep generated gui/models.ts stable for frontend imports.
type (
	DesktopNotificationRequest    = desktop.NotificationRequest
	DesktopNotificationClickEvent = desktop.NotificationClickEvent
	DesktopOSNotificationStatus   = desktop.OSNotificationStatus
	AppUpdateStatus               = appupdate.AppUpdateStatus
	AppUpdateState                = appupdate.State
)

// DesktopService exposes editor launching, file previews, explorer reveal, focus state, OS notifications, and GUI self-update over Wails RPC.
type DesktopService struct {
	notifier      *desktop.Notifier
	browserOpen   func(string) error
	windowFocused atomic.Bool
	appVersion    string
	updater       *appupdate.Updater
	// updateCLI and quit are wired by app.go. quit ends the process after an update relaunch.
	updateCLI func(ctx context.Context, version, expectedSHA256 string) (appupdate.CLIUpdate, error)
	quit      func()
	// openChats is the desktop-local queue for CLI `fabrik chat` navigation requests.
	openChats *openChatQueue
}

// PendingOpenChats returns CLI open-chat requests queued before the frontend registered its listener, in arrival order.
// The first call marks the frontend ready; later requests arrive live as desktop:open-chat events instead.
func (s *DesktopService) PendingOpenChats() []OpenChatPayload {
	if s == nil || s.openChats == nil {
		return []OpenChatPayload{}
	}
	return s.openChats.takeReady()
}

// newDesktopService wires the self-update state machine to emitter, which
// delivers "app-update:progress" events to the frontend.
func newDesktopService(notifier *desktop.Notifier, appVersion string, emitter events.Emitter) *DesktopService {
	if appVersion == "" {
		appVersion = GetAppVersion()
	}
	svc := &DesktopService{notifier: notifier, appVersion: appVersion}
	svc.windowFocused.Store(true)
	svc.updater = appupdate.NewUpdater(appVersion, appupdate.Options{UpdateCLI: svc.runCLIUpdate}, func(st appupdate.State) {
		if emitter != nil {
			emitter.Emit(appUpdateProgressEvent, st)
		}
	})
	return svc
}

// CheckAppUpdate probes the GUI release channel for a newer Fabrik GUI version.
func (s *DesktopService) CheckAppUpdate(force bool) AppUpdateStatus {
	return s.updater.Check(context.Background(), force)
}

// DownloadAppUpdate starts downloading and verifying the available GUI update in the background.
// Progress is published as "app-update:progress" events.
func (s *DesktopService) DownloadAppUpdate() error {
	return s.updater.StartDownload(context.Background())
}

// GetAppUpdateState returns the current self-update state.
func (s *DesktopService) GetAppUpdateState() AppUpdateState {
	return s.updater.State()
}

// InstallAppUpdate updates the GUI-managed CLI, applies the staged GUI update,
// starts the new build, and quits this app. It requires the state to be "ready".
// On failure the state is set to "error" (or "unsupported") and the error is returned.
func (s *DesktopService) InstallAppUpdate() error {
	relaunch, err := s.updater.Apply(context.Background())
	if err != nil {
		return err
	}
	if err := relaunch(); err != nil {
		return err
	}
	s.quitSoon()
	return nil
}

// CanRestorePreviousAppVersion reports whether a kept previous GUI copy can be restored.
func (s *DesktopService) CanRestorePreviousAppVersion() bool {
	return s.updater.PreviousVersionAvailable()
}

// RestorePreviousAppVersion swaps the kept previous GUI copy back in, starts it, and quits this app.
func (s *DesktopService) RestorePreviousAppVersion() error {
	relaunch, err := s.updater.RestorePreviousVersion()
	if err != nil {
		return err
	}
	if err := relaunch(); err != nil {
		return err
	}
	s.quitSoon()
	return nil
}

// quitSoon quits after a short delay so the RPC response reaches the frontend first.
func (s *DesktopService) quitSoon() {
	go func() {
		time.Sleep(300 * time.Millisecond)
		if s.quit != nil {
			s.quit()
		}
	}()
}

func (s *DesktopService) runCLIUpdate(ctx context.Context, version, expectedSHA256 string) (appupdate.CLIUpdate, error) {
	if s.updateCLI == nil {
		return appupdate.CLIUpdate{}, errors.New("CLI updater is not wired")
	}
	return s.updateCLI(ctx, version, expectedSHA256)
}

func (s *DesktopService) setWindowFocused(focused bool) bool {
	return s.windowFocused.Swap(focused) != focused
}

func (s *DesktopService) IsWindowFocused() bool {
	return s.windowFocused.Load()
}

func (s *DesktopService) DetectEditors() []EditorInfo {
	return nonNilSlice(desktop.DetectEditors())
}

func (s *DesktopService) OpenFileInEditor(repoPath, fileRef, editorPreset, customCmd string) error {
	return desktop.OpenFileInEditor(repoPath, fileRef, editorPreset, customCmd)
}

func (s *DesktopService) PreviewRepoFile(repoPath, fileRef string, focusLine int) (*FilePreview, error) {
	return desktop.PreviewRepoFile(repoPath, fileRef, focusLine)
}

func (s *DesktopService) ReadRepoFile(repoPath, fileRef string) (*RepoFileContent, error) {
	return desktop.ReadRepoFile(repoPath, fileRef)
}

func (s *DesktopService) ReadRepoBinaryFile(repoPath, fileRef string) (*RepoBinaryContent, error) {
	return desktop.ReadRepoBinaryFile(repoPath, fileRef)
}

func (s *DesktopService) ExistingRepoFiles(repoPath string, fileRefs []string) []string {
	return nonNilSlice(desktop.ExistingRepoFiles(repoPath, fileRefs))
}

func (s *DesktopService) OpenExternalURL(rawURL string) error {
	return desktop.OpenExternalURL(rawURL, s.browserOpen)
}

func (s *DesktopService) RevealInExplorer(dir string) error {
	return desktop.RevealInExplorer(dir)
}

func (s *DesktopService) RevealRepoFileInExplorer(repoPath, fileRef string) error {
	return desktop.RevealRepoFileInExplorer(repoPath, fileRef)
}

func (s *DesktopService) NotifyOS(req DesktopNotificationRequest) (bool, error) {
	return s.notifier.NotifyOS(req)
}

func (s *DesktopService) GetOSNotificationStatus() DesktopOSNotificationStatus {
	return s.notifier.Status()
}

func (s *DesktopService) RequestOSNotificationPermission() (DesktopOSNotificationStatus, error) {
	return s.notifier.RequestPermission()
}

func (s *DesktopService) OpenOSNotificationSettings() error {
	return s.notifier.OpenOSSettings()
}
