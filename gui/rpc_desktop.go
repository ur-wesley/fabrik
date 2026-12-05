//go:build !headless

package main

import (
	"context"
	"sync/atomic"

	"github.com/ur-wesley/fabrik/gui/internal/appupdate"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
)

// Type aliases keep generated gui/models.ts stable for frontend imports.
type (
	DesktopNotificationRequest    = desktop.NotificationRequest
	DesktopNotificationClickEvent = desktop.NotificationClickEvent
	DesktopOSNotificationStatus   = desktop.OSNotificationStatus
	AppUpdateStatus               = appupdate.AppUpdateStatus
)

// DesktopService exposes editor launching, file previews, explorer reveal, focus state, and OS notifications over Wails RPC.
type DesktopService struct {
	notifier      *desktop.Notifier
	browserOpen   func(string) error
	windowFocused atomic.Bool
	appVersion    string
}

func newDesktopService(notifier *desktop.Notifier, appVersion string) *DesktopService {
	svc := &DesktopService{notifier: notifier, appVersion: appVersion}
	svc.windowFocused.Store(true)
	return svc
}

// CheckAppUpdate probes the GUI release channel for a newer Fabrik GUI version.
func (s *DesktopService) CheckAppUpdate(force bool) AppUpdateStatus {
	ver := s.appVersion
	if ver == "" {
		ver = GetAppVersion()
	}
	return appupdate.Check(context.Background(), ver, force)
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
