package main

import (
	"context"

	"github.com/ur-wesley/fabrik/gui/internal/gitdiff"
)

// GitService exposes repository git diff inspection and staging actions over Wails RPC.
type GitService struct {
	svc *gitdiff.Service
	ctx context.Context
}

func (s *GitService) GetDiff(repoPath, scope string, ignoreWhitespace bool) (*GitDiffSnapshot, error) {
	return s.svc.GetDiffContext(s.ctx, repoPath, scope, ignoreWhitespace)
}

func (s *GitService) GetFilePair(repoPath, filePath, scope string) (*GitFilePair, error) {
	return s.svc.GetFilePairContext(s.ctx, repoPath, filePath, scope)
}

func (s *GitService) StageFile(repoPath, filePath string) error {
	return s.svc.StageFileContext(s.ctx, repoPath, filePath)
}

func (s *GitService) UnstageFile(repoPath, filePath string) error {
	return s.svc.UnstageFileContext(s.ctx, repoPath, filePath)
}

func (s *GitService) DiscardFile(repoPath, filePath string) error {
	return s.svc.DiscardFileContext(s.ctx, repoPath, filePath)
}

func (s *GitService) ApplyPatch(repoPath, patch string, cached, reverse bool) error {
	return s.svc.ApplyPatchContext(s.ctx, repoPath, patch, cached, reverse)
}
