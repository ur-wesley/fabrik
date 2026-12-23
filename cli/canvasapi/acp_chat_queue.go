package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// SteerOutcome reports how a smart steer handled the message.
type SteerOutcome struct {
	Mode     string `json:"mode"`
	StartNow bool   `json:"start_now"`
}

// injectLiveSteerToEntry injects a mid-run supplement into the live provider
// entry and records the synthetic Steered activity event on the active turn.
func injectLiveSteerToEntry(ctx context.Context, sid string, entry chatEntry, body string) error {
	sp, ok := entry.provider.(canvasacp.SteerProvider)
	if !ok {
		return fmt.Errorf("fabrik: provider does not support live steering")
	}
	if err := sp.InjectSupplement(ctx, entry.handle, body); err != nil {
		return err
	}
	resetAutoContinueOnHumanSend(sid, "user")
	defaultActiveTurns.emitSynthetic(sid, "", PatchEvent{
		Kind:   canvasacp.EventKindActivity,
		Title:  "Steered",
		Detail: strings.TrimSpace(body),
		Status: "done",
		Tool:   "steer",
	})
	return nil
}

// ChatQueueItem is one not-yet-sent message queued for a chat session.
type ChatQueueItem = canvasstore.ChatQueueItem

// chatQueueSessionID trims and validates the session id used by the queue operations.
func chatQueueSessionID(sessionID string) (string, error) {
	sid := strings.TrimSpace(sessionID)
	if sid == "" {
		return "", fmt.Errorf("fabrik: session id is required")
	}
	return sid, nil
}

// chatQueueStartNow reports whether the caller must start draining now: no turn is active and the queue is not
// paused. A running turn always wins, so a paused session with a turn in flight reports false either way.
func chatQueueStartNow(ctx context.Context, sid string) (bool, error) {
	if GetActiveChatTurn(sid).Active {
		return false, nil
	}
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil {
		return false, err
	}
	return !sess.QueuePaused, nil
}

// EnqueueChat stores the message at the tail of a session's queue. startNow is true when no turn is active and
// the queue is not paused: the caller must start draining immediately. It is a trusted local user message, so its
// per-send Git ceiling defaults to enabled.
func EnqueueChat(sessionID, message, attachmentsJSON string) (item ChatQueueItem, startNow bool, err error) {
	return EnqueueChatWithGitAccess(sessionID, message, attachmentsJSON, true)
}

// EnqueueChatWithGitAccess stores the message at the tail of a session's queue with an explicit per-send remote Git
// ceiling. A queued gitWrite=false message keeps denying commits and pushes even when a later drain is started by a
// different sender with Git access: the ceiling is persisted with the row and survives restarts.
func EnqueueChatWithGitAccess(
	sessionID, message, attachmentsJSON string, gitWrite bool,
) (item ChatQueueItem, startNow bool, err error) {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	queued, _, err := canvasstore.EnqueueChatMessageWithGitAccess(
		ctx, sid, message, attachmentsJSON, "user", "", gitWrite)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	// A human-enqueued prompt resets the auto-continue counter (E9, E11).
	resetAutoContinueOnHumanSend(sid, "user")
	startNow, err = chatQueueStartNow(ctx, sid)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	return queued, startNow, nil
}

// ListChatQueue returns a session's queued messages in send order.
func ListChatQueue(sessionID string) ([]ChatQueueItem, error) {
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return nil, err
	}
	return canvasstore.ListChatQueue(background(), sid)
}

// hasAttachmentsJSON reports whether attachmentsJSON encodes at least one attachment.
// Empty strings and empty JSON arrays ("[]", "null") count as no attachments.
func hasAttachmentsJSON(attachmentsJSON string) bool {
	trimmed := strings.TrimSpace(attachmentsJSON)
	if trimmed == "" || trimmed == "[]" || trimmed == "null" {
		return false
	}
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &items); err == nil {
		return len(items) > 0
	}
	return true
}

// RequeueChatAtFront puts an item a drain popped but could not start back at the head of its session's queue, so the
// next drain sends it first. Body, attachments and the per-send Git ceiling carry over unchanged; the re-queued row
// gets a new id. A ceiling that was denied stays denied across the requeue.
func RequeueChatAtFront(sessionID string, item ChatQueueItem) (ChatQueueItem, error) {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return ChatQueueItem{}, err
	}
	queued, _, err := canvasstore.EnqueueChatMessageWithGitAccess(
		ctx, sid, item.Body, item.AttachmentsJSON, "user", "", item.GitWrite)
	if err != nil {
		return ChatQueueItem{}, err
	}
	if moveErr := canvasstore.MoveChatQueueItemToFront(ctx, queued.ID); moveErr != nil {
		return ChatQueueItem{}, moveErr
	}
	list, err := canvasstore.ListChatQueue(ctx, sid)
	if err != nil {
		return queued, fmt.Errorf("fabrik: re-queued chat message %s: %w", queued.ID, err)
	}
	for _, stored := range list {
		if stored.ID == queued.ID {
			return stored, nil
		}
	}
	return queued, nil
}

// NextQueuedTurn pops the head when no turn is active and the queue is not paused.
func NextQueuedTurn(sessionID string) (ChatQueueItem, bool, error) {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	startNow, err := chatQueueStartNow(ctx, sid)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	if !startNow {
		return ChatQueueItem{}, false, nil
	}
	return canvasstore.PopChatQueue(ctx, sid)
}

// PauseQueuedSessionsOnStartup pauses every session that still holds queued messages and reports how many it paused.
// A GUI start calls it so a restart never auto-fires queued messages into the window the user just opened; they wait
// behind the chips' "N queued · Resume" instead (spec R1.5).
func PauseQueuedSessionsOnStartup() (int, error) {
	return canvasstore.PauseSessionsWithQueuedItems(background())
}
