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

// isSlashCommandBody reports whether body is a slash command, which must not be
// injected into a running turn.
func isSlashCommandBody(body string) bool {
	return strings.HasPrefix(strings.TrimSpace(body), "/")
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

// requireQueuedChatInSession fails when queueID is not a queued message of session sid.
func requireQueuedChatInSession(ctx context.Context, sid, queueID string) error {
	if queueID == "" {
		return fmt.Errorf("fabrik: queued message id is required")
	}
	items, err := canvasstore.ListChatQueue(ctx, sid)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.ID == queueID {
			return nil
		}
	}
	return fmt.Errorf("fabrik: queued message %s not found in session %s", queueID, sid)
}

// chatQueueID trims a queue item id.
func chatQueueID(queueID string) (string, error) {
	qid := strings.TrimSpace(queueID)
	if qid == "" {
		return "", fmt.Errorf("fabrik: queued message id is required")
	}
	return qid, nil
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

// EditQueuedChat rewrites a queued message body, keeping its place in the queue and its original Git ceiling.
func EditQueuedChat(sessionID, queueID, message string) (ChatQueueItem, error) {
	return EditQueuedChatWithGitAccess(sessionID, queueID, message, true)
}

// EditQueuedChatWithGitAccess rewrites a queued message body and narrows its per-send Git ceiling. An edit can only
// keep or lower the ceiling: passing gitWrite=true never raises the ceiling the message was enqueued with, so an edit
// must not widen a queued message's access.
func EditQueuedChatWithGitAccess(sessionID, queueID, message string, gitWrite bool) (ChatQueueItem, error) {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return ChatQueueItem{}, err
	}
	qid, err := chatQueueID(queueID)
	if err != nil {
		return ChatQueueItem{}, err
	}
	if err := requireQueuedChatInSession(ctx, sid, qid); err != nil {
		return ChatQueueItem{}, err
	}
	return canvasstore.UpdateChatQueueItemWithGitAccess(ctx, qid, message, gitWrite)
}

// RemoveQueuedChat drops a single queued message.
func RemoveQueuedChat(sessionID, queueID string) error {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return err
	}
	qid, err := chatQueueID(queueID)
	if err != nil {
		return err
	}
	if err := requireQueuedChatInSession(ctx, sid, qid); err != nil {
		return err
	}
	return canvasstore.DeleteChatQueueItem(ctx, qid)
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

// TryLiveSteer attempts to steer a running turn with body without interrupting it.
// It reports the mode ("live_injected" or "deferred") and whether the steer was handled.
func TryLiveSteer(
	ctx context.Context, sid, body, attachmentsJSON, queueID string, gitWrite bool,
) (mode string, handled bool) {
	sess, err := canvasstore.GetACPSession(ctx, sid)
	if err != nil || !ActiveSteeringForProvider(sess.Provider) {
		return "", false
	}
	if strings.TrimSpace(body) == "" || hasAttachmentsJSON(attachmentsJSON) || isSlashCommandBody(body) {
		return "", false
	}
	active, ready, stopping, turnGitWrite := defaultActiveTurns.turnSteerState(sid)
	if !active || stopping || (!gitWrite && turnGitWrite) {
		return "", false
	}
	if !ready {
		if defaultActiveTurns.tryParkDeferredSteer(sid, deferredSteer{
			body: body, queueID: queueID, gitWrite: gitWrite,
		}) {
			return "deferred", true
		}
		return "", false
	}
	entry, ok := defaultChatStore.get(sid)
	if !ok {
		return "", false
	}
	if err := injectLiveSteerToEntry(ctx, sid, entry, body); err != nil {
		return "", false
	}
	return "live_injected", true
}

// SteerChatSmart chooses the best way to steer a queued message: start it when
// idle, move slash commands to the front, inject into a live steerable turn, or
// fall back to interrupt-and-drain.
func SteerChatSmart(ctx context.Context, sessionID, queueID string) (SteerOutcome, error) {
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return SteerOutcome{}, err
	}
	qid, err := chatQueueID(queueID)
	if err != nil {
		return SteerOutcome{}, err
	}
	items, err := canvasstore.ListChatQueue(ctx, sid)
	if err != nil {
		return SteerOutcome{}, err
	}
	var item *ChatQueueItem
	firstUserID := ""
	for i := range items {
		if firstUserID == "" && items[i].Source == "user" {
			firstUserID = items[i].ID
		}
		if items[i].ID == qid {
			item = &items[i]
		}
	}
	if item == nil {
		return SteerOutcome{}, fmt.Errorf("fabrik: queued message %s not found in session %s", qid, sid)
	}
	alreadyFirstUser := firstUserID == qid
	if err := canvasstore.SetChatQueuePaused(ctx, sid, false); err != nil {
		return SteerOutcome{}, err
	}
	if !GetActiveChatTurn(sid).Active {
		if err := canvasstore.MoveChatQueueItemToFront(ctx, qid); err != nil {
			return SteerOutcome{}, err
		}
		return SteerOutcome{Mode: "started", StartNow: true}, nil
	}
	if isSlashCommandBody(item.Body) {
		if alreadyFirstUser {
			if err := canvasstore.MoveChatQueueItemToFront(ctx, qid); err != nil {
				return SteerOutcome{}, err
			}
			if err := interruptTurn(ctx, sid); err != nil {
				return SteerOutcome{}, err
			}
			return SteerOutcome{Mode: "interrupted", StartNow: false}, nil
		}
		if err := canvasstore.MoveChatQueueItemToFront(ctx, qid); err != nil {
			return SteerOutcome{}, err
		}
		return SteerOutcome{Mode: "moved_to_front", StartNow: false}, nil
	}
	if mode, handled := TryLiveSteer(ctx, sid, item.Body, item.AttachmentsJSON, qid, item.GitWrite); handled {
		if mode == "live_injected" {
			if err := canvasstore.DeleteChatQueueItem(ctx, qid); err != nil {
				return SteerOutcome{}, err
			}
			return SteerOutcome{Mode: "live_injected", StartNow: false}, nil
		}
		return SteerOutcome{Mode: mode, StartNow: false}, nil
	}
	if err := canvasstore.MoveChatQueueItemToFront(ctx, qid); err != nil {
		return SteerOutcome{}, err
	}
	if err := interruptTurn(ctx, sid); err != nil {
		return SteerOutcome{}, err
	}
	return SteerOutcome{Mode: "interrupted", StartNow: false}, nil
}

// SteerChat moves queueID to the head and interrupts the running turn. Send now is an explicit go, so it clears the
// queue pause first: the steered message runs next and the drain carries on with the rest of the queue. Returns
// startNow=true when no turn was running.
func SteerChat(sessionID, queueID string) (bool, error) {
	outcome, err := SteerChatSmart(background(), sessionID, queueID)
	return outcome.StartNow, err
}

// SteerDirectWithGitAccess steers a message that was not queued yet. A live
// steerable turn receives it in place; otherwise it is queued and steered.
func SteerDirectWithGitAccess(
	ctx context.Context, sessionID, message, attachmentsJSON string, gitWrite bool,
) (SteerOutcome, error) {
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return SteerOutcome{}, err
	}
	if GetActiveChatTurn(sid).Active {
		if mode, handled := TryLiveSteer(ctx, sid, message, attachmentsJSON, "", gitWrite); handled {
			return SteerOutcome{Mode: mode, StartNow: false}, nil
		}
	}
	queued, _, err := EnqueueChatWithGitAccess(sid, message, attachmentsJSON, gitWrite)
	if err != nil {
		return SteerOutcome{}, err
	}
	return SteerChatSmart(ctx, sid, queued.ID)
}

// ReorderQueuedChat moves a user-queued message before another user-queued
// message (or to the end when beforeQueueID is empty).
func ReorderQueuedChat(sessionID, queueID, beforeQueueID string) error {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return err
	}
	qid, err := chatQueueID(queueID)
	if err != nil {
		return err
	}
	return canvasstore.ReorderChatQueueItem(ctx, sid, qid, beforeQueueID)
}

// ResumeChatQueue clears the queue pause; startNow is true when the session is also idle.
func ResumeChatQueue(sessionID string) (bool, error) {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return false, err
	}
	if err := canvasstore.SetChatQueuePaused(ctx, sid, false); err != nil {
		return false, err
	}
	return chatQueueStartNow(ctx, sid)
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
