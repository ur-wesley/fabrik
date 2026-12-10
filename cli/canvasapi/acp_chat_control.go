package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasdecide"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// PauseChatQueueIfNonEmpty pauses a session's queue only when it holds at least
// one queued message, returning true when it paused. An empty queue has
// nothing to hold back, and a pause written for it would outlive the queue and
// keep the session paused until the user presses Resume on an empty chip row.
// The GUI calls this to pause and emit queue state; CLI history changes call it
// best-effort for the same protection.
func PauseChatQueueIfNonEmpty(sessionID string) (bool, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return false, errors.New("fabrik: session id is required")
	}
	items, err := canvasstore.ListChatQueue(ctx, sid)
	if err != nil {
		return false, err
	}
	if len(items) == 0 {
		return false, nil
	}
	if err := canvasstore.SetChatQueuePaused(ctx, sid, true); err != nil {
		return false, err
	}
	return true, nil
}

// pauseQueueIfNonEmpty pauses a session's queue only when it holds at least one queued message. An empty queue has
// nothing to hold back, and a pause written for it would outlive the queue and keep the session paused until the user
// presses Resume on an empty chip row.
func pauseQueueIfNonEmpty(ctx context.Context, sessionID string) error {
	items, err := canvasstore.ListChatQueue(ctx, sessionID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	return canvasstore.SetChatQueuePaused(ctx, sessionID, true)
}

// SetChatThinking updates a session's thinking_level override and refreshes its handle.
func SetChatThinking(sessionID, thinkingLevel string) (ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	normalized, err := canvasstore.NormalizeOptionalThinkingLevel(thinkingLevel)
	if err != nil {
		return ACPSession{}, err
	}
	sess, err := canvasstore.SetACPSessionThinking(ctx, sid, normalized)
	if err != nil {
		return ACPSession{}, err
	}
	defaultChatStore.update(sid, func(h *SessionHandle) {
		h.ThinkingLevel = sess.ThinkingLevel
	})
	return sess, nil
}

// SetChatAgent updates a session's active primary agent and refreshes its handle.
func SetChatAgent(sessionID, agent string) (ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	normalized, err := canvasstore.NormalizeCanvasAgent(agent)
	if err != nil {
		return ACPSession{}, err
	}
	sess, err := canvasstore.SetACPSessionAgent(ctx, sid, normalized)
	if err != nil {
		return ACPSession{}, err
	}
	defaultChatStore.update(sid, func(h *SessionHandle) {
		h.Agent = sess.Agent
	})
	return sess, nil
}

// SetChatAccessMode updates a session's directory access mode and refreshes its handle.
func SetChatAccessMode(sessionID, accessMode string) (ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	normalized, err := canvasstore.NormalizeOptionalAccessMode(accessMode)
	if err != nil {
		return ACPSession{}, err
	}
	sess, err := canvasstore.SetACPSessionAccessMode(ctx, sid, normalized)
	if err != nil {
		return ACPSession{}, err
	}
	defaultChatStore.update(sid, func(h *SessionHandle) {
		if sess.AccessMode != "" {
			h.AccessMode = sess.AccessMode
		} else if cfg, err := canvasstore.GetCanvasConfig(ctx); err == nil &&
			strings.TrimSpace(cfg.ACP.DefaultAccessMode) != "" {
			h.AccessMode = cfg.ACP.DefaultAccessMode
		} else {
			h.AccessMode = canvasstore.AccessModeFull
		}
	})
	return sess, nil
}

// ArchiveChat toggles a session's archived marker.
func ArchiveChat(sessionID string, archived bool) (ACPSession, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	return canvasstore.SetACPSessionArchived(background(), sid, archived)
}

// RenameChat updates a session's title and returns the updated session.
func RenameChat(sessionID, title string) (ACPSession, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	return canvasstore.RenameACPSession(background(), sid, title)
}

// SetChatScope updates a session's scope_json and refreshes the cached handle.
func SetChatScope(sessionID, scopeJSON string) (ACPSession, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return ACPSession{}, fmt.Errorf("fabrik: session id is required")
	}
	sess, err := canvasstore.SetACPSessionScope(ctx, sid, scopeJSON)
	if err != nil {
		return ACPSession{}, err
	}
	defaultChatStore.update(sid, func(h *SessionHandle) {
		h.Scope = scopeList(sess.ScopeJSON)
	})
	return sess, nil
}

// GetChatFlow returns a session's flow_json document ("{}" when unset).
func GetChatFlow(sessionID string) (string, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return "", fmt.Errorf("fabrik: session id is required")
	}
	return canvasstore.GetACPSessionFlow(background(), sid)
}

// SetChatFlow validates and stores a session's flow_json document, returning the stored value.
func SetChatFlow(sessionID, flowJSON string) (string, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return "", fmt.Errorf("fabrik: session id is required")
	}
	return canvasstore.SetACPSessionFlow(background(), sid, flowJSON)
}

// InterruptChat pauses the session's queue when it still holds messages and aborts the current in-flight turn without
// cancelling the session. Succeeds idempotently when the session exists in SQLite but is already idle.
func InterruptChat(sessionID string) error {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return fmt.Errorf("fabrik: session id is required")
	}
	pauseErr := pauseQueueIfNonEmpty(background(), sid)
	// The interrupt runs even when the pause write failed: a user pressing Stop must never be left with a running
	// turn because the database was locked or the row just went away. The pause error is still reported.
	return errors.Join(pauseErr, interruptTurn(background(), sid))
}

// interruptTurn aborts the in-flight turn and leaves the queue pause state untouched, so a steer can restart the
// queue while a user interrupt holds it back.
func interruptTurn(ctx context.Context, sessionID string) error {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return fmt.Errorf("fabrik: session id is required")
	}
	cancelledTurn := defaultActiveTurns.cancel(sid)
	if entry, ok := defaultChatStore.get(sid); ok {
		var err error
		if ip, ok := entry.provider.(canvasacp.InterruptibleProvider); ok {
			err = ip.Interrupt(entry.handle)
		} else {
			err = entry.provider.Cancel(entry.handle)
		}
		if err != nil && !cancelledTurn {
			return err
		}
		return nil
	}
	if cancelledTurn {
		return nil
	}
	if _, err := canvasstore.GetACPSession(ctx, sid); err != nil {
		return fmt.Errorf("fabrik: unknown session %q", sid)
	}
	return nil
}

// CancelChat pauses the session's queue when it still holds messages and aborts the live session permanently.
func CancelChat(sessionID string) error {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return fmt.Errorf("fabrik: session id is required")
	}
	entry, ok := defaultChatStore.get(sid)
	if !ok {
		return fmt.Errorf("fabrik: unknown session %q", sid)
	}
	pauseErr := pauseQueueIfNonEmpty(background(), sid)
	// As in InterruptChat, the cancel always reaches the provider; the pause error is still reported.
	return errors.Join(pauseErr, entry.provider.Cancel(entry.handle))
}

func interactiveEntry(sessionID string) (chatEntry, canvasacp.InteractiveProvider, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return chatEntry{}, nil, fmt.Errorf("fabrik: session id is required")
	}
	entry, ok := defaultChatStore.get(sid)
	if !ok {
		return chatEntry{}, nil, fmt.Errorf("fabrik: unknown session %q", sid)
	}
	ip, ok := entry.provider.(canvasacp.InteractiveProvider)
	if !ok {
		return chatEntry{}, nil, fmt.Errorf("fabrik: provider %q does not support interactive prompts", entry.provider.Name())
	}
	return entry, ip, nil
}

// ReplyChatQuestion submits the user's answers for a pending interactive form.
func ReplyChatQuestion(sessionID, formID string, answer map[string]any) error {
	entry, ip, err := interactiveEntry(sessionID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(formID) == "" {
		return fmt.Errorf("fabrik: form id is required")
	}
	rerr := ip.ReplyQuestion(background(), entry.handle, formID, answer)
	if rerr == nil {
		markBuildStatusRunning(background(), sessionID)
	}
	return rerr
}

// RejectChatQuestion cancels/dismisses a pending interactive form.
func RejectChatQuestion(sessionID, formID string) error {
	entry, ip, err := interactiveEntry(sessionID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(formID) == "" {
		return fmt.Errorf("fabrik: form id is required")
	}
	rerr := ip.RejectQuestion(background(), entry.handle, formID)
	if rerr == nil {
		markBuildStatusRunning(background(), sessionID)
	}
	return rerr
}

// ReplyChatPermission submits the user's permission decision (once|always|reject).
func ReplyChatPermission(sessionID, requestID, decision, message string) error {
	entry, ip, err := interactiveEntry(sessionID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(requestID) == "" {
		return fmt.Errorf("fabrik: permission request id is required")
	}
	if strings.TrimSpace(decision) == "" {
		return fmt.Errorf("fabrik: permission decision is required")
	}
	rerr := ip.ReplyPermission(background(), entry.handle, requestID, decision, message)
	if rerr == nil {
		markBuildStatusRunning(background(), sessionID)
	}
	return rerr
}

// FieldRecommendation aliases canvasdecide.FieldRecommendation for Wails bindings.
type FieldRecommendation = canvasdecide.FieldRecommendation

// QuestionRecommendation aliases canvasdecide.QuestionRecommendation for Wails bindings.
type QuestionRecommendation = canvasdecide.QuestionRecommendation

// RecommendChatQuestion evaluates a pending QuestionRequest using Jev.
func RecommendChatQuestion(sessionID string, question canvasacp.QuestionRequest) (QuestionRecommendation, error) {
	ctx := background()
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return canvasdecide.QuestionRecommendation{}, fmt.Errorf("fabrik: session id is required")
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return canvasdecide.QuestionRecommendation{}, err
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	var state strings.Builder
	if board, err := canvasstore.GetBoard(ctx, sess.BoardID); err == nil {
		fmt.Fprintf(&state, "Board: %s\n", strings.TrimSpace(board.Title))
	}
	if msgs, err := canvasstore.ListChatMessages(ctx, sid); err == nil && len(msgs) > 0 {
		start := len(msgs) - 4
		if start < 0 {
			start = 0
		}
		state.WriteString("\nRecent chat:\n")
		for _, m := range msgs[start:] {
			body := strings.TrimSpace(m.Body)
			if len(body) > 400 {
				body = body[:400] + "..."
			}
			if body != "" {
				fmt.Fprintf(&state, "- %s: %s\n", m.Role, body)
			}
		}
	}
	return canvasdecide.RecommendQuestion(ctx, cfg, state.String(), question)
}

// RecommendChatQuestionJSON parses questionJSON and returns Jev recommendations.
func RecommendChatQuestionJSON(sessionID, questionJSON string) (QuestionRecommendation, error) {
	var q canvasacp.QuestionRequest
	if err := json.Unmarshal([]byte(questionJSON), &q); err != nil {
		return QuestionRecommendation{}, fmt.Errorf("fabrik: invalid question json: %w", err)
	}
	return RecommendChatQuestion(sessionID, q)
}
