package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func scanChatMessage(row *sql.Row) (ChatMessage, error) {
	var m ChatMessage
	var patch, activity, attachments sql.NullString
	if err := row.Scan(&m.ID, &m.SessionID, &m.Role, &m.Body, &patch, &activity, &attachments, &m.CreatedAt); err != nil {
		return ChatMessage{}, err
	}
	m.PatchJSON = strPtr(patch)
	m.ActivityJSON = strPtr(activity)
	m.AttachmentsJSON = strPtr(attachments)
	return m, nil
}

func scanChatMessageRows(rows *sql.Rows) ([]ChatMessage, error) {
	defer rows.Close()
	var out []ChatMessage
	for rows.Next() {
		var m ChatMessage
		var patch, activity, attachments sql.NullString
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Body, &patch, &activity, &attachments, &m.CreatedAt); err != nil {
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
func AppendChatMessage(ctx context.Context, sessionID, role, body, patchJSON, activityJSON string) (ChatMessage, error) {
	return AppendChatMessageWithAttachments(ctx, sessionID, role, body, patchJSON, activityJSON, "")
}

// AppendChatMessageWithAttachments appends one message with optional attachment
// metadata JSON to a session.
func AppendChatMessageWithAttachments(ctx context.Context, sessionID, role, body, patchJSON, activityJSON, attachmentsJSON string) (ChatMessage, error) {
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

	if ok, err := rowExists(ctx, db, "canvas_acp_sessions", sessionID); err != nil {
		return ChatMessage{}, err
	} else if !ok {
		return ChatMessage{}, fmt.Errorf("fabrik: acp session %s not found", sessionID)
	}
	id, err := store.NewHashID("ccm-")
	if err != nil {
		return ChatMessage{}, err
	}
	ts := nowRFC3339()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_chat_messages (id, session_id, role, body, patch_json, activity_json, attachments_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, sessionID, role, body, patch, activity, attachments, ts); err != nil {
		return ChatMessage{}, err
	}
	m := ChatMessage{ID: id, SessionID: sessionID, Role: role, Body: body, PatchJSON: strPtr(patch), ActivityJSON: strPtr(activity), AttachmentsJSON: strPtr(attachments), CreatedAt: ts}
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
		FROM canvas_chat_messages WHERE session_id = ? ORDER BY created_at ASC, rowid ASC`, sessionID)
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

	res, err := db.ExecContext(ctx, `DELETE FROM canvas_chat_messages WHERE id = ?`, id)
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
