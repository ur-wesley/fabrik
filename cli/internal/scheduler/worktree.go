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
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "rev-parse", "--is-inside-work-tree")
	iexec.HideWindow(cmd)
	out, err := cmd.Output()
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
	headCmd := exec.CommandContext(ctx, "git", "-C", repo, "rev-parse", "--verify", "HEAD")
	iexec.HideWindow(headCmd)
	if out, err := headCmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("fabrik: worktree isolation requires a HEAD commit: %s", strings.TrimSpace(string(out)))
	}

	safeID := sanitizeBranchSegment(jobID)
	wtRoot := filepath.Join(repo, ".fabrik", "worktrees")
	if err := os.MkdirAll(wtRoot, 0o755); err != nil {
		return nil, err
	}
	wtPath := filepath.Join(wtRoot, safeID)
	if _, err := os.Stat(wtPath); err == nil {
		rmCmd := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "remove", "--force", wtPath)
		iexec.HideWindow(rmCmd)
		_, _ = rmCmd.CombinedOutput()
		_ = os.RemoveAll(wtPath)
	}
	branchName := fmt.Sprintf("fabrik-wt-%s-%d", safeID, time.Now().UnixNano()%100000)
	addCmd := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "add", "-b", branchName, wtPath, "HEAD")
	iexec.HideWindow(addCmd)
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
	cleanCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if ctx != nil && ctx.Err() == nil {
		cleanCtx = ctx
	}

	diffCmd := exec.CommandContext(cleanCtx, "git", "-C", w.worktreePath, "diff", "--no-color", "HEAD")
	iexec.HideWindow(diffCmd)
	if out, err := diffCmd.Output(); err == nil {
		capturedDiff = string(out)
	}

	statusCmd := exec.CommandContext(cleanCtx, "git", "-C", w.worktreePath, "status", "--porcelain")
	iexec.HideWindow(statusCmd)
	statusOut, _ := statusCmd.Output()
	hasDirty := strings.TrimSpace(string(statusOut)) != ""

	revCmd := exec.CommandContext(cleanCtx, "git", "-C", w.repoPath, "rev-list", "--count", "HEAD.."+w.branchName)
	iexec.HideWindow(revCmd)
	revOut, _ := revCmd.Output()
	hasCommits := strings.TrimSpace(string(revOut)) != "" && strings.TrimSpace(string(revOut)) != "0"

	rmCmd := exec.CommandContext(cleanCtx, "git", "-C", w.repoPath, "worktree", "remove", "--force", w.worktreePath)
	iexec.HideWindow(rmCmd)
	if _, err := rmCmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(w.worktreePath)
	}
	pruneCmd := exec.CommandContext(cleanCtx, "git", "-C", w.repoPath, "worktree", "prune")
	iexec.HideWindow(pruneCmd)
	_, _ = pruneCmd.CombinedOutput()

	if hasCommits || hasDirty {
		branchNote = "worktree branch: " + w.branchName
	} else {
		delCmd := exec.CommandContext(cleanCtx, "git", "-C", w.repoPath, "branch", "-D", w.branchName)
		iexec.HideWindow(delCmd)
		_, _ = delCmd.CombinedOutput()
	}
	return capturedDiff, branchNote
}
