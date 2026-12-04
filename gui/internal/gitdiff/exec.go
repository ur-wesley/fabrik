package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

type cappedErrBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (b *cappedErrBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rem := b.max - b.buf.Len()
	if rem > 0 {
		take := min(len(p), rem)
		_, _ = b.buf.Write(p[:take])
	}
	return len(p), nil
}

func (b *cappedErrBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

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

func runGitLimited(ctx context.Context, repo string, maxBytes int64, args ...string) ([]byte, bool, error) {
	cctx, cancel := context.WithTimeout(normContext(ctx), diffTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...) //nolint:gosec // fixed git binary, validated args
	proc.HideWindow(cmd)
	cmd.Dir = repo
	cmd.Env = repopath.GitEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	stderr := &cappedErrBuf{max: 64 << 10}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, false, err
	}
	readBuf, readErr := io.ReadAll(io.LimitReader(stdout, maxBytes+1))
	if int64(len(readBuf)) > maxBytes {
		cancel()
		_ = stdout.Close()
		_ = cmd.Wait()
		return readBuf[:maxBytes], true, nil
	}
	waitErr := cmd.Wait()
	if readErr != nil && waitErr == nil {
		waitErr = readErr
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = waitErr.Error()
		}
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			msg = fmt.Sprintf("timed out after %s", diffTimeout)
		}
		return readBuf, false, fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return readBuf, false, nil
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
