package canvasapi

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// ThreadWorktreeInfo describes a thread's isolated git worktree.
type ThreadWorktreeInfo struct {
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	BaseBranch string `json:"base_branch"`
}

// ThreadWorktreeStatus describes live worktree state.
type ThreadWorktreeStatus struct {
	Branch       string `json:"branch"`
	BaseBranch   string `json:"base_branch"`
	Path         string `json:"path"`
	AheadCount   int    `json:"ahead_count"`
	BehindCount  int    `json:"behind_count"`
	ChangedFiles int    `json:"changed_files"`
	Dirty        bool   `json:"dirty"`
}

// worktreeReleaseHooks run before a worktree directory is removed so Wave 4
// GUI code can plug TerminalService tab teardown without a circular import.
//
//nolint:gochecknoglobals // worktree release serialization is intentionally process-wide and mutex-guarded.
var worktreeReleaseMu sync.Mutex

//nolint:gochecknoglobals // hook registry is intentionally process-wide.
var worktreeReleaseHooks []func(worktreePath string)

// RegisterWorktreeReleaseHook adds a cleanup hook invoked with the worktree
// path before RemoveThreadWorktree deletes it.
func RegisterWorktreeReleaseHook(fn func(worktreePath string)) {
	if fn == nil {
		return
	}
	worktreeReleaseMu.Lock()
	worktreeReleaseHooks = append(worktreeReleaseHooks, fn)
	worktreeReleaseMu.Unlock()
}

func runWorktreeReleaseHooks(path string) {
	worktreeReleaseMu.Lock()
	hooks := append([]func(string){}, worktreeReleaseHooks...)
	worktreeReleaseMu.Unlock()
	for _, fn := range hooks {
		runWorktreeReleaseHook(fn, path)
	}
}

func gitRun(ctx context.Context, dir string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	//nolint:gosec // git binary with caller-controlled args; dir comes from board/session records.
	cmd := exec.CommandContext(cctx, "git", args...)
	//nolint:contextcheck // cmd.Cancel runs after parent ctx cancellation; cleanup requires an uncancelled timeout.
	iexec.ConfigureProcessTree(cmd)
	cmd.Env = iexec.MergeEnv(os.Environ(), []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never"})
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func boardRepoPath(ctx context.Context, boardID string) (string, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return "", fmt.Errorf("fabrik: board id is required")
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(board.ProjectID) == "" {
		return "", fmt.Errorf("fabrik: Link a repository to this project first")
	}
	proj, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return "", err
	}
	if proj.RepoPath == nil || strings.TrimSpace(*proj.RepoPath) == "" {
		return "", fmt.Errorf("fabrik: Link a repository to this project first")
	}
	return strings.TrimSpace(*proj.RepoPath), nil
}

func sanitizeBranchSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "chat"
	}
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "chat"
	}
	if len(out) > 48 {
		out = strings.Trim(out[:48], "-")
	}
	return out
}

func shortSessionID(id string) string {
	clean := strings.TrimSpace(id)
	for _, prefix := range []string{"cas-", "ccm-", "ccq-"} {
		clean = strings.TrimPrefix(clean, prefix)
	}
	clean = strings.ReplaceAll(clean, "-", "")
	if len(clean) > 8 {
		return clean[:8]
	}
	if clean == "" {
		return "thread"
	}
	return clean
}

// CreateThreadWorktree creates <repo>/.fabrik/worktrees/chat-<sessionID> on a
// fresh branch from HEAD and binds it to the session (E5, E9, E10).
func CreateThreadWorktree(ctx context.Context, boardID, sessionID, branchSlug string) (*ThreadWorktreeInfo, error) {
	boardID = strings.TrimSpace(boardID)
	sessionID = strings.TrimSpace(sessionID)
	if boardID == "" || sessionID == "" {
		return nil, fmt.Errorf("fabrik: board id and session id are required")
	}
	repo, err := boardRepoPath(ctx, boardID)
	if err != nil {
		return nil, err
	}
	if _, err = os.Stat(filepath.Join(repo, ".git")); err != nil {
		return nil, fmt.Errorf(
			"fabrik: not a git repository (initialize git and make an initial commit to enable worktrees & "+
				"checkpoints): %s", repo)
	}
	if out, herr := gitRun(ctx, repo, "rev-parse", "--verify", "HEAD"); herr != nil || strings.TrimSpace(out) == "" {
		return nil, fmt.Errorf(
			"fabrik: HEAD-less git repo: initialize git and make an initial commit to enable worktrees & checkpoints")
	}
	sess, err := canvasstore.GetACPSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(sess.BoardID) != boardID {
		return nil, fmt.Errorf("fabrik: session %s does not belong to board %s", sessionID, boardID)
	}
	baseBranch, err := gitRun(ctx, repo, "branch", "--show-current")
	if err != nil || strings.TrimSpace(baseBranch) == "" {
		baseBranch = "HEAD"
	} else {
		baseBranch = strings.TrimSpace(baseBranch)
	}
	slug := sanitizeBranchSlug(branchSlug)
	branch := "fabrik/chat-" + slug + "-" + shortSessionID(sessionID)
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(branchSlug)), "build-") {
		// Inline build threads use fabrik/build-<slug>-<short>; the caller
		// already embedded the short id in the slug.
		branch = "fabrik/" + slug
	}
	wtPath := filepath.Join(repo, ".fabrik", "worktrees", "chat-"+sessionID)
	if _, statErr := os.Stat(wtPath); statErr == nil {
		return nil, fmt.Errorf("fabrik: worktree already exists at %s", wtPath)
	}
	if out, err := gitRun(ctx, repo, "worktree", "add", "-b", branch, wtPath); err != nil {
		return nil, fmt.Errorf("fabrik: git worktree add failed: %s: %w", truncateFirstLine(out, 200), err)
	}
	if _, err := canvasstore.SetACPSessionWorktree(ctx, sessionID, wtPath, branch, baseBranch); err != nil {
		_, kerr := gitRun(ctx, repo, "worktree", "remove", "--force", wtPath)
		if kerr != nil {
			log.Printf("canvasapi: roll back worktree %s after a failed session write: %v", wtPath, kerr)
		}
		return nil, err
	}
	return &ThreadWorktreeInfo{Path: wtPath, Branch: branch, BaseBranch: baseBranch}, nil
}

// GetThreadWorktreeStatus reports branch, base, ahead/behind, dirty and file count.
func GetThreadWorktreeStatus(ctx context.Context, boardID, sessionID string) (*ThreadWorktreeStatus, error) {
	sessionID = strings.TrimSpace(sessionID)
	if strings.TrimSpace(boardID) == "" || sessionID == "" {
		return nil, fmt.Errorf("fabrik: board id and session id are required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	wtPath := strings.TrimSpace(sess.WorktreePath)
	if wtPath == "" {
		return nil, fmt.Errorf("fabrik: session %s has no worktree", sessionID)
	}
	branch := strings.TrimSpace(sess.WorktreeBranch)
	if out, err := gitRun(ctx, wtPath, "rev-parse", "--show-toplevel"); err == nil && strings.TrimSpace(out) != "" {
		if cur, cerr := gitRun(ctx, wtPath, "branch", "--show-current"); cerr == nil && strings.TrimSpace(cur) != "" {
			branch = strings.TrimSpace(cur)
		}
	} else {
		return nil, fmt.Errorf("fabrik: worktree path %s is not a git worktree", wtPath)
	}
	base := strings.TrimSpace(sess.BaseBranch)
	ahead, behind := worktreeDivergence(ctx, wtPath, base, branch)
	dirty, changed := worktreeDirtyState(ctx, wtPath)
	return &ThreadWorktreeStatus{
		Branch: branch, BaseBranch: base, Path: wtPath,
		AheadCount: ahead, BehindCount: behind, ChangedFiles: changed, Dirty: dirty,
	}, nil
}

// RemoveThreadWorktree tears down a thread worktree with the safe Windows
// cleanup sequence (E8): dirty check, release hooks, cancel active turn,
// releaseWorkDir, git worktree remove + prune, clear session binding.
func RemoveThreadWorktree(ctx context.Context, boardID, sessionID string, force bool) error {
	sessionID = strings.TrimSpace(sessionID)
	if strings.TrimSpace(boardID) == "" || sessionID == "" {
		return fmt.Errorf("fabrik: board id and session id are required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sessionID)
	if err != nil {
		return err
	}
	wtPath := strings.TrimSpace(sess.WorktreePath)
	if wtPath == "" {
		return fmt.Errorf("fabrik: session %s has no worktree", sessionID)
	}
	repo, repoErr := boardRepoPath(ctx, boardID)
	if repoErr != nil {
		repo = ""
	}
	if st, serr := GetThreadWorktreeStatus(ctx, boardID, sessionID); serr == nil && st.Dirty && !force {
		return fmt.Errorf("fabrik: worktree %s has uncommitted changes (use force to remove anyway)", wtPath)
	}
	if !force {
		if blocker := findWorktreeBlocker(ctx, sessionID, wtPath); blocker != "" {
			return fmt.Errorf("fabrik: worktree %s is in use by %s", wtPath, blocker)
		}
	}
	runWorktreeReleaseHooks(wtPath)
	if terrr := interruptTurn(ctx, sessionID); terrr != nil {
		log.Printf("canvasapi: interrupt session %s before worktree removal: %v", sessionID, terrr)
	}
	defaultACPRegistry.releaseWorkDir(wtPath)
	args := []string{"worktree", "remove", wtPath}
	if force {
		args = []string{"worktree", "remove", "--force", wtPath}
	}
	scopeDir := repo
	if strings.TrimSpace(scopeDir) == "" {
		scopeDir = wtPath
	}
	if out, err := gitRun(ctx, scopeDir, args...); err != nil {
		// If the worktree dir is already gone, treat as success after prune.
		if _, statErr := os.Stat(wtPath); statErr != nil {
			pruneWorktreeRecords(ctx, scopeDir)
			clearSessionWorktree(ctx, sessionID)
			//nolint:nilerr // the directory is already gone, so the worktree is removed.
			return nil
		}
		return fmt.Errorf("fabrik: git worktree remove failed (close editors/terminals locking %s first): %s: %w",
			wtPath, truncateFirstLine(out, 200), err)
	}
	pruneWorktreeRecords(ctx, scopeDir)
	clearSessionWorktree(ctx, sessionID)
	return nil
}

// worktreeDivergence returns how many commits the worktree branch is ahead of and
// behind its base branch. An unusable base branch yields zeroes.
func worktreeDivergence(ctx context.Context, wtPath, base, branch string) (ahead, behind int) {
	if base == "" || base == "HEAD" || branch == "" {
		return 0, 0
	}
	out, err := gitRun(ctx, wtPath, "rev-list", "--left-right", "--count", base+"..."+branch)
	if err != nil {
		return 0, 0
	}
	parts := strings.Fields(strings.TrimSpace(out))
	if len(parts) != 2 {
		return 0, 0
	}
	// rev-list A...B prints "<behind> <ahead>" (left=A, right=B).
	if n, nerr := strconv.Atoi(parts[0]); nerr == nil {
		behind = n
	}
	if n, nerr := strconv.Atoi(parts[1]); nerr == nil {
		ahead = n
	}
	return ahead, behind
}

// worktreeDirtyState reports whether the worktree has uncommitted changes and how
// many paths changed.
func worktreeDirtyState(ctx context.Context, wtPath string) (dirty bool, changed int) {
	out, err := gitRun(ctx, wtPath, "status", "--porcelain")
	if err != nil {
		return false, 0
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return false, 0
	}
	return true, len(strings.Split(out, "\n"))
}

// runWorktreeReleaseHook runs one release hook, logging a panic instead of
// unwinding the worktree removal that triggered it.
func runWorktreeReleaseHook(fn func(string), path string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("canvasapi: worktree release hook panicked for %s: %v", path, r)
		}
	}()
	fn(path)
}

// gitProbe runs a read-only git query whose failure only degrades a cosmetic
// field, so the error is logged and the empty output returned.
func gitProbe(ctx context.Context, dir string, args ...string) string {
	out, err := gitRun(ctx, dir, args...)
	if err != nil {
		log.Printf("canvasapi: git %s in %s: %v", strings.Join(args, " "), dir, err)
	}
	return out
}

// pruneWorktreeRecords drops stale worktree records for dir. It is best-effort:
// the worktree directory is already gone, so a failed prune only leaves records.
func pruneWorktreeRecords(ctx context.Context, dir string) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	if _, err := gitRun(ctx, dir, "worktree", "prune"); err != nil {
		log.Printf("canvasapi: prune worktree records in %s: %v", dir, err)
	}
}

// clearSessionWorktree forgets the session's worktree binding. It is best-effort:
// the worktree directory is already gone, so a failed write only leaves a stale
// path on the session row.
func clearSessionWorktree(ctx context.Context, sessionID string) {
	if _, err := canvasstore.SetACPSessionWorktree(ctx, sessionID, "", "", ""); err != nil {
		log.Printf("canvasapi: clear worktree binding of session %s: %v", sessionID, err)
	}
}

func findWorktreeBlocker(ctx context.Context, excludeSessionID, wtPath string) string {
	wtPath = strings.TrimSpace(wtPath)
	if wtPath == "" {
		return ""
	}
	if jobs, err := canvasstore.ListRunningQueueJobs(ctx); err == nil {
		for _, j := range jobs {
			if strings.TrimSpace(j.WorktreePath) == wtPath {
				return "queue job " + j.ID
			}
		}
	}
	if tasks, err := canvasstore.ListRunningDelegatedTasks(ctx); err == nil {
		for _, t := range tasks {
			if strings.TrimSpace(t.WorktreePath) == wtPath {
				return "delegated task " + t.ID
			}
		}
	}
	for sid, started := range ActiveChatTurnStarts() {
		if sid == excludeSessionID || started.IsZero() {
			continue
		}
		if sess, err := canvasstore.GetACPSession(ctx, sid); err == nil {
			if strings.TrimSpace(sess.WorktreePath) == wtPath {
				return "chat session " + sid
			}
		}
	}
	return ""
}
