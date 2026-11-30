package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func scanACPSession(row *sql.Row) (ACPSession, error) {
	var s ACPSession
	if err := row.Scan(&s.ID, &s.BoardID, &s.Provider, &s.Model, &s.ScopeJSON, &s.ProviderSessionID, &s.ThinkingLevel, &s.Agent, &s.AccessMode, &s.ArchivedAt, &s.Title, &s.TokensIn, &s.TokensOut, &s.LastTurnAt, &s.CreatedAt, &s.LastMessageAt, &s.MessageCount); err != nil {
		return ACPSession{}, err
	}
	return s, nil
}

func scanACPSessionRows(rows *sql.Rows) ([]ACPSession, error) {
	defer rows.Close()
	var out []ACPSession
	for rows.Next() {
		var s ACPSession
		if err := rows.Scan(&s.ID, &s.BoardID, &s.Provider, &s.Model, &s.ScopeJSON, &s.ProviderSessionID, &s.ThinkingLevel, &s.Agent, &s.AccessMode, &s.ArchivedAt, &s.Title, &s.TokensIn, &s.TokensOut, &s.LastTurnAt, &s.CreatedAt, &s.LastMessageAt, &s.MessageCount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CreateACPSessionOptions configures optional session overrides on creation.
type CreateACPSessionOptions struct {
	Agent         string
	ThinkingLevel string
	AccessMode    string
}

// CreateACPSession opens an agent chat session on a board.
// provider must be opencode|cursor; model is required.
func CreateACPSession(ctx context.Context, boardID, provider, model, scopeJSON string) (ACPSession, error) {
	return CreateACPSessionWithOptions(ctx, boardID, provider, model, scopeJSON, CreateACPSessionOptions{})
}

// CreateACPSessionWithOptions opens an agent chat session on a board with
// initial agent, thinking level, and directory access mode in a single insert.
func CreateACPSessionWithOptions(ctx context.Context, boardID, provider, model, scopeJSON string, opts CreateACPSessionOptions) (ACPSession, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return ACPSession{}, errors.New("fabrik: board id is required")
	}
	p, err := NormalizeACPProvider(provider)
	if err != nil {
		return ACPSession{}, err
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return ACPSession{}, errors.New("fabrik: model is required")
	}
	scope, err := normalizeJSONDoc(scopeJSON, "{}")
	if err != nil {
		return ACPSession{}, fmt.Errorf("fabrik: invalid scope_json: %w", err)
	}
	agent, err := NormalizeCanvasAgent(opts.Agent)
	if err != nil {
		return ACPSession{}, err
	}
	thinkingLevel, err := NormalizeOptionalThinkingLevel(opts.ThinkingLevel)
	if err != nil {
		return ACPSession{}, err
	}
	accessMode, err := NormalizeOptionalAccessMode(opts.AccessMode)
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	if ok, err := rowExists(ctx, db, "canvas_boards", boardID); err != nil {
		return ACPSession{}, err
	} else if !ok {
		return ACPSession{}, fmt.Errorf("fabrik: canvas board %s not found", boardID)
	}
	id, err := store.NewHashID("cas-")
	if err != nil {
		return ACPSession{}, err
	}
	ts := nowRFC3339()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_acp_sessions (id, board_id, provider, model, scope_json, provider_session_id, thinking_level, agent, access_mode, archived_at, title, created_at)
		VALUES (?, ?, ?, ?, ?, '', ?, ?, ?, '', '', ?)`, id, boardID, p, model, scope, thinkingLevel, agent, accessMode, ts); err != nil {
		return ACPSession{}, err
	}
	return ACPSession{
		ID:                id,
		BoardID:           boardID,
		Provider:          p,
		Model:             model,
		ScopeJSON:         scope,
		ProviderSessionID: "",
		ThinkingLevel:     thinkingLevel,
		Agent:             agent,
		AccessMode:        accessMode,
		Title:             "",
		CreatedAt:         ts,
		LastMessageAt:     ts,
		MessageCount:      0,
	}, nil
}

// GetACPSession fetches a session by id.
func GetACPSession(ctx context.Context, id string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	s, err := scanACPSession(db.QueryRowContext(ctx, `
		SELECT s.id, s.board_id, s.provider, s.model, s.scope_json, s.provider_session_id, s.thinking_level, s.agent, s.access_mode, s.archived_at, s.title, s.tokens_in, s.tokens_out, s.last_turn_at, s.created_at,
			COALESCE(MAX(m.created_at), s.created_at) AS last_message_at, COUNT(m.id) AS message_count
		FROM canvas_acp_sessions s LEFT JOIN canvas_chat_messages m ON m.session_id = s.id WHERE s.id = ? GROUP BY s.id`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return s, err
}

// ListACPSessions returns all sessions of a board ordered by creation time.
func ListACPSessions(ctx context.Context, boardID string) ([]ACPSession, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, errors.New("fabrik: board id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT s.id, s.board_id, s.provider, s.model, s.scope_json, s.provider_session_id, s.thinking_level, s.agent, s.access_mode, s.archived_at, s.title, s.tokens_in, s.tokens_out, s.last_turn_at, s.created_at,
			COALESCE(MAX(m.created_at), s.created_at) AS last_message_at, COUNT(m.id) AS message_count
		FROM canvas_acp_sessions s LEFT JOIN canvas_chat_messages m ON m.session_id = s.id WHERE s.board_id = ? GROUP BY s.id ORDER BY s.created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	out, err := scanACPSessionRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []ACPSession{}
	}
	return out, nil
}

// DeleteACPSession removes a session (messages cascade via FK).
func DeleteACPSession(ctx context.Context, id string) error {
	id, err := requireID(id, "acp session")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `DELETE FROM canvas_acp_sessions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return nil
}

// UpdateACPSessionProviderID persists the provider-native session id when the agent reports one.
func UpdateACPSessionProviderID(ctx context.Context, id, providerSessionID string) error {
	id, err := requireID(id, "acp session")
	if err != nil {
		return err
	}
	providerSessionID = strings.TrimSpace(providerSessionID)
	if providerSessionID == "" {
		return errors.New("fabrik: provider_session_id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `
		UPDATE canvas_acp_sessions SET provider_session_id = ? WHERE id = ?`, providerSessionID, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return nil
}

// SetACPSessionThinking updates the session thinking_level override (""
// inherits the provider default) and returns the updated session.
func SetACPSessionThinking(ctx context.Context, id, thinkingLevel string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	normalized, err := NormalizeOptionalThinkingLevel(thinkingLevel)
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `
		UPDATE canvas_acp_sessions SET thinking_level = ? WHERE id = ?`, normalized, id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}

// SetACPSessionArchived toggles a session's archived_at marker (now when
// archived, '' when restored) and returns the updated session.
func SetACPSessionArchived(ctx context.Context, id string, archived bool) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	value := ""
	if archived {
		value = nowRFC3339()
	}
	res, err := db.ExecContext(ctx, `
		UPDATE canvas_acp_sessions SET archived_at = ? WHERE id = ?`, value, id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}

// RenameACPSession updates a session's title and returns the updated session.
func RenameACPSession(ctx context.Context, id, title string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	title = strings.TrimSpace(title)
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `
		UPDATE canvas_acp_sessions SET title = ? WHERE id = ?`, title, id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", id)
	}
	return GetACPSession(ctx, id)
}
