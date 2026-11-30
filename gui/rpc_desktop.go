package main

import "github.com/ur-wesley/fabrik/gui/internal/desktop"

// DesktopService exposes editor launching, file previews, explorer reveal, and OS notifications over Wails RPC.
type DesktopService struct {
	notifier    *desktop.Notifier
	browserOpen func(string) error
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
