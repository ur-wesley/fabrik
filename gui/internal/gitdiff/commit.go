package gitdiff

import (
	"context"
	"errors"
	"strings"
)

// Commit records the staged changes. With amend the previous commit is
// replaced; an empty message then keeps the previous message.
func (s *Service) Commit(repoPath, message string, amend bool) error {
	return s.CommitContext(context.Background(), repoPath, message, amend)
}

// CommitContext records the staged changes while honoring ctx.
func (s *Service) CommitContext(ctx context.Context, repoPath, message string, amend bool) error {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return err
	}
	msg := strings.TrimSpace(message)
	if msg == "" && !amend {
		return errors.New("commit message is required")
	}
	args := []string{"commit"}
	if amend {
		if !gitHasHead(ctx, repo) {
			return errors.New("nothing to amend: the repository has no commits yet")
		}
		args = append(args, "--amend")
	}
	if msg == "" {
		args = append(args, "--no-edit")
	} else {
		args = append(args, "-m", msg)
	}
	_, err = runGitTimeout(ctx, repo, commitTimeout, args...)
	return err
}

// LastCommitMessage returns the full message of HEAD, or "" for a repository
// without commits.
func (s *Service) LastCommitMessage(repoPath string) (string, error) {
	return s.LastCommitMessageContext(context.Background(), repoPath)
}

// LastCommitMessageContext returns the full message of HEAD while honoring ctx.
func (s *Service) LastCommitMessageContext(ctx context.Context, repoPath string) (string, error) {
	repo, err := validateGitRepo(repoPath)
	if err != nil {
		return "", err
	}
	if !gitHasHead(ctx, repo) {
		return "", nil
	}
	out, err := runGit(ctx, repo, "log", "-1", "--format=%B")
	if err != nil {
		return "", err
	}
	return strings.TrimRight(out, "\r\n"), nil
}
