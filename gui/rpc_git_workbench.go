package main

import (
	"context"
	"errors"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/gitdiff"
)

// Commit records staged changes; amend replaces HEAD (empty message keeps it).
func (s *GitService) Commit(repoPath, message string, amend bool) error {
	return s.svc.CommitContext(s.ctx, repoPath, message, amend)
}

// LastCommitMessage returns HEAD's full message ("" without commits).
func (s *GitService) LastCommitMessage(repoPath string) (string, error) {
	return s.svc.LastCommitMessageContext(s.ctx, repoPath)
}

// GetBranches lists local and remote-tracking branches.
func (s *GitService) GetBranches(repoPath string) (*gitdiff.BranchList, error) {
	return s.svc.BranchesContext(s.ctx, repoPath)
}

// SwitchBranch checks out a local branch or tracks a remote one.
func (s *GitService) SwitchBranch(repoPath, name string) error {
	return s.svc.SwitchBranchContext(s.ctx, repoPath, name)
}

// CreateBranch creates a branch at startPoint (HEAD when empty).
func (s *GitService) CreateBranch(repoPath, name, startPoint string, checkout bool) error {
	return s.svc.CreateBranchContext(s.ctx, repoPath, name, startPoint, checkout)
}

// DeleteBranch deletes a local branch; force also deletes unmerged work.
func (s *GitService) DeleteBranch(repoPath, name string, force bool) error {
	return s.svc.DeleteBranchContext(s.ctx, repoPath, name, force)
}

// GetRemotes lists remotes with credentials stripped from their URLs.
func (s *GitService) GetRemotes(repoPath string) ([]gitdiff.Remote, error) {
	return s.svc.RemotesContext(s.ctx, repoPath)
}

// Fetch fetches one remote, or all remotes when remote is empty.
func (s *GitService) Fetch(repoPath, remote string) error {
	return s.svc.FetchContext(s.ctx, repoPath, remote)
}

// Pull fast-forwards the current branch from its upstream.
func (s *GitService) Pull(repoPath string) error {
	return s.svc.PullContext(s.ctx, repoPath)
}

// Push publishes the current branch; force uses --force-with-lease.
func (s *GitService) Push(repoPath string, force bool) error {
	return s.svc.PushContext(s.ctx, repoPath, force)
}

// commitMessageTimeout bounds one AI commit-message run (agent start + reply).
const commitMessageTimeout = 2 * time.Minute

// GenerateCommitMessage drafts a commit message for the staged changes with
// the given ACP provider and model (empty = canvas defaults, preferring the
// provider's title model). ctx is cancelled when the frontend cancels the call.
func (s *GitService) GenerateCommitMessage(ctx context.Context, repoPath, provider, model string) (string, error) {
	sum, err := s.svc.StagedSummaryContext(ctx, repoPath)
	if err != nil {
		return "", err
	}
	if sum.Empty {
		return "", errors.New("nothing staged: select the files to commit first")
	}
	cctx, cancel := context.WithTimeout(ctx, commitMessageTimeout)
	defer cancel()
	return canvasapi.GenerateCommitMessage(cctx, canvasapi.CommitMessageInput{
		RepoPath:       repoPath,
		Branch:         sum.Branch,
		Stat:           sum.Stat,
		Diff:           sum.Diff,
		DiffTruncated:  sum.Truncated,
		RecentSubjects: sum.RecentSubjects,
	}, provider, model)
}
