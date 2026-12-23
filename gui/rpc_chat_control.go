package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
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
// T3 manages continuation natively; this returns the current session snapshot.
func (s *ChatService) SetAutoContinue(boardID, sessionID string, enabled bool) (*CanvasACPSession, error) {
	_, _ = boardID, enabled
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.GetSession(s.bgCtx(), sessionID)
}

// ResumeAutoContinue resets the auto-continue circuit breaker. T3 manages
// continuation natively, so this is a no-op once the backend is available.
func (s *ChatService) ResumeAutoContinue(sessionID string) error {
	_ = sessionID
	_, err := s.requireT3()
	return err
}

// CreateWorktree creates an isolated git worktree for a chat thread on branch
// fabrik/chat-<slug>-<session>.
func (s *ChatService) CreateWorktree(boardID, sessionID, branchSlug string) (*canvasapi.ThreadWorktreeInfo, error) {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.CreateWorktree(s.bgCtx(), sessionID, branchSlug)
}

// GetWorktreeStatus reports the thread worktree's branch, ahead/behind and
// dirty state.
func (s *ChatService) GetWorktreeStatus(boardID, sessionID string) (*canvasapi.ThreadWorktreeStatus, error) {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.GetWorktreeStatus(s.bgCtx(), sessionID)
}

// RemoveWorktree tears a thread worktree down (force removes with uncommitted
// changes). Active PTY sessions inside the worktree are closed first via the
// worktree release hook.
func (s *ChatService) RemoveWorktree(boardID, sessionID string, force bool) error {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	return b.RemoveWorktree(s.bgCtx(), sessionID, force)
}

// ShipCapabilities reports repo/worktree/gh/dirty/branch state for the ship menu.
func (s *ChatService) ShipCapabilities(boardID, sessionID string) (*canvasapi.ShipCapabilities, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return s.t3ShipCapabilities(b, boardID, sessionID)
}

// ShipCommit commits the session worktree (or board repo) with message.
func (s *ChatService) ShipCommit(boardID, sessionID, message string, stageAll bool) (*canvasapi.ShipCommitResult, error) {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.ShipCommit(s.bgCtx(), sessionID, message, stageAll)
}

// ShipPush pushes the current branch (setUpstream adds -u origin).
func (s *ChatService) ShipPush(boardID, sessionID string, setUpstream bool) (*canvasapi.ShipPushResult, error) {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.ShipPush(s.bgCtx(), sessionID, setUpstream)
}

// ShipCreatePR opens a GitHub PR via `gh` for the session branch.
func (s *ChatService) ShipCreatePR(boardID, sessionID, title, body, base string, draft bool) (*canvasapi.ShipPRResult, error) {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.ShipCreatePR(s.bgCtx(), sessionID, title, body, base, draft)
}

// ShipMergeWorktree merges the session worktree branch into its base branch
// (removeAfter also removes the worktree).
func (s *ChatService) ShipMergeWorktree(boardID, sessionID string, removeAfter bool) (*canvasapi.ShipMergeResult, error) {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.ShipMergeWorktree(s.bgCtx(), sessionID, removeAfter)
}

// StartDelegate spawns a tracked async child session linked to the parent thread.
func (s *ChatService) StartDelegate(in canvasapi.StartDelegatedTaskInput) (*canvasapi.DelegatedTask, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.StartDelegate(s.bgCtx(), in)
}

// ListDelegates returns every delegated task spawned from a parent session.
func (s *ChatService) ListDelegates(boardID, parentSessionID string) ([]canvasapi.DelegatedTask, error) {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return sliceResult(b.ListDelegates(s.bgCtx(), parentSessionID))
}

// ListBoardDelegates returns every delegated task belonging to a board.
func (s *ChatService) ListBoardDelegates(boardID string) ([]canvasapi.DelegatedTask, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return sliceResult(b.ListBoardDelegates(s.bgCtx(), boardID, s.ensureSessionBoardRepo(boardID)))
}

// GetDelegate fetches one delegated task.
func (s *ChatService) GetDelegate(boardID, taskID string) (*canvasapi.DelegatedTask, error) {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.GetDelegate(s.bgCtx(), taskID)
}

// CancelDelegate cancels the child turn and marks the task cancelled.
func (s *ChatService) CancelDelegate(boardID, taskID string) error {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	return b.Cancel(s.bgCtx(), taskID)
}

// ReadDelegateTranscript returns the bounded child-session transcript.
func (s *ChatService) ReadDelegateTranscript(boardID, taskID string, limit int) (*DelegateTranscriptResult, error) {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	msgs, err := b.ReadDelegateTranscript(s.bgCtx(), taskID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]CanvasChatMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, CanvasChatMessage(m))
	}
	return &DelegateTranscriptResult{Messages: out}, nil
}

// ListForwardedPrompts returns pending child/job questions & permissions
// forwarded into a parent chat thread.
func (s *ChatService) ListForwardedPrompts(boardID, sessionID string) []canvasapi.ForwardedPrompt {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return []canvasapi.ForwardedPrompt{}
	}
	items, err := b.ListPendingRuntimeRequests(s.bgCtx(), sessionID)
	if err != nil {
		return []canvasapi.ForwardedPrompt{}
	}
	return nonNilSlice(items)
}

// ReplyForwardedQuestion answers a pending forwarded question from the parent thread.
func (s *ChatService) ReplyForwardedQuestion(boardID, sessionID, requestID string, answers [][]string) error {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	if answers == nil {
		answers = [][]string{}
	}
	raw, err := json.Marshal(answers)
	if err != nil {
		return err
	}
	return b.ReplyQuestion(s.bgCtx(), sessionID, requestID, string(raw))
}

// ReplyForwardedPermission decides a pending forwarded permission (once/always/reject).
func (s *ChatService) ReplyForwardedPermission(boardID, sessionID, requestID, outcome string) error {
	_ = boardID
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	return b.ReplyPermission(s.bgCtx(), sessionID, requestID, outcome, "")
}

// SpawnBuildChat creates an inline build/verify thread.
func (s *ChatService) SpawnBuildChat(ctx context.Context, in canvasapi.SpawnBuildChatInput) (*canvasapi.SpawnBuildChatResult, error) {
	_ = ctx
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	boardID := strings.TrimSpace(in.BoardID)
	if boardID == "" {
		return nil, errors.New("fabrik: board id is required")
	}
	agent := "build"
	if strings.EqualFold(strings.TrimSpace(in.ThreadKind), "verify") {
		agent = "general"
	}
	thinkingLevel := strings.TrimSpace(in.ThinkingLevel)
	accessMode := strings.TrimSpace(in.AccessMode)
	toolsConfigJSON := ""
	if parentID := strings.TrimSpace(in.ParentSessionID); parentID != "" {
		if parent, perr := b.GetSession(s.bgCtx(), parentID); perr == nil && parent != nil {
			if thinkingLevel == "" {
				thinkingLevel = strings.TrimSpace(parent.ThinkingLevel)
			}
			if accessMode == "" {
				accessMode = strings.TrimSpace(parent.AccessMode)
			}
			toolsConfigJSON = strings.TrimSpace(parent.ToolsConfigJSON)
		}
	}
	scopeJSON := "{}"
	if len(in.ScopeThoughtIDs) > 0 {
		if raw, merr := json.Marshal(in.ScopeThoughtIDs); merr == nil {
			scopeJSON = string(raw)
		}
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		if agent == "general" {
			title = "Verify"
		} else {
			title = "Build"
		}
	}
	prompt := strings.TrimSpace(in.Prompt)
	plan := strings.TrimSpace(in.PlanMarkdown)
	if prompt == "" {
		prompt = plan
	} else if plan != "" {
		prompt = prompt + "\n\n" + plan
	}

	sess, err := b.StartSession(s.bgCtx(), t3engine.StartSessionInput{
		BoardID:         boardID,
		RepoPath:        s.ensureSessionBoardRepo(boardID),
		Title:           title,
		Provider:        in.Provider,
		Model:           in.Model,
		ScopeJSON:       scopeJSON,
		ToolsConfigJSON: toolsConfigJSON,
		Agent:           agent,
		ThinkingLevel:   thinkingLevel,
		AccessMode:      accessMode,
	})
	if err != nil {
		return nil, err
	}
	worktreeCreated := false
	if strings.EqualFold(strings.TrimSpace(in.Isolation), "worktree") {
		if _, werr := b.CreateWorktree(s.bgCtx(), sess.ID, "build-"+sess.ID); werr != nil {
			_ = b.Delete(s.bgCtx(), sess.ID)
			return nil, werr
		}
		worktreeCreated = true
		if updated, gerr := b.GetSession(s.bgCtx(), sess.ID); gerr == nil && updated != nil {
			sess = updated
		}
	}
	if in.AutoStart && prompt != "" {
		sid := sess.ID
		go func() {
			defer func() { _ = recover() }()
			_, _ = b.SendStream(s.bgCtx(), sid, prompt, "")
		}()
	}
	return &canvasapi.SpawnBuildChatResult{
		Session:         *sess,
		WorktreeCreated: worktreeCreated,
		InitialPrompt:   prompt,
	}, nil
}

// SessionDiffStats reports git diff stats per session workdir.
func (s *ChatService) SessionDiffStats(boardID string) ([]canvasapi.SessionDiffStat, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return sliceResult(b.SessionDiffStats(s.bgCtx(), boardID, s.ensureSessionBoardRepo(boardID)))
}
