package canvasapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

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
// the queue is not paused: the caller must start draining immediately.
func EnqueueChat(sessionID, message, attachmentsJSON string) (item ChatQueueItem, startNow bool, err error) {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	queued, err := canvasstore.EnqueueChatMessage(ctx, sid, message, attachmentsJSON)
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

// EditQueuedChat rewrites a queued message body, keeping its place in the queue.
func EditQueuedChat(sessionID, queueID, message string) (ChatQueueItem, error) {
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
	return canvasstore.UpdateChatQueueItem(ctx, qid, message)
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

// SteerChat moves queueID to the head and interrupts the running turn. Send now is an explicit go, so it clears the
// queue pause first: the steered message runs next and the drain carries on with the rest of the queue. Returns
// startNow=true when no turn was running.
func SteerChat(sessionID, queueID string) (bool, error) {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return false, err
	}
	qid, err := chatQueueID(queueID)
	if err != nil {
		return false, err
	}
	if err := requireQueuedChatInSession(ctx, sid, qid); err != nil {
		return false, err
	}
	// The pause is cleared before the move and the interrupt: a paused queue would otherwise refuse the steered message
	// and the user's explicit Send now would do nothing.
	if err := canvasstore.SetChatQueuePaused(ctx, sid, false); err != nil {
		return false, err
	}
	if err := canvasstore.MoveChatQueueItemToFront(ctx, qid); err != nil {
		return false, err
	}
	if !GetActiveChatTurn(sid).Active {
		return true, nil
	}
	if err := interruptTurn(ctx, sid); err != nil {
		return false, err
	}
	return false, nil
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
// next drain sends it first. Body and attachments carry over unchanged; the re-queued row gets a new id.
func RequeueChatAtFront(sessionID string, item ChatQueueItem) (ChatQueueItem, error) {
	ctx := background()
	sid, err := chatQueueSessionID(sessionID)
	if err != nil {
		return ChatQueueItem{}, err
	}
	queued, err := canvasstore.EnqueueChatMessage(ctx, sid, item.Body, item.AttachmentsJSON)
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
