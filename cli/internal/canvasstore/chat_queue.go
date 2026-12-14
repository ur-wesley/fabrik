package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// ChatQueueItem is one not-yet-sent message queued for an ACP session.
type ChatQueueItem struct {
	ID              string `json:"id"`
	SessionID       string `json:"session_id"`
	Body            string `json:"body"`
	AttachmentsJSON string `json:"attachments_json"`
	Source          string `json:"source"`
	DedupeKey       string `json:"dedupe_key,omitempty"`
	CreatedAt       string `json:"created_at"`
	Position        int    `json:"position"`
	// GitWrite is the per-send remote Git ceiling this queued message was
	// enqueued with. It is internal trusted state and never crosses the JSON
	// boundary: a caller must use the explicit *WithGitAccess operations.
	GitWrite bool `json:"-"`
}

func chatQueueItemFromRow(row interface{ Scan(...any) error }) (ChatQueueItem, error) {
	var it ChatQueueItem
	var gitWrite int
	err := row.Scan(&it.ID, &it.SessionID, &it.Body, &it.AttachmentsJSON, &it.Position, &it.CreatedAt,
		&it.Source, &it.DedupeKey, &gitWrite)
	it.GitWrite = gitWrite != 0
	return it, err
}

func scanChatQueueRows(rows *sql.Rows) ([]ChatQueueItem, error) {
	defer closeQuiet(rows)
	var out []ChatQueueItem
	for rows.Next() {
		it, err := chatQueueItemFromRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

const chatQueueSelectCols = `id, session_id, body, attachments_json, position, created_at, source, dedupe_key, git_write`

func chatQueueSessionID(ctx context.Context, sessionID string) (string, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "", errors.New("fabrik: session id is required")
	}
	return sessionID, nil
}

// getChatQueueItemTx reads a single queue item inside a transaction.
func getChatQueueItemTx(ctx context.Context, tx *sql.Tx, id string) (ChatQueueItem, error) {
	it, err := chatQueueItemFromRow(tx.QueryRowContext(ctx, `
		SELECT `+chatQueueSelectCols+` FROM canvas_chat_queue WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return ChatQueueItem{}, fmt.Errorf("fabrik: chat queue item %s not found", id)
	}
	if err != nil {
		return ChatQueueItem{}, err
	}
	return it, nil
}

// GetChatQueueItem reads a single queued message by id.
func GetChatQueueItem(ctx context.Context, id string) (ChatQueueItem, error) {
	id, err := requireID(id, "chat queue item")
	if err != nil {
		return ChatQueueItem{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatQueueItem{}, err
	}
	defer releaseDB(db)
	it, err := chatQueueItemFromRow(db.QueryRowContext(ctx, `
		SELECT `+chatQueueSelectCols+` FROM canvas_chat_queue WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return ChatQueueItem{}, fmt.Errorf("fabrik: chat queue item %s not found", id)
	}
	if err != nil {
		return ChatQueueItem{}, err
	}
	return it, nil
}

// ReorderChatQueueItem moves a user-queued message within its session's user
// lane. Automatic queue items (source continuation) stay in their own lane ahead
// of user items and cannot be moved or crossed.
func ReorderChatQueueItem(ctx context.Context, sessionID, queueID, beforeQueueID string) error {
	sessionID, err := chatQueueSessionID(ctx, sessionID)
	if err != nil {
		return err
	}
	queueID, err = requireID(queueID, "chat queue item")
	if err != nil {
		return err
	}
	beforeQueueID = strings.TrimSpace(beforeQueueID)
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	rows, err := tx.QueryContext(ctx, `
		SELECT `+chatQueueSelectCols+`
		FROM canvas_chat_queue WHERE session_id = ?
		ORDER BY position ASC, created_at ASC, rowid ASC`, sessionID)
	if err != nil {
		return err
	}
	items, err := scanChatQueueRows(rows)
	if err != nil {
		return err
	}
	var target *ChatQueueItem
	for i := range items {
		if items[i].ID == queueID {
			target = &items[i]
			break
		}
	}
	if target == nil {
		return fmt.Errorf("fabrik: chat queue item %s not found in session %s", queueID, sessionID)
	}
	if target.Source != "user" {
		return errors.New("fabrik: automatic queue items cannot be reordered")
	}
	if beforeQueueID != "" {
		if beforeQueueID == queueID {
			return nil
		}
		var before *ChatQueueItem
		for i := range items {
			if items[i].ID == beforeQueueID {
				before = &items[i]
				break
			}
		}
		if before == nil {
			return fmt.Errorf("fabrik: chat queue item %s not found in session %s", beforeQueueID, sessionID)
		}
		if before.Source != "user" {
			return errors.New("fabrik: cannot reorder ahead of automatic queue items")
		}
	}

	autoItems := make([]ChatQueueItem, 0, len(items))
	userItems := make([]ChatQueueItem, 0, len(items))
	for _, it := range items {
		if it.Source == "user" {
			userItems = append(userItems, it)
		} else {
			autoItems = append(autoItems, it)
		}
	}
	remaining := make([]ChatQueueItem, 0, len(userItems))
	for _, it := range userItems {
		if it.ID == queueID {
			continue
		}
		remaining = append(remaining, it)
	}
	reorderedUser := make([]ChatQueueItem, 0, len(remaining)+1)
	if beforeQueueID == "" {
		reorderedUser = append(reorderedUser, remaining...)
		reorderedUser = append(reorderedUser, *target)
	} else {
		inserted := false
		for _, it := range remaining {
			if it.ID == beforeQueueID && !inserted {
				reorderedUser = append(reorderedUser, *target)
				inserted = true
			}
			reorderedUser = append(reorderedUser, it)
		}
		if !inserted {
			reorderedUser = append(reorderedUser, *target)
		}
	}
	reordered := append(autoItems, reorderedUser...)
	for i, it := range reordered {
		if it.Position == i+1 {
			continue
		}
		if _, execErr := tx.ExecContext(ctx,
			`UPDATE canvas_chat_queue SET position = ? WHERE id = ?`, i+1, it.ID); execErr != nil {
			return execErr
		}
	}
	return commitWriteTx(tx, cleanup)
}

// EnqueueChatMessage appends a message to the tail of a session's queue.
// A message needs a non-empty body or non-empty attachments JSON. It is a
// trusted local message, so its per-send Git ceiling defaults to enabled.
func EnqueueChatMessage(ctx context.Context, sessionID, body, attachmentsJSON string) (ChatQueueItem, error) {
	item, _, err := enqueueChatMessage(ctx, sessionID, body, attachmentsJSON, "user", "", true)
	return item, err
}

// EnqueueChatMessageWithOptions appends a message with source/dedupe tracking.
// source is "user" or "continuation" (defaults to "user" when blank). When
// dedupeKey is non-empty, a repeat enqueue for the same (session_id, dedupe_key)
// is a clean no-op returning the existing row with inserted=false, including its
// original Git ceiling. It is a trusted local message, so gitWrite defaults to
// enabled.
func EnqueueChatMessageWithOptions(
	ctx context.Context, sessionID, body, attachmentsJSON, source, dedupeKey string,
) (item ChatQueueItem, inserted bool, err error) {
	return enqueueChatMessage(ctx, sessionID, body, attachmentsJSON, source, dedupeKey, true)
}

// EnqueueChatMessageWithGitAccess appends a message with an explicit per-send
// remote Git ceiling. gitWrite=false keeps the queued message from committing
// or pushing even when a different sender with Git access later starts the
// drain, so the ceiling survives restarts with the row.
func EnqueueChatMessageWithGitAccess(
	ctx context.Context, sessionID, body, attachmentsJSON, source, dedupeKey string, gitWrite bool,
) (item ChatQueueItem, inserted bool, err error) {
	return enqueueChatMessage(ctx, sessionID, body, attachmentsJSON, source, dedupeKey, gitWrite)
}

func enqueueChatMessage(
	ctx context.Context, sessionID, body, attachmentsJSON, source, dedupeKey string, gitWrite bool,
) (item ChatQueueItem, inserted bool, err error) {
	sessionID, err = chatQueueSessionID(ctx, sessionID)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	attachments, err := normalizeJSONDoc(attachmentsJSON, "")
	if err != nil {
		return ChatQueueItem{}, false, fmt.Errorf("fabrik: invalid attachments_json: %w", err)
	}
	if strings.TrimSpace(body) == "" && attachments == "" {
		return ChatQueueItem{}, false, errors.New("fabrik: message is required")
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = "user"
	}
	dedupeKey = strings.TrimSpace(dedupeKey)
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	defer releaseDB(db)

	if ok, existsErr := rowExists(ctx, db, "canvas_acp_sessions", sessionID); existsErr != nil {
		return ChatQueueItem{}, false, existsErr
	} else if !ok {
		return ChatQueueItem{}, false, fmt.Errorf("fabrik: acp session %s not found", sessionID)
	}
	if dedupeKey != "" {
		existing, scanErr := chatQueueItemFromRow(db.QueryRowContext(ctx, `
			SELECT `+chatQueueSelectCols+` FROM canvas_chat_queue
			WHERE session_id = ? AND dedupe_key = ? LIMIT 1`, sessionID, dedupeKey))
		if scanErr == nil {
			return existing, false, nil
		}
		if !errors.Is(scanErr, sql.ErrNoRows) {
			return ChatQueueItem{}, false, scanErr
		}
	}
	id, err := store.NewHashID("ccq-")
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	ts := nowRFC3339()

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	defer cleanup()

	var position int
	if scanErr := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(position), 0) + 1 FROM canvas_chat_queue WHERE session_id = ?`,
		sessionID).Scan(&position); scanErr != nil {
		return ChatQueueItem{}, false, scanErr
	}
	if _, execErr := tx.ExecContext(ctx, `
		INSERT INTO canvas_chat_queue (id, session_id, body, attachments_json, position, created_at, source, dedupe_key, git_write)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, sessionID, body, attachments, position, ts, source, dedupeKey,
		boolToInt(gitWrite)); execErr != nil {
		if isDedupeConflict(dedupeKey, execErr) {
			rollbackQuiet(tx)
			cleanup()
			return existingDedupedItem(ctx, db, sessionID, dedupeKey, execErr)
		}
		return ChatQueueItem{}, false, execErr
	}
	if commitErr := commitWriteTx(tx, cleanup); commitErr != nil {
		if isDedupeConflict(dedupeKey, commitErr) {
			return existingDedupedItem(ctx, db, sessionID, dedupeKey, commitErr)
		}
		return ChatQueueItem{}, false, commitErr
	}
	return ChatQueueItem{
		ID:              id,
		SessionID:       sessionID,
		Body:            body,
		AttachmentsJSON: attachments,
		Position:        position,
		CreatedAt:       ts,
		Source:          source,
		DedupeKey:       dedupeKey,
		GitWrite:        gitWrite,
	}, true, nil
}

// ListChatQueue returns a session's queued messages in send order.
// isDedupeConflict reports whether err is the unique-index hit for dedupeKey.
func isDedupeConflict(dedupeKey string, cause error) bool {
	return dedupeKey != "" && strings.Contains(strings.ToLower(cause.Error()), "unique")
}

// existingDedupedItem returns the row that already owns dedupeKey, so a repeated
// enqueue is idempotent. It reports cause when the row cannot be re-read.
func existingDedupedItem(
	ctx context.Context, db *sql.DB, sessionID, dedupeKey string, cause error,
) (ChatQueueItem, bool, error) {
	existing, serr := chatQueueItemFromRow(db.QueryRowContext(ctx, `
		SELECT `+chatQueueSelectCols+` FROM canvas_chat_queue
		WHERE session_id = ? AND dedupe_key = ? LIMIT 1`, sessionID, dedupeKey))
	if serr != nil {
		return ChatQueueItem{}, false, cause
	}
	return existing, false, nil
}

func ListChatQueue(ctx context.Context, sessionID string) ([]ChatQueueItem, error) {
	sessionID, err := chatQueueSessionID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT `+chatQueueSelectCols+`
		FROM canvas_chat_queue WHERE session_id = ?
		ORDER BY position ASC, created_at ASC, rowid ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	out, err := scanChatQueueRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ChatQueueItem{}
	}
	return out, nil
}

// UpdateChatQueueItem rewrites a queued message body in place, keeping its
// position and its original Git ceiling.
func UpdateChatQueueItem(ctx context.Context, id, body string) (ChatQueueItem, error) {
	return updateChatQueueItem(ctx, id, body, nil)
}

// UpdateChatQueueItemWithGitAccess rewrites a queued message body and narrows
// its Git ceiling. An edit can only keep or lower the ceiling stored with the
// row: passing gitWrite=true never raises a deny that the item was enqueued
// with, so an edit can never widen a queued message's access.
func UpdateChatQueueItemWithGitAccess(ctx context.Context, id, body string, gitWrite bool) (ChatQueueItem, error) {
	return updateChatQueueItem(ctx, id, body, &gitWrite)
}

func updateChatQueueItem(ctx context.Context, id, body string, requested *bool) (ChatQueueItem, error) {
	id, err := requireID(id, "chat queue item")
	if err != nil {
		return ChatQueueItem{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatQueueItem{}, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return ChatQueueItem{}, err
	}
	defer cleanup()

	current, err := getChatQueueItemTx(ctx, tx, id)
	if err != nil {
		return ChatQueueItem{}, err
	}
	if strings.TrimSpace(body) == "" && strings.TrimSpace(current.AttachmentsJSON) == "" {
		return ChatQueueItem{}, errors.New("fabrik: message is required")
	}
	nextGitWrite := current.GitWrite
	if requested != nil {
		nextGitWrite = current.GitWrite && *requested
	}
	if _, execErr := tx.ExecContext(ctx,
		`UPDATE canvas_chat_queue SET body = ?, git_write = ? WHERE id = ?`,
		body, boolToInt(nextGitWrite), id); execErr != nil {
		return ChatQueueItem{}, execErr
	}
	if commitErr := commitWriteTx(tx, cleanup); commitErr != nil {
		return ChatQueueItem{}, commitErr
	}
	current.Body = body
	current.GitWrite = nextGitWrite
	return current, nil
}

// DeleteChatQueueItem removes a single queued message. When it was the last one, the session's pause is cleared in the
// same transaction: an empty queue has nothing left to drain.
func DeleteChatQueueItem(ctx context.Context, id string) error {
	id, err := requireID(id, "chat queue item")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	current, err := getChatQueueItemTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if _, execErr := tx.ExecContext(ctx, `DELETE FROM canvas_chat_queue WHERE id = ?`, id); execErr != nil {
		return execErr
	}
	if err := clearChatQueuePauseWhenEmptyTx(ctx, tx, current.SessionID); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// MoveChatQueueItemToFront makes the item the next one to be sent.
func MoveChatQueueItemToFront(ctx context.Context, id string) error {
	id, err := requireID(id, "chat queue item")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	current, err := getChatQueueItemTx(ctx, tx, id)
	if err != nil {
		return err
	}
	var next int
	if scanErr := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MIN(position), 0) - 1 FROM canvas_chat_queue WHERE session_id = ?`,
		current.SessionID).Scan(&next); scanErr != nil {
		return scanErr
	}
	if _, execErr := tx.ExecContext(ctx,
		`UPDATE canvas_chat_queue SET position = ? WHERE id = ?`, next, id); execErr != nil {
		return execErr
	}
	return commitWriteTx(tx, cleanup)
}

// PopChatQueue deletes and returns the head of a session's queue. ok is false
// when the queue is empty.
func PopChatQueue(ctx context.Context, sessionID string) (ChatQueueItem, bool, error) {
	sessionID, err := chatQueueSessionID(ctx, sessionID)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return ChatQueueItem{}, false, err
	}
	defer cleanup()

	head, scanErr := chatQueueItemFromRow(tx.QueryRowContext(ctx, `
		SELECT `+chatQueueSelectCols+`
		FROM canvas_chat_queue WHERE session_id = ?
		ORDER BY position ASC, created_at ASC, rowid ASC LIMIT 1`, sessionID))
	if errors.Is(scanErr, sql.ErrNoRows) {
		return ChatQueueItem{}, false, nil
	}
	if scanErr != nil {
		return ChatQueueItem{}, false, scanErr
	}
	if _, execErr := tx.ExecContext(ctx,
		`DELETE FROM canvas_chat_queue WHERE id = ?`, head.ID); execErr != nil {
		return ChatQueueItem{}, false, execErr
	}
	if err := clearChatQueuePauseWhenEmptyTx(ctx, tx, sessionID); err != nil {
		return ChatQueueItem{}, false, err
	}
	if commitErr := commitWriteTx(tx, cleanup); commitErr != nil {
		return ChatQueueItem{}, false, commitErr
	}
	return head, true, nil
}

// clearChatQueuePauseWhenEmptyTx clears a session's queue pause once its queue has no rows left, inside the caller's
// transaction. An empty queue has nothing to drain, so a pause left behind by Stop or a failed turn would otherwise
// stick and keep the chips showing Resume for a queue that no longer exists.
func clearChatQueuePauseWhenEmptyTx(ctx context.Context, tx *sql.Tx, sessionID string) error {
	var remaining int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM canvas_chat_queue WHERE session_id = ?`, sessionID).Scan(&remaining); err != nil {
		return err
	}
	if remaining > 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx,
		`UPDATE canvas_acp_sessions SET queue_paused = 0 WHERE id = ?`, sessionID)
	return err
}

// SetChatQueuePaused pauses or resumes automatic draining of a session queue.
func SetChatQueuePaused(ctx context.Context, sessionID string, paused bool) error {
	sessionID, err := chatQueueSessionID(ctx, sessionID)
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db,
		`UPDATE canvas_acp_sessions SET queue_paused = ? WHERE id = ?`, boolToInt(paused), sessionID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: acp session %s not found", sessionID)
	}
	return nil
}

// PauseSessionsWithQueuedItems pauses every session that still holds queued messages and reports how many it paused.
// A GUI start calls it so nothing auto-fires into a window the user just opened: the messages wait behind the chips'
// "N queued · Resume" instead (spec R1.5).
func PauseSessionsWithQueuedItems(ctx context.Context) (int, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET queue_paused = 1
		WHERE queue_paused = 0 AND id IN (SELECT DISTINCT session_id FROM canvas_chat_queue)`)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(n), nil
}
