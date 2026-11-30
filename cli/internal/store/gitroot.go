package store

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

func gitTopLevelContext(ctx context.Context, start string) (string, error) {
	//nolint:gosec // G204: git with our own repo path arg
	cmd := exec.CommandContext(ctx, "git", "-C", start, "rev-parse", "--show-toplevel")
	iexec.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func gitMainWorktreeContext(ctx context.Context, start string) (string, error) {
	//nolint:gosec // G204: git with our own repo path arg
	cmd := exec.CommandContext(ctx, "git", "-C", start, "worktree", "list", "--porcelain")
	iexec.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if strings.HasPrefix(line, "worktree ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "worktree ")), nil
		}
	}
	return "", errors.New("no worktree")
}

func hasIssuesDB(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, ".fabrik", "issues.db"))
	return err == nil && !st.IsDir()
}

func hasIssueStore(dir string) bool {
	return hasIssuesDB(dir)
}

func repoRootFromGitContext(ctx context.Context, start string) (string, bool) {
	top, err := gitTopLevelContext(ctx, start)
	if err != nil {
		return "", false
	}
	if hasIssueStore(top) {
		return top, true
	}
	main, err := gitMainWorktreeContext(ctx, start)
	if err == nil && main != "" && main != top && hasIssueStore(main) {
		return main, true
	}
	return "", false
}
