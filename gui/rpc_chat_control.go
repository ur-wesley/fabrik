package main

import (
	"context"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// DelegateTranscriptResult is the bounded child-session transcript read: the
// tail of the child thread's messages plus the stored task summary. A struct
// keeps the Wails binding to a single (result, error) shape.
type DelegateTranscriptResult struct {
	Messages []CanvasChatMessage `json:"messages"`
	Summary  string              `json:"summary"`
}

// Wave 4 chat control-plane RPCs (Hardening Matrix E13, E16): auto-continue,
// per-thread worktrees, ship-from-chat, async delegation and forwarded
// prompts. Every method scopes to (board_id, session_id) — resolved to
// ResBoard + ResChatSession (see remote_access_overrides.go) — except
// ResumeAutoContinue, which takes only sessionID and scopes to ResChatSession
// alone.

// SetAutoContinue toggles automatic continuation wakes for a chat thread.
func (s *ChatService) SetAutoContinue(boardID, sessionID string, enabled bool) (*CanvasACPSession, error) {
	return canvasapi.SetSessionAutoContinue(boardID, sessionID, enabled)
}

// ResumeAutoContinue resets the auto-continue circuit breaker and enqueues one
// manual continuation turn, draining it when the session is idle (E9).
func (s *ChatService) ResumeAutoContinue(sessionID string) error {
	sid := strings.TrimSpace(sessionID)
	sess, err := canvasapi.GetACPSession(sid)
	if err != nil {
		return err
	}
	if _, err := canvasapi.ResumeAutoContinue(sess.BoardID, sid); err != nil {
		return err
	}
	s.emitQueue(sid, "")
	return nil
}

// CreateWorktree creates an isolated git worktree for a chat thread on branch
// fabrik/chat-<slug>-<session>.
func (s *ChatService) CreateWorktree(boardID, sessionID, branchSlug string) (*canvasapi.ThreadWorktreeInfo, error) {
	return canvasapi.CreateThreadWorktree(s.bgCtx(), boardID, sessionID, branchSlug)
}

// GetWorktreeStatus reports the thread worktree's branch, ahead/behind and
// dirty state.
func (s *ChatService) GetWorktreeStatus(boardID, sessionID string) (*canvasapi.ThreadWorktreeStatus, error) {
	return canvasapi.GetThreadWorktreeStatus(s.bgCtx(), boardID, sessionID)
}

// RemoveWorktree tears a thread worktree down (force removes with uncommitted
// changes). Active PTY sessions inside the worktree are closed first via the
// worktree release hook.
func (s *ChatService) RemoveWorktree(boardID, sessionID string, force bool) error {
	return canvasapi.RemoveThreadWorktree(s.bgCtx(), boardID, sessionID, force)
}

// ShipCapabilities reports repo/worktree/gh/dirty/branch state for the ship menu.
func (s *ChatService) ShipCapabilities(boardID, sessionID string) (*canvasapi.ShipCapabilities, error) {
	return canvasapi.CheckShipCapabilities(s.bgCtx(), boardID, sessionID)
}

// ShipCommit commits the session worktree (or board repo) with message.
func (s *ChatService) ShipCommit(boardID, sessionID, message string, stageAll bool) (*canvasapi.ShipCommitResult, error) {
	return canvasapi.ShipCommit(s.bgCtx(), boardID, sessionID, message, stageAll)
}

// ShipPush pushes the current branch (setUpstream adds -u origin).
func (s *ChatService) ShipPush(boardID, sessionID string, setUpstream bool) (*canvasapi.ShipPushResult, error) {
	return canvasapi.ShipPush(s.bgCtx(), boardID, sessionID, setUpstream)
}

// ShipCreatePR opens a GitHub PR via `gh` for the session branch.
func (s *ChatService) ShipCreatePR(boardID, sessionID, title, body, base string, draft bool) (*canvasapi.ShipPRResult, error) {
	return canvasapi.ShipCreatePR(s.bgCtx(), boardID, sessionID, title, body, base, draft)
}

// ShipMergeWorktree merges the session worktree branch into its base branch
// (removeAfter also removes the worktree).
func (s *ChatService) ShipMergeWorktree(boardID, sessionID string, removeAfter bool) (*canvasapi.ShipMergeResult, error) {
	return canvasapi.ShipMergeWorktree(s.bgCtx(), boardID, sessionID, removeAfter)
}

// StartDelegate spawns a tracked async child session linked to the parent thread.
func (s *ChatService) StartDelegate(in canvasapi.StartDelegatedTaskInput) (*canvasapi.DelegatedTask, error) {
	task, err := canvasapi.StartDelegatedTask(s.bgCtx(), in)
	if err != nil {
		return nil, err
	}
	out := canvasapi.DelegatedTask(*task)
	return &out, nil
}

// ListDelegates returns every delegated task spawned from a parent session.
func (s *ChatService) ListDelegates(boardID, parentSessionID string) ([]canvasapi.DelegatedTask, error) {
	return sliceResult(canvasapi.ListDelegatedTasks(boardID, parentSessionID))
}

// ListBoardDelegates returns every delegated task belonging to a board.
func (s *ChatService) ListBoardDelegates(boardID string) ([]canvasapi.DelegatedTask, error) {
	return sliceResult(canvasapi.ListBoardDelegatedTasks(boardID))
}

// GetDelegate fetches one delegated task.
func (s *ChatService) GetDelegate(boardID, taskID string) (*canvasapi.DelegatedTask, error) {
	task, err := canvasapi.GetDelegatedTask(boardID, taskID)
	if err != nil {
		return nil, err
	}
	out := canvasapi.DelegatedTask(task)
	return &out, nil
}

// CancelDelegate cancels the child turn and marks the task cancelled.
func (s *ChatService) CancelDelegate(boardID, taskID string) error {
	_, err := canvasapi.CancelDelegatedTask(s.bgCtx(), boardID, taskID)
	return err
}

// ReadDelegateTranscript returns the bounded child-session transcript.
func (s *ChatService) ReadDelegateTranscript(boardID, taskID string, limit int) (*DelegateTranscriptResult, error) {
	msgs, summary, err := canvasapi.ReadDelegatedTaskTranscript(boardID, taskID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]CanvasChatMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, CanvasChatMessage(m))
	}
	return &DelegateTranscriptResult{Messages: out, Summary: summary}, nil
}

// ListForwardedPrompts returns pending child/job questions & permissions
// forwarded into a parent chat thread.
func (s *ChatService) ListForwardedPrompts(boardID, sessionID string) []canvasapi.ForwardedPrompt {
	return nonNilSlice(canvasapi.ListForwardedPrompts(boardID, sessionID))
}

// ReplyForwardedQuestion answers a pending forwarded question from the parent thread.
func (s *ChatService) ReplyForwardedQuestion(boardID, sessionID, requestID string, answers [][]string) error {
	return canvasapi.ReplyForwardedQuestionByOrigin(boardID, sessionID, requestID, answers)
}

// ReplyForwardedPermission decides a pending forwarded permission (once/always/reject).
func (s *ChatService) ReplyForwardedPermission(boardID, sessionID, requestID, outcome string) error {
	return canvasapi.ReplyForwardedPermissionByOrigin(boardID, sessionID, requestID, outcome)
}

// SpawnBuildChat creates an inline build/verify thread.
func (s *ChatService) SpawnBuildChat(ctx context.Context, in canvasapi.SpawnBuildChatInput) (*canvasapi.SpawnBuildChatResult, error) {
	res, err := canvasapi.SpawnBuildChat(s.bgCtx(), in)
	if err != nil {
		return nil, err
	}
	sess := CanvasACPSession(res.Session)
	if _, aerr := s.announceSession(&sess, nil); aerr != nil {
		return nil, aerr
	}
	res.Session = canvasapi.ACPSession(sess)
	if in.AutoStart {
		if strings.TrimSpace(res.InitialPrompt) != "" {
			sid := res.Session.ID
			prompt := res.InitialPrompt
			gitWrite := allowAgentGitWrite(ctx)
			go func() {
				defer func() { _ = recover() }()
				if _, serr := s.sendStream(sid, prompt, "", sendFromUser, gitWrite); serr != nil {
					boardID, repoPath, title := resolveChatSessionContext(sid)
					s.emit.Emit(CanvasEventChatError, chatErrorPayload(sid, boardID, repoPath, title, "", serr.Error()))
				}
			}()
		}
	}
	out := res
	return &out, nil
}

// SessionDiffStats reports git diff stats per session workdir.
func (s *ChatService) SessionDiffStats(boardID string) ([]canvasapi.SessionDiffStat, error) {
	return sliceResult(canvasapi.ListSessionDiffStats(s.bgCtx(), boardID))
}
