package main

import "github.com/ur-wesley/fabrik/gui/internal/desktop"

// FilesService exposes read-only repo file previews to the in-app viewer. It is remote-capable:
// the same calls run locally and on a remote server, so the viewer does not depend on DesktopService.
type FilesService struct{}

// PreviewRepoFile returns a preview of a repo file, optionally focused on a line.
func (s *FilesService) PreviewRepoFile(repoPath, fileRef string, focusLine int) (*FilePreview, error) {
	return desktop.PreviewRepoFile(repoPath, fileRef, focusLine)
}

// ReadRepoFile reads a repo file up to 2 MiB for read-only viewing.
func (s *FilesService) ReadRepoFile(repoPath, fileRef string) (*RepoFileContent, error) {
	return desktop.ReadRepoFile(repoPath, fileRef)
}

// ReadRepoBinaryFile reads a bounded binary repo file encoded as base64.
func (s *FilesService) ReadRepoBinaryFile(repoPath, fileRef string) (*RepoBinaryContent, error) {
	return desktop.ReadRepoBinaryFile(repoPath, fileRef)
}

// ExistingRepoFiles returns the subset of fileRefs that exist in the repo.
func (s *FilesService) ExistingRepoFiles(repoPath string, fileRefs []string) []string {
	return nonNilSlice(desktop.ExistingRepoFiles(repoPath, fileRefs))
}
