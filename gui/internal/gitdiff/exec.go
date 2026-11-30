package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

func normContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func validateGitRepo(repoPath string) (string, error) {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return "", errors.New("repository path is required")
	}
	if !repopath.IsGitRepo(repo) {
		return "", errors.New("not a git repository")
	}
	return repo, nil
}

func runGit(ctx context.Context, repo string, args ...string) (string, error) {
	return runGitTimeout(ctx, repo, diffTimeout, args...)
}

// runGitTimeout runs git in repo with an explicit timeout. Interactive
// credential prompts are disabled so a call never waits on a terminal.
func runGitTimeout(ctx context.Context, repo string, timeout time.Duration, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(normContext(ctx), timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...) //nolint:gosec // fixed git binary, validated args
	proc.HideWindow(cmd)
	cmd.Dir = repo
	cmd.Env = repopath.GitEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			msg = fmt.Sprintf("timed out after %s", timeout)
		}
		return stdout.String(), fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

func runGitAllowExit(ctx context.Context, repo string, args ...string) (string, bool) {
	out, err := runGit(ctx, repo, args...)
	return out, err == nil
}

func gitHasHead(ctx context.Context, repo string) bool {
	_, ok := runGitAllowExit(ctx, repo, "rev-parse", "--verify", "HEAD")
	return ok
}

func resolveBranchBaseRef(ctx context.Context, repo string) string {
	for _, ref := range []string{"origin/main", "origin/master", "main", "master"} {
		if _, ok := runGitAllowExit(ctx, repo, "rev-parse", "--verify", ref); ok {
			if mb, mok := runGitAllowExit(ctx, repo, "merge-base", ref, "HEAD"); mok {
				if clean := strings.TrimSpace(mb); clean != "" {
					return clean
				}
			}
		}
	}
	if _, ok := runGitAllowExit(ctx, repo, "rev-parse", "--verify", "HEAD~1"); ok {
		return "HEAD~1"
	}
	return "HEAD"
}
