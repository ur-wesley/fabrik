package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/checkpoint"
)

// maxTurnDiffBytes caps the diff a turn changes card ships to the UI.
const maxTurnDiffBytes = 400_000

// checkpointSnapshotTimeout bounds one turn's checkpoint git work so a hung
// git can never block a turn's start or end indefinitely. A variable so tests
// can shrink it.
//
//nolint:gochecknoglobals // test seam: tests shrink the timeout to bound git work.
var checkpointSnapshotTimeout = 60 * time.Second

// checkpointGitCtx bounds the checkpoint git work of one turn stage.
func checkpointGitCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, checkpointSnapshotTimeout)
}

// TurnChanges is everything a turn did to the session's repository.
type TurnChanges struct {
	Diff string `json:"diff"`
	// RepoRoot is the git top level of the turn's checkpoint repository, "" when
	// the turn has none. Callers that apply a hunk need it, because the session's
	// own path may be a subdirectory of the repository.
	RepoRoot string                   `json:"repo_root"`
	Files    []checkpoint.ChangedFile `json:"files"`
	// Available is false when the turn has no checkpoint: a non-git working
	// directory, or a turn that is still running and has no after snapshot yet.
	Available bool `json:"available"`
	Truncated bool `json:"truncated"`
}

// checkpointRef is the private ref that holds one stage of a turn's snapshot.
func checkpointRef(sessionID, userMessageID, stage string) string {
	return fmt.Sprintf("refs/fabrik/checkpoints/%s/%s/%s", sessionID, userMessageID, stage)
}

// checkpointSessionRefPrefix is the ref namespace owned by one chat session.
func checkpointSessionRefPrefix(sessionID string) string {
	return fmt.Sprintf("refs/fabrik/checkpoints/%s/", sessionID)
}

// checkpointTurnIDs normalises the ids a turn's checkpoint is keyed by.
func checkpointTurnIDs(sessionID, userMessageID string) (string, string, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return "", "", errors.New("fabrik: session id is required")
	}
	uid := strings.TrimSpace(userMessageID)
	if uid == "" {
		return "", "", errors.New("fabrik: chat message id is required")
	}
	return sid, uid, nil
}

// beginTurnCheckpoint records the pre-turn snapshot of repo for the turn that
// userMessageID started. It is best-effort: a failure is logged and never
// fails or alters the turn, and a non-git repo records nothing.
func beginTurnCheckpoint(ctx context.Context, sessionID, userMessageID, repo string) {
	sid, uid, err := checkpointTurnIDs(sessionID, userMessageID)
	if err != nil || strings.TrimSpace(repo) == "" {
		return
	}
	// A hung git kills only this snapshot: the timeout expires, Snapshot fails
	// and the turn continues without a checkpoint.
	gctx, cancel := checkpointGitCtx(ctx)
	defer cancel()
	if !checkpoint.Available(gctx, repo) {
		return
	}
	sha, err := checkpoint.Snapshot(gctx, repo, checkpointRef(sid, uid, "before"))
	if err != nil {
		log.Printf("canvas chat: checkpoint before session=%s message=%s: %v", sid, uid, err)
		return
	}
	if err := canvasstore.PutChatCheckpointBefore(ctx, sid, uid, repo, sha); err != nil {
		log.Printf("canvas chat: checkpoint before session=%s message=%s: %v", sid, uid, err)
	}
}

// endTurnCheckpoint records the post-turn snapshot of a checkpointed turn. It
// runs for a turn that succeeded, failed or was cancelled, and is best-effort
// like beginTurnCheckpoint. A turn without a before snapshot is skipped, so a
// non-git session never gains a checkpoint row.
func endTurnCheckpoint(ctx context.Context, sessionID, userMessageID, repo string) {
	sid, uid, err := checkpointTurnIDs(sessionID, userMessageID)
	if err != nil || strings.TrimSpace(repo) == "" {
		return
	}
	_, ok, cpErr := canvasstore.GetChatCheckpoint(ctx, sid, uid)
	if cpErr != nil {
		log.Printf("canvas chat: checkpoint after session=%s message=%s: %v", sid, uid, cpErr)
		return
	}
	if !ok {
		return
	}
	gctx, cancel := checkpointGitCtx(ctx)
	defer cancel()
	if !checkpoint.Available(gctx, repo) {
		return
	}
	sha, err := checkpoint.Snapshot(gctx, repo, checkpointRef(sid, uid, "after"))
	if err != nil {
		log.Printf("canvas chat: checkpoint after session=%s message=%s: %v", sid, uid, err)
		return
	}
	if err := canvasstore.SetChatCheckpointAfter(ctx, sid, uid, sha); err != nil {
		log.Printf("canvas chat: checkpoint after session=%s message=%s: %v", sid, uid, err)
	}
}

// dropSessionCheckpoints deletes every ref a closed session left behind. It is
// best-effort, so closing a chat never fails on checkpoint cleanup.
func dropSessionCheckpoints(ctx context.Context, sessionID, repo string) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" || strings.TrimSpace(repo) == "" {
		return
	}
	if !checkpoint.Available(ctx, repo) {
		return
	}
	if err := checkpoint.DropRefs(ctx, repo, checkpointSessionRefPrefix(sid)); err != nil {
		log.Printf("canvas chat: checkpoint drop session=%s: %v", sid, err)
	}
}

// GetTurnChanges reports what one turn changed that is still present in the
// working tree, so the UI's changes card shrinks as files are undone. The turn
// baseline is the after snapshot when it exists, otherwise a snapshot of the
// current tree (a crash); a still-running turn with no after snapshot reports
// Available false. Available stays true whenever a checkpoint exists, even when
// every change has been undone.
func GetTurnChanges(sessionID, userMessageID string) (TurnChanges, error) {
	ctx := background()
	sid, uid, err := checkpointTurnIDs(sessionID, userMessageID)
	if err != nil {
		return TurnChanges{}, err
	}
	cp, ok, err := canvasstore.GetChatCheckpoint(ctx, sid, uid)
	if err != nil {
		return TurnChanges{}, err
	}
	if !ok || strings.TrimSpace(cp.BeforeSHA) == "" {
		return TurnChanges{Files: []checkpoint.ChangedFile{}}, nil
	}
	repo := strings.TrimSpace(cp.RepoPath)
	if repo == "" || !checkpoint.Available(ctx, repo) {
		return TurnChanges{Files: []checkpoint.ChangedFile{}}, nil
	}
	repoRoot, rootErr := checkpoint.Root(ctx, repo)
	if rootErr != nil {
		return TurnChanges{}, rootErr
	}

	// The end-of-turn baseline: the recorded after snapshot, or the current tree
	// when the after snapshot was lost. The current tree snapshot is needed in
	// both cases, to see which of the turn's changes are still there now.
	to, cur, hasBaseline, berr := turnDiffBaselines(ctx, repo, cp, sid, uid)
	if berr != nil {
		return TurnChanges{}, berr
	}
	if !hasBaseline {
		return TurnChanges{Files: []checkpoint.ChangedFile{}}, nil
	}

	turnFiles, err := checkpoint.Changes(ctx, repo, cp.BeforeSHA, to)
	if err != nil {
		return TurnChanges{}, err
	}
	turnPaths := make(map[string]struct{}, len(turnFiles))
	for _, file := range turnFiles {
		turnPaths[file.Path] = struct{}{}
	}
	nowFiles, err := checkpoint.Changes(ctx, repo, cp.BeforeSHA, cur)
	if err != nil {
		return TurnChanges{}, err
	}
	files := make([]checkpoint.ChangedFile, 0, len(nowFiles))
	paths := make([]string, 0, len(nowFiles))
	for _, file := range nowFiles {
		if _, ok := turnPaths[file.Path]; !ok {
			continue
		}
		files = append(files, file)
		paths = append(paths, file.Path)
	}

	// An all-undone turn has no paths to diff; an empty path list would make
	// checkpoint.Diff dump the whole tree.
	diff := ""
	if len(paths) > 0 {
		diff, err = checkpoint.Diff(ctx, repo, cp.BeforeSHA, cur, paths)
		if err != nil {
			return TurnChanges{}, err
		}
	}
	diff, truncated := truncateTurnDiff(diff)
	return TurnChanges{Available: true, Files: files, Diff: diff, Truncated: truncated, RepoRoot: repoRoot}, nil
}

// turnDiffBaselines resolves the turn's end state (to) and the current tree
// snapshot (cur). hasBaseline is false when the turn has no usable end state:
// a missing after snapshot for a still-active turn, or a non-git repository.
func turnDiffBaselines(
	ctx context.Context,
	repo string,
	cp canvasstore.ChatCheckpoint,
	sid, uid string,
) (to, cur string, hasBaseline bool, err error) {
	to = strings.TrimSpace(cp.AfterSHA)
	if to != "" {
		cur, err = throwawaySnapshot(ctx, repo, sid, uid)
		return to, cur, true, err
	}
	if GetActiveChatTurn(sid).Active {
		return "", "", false, nil
	}
	sha, serr := throwawaySnapshot(ctx, repo, sid, uid)
	if serr != nil {
		if errors.Is(serr, checkpoint.ErrNotGit) {
			return "", "", false, nil
		}
		return "", "", false, serr
	}
	// The tree now *is* the turn's end state, so one snapshot serves both.
	return sha, sha, true, nil
}

// UndoTurnFiles restores the turn's own changes to its before snapshot and
// returns the restored paths. A nil or empty paths list means the paths this
// turn changed (never "every path that differs from the snapshot"), so a file
// the user edited by hand outside the turn is left alone. It is refused while
// the session has a turn in flight, because that turn owns the tree.
func UndoTurnFiles(sessionID, userMessageID string, paths []string) ([]string, error) {
	ctx := background()
	sid, uid, err := checkpointTurnIDs(sessionID, userMessageID)
	if err != nil {
		return nil, err
	}
	release, err := beginHistoryChange(sid)
	if err != nil {
		return nil, err
	}
	defer release()
	cp, ok, err := canvasstore.GetChatCheckpoint(ctx, sid, uid)
	if err != nil {
		return nil, err
	}
	if !ok || strings.TrimSpace(cp.BeforeSHA) == "" {
		return nil, fmt.Errorf("fabrik: chat turn %s has no checkpoint to undo", uid)
	}
	repo := strings.TrimSpace(cp.RepoPath)
	if repo == "" || !checkpoint.Available(ctx, repo) {
		return nil, fmt.Errorf("fabrik: chat turn %s has no git repository to restore", uid)
	}
	if err = checkSharedRepoWriters(ctx, checkpointRootOrRepo(ctx, repo), sid); err != nil {
		return nil, err
	}
	targets := paths
	turnPaths, perr := turnChangedPaths(ctx, repo, cp, true)
	if perr != nil {
		return nil, perr
	}
	if len(targets) == 0 {
		// An empty turn changed nothing, so there is nothing to restore and an
		// empty path list must never reach RestorePaths (nil there means "all").
		if len(turnPaths) == 0 {
			return []string{}, nil
		}
		targets = turnPaths
	} else if perr := requireTurnPaths(targets, turnPaths); perr != nil {
		return nil, perr
	}
	restored, err := checkpoint.RestorePaths(ctx, repo, cp.BeforeSHA, targets)
	if err != nil {
		if restored == nil {
			restored = []string{}
		}
		return restored, err
	}
	if restored == nil {
		restored = []string{}
	}
	return restored, nil
}

// requireTurnPaths rejects a selection that names a path the turn did not change, so a caller can never make an undo
// write a path outside the turn's own footprint.
func requireTurnPaths(selected, turnPaths []string) error {
	changed := make(map[string]struct{}, len(turnPaths))
	for _, path := range turnPaths {
		changed[path] = struct{}{}
	}
	for _, path := range selected {
		if _, ok := changed[path]; !ok {
			return fmt.Errorf("fabrik: path %q was not changed by this turn", path)
		}
	}
	return nil
}

// turnChangedPaths lists the paths one checkpointed turn changed, in path
// order. The end state is the recorded after snapshot; a turn whose after
// snapshot was lost (crash) can only be bounded by the current tree, which
// fallbackToNow allows. It never widens to hand edits made after the turn when
// an after snapshot exists.
func turnChangedPaths(
	ctx context.Context,
	repo string,
	cp canvasstore.ChatCheckpoint,
	fallbackToNow bool,
) ([]string, error) {
	if strings.TrimSpace(cp.BeforeSHA) == "" {
		return []string{}, nil
	}
	to := strings.TrimSpace(cp.AfterSHA)
	if to == "" {
		if !fallbackToNow {
			return []string{}, nil
		}
		sha, err := throwawaySnapshot(ctx, repo, cp.SessionID, cp.UserMessageID)
		if err != nil {
			return nil, err
		}
		to = sha
	}
	changed, err := checkpoint.Changes(ctx, repo, cp.BeforeSHA, to)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(changed))
	for _, file := range changed {
		paths = append(paths, file.Path)
	}
	return paths, nil
}

// throwawaySnapshot captures the current working tree under a temporary ref
// and drops that ref again, for a turn whose end state is not on disk yet.
func throwawaySnapshot(ctx context.Context, repo, sessionID, userMessageID string) (string, error) {
	ref := checkpointRef(sessionID, userMessageID, "tmp")
	gctx, cancel := checkpointGitCtx(ctx)
	defer cancel()
	sha, err := checkpoint.Snapshot(gctx, repo, ref)
	if err != nil {
		return "", err
	}
	if derr := checkpoint.DropRefs(gctx, repo, ref); derr != nil {
		log.Printf("canvas chat: checkpoint drop tmp ref %s: %v", ref, derr)
	}
	return sha, nil
}

// checkSharedRepoWriters refuses a file restore when another writer owns the
// same working tree (E7): (a) any other active chat turn targeting repoRoot,
// (b) any running scheduler queue job on that tree, or (c) any running
// delegated child on that tree. It returns the blocking owner in the error.
func checkSharedRepoWriters(ctx context.Context, repoRoot, excludeSessionID string) error {
	root := normalizeRepoRoot(repoRoot)
	if root == "" {
		return nil
	}
	for sid := range defaultActiveTurns.startedSessions() {
		if strings.TrimSpace(sid) == "" || sid == excludeSessionID {
			continue
		}
		other, err := sessionRepoRoot(ctx, sid)
		if err != nil || other == "" {
			continue
		}
		if normalizeRepoRoot(other) == root {
			return fmt.Errorf("fabrik: cannot restore files: active turn in session %q targets the same repository", sid)
		}
	}
	if jobs, err := canvasstore.ListRunningQueueJobs(ctx); err == nil {
		for _, job := range jobs {
			for _, candidate := range []string{job.WorktreePath, job.RepoPath} {
				if normalizeRepoRoot(candidate) == root {
					return fmt.Errorf("fabrik: cannot restore files: running queue job %q targets the same working tree", job.ID)
				}
			}
		}
	}
	if tasks, err := canvasstore.ListRunningDelegatedTasks(ctx); err == nil {
		for _, task := range tasks {
			if normalizeRepoRoot(task.WorktreePath) == root {
				return fmt.Errorf("fabrik: cannot restore files: running delegated task %q targets the same working tree", task.ID)
			}
		}
	}
	return nil
}

// checkpointRootOrRepo resolves the repository top level for writer
// comparison, falling back to the recorded path when git cannot answer.
func checkpointRootOrRepo(ctx context.Context, repo string) string {
	if root, err := checkpoint.Root(ctx, repo); err == nil && strings.TrimSpace(root) != "" {
		return strings.TrimSpace(root)
	}
	return repo
}

// normalizeRepoRoot cleans a repo path for working-tree comparison,
// resolving symlinks best-effort so temp-dir aliases still match.
func normalizeRepoRoot(path string) string {
	cleaned := strings.TrimSpace(path)
	if cleaned == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil && strings.TrimSpace(resolved) != "" {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(cleaned)
}

// sessionRepoRoot resolves the working tree a session writes to: its bound
// worktree when set, otherwise its board's repository. Best-effort: unknown
// sessions report "" so a lookup failure never blocks a restore.
func sessionRepoRoot(ctx context.Context, sessionID string) (string, error) {
	sess, err := canvasstore.GetACPSession(ctx, sessionID)
	if err != nil {
		return "", err
	}
	if wt := strings.TrimSpace(sess.WorktreePath); wt != "" {
		return wt, nil
	}
	return resolveSessionRepoPath(ctx, sess, ""), nil
}

// truncateTurnDiff caps a unified diff at maxTurnDiffBytes on a rune boundary.
func truncateTurnDiff(diff string) (string, bool) {
	if len(diff) <= maxTurnDiffBytes {
		return diff, false
	}
	cut := diff[:maxTurnDiffBytes]
	for len(cut) > 0 {
		r, size := utf8.DecodeLastRuneInString(cut)
		if r != utf8.RuneError || size > 1 {
			break
		}
		cut = cut[:len(cut)-1]
	}
	return cut, true
}
