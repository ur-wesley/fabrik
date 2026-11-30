package issuestore

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

func (s *Store) git(ctx context.Context, args ...string) (string, error) {
	full := append([]string{"-C", s.Repo}, args...)
	//nolint:gosec // G204: binary is the fixed string "git"; args are repo paths and git refs built in-package.
	cmd := exec.CommandContext(ctx, "git", full...)
	iexec.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		diag := strings.TrimSpace(stderr.String())
		if diag == "" {
			diag = strings.TrimSpace(stdout.String())
		}
		if diag == "" {
			return "", err
		}
		return "", fmt.Errorf("%s: %w", diag, err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func (s *Store) gitBranch(ctx context.Context) (string, error) {
	if out, err := s.git(ctx, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		return out, nil
	}
	if out, err := s.git(ctx, "symbolic-ref", "--short", "HEAD"); err == nil {
		return out, nil
	}
	return "", fmt.Errorf("fabrik: not a git repository: %s", s.Repo)
}

func (s *Store) gitHead(ctx context.Context) string {
	out, err := s.git(ctx, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

func (s *Store) listConflicts(ctx context.Context) ([]string, error) {
	out, err := s.git(ctx, "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	var files []string
	if strings.TrimSpace(out) != "" {
		for _, line := range strings.Split(out, "\n") {
			if f := strings.TrimSpace(line); f != "" {
				files = append(files, f)
			}
		}
	}
	return files, nil
}

func isUpToDate(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "up to date") ||
		strings.Contains(lower, "up-to-date") ||
		strings.Contains(lower, "everything up-to-date")
}

func isNothingToCommitErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "nothing to commit") ||
		strings.Contains(msg, "no changes added to commit") ||
		strings.Contains(msg, "nothing added to commit")
}
