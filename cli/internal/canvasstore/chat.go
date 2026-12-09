package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func scanChatMessageRows(rows *sql.Rows) ([]ChatMessage, error) {
	defer closeQuiet(rows)
	var out []ChatMessage
	for rows.Next() {
		var m ChatMessage
		var patch, activity, attachments sql.NullString
		if err := rows.Scan(
			&m.ID, &m.SessionID, &m.Role, &m.Body,
			&patch, &activity, &attachments, &m.CreatedAt,
		); err != nil {
			return nil, err
		}
		m.PatchJSON = strPtr(patch)
		m.ActivityJSON = strPtr(activity)
		m.AttachmentsJSON = strPtr(attachments)
		out = append(out, m)
	}
	return out, rows.Err()
}

// AppendChatMessage appends one message to a session. role is required
// (e.g. user|assistant|system); patchJSON empty => NULL, else must be valid JSON.
func AppendChatMessage(
	ctx context.Context,
	sessionID, role, body, patchJSON, activityJSON string,
) (ChatMessage, error) {
	return AppendChatMessageWithAttachments(ctx, sessionID, role, body, patchJSON, activityJSON, "")
}

// AppendChatMessageWithAttachments appends one message with optional attachment
// metadata JSON to a session.
func AppendChatMessageWithAttachments(
	ctx context.Context,
	sessionID, role, body, patchJSON, activityJSON, attachmentsJSON string,
) (ChatMessage, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return ChatMessage{}, errors.New("fabrik: session id is required")
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if role == "" {
		return ChatMessage{}, errors.New("fabrik: role is required")
	}
	var patch, activity, attachments sql.NullString
	if strings.TrimSpace(patchJSON) != "" {
		p, err := normalizeJSONDoc(patchJSON, "{}")
		if err != nil {
			return ChatMessage{}, fmt.Errorf("fabrik: invalid patch_json: %w", err)
		}
		patch = sql.NullString{String: p, Valid: true}
	}
	if strings.TrimSpace(activityJSON) != "" {
		a, err := normalizeJSONDoc(activityJSON, "[]")
		if err != nil {
			return ChatMessage{}, fmt.Errorf("fabrik: invalid activity_json: %w", err)
		}
		activity = sql.NullString{String: a, Valid: true}
	}
	if strings.TrimSpace(attachmentsJSON) != "" {
		att, err := normalizeJSONDoc(attachmentsJSON, "[]")
		if err != nil {
			return ChatMessage{}, fmt.Errorf("fabrik: invalid attachments_json: %w", err)
		}
		attachments = sql.NullString{String: att, Valid: true}
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatMessage{}, err
	}
	defer releaseDB(db)

	if ok, existsErr := rowExists(ctx, db, "canvas_acp_sessions", sessionID); existsErr != nil {
		return ChatMessage{}, existsErr
	} else if !ok {
		return ChatMessage{}, fmt.Errorf("fabrik: acp session %s not found", sessionID)
	}
	id, err := store.NewHashID("ccm-")
	if err != nil {
		return ChatMessage{}, err
	}
	ts := nowRFC3339()
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_chat_messages (id, session_id, role, body, patch_json, activity_json, attachments_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, sessionID, role, body, patch, activity, attachments, ts); err != nil {
		return ChatMessage{}, err
	}
	m := ChatMessage{
		ID: id, SessionID: sessionID, Role: role, Body: body,
		PatchJSON: strPtr(patch), ActivityJSON: strPtr(activity),
		AttachmentsJSON: strPtr(attachments), CreatedAt: ts,
	}
	return m, nil
}

// ListChatMessages returns a session's messages in insertion order.
func ListChatMessages(ctx context.Context, sessionID string) ([]ChatMessage, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, errors.New("fabrik: session id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT id, session_id, role, body, patch_json, activity_json, attachments_json, created_at
		FROM canvas_chat_messages WHERE session_id = ? ORDER BY rowid ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	out, err := scanChatMessageRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ChatMessage{}
	}
	return out, nil
}

// ListChatMessagesFrom returns messageID and every later message of the
// session in insertion (rowid) order.
func ListChatMessagesFrom(ctx context.Context, sessionID, messageID string) ([]ChatMessage, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, errors.New("fabrik: session id is required")
	}
	messageID, err := requireID(messageID, "chat message")
	if err != nil {
		return nil, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	var targetRowid int64
	err = db.QueryRowContext(ctx, `
		SELECT rowid FROM canvas_chat_messages
		WHERE id = ? AND session_id = ?`, messageID, sessionID).Scan(&targetRowid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("fabrik: chat message %s not found", messageID)
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT id, session_id, role, body, patch_json, activity_json, attachments_json, created_at
		FROM canvas_chat_messages WHERE session_id = ? AND rowid >= ? ORDER BY rowid ASC`,
		sessionID, targetRowid)
	if err != nil {
		return nil, err
	}
	out, err := scanChatMessageRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ChatMessage{}
	}
	return out, nil
}

// DeleteChatMessagesFrom deletes messageID and every later message of the
// session (rowid order) and returns how many messages went away.
// Checkpoints whose user message no longer exists are removed in the same
// transaction, so a rewind never leaves an anchor pointing at a cut message.
func DeleteChatMessagesFrom(ctx context.Context, sessionID, messageID string) (int, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return 0, errors.New("fabrik: session id is required")
	}
	messageID, err := requireID(messageID, "chat message")
	if err != nil {
		return 0, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return 0, err
	}
	defer cleanup()

	var rowid int64
	err = tx.QueryRowContext(ctx, `
		SELECT rowid FROM canvas_chat_messages
		WHERE id = ? AND session_id = ?`, messageID, sessionID).Scan(&rowid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("fabrik: chat message %s not found", messageID)
	}
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `
		DELETE FROM canvas_chat_messages
		WHERE session_id = ? AND rowid >= ?`,
		sessionID, rowid)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if _, orphanErr := tx.ExecContext(ctx, `
		DELETE FROM canvas_chat_checkpoints
		WHERE session_id = ? AND user_message_id NOT IN (
			SELECT id FROM canvas_chat_messages WHERE session_id = ?)`, sessionID, sessionID); orphanErr != nil {
		return 0, orphanErr
	}
	if _, artErr := tx.ExecContext(ctx, `
		DELETE FROM canvas_chat_artifacts
		WHERE session_id = ? AND message_id <> '' AND message_id NOT IN (
			SELECT id FROM canvas_chat_messages WHERE session_id = ?)`, sessionID, sessionID); artErr != nil {
		return 0, artErr
	}
	if commitErr := commitWriteTx(tx, cleanup); commitErr != nil {
		return 0, commitErr
	}
	return int(n), nil
}

// CopyChatMessagesUpTo copies the messages of fromSessionID up to and
// including the assistant reply that follows uptoID into toSessionID. Copied
// messages get fresh ids, keep their bodies, payloads and relative order, and
// are returned as a count. A fork target is normally empty; original
// created_at values are reused so ordering never depends on copy time.
func CopyChatMessagesUpTo(ctx context.Context, fromSessionID, toSessionID, uptoID string) (int, error) {
	fromSessionID, err := requireID(fromSessionID, "acp session")
	if err != nil {
		return 0, err
	}
	toSessionID, err = requireID(toSessionID, "acp session")
	if err != nil {
		return 0, err
	}
	if fromSessionID == toSessionID {
		return 0, errors.New("fabrik: cannot copy chat messages into the same session")
	}
	uptoID, err = requireID(uptoID, "chat message")
	if err != nil {
		return 0, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)

	for _, sid := range []string{fromSessionID, toSessionID} {
		if ok, existsErr := rowExists(ctx, db, "canvas_acp_sessions", sid); existsErr != nil {
			return 0, existsErr
		} else if !ok {
			return 0, fmt.Errorf("fabrik: acp session %s not found", sid)
		}
	}

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return 0, err
	}
	defer cleanup()

	var uptoRowid int64
	err = tx.QueryRowContext(ctx, `
		SELECT rowid FROM canvas_chat_messages
		WHERE id = ? AND session_id = ?`, uptoID, fromSessionID).Scan(&uptoRowid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("fabrik: chat message %s not found", uptoID)
	}
	if err != nil {
		return 0, err
	}

	lastRowid := uptoRowid
	var replyRowid int64
	err = tx.QueryRowContext(ctx, `
		SELECT rowid FROM canvas_chat_messages
		WHERE session_id = ? AND role = 'assistant'
			AND rowid >= ?
		ORDER BY rowid ASC LIMIT 1`,
		fromSessionID, uptoRowid).Scan(&replyRowid)
	switch {
	case err == nil:
		lastRowid = replyRowid
	case !errors.Is(err, sql.ErrNoRows):
		return 0, err
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT id, session_id, role, body, patch_json, activity_json, attachments_json, created_at
		FROM canvas_chat_messages
		WHERE session_id = ? AND rowid <= ?
		ORDER BY rowid ASC`, fromSessionID, lastRowid)
	if err != nil {
		return 0, err
	}
	msgs, err := scanChatMessageRows(rows)
	if err != nil {
		return 0, err
	}

	if insertErr := insertCopiedChatMessages(ctx, tx, toSessionID, msgs); insertErr != nil {
		return 0, insertErr
	}
	if commitErr := commitWriteTx(tx, cleanup); commitErr != nil {
		return 0, commitErr
	}
	return len(msgs), nil
}

func insertCopiedChatMessages(ctx context.Context, tx *sql.Tx, toSessionID string, msgs []ChatMessage) error {
	for _, m := range msgs {
		id, err := store.NewHashID("ccm-")
		if err != nil {
			return err
		}
		if _, execErr := tx.ExecContext(ctx, `
			INSERT INTO canvas_chat_messages
				(id, session_id, role, body, patch_json, activity_json, attachments_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, toSessionID, m.Role, m.Body, nullStringPtr(m.PatchJSON),
			nullStringPtr(m.ActivityJSON), nullStringPtr(m.AttachmentsJSON), m.CreatedAt); execErr != nil {
			return execErr
		}
	}
	return nil
}

func nullStringPtr(v *string) sql.NullString {
	if v == nil || strings.TrimSpace(*v) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *v, Valid: true}
}

// DeleteChatMessage removes a single message.
func DeleteChatMessage(ctx context.Context, id string) error {
	id, err := requireID(id, "chat message")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `DELETE FROM canvas_chat_messages WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: chat message %s not found", id)
	}
	return nil
}
