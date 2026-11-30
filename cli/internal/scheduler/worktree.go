package scheduler

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

type jobWorktree struct {
	repoPath     string
	worktreePath string
	branchName   string
}

func isGitRepository(ctx context.Context, repoPath string) bool {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return false
	}
	out, err := gitCmd(ctx, repo, "rev-parse", "--is-inside-work-tree").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "true"
}

func sanitizeBranchSegment(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "job"
	}
	return out
}

// prepareJobWorktree creates an isolated git worktree under <repo>/.fabrik/worktrees/<jobID>
// when repoPath is a valid git repository with a HEAD commit.
func prepareJobWorktree(ctx context.Context, repoPath, jobID string) (*jobWorktree, error) {
	repo := strings.TrimSpace(repoPath)
	if !isGitRepository(ctx, repo) {
		return nil, fmt.Errorf("fabrik: worktree isolation requires a git repository (%q)", repo)
	}
	headCmd := gitCmd(ctx, repo, "rev-parse", "--verify", "HEAD")
	if out, err := headCmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("fabrik: worktree isolation requires a HEAD commit: %s", strings.TrimSpace(string(out)))
	}

	safeID := sanitizeBranchSegment(jobID)
	wtRoot := filepath.Join(repo, ".fabrik", "worktrees")
	if err := os.MkdirAll(wtRoot, 0o750); err != nil {
		return nil, err
	}
	wtPath := filepath.Join(wtRoot, safeID)
	if _, err := os.Stat(wtPath); err == nil {
		if _, rerr := gitCmd(ctx, repo, "worktree", "remove", "--force", wtPath).CombinedOutput(); rerr != nil {
			_ = rerr // Best-effort stale cleanup; RemoveAll below is the real fallback.
		}
		if rerr := os.RemoveAll(wtPath); rerr != nil {
			_ = rerr // Best-effort; worktree add reports a conflict if the path persists.
		}
	}
	branchName := fmt.Sprintf("fabrik-wt-%s-%d", safeID, time.Now().UnixNano()%100000)
	addCmd := gitCmd(ctx, repo, "worktree", "add", "-b", branchName, wtPath, "HEAD")
	if out, err := addCmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("fabrik: git worktree add failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return &jobWorktree{
		repoPath:     repo,
		worktreePath: wtPath,
		branchName:   branchName,
	}, nil
}

// finalize captures any uncommitted diff inside the worktree, removes the
// temporary worktree directory, and keeps the branch only if commits/changes exist.
func (w *jobWorktree) finalize(ctx context.Context) (capturedDiff string, branchNote string) {
	if w == nil {
		return "", ""
	}
	if ctx == nil {
		return "", ""
	}
	// Detach cancellation so cleanup completes even if the parent was
	// cancelled, while still inheriting request values.
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if ctx.Err() == nil {
		cleanCtx = ctx
	}

	if out, err := gitCmd(cleanCtx, w.worktreePath, "diff", "--no-color", "HEAD").Output(); err == nil {
		capturedDiff = string(out)
	}

	statusOut, serr := gitCmd(cleanCtx, w.worktreePath, "status", "--porcelain").Output()
	hasDirty := serr == nil && strings.TrimSpace(string(statusOut)) != ""

	revOut, rerr := gitCmd(cleanCtx, w.repoPath, "rev-list", "--count", "HEAD.."+w.branchName).Output()
	hasCommits := rerr == nil && strings.TrimSpace(string(revOut)) != "" && strings.TrimSpace(string(revOut)) != "0"

	if _, err := gitCmd(cleanCtx, w.repoPath, "worktree", "remove", "--force",
		w.worktreePath).CombinedOutput(); err != nil {
		if rerr := os.RemoveAll(w.worktreePath); rerr != nil {
			_ = rerr // Best-effort fallback; prune below still runs.
		}
	}
	if _, perr := gitCmd(cleanCtx, w.repoPath, "worktree", "prune").CombinedOutput(); perr != nil {
		_ = perr // Best-effort prune; a stale entry harms nothing.
	}

	if hasCommits || hasDirty {
		branchNote = "worktree branch: " + w.branchName
	} else {
		if _, derr := gitCmd(cleanCtx, w.repoPath, "branch", "-D", w.branchName).CombinedOutput(); derr != nil {
			_ = derr // Best-effort; the branch is a temporary artifact.
		}
	}
	return capturedDiff, branchNote
}

// gitCmd builds a `git -C <repo> ...` command with a hidden window.
// The binary is fixed and args are internally constructed from validated
// repo paths and sanitized branch segments, never raw user input.
func gitCmd(ctx context.Context, repo string, args ...string) *exec.Cmd {
	// #nosec G204 -- fixed "git" binary; args come from validated internal paths.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...)
	iexec.HideWindow(cmd)
	return cmd
}
