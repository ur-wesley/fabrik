package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// enqueueMoveContinuePrompt is the store call that queues a move's continue
// prompt. It is a variable so tests can script a failure after staging.
//
//nolint:gochecknoglobals // test seam for a staged move's prompt enqueue.
var enqueueMoveContinuePrompt = canvasstore.EnqueueChatMessage

// stagedSessionMove is a chat-session move parked on an in-flight turn. The
// turn's finishChatTurn commits it after finalization so the live turn is never
// pulled out from under its provider session.
type stagedSessionMove struct {
	TargetBoardID string
	ProjectID     string
	ProjectTitle  string
	RepoPath      string
	SwitchTo      bool
}

// MoveChatSessionOptions configures one chat-session move.
type MoveChatSessionOptions struct {
	ContinuePrompt string
	SwitchTo       bool
	InFlight       bool
}

// MoveChatSessionResult reports the moved (or deferred) chat session and its
// destination project metadata.
type MoveChatSessionResult struct {
	OK           bool                   `json:"ok"`
	Session      canvasstore.ACPSession `json:"session"`
	ProjectID    string                 `json:"project_id"`
	ProjectTitle string                 `json:"project_title"`
	BoardID      string                 `json:"board_id"`
	RepoPath     string                 `json:"repo_path"`
	Deferred     bool                   `json:"deferred,omitempty"`
	Queued       bool                   `json:"queued,omitempty"`
}

// validateMovableSession loads sessionID and rejects moves that would strand
// another resource: archived sessions, worktree-bound chats, delegated child
// threads and chats with a running delegated task.
func validateMovableSession(ctx context.Context, sessionID string) (canvasstore.ACPSession, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return canvasstore.ACPSession{}, errors.New("fabrik: session id is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return canvasstore.ACPSession{}, err
	}
	if strings.TrimSpace(sess.ArchivedAt) != "" {
		return canvasstore.ACPSession{}, errors.New("fabrik: cannot move an archived chat session")
	}
	if strings.TrimSpace(sess.WorktreePath) != "" {
		return canvasstore.ACPSession{}, errors.New("fabrik: cannot move a chat with an active git worktree")
	}
	if strings.TrimSpace(sess.ParentSessionID) != "" {
		return canvasstore.ACPSession{}, errors.New("fabrik: cannot move a child/delegated thread")
	}
	tasks, err := canvasstore.ListDelegatedTasksByParent(ctx, sid)
	if err != nil {
		return canvasstore.ACPSession{}, err
	}
	for _, task := range tasks {
		if strings.EqualFold(strings.TrimSpace(task.Status), canvasstore.DelegatedStatusRunning) {
			return canvasstore.ACPSession{}, errors.New("fabrik: cannot move a chat with a running delegated task")
		}
	}
	return sess, nil
}

// MoveChatSessionToBoard moves a chat session to an existing target board. If
// the session has an in-flight turn, the move is staged and committed when that
// turn finishes; an idle session moves immediately.
func MoveChatSessionToBoard(
	ctx context.Context, sessionID, targetBoardID string, opts MoveChatSessionOptions,
) (MoveChatSessionResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	target := strings.TrimSpace(targetBoardID)
	if target == "" {
		return MoveChatSessionResult{}, errors.New("fabrik: board id is required")
	}
	board, err := canvasstore.GetBoard(ctx, target)
	if err != nil {
		return MoveChatSessionResult{}, err
	}
	proj, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return MoveChatSessionResult{}, err
	}
	repoPath := ""
	if proj.RepoPath != nil {
		repoPath = strings.TrimSpace(*proj.RepoPath)
	}
	return moveChatSessionToBoard(ctx, sessionID, board.ID, proj, repoPath, opts)
}

// MoveChatSessionToRepo moves a chat session into the project board linked to
// repoPath (creating the project and its Main board when needed).
func MoveChatSessionToRepo(
	ctx context.Context, sessionID, repoPath string, opts MoveChatSessionOptions,
) (MoveChatSessionResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return MoveChatSessionResult{}, errors.New("fabrik: session id is required")
	}
	if _, err := validateMovableSession(ctx, sid); err != nil {
		return MoveChatSessionResult{}, err
	}
	abs, err := canvasstore.ValidateRepoPath(repoPath)
	if err != nil {
		return MoveChatSessionResult{}, err
	}
	proj, board, err := canvasstore.EnsureProjectBoardForRepo(ctx, "", abs)
	if err != nil {
		return MoveChatSessionResult{}, err
	}
	return moveChatSessionToBoard(ctx, sid, board.ID, proj, abs, opts)
}

func moveChatSessionToBoard(
	ctx context.Context,
	sessionID, targetBoardID string,
	proj canvasstore.Project,
	repoPath string,
	opts MoveChatSessionOptions,
) (MoveChatSessionResult, error) {
	sess, err := validateMovableSession(ctx, sessionID)
	if err != nil {
		return MoveChatSessionResult{}, err
	}
	if _, err := canvasstore.GetBoard(ctx, targetBoardID); err != nil {
		return MoveChatSessionResult{}, err
	}
	if strings.TrimSpace(sess.BoardID) == strings.TrimSpace(targetBoardID) {
		return MoveChatSessionResult{}, errors.New("fabrik: chat session is already in this project")
	}

	projTitle := strings.TrimSpace(proj.Title)
	// A live turn owns the session until finishChatTurn commits its deferred
	// move, so stage the request instead of racing its provider stream.
	mv := stagedSessionMove{
		TargetBoardID: targetBoardID,
		ProjectID:     proj.ID,
		ProjectTitle:  projTitle,
		RepoPath:      repoPath,
		SwitchTo:      opts.SwitchTo,
	}
	if defaultActiveTurns.stageSessionMove(sess.ID, mv) {
		defaultActiveTurns.emitSynthetic(sess.ID, "", PatchEvent{
			Kind:   canvasacp.EventKindActivity,
			Title:  "Moving chat to " + projTitle + " after this turn",
			Status: "running",
			TS:     time.Now().UnixMilli(),
		})
		prompt := strings.TrimSpace(opts.ContinuePrompt)
		if prompt != "" {
			if _, qerr := enqueueMoveContinuePrompt(ctx, sess.ID, prompt, ""); qerr != nil {
				defaultActiveTurns.clearStagedSessionMove(sess.ID)
				return MoveChatSessionResult{}, qerr
			}
		}
		return MoveChatSessionResult{
			OK:           true,
			Session:      sess,
			ProjectID:    proj.ID,
			ProjectTitle: projTitle,
			BoardID:      targetBoardID,
			RepoPath:     repoPath,
			Deferred:     true,
			Queued:       prompt != "",
		}, nil
	}

	release, err := beginHistoryChange(sess.ID)
	if err != nil {
		return MoveChatSessionResult{}, err
	}
	defer release()
	updated, err := commitSessionMove(ctx, sess.ID, targetBoardID, proj.ID, projTitle, repoPath, opts.SwitchTo)
	if err != nil {
		return MoveChatSessionResult{}, err
	}
	res := MoveChatSessionResult{
		OK:           true,
		Session:      updated,
		ProjectID:    proj.ID,
		ProjectTitle: projTitle,
		BoardID:      targetBoardID,
		RepoPath:     repoPath,
	}
	prompt := strings.TrimSpace(opts.ContinuePrompt)
	if prompt != "" {
		if _, qerr := enqueueMoveContinuePrompt(ctx, sess.ID, prompt, ""); qerr != nil {
			return res, qerr
		}
		res.Queued = true
		if cont := controlContinuation(); cont.triggerDrain != nil {
			cont.triggerDrain(targetBoardID, sess.ID)
		}
	}
	return res, nil
}

// commitSessionMove performs the atomic store move plus the live-session drop,
// persisted activity marker and separately-scoped control-plane events. It is
// shared by the idle path and finishChatTurn's deferred mid-turn path.
func commitSessionMove(
	ctx context.Context,
	sid, targetBoardID, projectID, projectTitle, repoPath string,
	switchTo bool,
) (canvasstore.ACPSession, error) {
	oldBoardID, updated, err := canvasstore.MoveACPSessionBoard(ctx, sid, targetBoardID)
	if err != nil {
		return canvasstore.ACPSession{}, err
	}
	controlBackgroundCompaction().Invalidate(sid)
	controlIdleCompaction().Cancel(sid)
	dropLiveChatSession(sid)
	title := sessionMoveTitle(projectTitle)
	if _, aerr := canvasstore.AppendChatMessage(
		ctx, sid, "assistant", "", "", sessionMoveActivityJSON(title),
	); aerr != nil {
		log.Printf("canvasapi: record chat move for session %s: %v", sid, aerr)
	}
	// Each event carries a single board so remote event scoping never sees two
	// repositories in one payload. The outbound event deliberately omits the
	// session id: that session now belongs to the target board.
	emitControlEvent(CanvasEventBoardChanged, oldBoardID, "", map[string]any{
		"reason": "session-moved-out",
	})
	emitControlEvent(CanvasEventBoardChanged, targetBoardID, sid, map[string]any{
		"reason": "session-moved-in",
	})
	emitControlEvent(CanvasEventChatSessionMoved, targetBoardID, sid, map[string]any{
		"project_id":    projectID,
		"project_title": projectTitle,
		"repo_path":     repoPath,
		"switch_to":     switchTo,
	})
	emitControlEvent(CanvasEventChatHistoryChanged, targetBoardID, sid, map[string]any{
		"reason": "project-moved",
	})
	updated.ReplayPending = true
	updated.ProviderSessionID = ""
	return updated, nil
}

// sessionMoveTitle is the persisted activity line for a completed move.
func sessionMoveTitle(projectTitle string) string {
	return fmt.Sprintf("Moved chat to project %q", strings.TrimSpace(projectTitle))
}

// sessionMoveActivityJSON renders the persisted activity marker the chat feed
// replays after a reload.
func sessionMoveActivityJSON(title string) string {
	raw, err := json.Marshal([]PatchEvent{{
		Kind:   canvasacp.EventKindActivity,
		Title:  title,
		Status: "done",
		TS:     time.Now().UnixMilli(),
	}})
	if err != nil {
		return "[]"
	}
	return string(raw)
}
