package main

import (
	"github.com/ur-wesley/fabrik/gui/internal/gitdiff"
)

// GetLog returns a page of commit history for ref (default HEAD).
func (s *GitService) GetLog(repoPath, ref string, skip, limit int) (*gitdiff.CommitPage, error) {
	return s.svc.LogContext(s.ctx, repoPath, ref, skip, limit)
}

// GetCommitDetail returns metadata, changed files and patch for one commit.
func (s *GitService) GetCommitDetail(repoPath, sha string) (*gitdiff.CommitDetail, error) {
	return s.svc.CommitDetailContext(s.ctx, repoPath, sha)
}

func (s *GitService) StashList(repoPath string) ([]gitdiff.StashEntry, error) {
	return s.svc.StashListContext(s.ctx, repoPath)
}

func (s *GitService) StashPush(repoPath, message string, includeUntracked bool) error {
	return s.svc.StashPushContext(s.ctx, repoPath, message, includeUntracked)
}

func (s *GitService) StashPop(repoPath string, index int) error {
	return s.svc.StashPopContext(s.ctx, repoPath, index)
}

func (s *GitService) StashApply(repoPath string, index int) error {
	return s.svc.StashApplyContext(s.ctx, repoPath, index)
}

func (s *GitService) StashDrop(repoPath string, index int) error {
	return s.svc.StashDropContext(s.ctx, repoPath, index)
}
