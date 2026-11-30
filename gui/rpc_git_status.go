package main

import "github.com/ur-wesley/fabrik/gui/internal/gitdiff"

// GetRepoStatus returns branch and working tree status for the repository at repoPath.
func (s *GitService) GetRepoStatus(repoPath string) (*gitdiff.RepoStatus, error) {
	return s.svc.RepoStatusContext(s.ctx, repoPath)
}
