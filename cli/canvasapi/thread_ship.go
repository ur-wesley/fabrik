package canvasapi

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// Ship results and capabilities (E5).
type (
	ShipCommitResult struct {
		CommitSHA string `json:"commit_sha"`
		Subject   string `json:"subject"`
		Branch    string `json:"branch"`
	}
	ShipPushResult struct {
		PushedBranch string `json:"pushed_branch"`
	}
	ShipPRResult struct {
		URL string `json:"url"`
	}
	ShipMergeResult struct {
		CommitSHA string `json:"commit_sha,omitempty"`
		Merged    bool   `json:"merged"`
	}
	ShipCapabilities struct {
		Branch      string `json:"branch"`
		BaseBranch  string `json:"base_branch"`
		AheadCount  int    `json:"ahead_count"`
		HasRepo     bool   `json:"has_repo"`
		HasWorktree bool   `json:"has_worktree"`
		GhAvailable bool   `json:"gh_available"`
		Dirty       bool   `json:"dirty"`
	}
)

// ErrGhMissing is returned when `gh` is not on PATH.
type GhMissingError struct{ Msg string }

func (e *GhMissingError) Error() string { return e.Msg }

// shipRepoDir resolves the working directory for ship actions: the session
// worktree when set (and present), else the board repo path. Home boards
// without a repo get a typed guidance error.
func shipRepoDir(ctx context.Context, boardID, sessionID string) (string, canvasstore.ACPSession, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "", canvasstore.ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sessionID)
	if err != nil {
		return "", canvasstore.ACPSession{}, err
	}
	if wt := strings.TrimSpace(sess.WorktreePath); wt != "" {
		if info, serr := os.Stat(wt); serr == nil && info.IsDir() {
			return wt, sess, nil
		}
	}
	repo, err := boardRepoPath(ctx, strings.TrimSpace(boardID))
	if err != nil {
		return "", sess, err
	}
	return repo, sess, nil
}

func gitStatusPorcelain(ctx context.Context, dir string) (string, error) {
	return gitRun(ctx, dir, "status", "--porcelain")
}

// porcelainDirtyIgnoringFabrik reports whether git status shows real changes.
// Untracked `.fabrik/` runtime metadata (worktrees, caches) never counts as
// dirty: thread worktrees live under `<repo>/.fabrik/worktrees/`, so a plain
// `git status --porcelain` is always "dirty" once any worktree exists.
func porcelainDirtyIgnoringFabrik(ctx context.Context, dir string) (bool, error) {
	out, err := gitStatusPorcelain(ctx, dir)
	if err != nil {
		return false, err
	}
	for _, line := range splitLines(strings.TrimSpace(out)) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) > 2 && line[:2] == "??" {
			path := strings.TrimSpace(line[2:])
			path = strings.Trim(path, `"`)
			if path == ".fabrik" || strings.HasPrefix(path, ".fabrik/") {
				continue
			}
		}
		return true, nil
	}
	return false, nil
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// ShipCommit commits in the session worktree (or board repo).
func ShipCommit(ctx context.Context, boardID, sessionID, message string, stageAll bool) (*ShipCommitResult, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return nil, fmt.Errorf("fabrik: commit message is required")
	}
	dir, sess, err := shipRepoDir(ctx, boardID, sessionID)
	if err != nil {
		return nil, err
	}
	_ = sess
	dirty, err := porcelainDirtyIgnoringFabrik(ctx, dir)
	if err != nil {
		return nil, fmt.Errorf("fabrik: git status failed: %w", err)
	}
	if !dirty {
		return nil, fmt.Errorf("fabrik: nothing to commit (working tree clean)")
	}
	if stageAll {
		if out, serr := gitRun(ctx, dir, "add", "-A", "--", ".", ":!.fabrik"); serr != nil {
			return nil, fmt.Errorf("fabrik: git add failed: %s: %w", truncateFirstLine(out, 200), serr)
		}
	}
	if out, cerr := gitRun(ctx, dir, "commit", "-m", message); cerr != nil {
		return nil, fmt.Errorf("fabrik: git commit failed: %s: %w", truncateFirstLine(out, 300), cerr)
	}
	sha, err := gitRun(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("fabrik: git rev-parse HEAD failed: %w", err)
	}
	subject := gitProbe(ctx, dir, "log", "-1", "--format=%s")
	branch := gitProbe(ctx, dir, "branch", "--show-current")
	if _, merr := canvasstore.AppendChatMessage(ctx, strings.TrimSpace(sessionID), "system",
		fmt.Sprintf("Committed %s %s", truncateFirstLine(sha, 12), truncateFirstLine(subject, 120)), "", ""); merr != nil {
		log.Printf("canvasapi: record commit notice for session %s: %v", sessionID, merr)
	}
	markShippedIfBuild(ctx, sessionID)
	return &ShipCommitResult{
		CommitSHA: strings.TrimSpace(sha), Subject: strings.TrimSpace(subject), Branch: strings.TrimSpace(branch),
	}, nil
}

// ShipPush pushes the current branch.
func ShipPush(ctx context.Context, boardID, sessionID string, setUpstream bool) (*ShipPushResult, error) {
	dir, _, err := shipRepoDir(ctx, boardID, sessionID)
	if err != nil {
		return nil, err
	}
	branch, err := gitRun(ctx, dir, "branch", "--show-current")
	if err != nil || strings.TrimSpace(branch) == "" {
		return nil, fmt.Errorf("fabrik: cannot determine current branch (detached HEAD?)")
	}
	branch = strings.TrimSpace(branch)
	var out string
	if setUpstream {
		out, err = gitRun(ctx, dir, "push", "-u", "origin", branch)
	} else {
		out, err = gitRun(ctx, dir, "push")
	}
	if err != nil {
		return nil, fmt.Errorf("fabrik: git push failed: %s: %w", truncateFirstLine(out, 300), err)
	}
	return &ShipPushResult{PushedBranch: branch}, nil
}

// ShipCreatePR creates a PR via `gh`.
func ShipCreatePR(
	ctx context.Context,
	boardID, sessionID, title, body, base string,
	draft bool,
) (*ShipPRResult, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return nil, fmt.Errorf("fabrik: PR title is required")
	}
	dir, _, err := shipRepoDir(ctx, boardID, sessionID)
	if err != nil {
		return nil, err
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		return nil, &GhMissingError{Msg: "fabrik: gh CLI not found (install GitHub CLI to create PRs)"}
	}
	args := []string{"pr", "create", "--title", title}
	if strings.TrimSpace(body) != "" {
		args = append(args, "--body", strings.TrimSpace(body))
	}
	if strings.TrimSpace(base) != "" {
		args = append(args, "--base", strings.TrimSpace(base))
	}
	if draft {
		args = append(args, "--draft")
	}
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	//nolint:gosec // gh binary resolved via LookPath; args are caller PR fields.
	cmd := exec.CommandContext(cctx, gh, args...)
	//nolint:contextcheck // cmd.Cancel runs after parent ctx cancellation; cleanup requires an uncancelled timeout.
	iexec.ConfigureProcessTree(cmd)
	cmd.Dir = dir
	raw, err := cmd.CombinedOutput()
	out := strings.TrimSpace(string(raw))
	if err != nil {
		lower := strings.ToLower(out)
		if strings.Contains(lower, "not logged") || strings.Contains(lower, "auth") || strings.Contains(lower, "no token") {
			return nil, fmt.Errorf("fabrik: gh is not authenticated (run `gh auth login` first): %s",
				truncateFirstLine(out, 300))
		}
		return nil, fmt.Errorf("fabrik: gh pr create failed: %s: %w", truncateFirstLine(out, 300), err)
	}
	url := out
	// gh prints the PR URL on the last line.
	if lines := strings.Split(out, "\n"); len(lines) > 0 {
		url = strings.TrimSpace(lines[len(lines)-1])
	}
	if _, merr := canvasstore.AppendChatMessage(ctx, strings.TrimSpace(sessionID), "system",
		"Created PR: "+url, "", ""); merr != nil {
		log.Printf("canvasapi: record PR notice for session %s: %v", sessionID, merr)
	}
	markShippedIfBuild(ctx, sessionID)
	return &ShipPRResult{URL: url}, nil
}

// ShipMergeWorktree merges the session worktree branch into its base branch in
// the main repo (fast-forward when possible, else merge commit).
func ShipMergeWorktree(ctx context.Context, boardID, sessionID string, removeAfter bool) (*ShipMergeResult, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, fmt.Errorf("fabrik: session id is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	wtBranch := strings.TrimSpace(sess.WorktreeBranch)
	base := strings.TrimSpace(sess.BaseBranch)
	wtPath := strings.TrimSpace(sess.WorktreePath)
	if wtBranch == "" || base == "" || wtPath == "" {
		return nil, fmt.Errorf("fabrik: session %s has no worktree to merge", sessionID)
	}
	repo, err := boardRepoPath(ctx, strings.TrimSpace(boardID))
	if err != nil {
		return nil, err
	}
	if dirty, serr := porcelainDirtyIgnoringFabrik(ctx, wtPath); serr == nil && dirty {
		return nil, fmt.Errorf("fabrik: worktree %s is dirty (commit or stash first)", wtPath)
	}
	if dirty, serr := porcelainDirtyIgnoringFabrik(ctx, repo); serr == nil && dirty {
		return nil, fmt.Errorf("fabrik: main repo %s is dirty (commit or stash first)", repo)
	}
	if out, err := gitRun(ctx, repo, "checkout", base); err != nil {
		return nil, fmt.Errorf("fabrik: git checkout %s failed: %s: %w", base, truncateFirstLine(out, 200), err)
	}
	if out, err := gitRun(ctx, repo, "merge", "--no-edit", wtBranch); err != nil {
		return nil, fmt.Errorf("fabrik: git merge %s into %s failed (resolve conflicts first): %s: %w",
			wtBranch, base, truncateFirstLine(out, 300), err)
	}
	sha := gitProbe(ctx, repo, "rev-parse", "HEAD")
	res := &ShipMergeResult{Merged: true, CommitSHA: strings.TrimSpace(sha)}
	if removeAfter {
		if err := RemoveThreadWorktree(ctx, boardID, sessionID, false); err != nil {
			return res, fmt.Errorf("fabrik: merged %s but worktree removal failed: %w", wtBranch, err)
		}
	}
	markShippedIfBuild(ctx, sessionID)
	return res, nil
}

// markShippedIfBuild transitions build threads to shipped after ship actions.
func markShippedIfBuild(ctx context.Context, sessionID string) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return
	}
	ctx = context.WithoutCancel(ctx)
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(sess.ThreadKind), "build") {
		return
	}
	if _, uerr := canvasstore.UpdateACPSessionBuildStatus(ctx, sid, "shipped"); uerr != nil {
		log.Printf("canvasapi: mark session %s shipped: %v", sid, uerr)
	}
}

// CheckShipCapabilities reports repo/worktree/gh/dirty/branch state.
func CheckShipCapabilities(ctx context.Context, boardID, sessionID string) (*ShipCapabilities, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, fmt.Errorf("fabrik: session id is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	caps := &ShipCapabilities{BaseBranch: strings.TrimSpace(sess.BaseBranch)}
	if wt := strings.TrimSpace(sess.WorktreePath); wt != "" {
		if info, serr := os.Stat(wt); serr == nil && info.IsDir() {
			caps.HasWorktree = true
		}
	}
	repo := ""
	if r, rerr := boardRepoPath(ctx, strings.TrimSpace(boardID)); rerr == nil {
		repo = r
		caps.HasRepo = true
	}
	if _, err := exec.LookPath("gh"); err == nil {
		caps.GhAvailable = true
	}
	dir := ""
	if caps.HasWorktree {
		dir = strings.TrimSpace(sess.WorktreePath)
		caps.Branch = strings.TrimSpace(sess.WorktreeBranch)
	} else if repo != "" {
		dir = repo
		if cur, cerr := gitRun(ctx, dir, "branch", "--show-current"); cerr == nil {
			caps.Branch = strings.TrimSpace(cur)
		}
	}
	if dir != "" {
		fillShipWorktreeState(ctx, caps, dir, repo)
	}
	return caps, nil
}

// fillShipWorktreeState adds the dirty flag and the ahead count of the branch the
// capabilities describe. Both probes are best-effort: an unreadable worktree
// leaves the zero values in place.
func fillShipWorktreeState(ctx context.Context, caps *ShipCapabilities, dir, repo string) {
	if dirty, serr := porcelainDirtyIgnoringFabrik(ctx, dir); serr == nil && dirty {
		caps.Dirty = true
	}
	if caps.BaseBranch == "" || caps.BaseBranch == "HEAD" || caps.Branch == "" || repo == "" {
		return
	}
	out, err := gitRun(ctx, dir, "rev-list", "--left-right", "--count", caps.BaseBranch+"..."+caps.Branch)
	if err != nil {
		return
	}
	parts := strings.Fields(strings.TrimSpace(out))
	if len(parts) != 2 {
		return
	}
	if n, serr := strconv.Atoi(parts[1]); serr == nil {
		caps.AheadCount = n
	}
}
