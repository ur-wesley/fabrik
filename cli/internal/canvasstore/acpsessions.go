package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func scanACPSessionFields(dest *ACPSession) []any {
	return []any{
		&dest.ID, &dest.BoardID, &dest.Provider, &dest.Model, &dest.ScopeJSON,
		&dest.ProviderSessionID, &dest.ThinkingLevel, &dest.Agent, &dest.AccessMode,
		&dest.ArchivedAt, &dest.Title, &dest.TokensIn, &dest.TokensOut,
		&dest.ReasoningTokens, &dest.CacheReadTokens, &dest.CacheWriteTokens, &dest.CostUSD,
		&dest.LastContextTokens, &dest.LastInputTokens, &dest.LastOutputTokens,
		&dest.LastReasoningTokens, &dest.LastCacheReadTokens, &dest.LastCacheWriteTokens,
		&dest.ToolsConfigJSON, &dest.LastTurnAt, &dest.CreatedAt,
		&dest.QueuePaused, &dest.ReplayPending, &dest.LastMessageAt, &dest.MessageCount,
		&dest.WorktreePath, &dest.WorktreeBranch, &dest.BaseBranch,
		&dest.AutoContinue, &dest.AutoContinueCount,
		&dest.ThreadKind, &dest.ParentSessionID, &dest.BuildStatus,
		&dest.PromptCacheExpiresAt, &dest.PromptCacheTTLMS, &dest.AutoCompactThreshold,
		&dest.LastCompactedAt, &dest.CompactionDismissed,
	}
}

func scanACPSession(row *sql.Row) (ACPSession, error) {
	var s ACPSession
	if err := row.Scan(scanACPSessionFields(&s)...); err != nil {
		return ACPSession{}, err
	}
	return s, nil
}

func scanACPSessionRows(rows *sql.Rows) ([]ACPSession, error) {
	defer closeQuiet(rows)
	var out []ACPSession
	for rows.Next() {
		var s ACPSession
		if err := rows.Scan(scanACPSessionFields(&s)...); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// CreateACPSessionOptions configures optional session overrides on creation.
type CreateACPSessionOptions struct {
	Agent           string
	ThinkingLevel   string
	AccessMode      string
	ToolsConfigJSON string
	ThreadKind      string
	ParentSessionID string
	BuildStatus     string
}

// CreateACPSession opens an agent chat session on a board.
// provider must be opencode|cursor; model is required.
func CreateACPSession(ctx context.Context, boardID, provider, model, scopeJSON string) (ACPSession, error) {
	return CreateACPSessionWithOptions(ctx, boardID, provider, model, scopeJSON, CreateACPSessionOptions{})
}

// CreateACPSessionWithOptions opens an agent chat session on a board with
// initial agent, thinking level, and directory access mode in a single insert.
func CreateACPSessionWithOptions(
	ctx context.Context,
	boardID, provider, model, scopeJSON string,
	opts CreateACPSessionOptions,
) (ACPSession, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return ACPSession{}, errors.New("fabrik: board id is required")
	}
	p, err := NormalizeACPProviderID(ctx, provider)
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
	toolsCfg, err := normalizeJSONDoc(opts.ToolsConfigJSON, "{}")
	if err != nil {
		return ACPSession{}, fmt.Errorf("fabrik: invalid tools_config_json: %w", err)
	}
	if !strings.HasPrefix(toolsCfg, "{") {
		return ACPSession{}, fmt.Errorf("fabrik: tools_config_json must be a JSON object")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	if ok, existsErr := rowExists(ctx, db, "canvas_boards", boardID); existsErr != nil {
		return ACPSession{}, existsErr
	} else if !ok {
		return ACPSession{}, fmt.Errorf("fabrik: canvas board %s not found", boardID)
	}
	id, err := store.NewHashID("cas-")
	if err != nil {
		return ACPSession{}, err
	}
	ts := nowRFC3339()
	threadKind := strings.TrimSpace(opts.ThreadKind)
	parentSessionID := strings.TrimSpace(opts.ParentSessionID)
	buildStatus := strings.TrimSpace(opts.BuildStatus)
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_acp_sessions (id, board_id, provider, model, scope_json,
			provider_session_id, thinking_level, agent, access_mode, archived_at,
			title, tools_config_json, created_at, thread_kind, parent_session_id, build_status)
		VALUES (?, ?, ?, ?, ?, '', ?, ?, ?, '', '', ?, ?, ?, ?, ?)`,
		id, boardID, p, model, scope, thinkingLevel, agent, accessMode, toolsCfg, ts,
		threadKind, parentSessionID, buildStatus); err != nil {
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
		ToolsConfigJSON:   toolsCfg,
		CreatedAt:         ts,
		LastMessageAt:     ts,
		MessageCount:      0,
		AutoContinue:      true,
		ThreadKind:        threadKind,
		ParentSessionID:   parentSessionID,
		BuildStatus:       buildStatus,
	}, nil
}

const acpSessionSelectCols = `
	s.id, s.board_id, s.provider, s.model, s.scope_json,
	s.provider_session_id, s.thinking_level, s.agent, s.access_mode,
	s.archived_at, s.title, s.tokens_in, s.tokens_out,
	s.reasoning_tokens, s.cache_read_tokens, s.cache_write_tokens, s.cost_usd,
	s.last_context_tokens, s.last_input_tokens, s.last_output_tokens,
	s.last_reasoning_tokens, s.last_cache_read_tokens, s.last_cache_write_tokens,
	s.tools_config_json, s.last_turn_at, s.created_at, s.queue_paused, s.replay_pending,
	COALESCE(MAX(m.created_at), s.created_at) AS last_message_at, COUNT(m.id) AS message_count,
	s.worktree_path, s.worktree_branch, s.base_branch, s.auto_continue, s.auto_continue_count,
	s.thread_kind, s.parent_session_id, s.build_status,
	s.prompt_cache_expires_at, s.prompt_cache_ttl_ms, s.auto_compact_threshold,
	s.last_compacted_at, s.compaction_dismissed`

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
	return getACPSessionWithDB(ctx, db, id)
}

func getACPSessionWithDB(ctx context.Context, db *sql.DB, id string) (ACPSession, error) {
	s, err := scanACPSession(db.QueryRowContext(ctx, `
		SELECT `+acpSessionSelectCols+`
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
		SELECT `+acpSessionSelectCols+`
		FROM canvas_acp_sessions s LEFT JOIN canvas_chat_messages m ON m.session_id = s.id
		WHERE s.board_id = ? GROUP BY s.id ORDER BY s.created_at ASC`, boardID)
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

// DeleteACPSession removes a session (messages cascade via FK). Inline HTML
// renders are deleted explicitly as well so sessions migrated before the FK
// existed never leak their page blobs.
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

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	res, err := tx.ExecContext(ctx, `DELETE FROM canvas_acp_sessions WHERE id = ?`, id)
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
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM canvas_chat_html_renders WHERE session_id = ?`, id); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}

// UpdateACPSessionProviderID persists the provider-native session id when the agent reports one.
// An empty id clears the binding.
func UpdateACPSessionProviderID(ctx context.Context, id, providerSessionID string) error {
	id, err := requireID(id, "acp session")
	if err != nil {
		return err
	}
	providerSessionID = strings.TrimSpace(providerSessionID)
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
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

// SetACPSessionProviderSessionID persists the provider-native session id and
// returns the updated session.
func SetACPSessionProviderSessionID(ctx context.Context, id, providerSessionID string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	providerSessionID = strings.TrimSpace(providerSessionID)
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET provider_session_id = ? WHERE id = ?`, providerSessionID, id)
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
	return getACPSessionWithDB(ctx, db, id)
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

	res, err := execWrite(ctx, db, `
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
	return getACPSessionWithDB(ctx, db, id)
}

// SetACPSessionArchived toggles a session's archived_at marker (now when
// archived, empty when restored) and returns the updated session.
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
	res, err := execWrite(ctx, db, `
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
	return getACPSessionWithDB(ctx, db, id)
}

// SetACPSessionReplayPending marks whether the next turn must replay the stored
// transcript (set after a rewind, fork or provider switch).
func SetACPSessionReplayPending(ctx context.Context, id string, pending bool) error {
	id, err := requireID(id, "acp session")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET replay_pending = ? WHERE id = ?`, boolToInt(pending), id)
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

// MoveACPSessionBoard moves a chat session to another board (project). It keeps
// messages, artifacts, inline HTML renders and queued messages, resets the
// session's board-local scope, drops its provider-native binding and marks the
// next turn for transcript replay. Archived sessions, sessions with an active
// worktree and child/delegated threads are rejected.
func MoveACPSessionBoard(ctx context.Context, sessionID, targetBoardID string) (string, ACPSession, error) {
	sid, err := requireID(sessionID, "acp session")
	if err != nil {
		return "", ACPSession{}, err
	}
	target, err := requireID(targetBoardID, "board")
	if err != nil {
		return "", ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return "", ACPSession{}, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return "", ACPSession{}, err
	}
	defer cleanup()

	var oldBoardID, archivedAt, worktreePath, parentSessionID string
	err = tx.QueryRowContext(ctx, `
		SELECT board_id, archived_at, worktree_path, parent_session_id
		FROM canvas_acp_sessions WHERE id = ?`, sid).
		Scan(&oldBoardID, &archivedAt, &worktreePath, &parentSessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ACPSession{}, fmt.Errorf("fabrik: acp session %s not found", sid)
	}
	if err != nil {
		return "", ACPSession{}, err
	}
	if strings.TrimSpace(archivedAt) != "" {
		return "", ACPSession{}, errors.New("fabrik: cannot move an archived chat session")
	}
	if strings.TrimSpace(worktreePath) != "" {
		return "", ACPSession{}, errors.New("fabrik: cannot move a chat with an active git worktree")
	}
	if strings.TrimSpace(parentSessionID) != "" {
		return "", ACPSession{}, errors.New("fabrik: cannot move a child/delegated thread")
	}
	if ok, existsErr := rowExistsTx(ctx, tx, "canvas_boards", target); existsErr != nil {
		return "", ACPSession{}, existsErr
	} else if !ok {
		return "", ACPSession{}, fmt.Errorf("fabrik: canvas board %s not found", target)
	}
	if strings.TrimSpace(oldBoardID) == target {
		return "", ACPSession{}, errors.New("fabrik: chat session is already in this project")
	}
	if _, execErr := tx.ExecContext(ctx, `
		UPDATE canvas_acp_sessions
		SET board_id = ?, scope_json = '[]', provider_session_id = '', replay_pending = 1,
			prompt_cache_expires_at = '', prompt_cache_ttl_ms = 0
		WHERE id = ?`, target, sid); execErr != nil {
		return "", ACPSession{}, execErr
	}
	if commitErr := commitWriteTx(tx, cleanup); commitErr != nil {
		return "", ACPSession{}, commitErr
	}
	updated, err := GetACPSession(ctx, sid)
	if err != nil {
		return "", ACPSession{}, err
	}
	return oldBoardID, updated, nil
}

// SetACPSessionProvider switches a session to another provider/model and drops
// its provider-native session id, so the next turn starts a fresh provider
// conversation seeded from the stored transcript.
func SetACPSessionProvider(ctx context.Context, id, provider, model string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	p, err := NormalizeACPProviderID(ctx, provider)
	if err != nil {
		return ACPSession{}, err
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return ACPSession{}, errors.New("fabrik: model is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET provider = ?, model = ?, provider_session_id = ''
		WHERE id = ?`, p, model, id)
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
	return getACPSessionWithDB(ctx, db, id)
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

	res, err := execWrite(ctx, db, `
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
	return getACPSessionWithDB(ctx, db, id)
}

// UpdateACPSessionBuildStatus sets build_status and returns the updated session.
func UpdateACPSessionBuildStatus(ctx context.Context, sessionID, status string) (ACPSession, error) {
	id, err := requireID(sessionID, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET build_status = ? WHERE id = ?`, strings.TrimSpace(status), id)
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
	return getACPSessionWithDB(ctx, db, id)
}

// UpdateACPSessionThreadMeta sets thread_kind, parent_session_id and build_status.
func UpdateACPSessionThreadMeta(ctx context.Context, sessionID, threadKind, parentSessionID,
	buildStatus string) (ACPSession, error) {
	id, err := requireID(sessionID, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET thread_kind = ?, parent_session_id = ?, build_status = ? WHERE id = ?`,
		strings.TrimSpace(threadKind), strings.TrimSpace(parentSessionID), strings.TrimSpace(buildStatus), id)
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
	return getACPSessionWithDB(ctx, db, id)
}

// ListChildACPSessions returns non-archived sessions with parent_session_id set.
func ListChildACPSessions(ctx context.Context, parentSessionID string) ([]ACPSession, error) {
	parentSessionID = strings.TrimSpace(parentSessionID)
	if parentSessionID == "" {
		return nil, errors.New("fabrik: parent session id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT `+acpSessionSelectCols+`
		FROM canvas_acp_sessions s LEFT JOIN canvas_chat_messages m ON m.session_id = s.id
		WHERE s.parent_session_id = ? GROUP BY s.id ORDER BY s.created_at ASC`, parentSessionID)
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
