package canvasstore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrNotFound reports that a stored record does not exist for the session it
// was asked for.
var ErrNotFound = errors.New("fabrik: not found")

// ChatHTMLRender is one inline HTML page a chat turn published with
// chat_render_html. HTML is stored verbatim; Height is already clamped by the
// publisher so the render survives a restart without re-measuring.
type ChatHTMLRender struct {
	ID        string `json:"id"`
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id"`
	Title     string `json:"title"`
	HTML      string `json:"html"`
	CreatedAt string `json:"created_at"`
	Height    int    `json:"height"`
}

const chatHTMLRenderSelectCols = `
	id, session_id, turn_id, title, html, height, created_at`

// newChatHTMLRenderID returns "hr_" plus 12 hex characters.
func newChatHTMLRenderID() (string, error) {
	var nonce [6]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	return "hr_" + hex.EncodeToString(nonce[:]), nil
}

// InsertChatHTMLRender stores one render and returns it with the generated id
// and timestamp filled in.
func InsertChatHTMLRender(ctx context.Context, r ChatHTMLRender) (ChatHTMLRender, error) {
	out := r
	out.SessionID = strings.TrimSpace(r.SessionID)
	if out.SessionID == "" {
		return ChatHTMLRender{}, errors.New("fabrik: session id is required")
	}
	out.TurnID = strings.TrimSpace(r.TurnID)
	out.Title = strings.TrimSpace(r.Title)
	if strings.TrimSpace(out.ID) == "" {
		id, err := newChatHTMLRenderID()
		if err != nil {
			return ChatHTMLRender{}, err
		}
		out.ID = id
	}
	if out.CreatedAt = strings.TrimSpace(r.CreatedAt); out.CreatedAt == "" {
		out.CreatedAt = nowRFC3339()
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatHTMLRender{}, err
	}
	defer releaseDB(db)

	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_chat_html_renders
			(id, session_id, turn_id, title, html, height, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		out.ID, out.SessionID, out.TurnID, out.Title, out.HTML, out.Height, out.CreatedAt); err != nil {
		return ChatHTMLRender{}, err
	}
	return out, nil
}

// ListChatHTMLRendersSince returns the metadata of every render the session
// published at or after since, oldest first. It never selects html: a turn
// sweep only needs the id, title and height, and the row is read back by the
// GUI separately. created_at is compared as parsed time, not as a string, so a
// differently formatted timestamp can never reorder or drop a render.
func ListChatHTMLRendersSince(ctx context.Context, sessionID string, since time.Time) ([]ChatHTMLRender, error) {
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
		SELECT id, session_id, turn_id, title, height, created_at
		FROM canvas_chat_html_renders WHERE session_id = ?
		ORDER BY created_at ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)

	var out []ChatHTMLRender
	for rows.Next() {
		var r ChatHTMLRender
		if err := rows.Scan(&r.ID, &r.SessionID, &r.TurnID, &r.Title, &r.Height, &r.CreatedAt); err != nil {
			return nil, err
		}
		at, perr := time.Parse(time.RFC3339Nano, r.CreatedAt)
		// A row whose time cannot be read is dropped: keeping it would replay an
		// old page into every later turn of the session.
		if perr != nil || at.Before(since) {
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetChatHTMLRender returns one render, scoped strictly to its session. A
// render of another session reports ErrNotFound, never its content.
func GetChatHTMLRender(ctx context.Context, sessionID, id string) (ChatHTMLRender, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return ChatHTMLRender{}, errors.New("fabrik: session id is required")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return ChatHTMLRender{}, fmt.Errorf("%w: chat html render id is required", ErrNotFound)
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatHTMLRender{}, err
	}
	defer releaseDB(db)

	var out ChatHTMLRender
	err = db.QueryRowContext(ctx, `
		SELECT `+chatHTMLRenderSelectCols+`
		FROM canvas_chat_html_renders WHERE id = ? AND session_id = ?`, id, sessionID).
		Scan(&out.ID, &out.SessionID, &out.TurnID, &out.Title, &out.HTML, &out.Height, &out.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ChatHTMLRender{}, fmt.Errorf("%w: chat html render %q in session %q", ErrNotFound, id, sessionID)
	}
	if err != nil {
		return ChatHTMLRender{}, err
	}
	return out, nil
}
