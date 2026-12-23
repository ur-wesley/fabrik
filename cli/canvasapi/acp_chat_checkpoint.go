package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/checkpoint"
)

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
