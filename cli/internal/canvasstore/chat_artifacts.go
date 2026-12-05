package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// ChatArtifact is one file produced or edited by a chat turn, upserted per
// (session_id, path). Re-upserting the same path bumps Revision and refreshes
// UpdatedAt without blanking fields the caller omitted.
type ChatArtifact struct {
	Path            string `json:"path"`
	CreatedAt       string `json:"created_at"`
	MessageID       string `json:"message_id"`
	Kind            string `json:"kind"`
	Title           string `json:"title"`
	Summary         string `json:"summary"`
	Scope           string `json:"scope"`
	ID              string `json:"id"`
	SessionID       string `json:"session_id"`
	MimeType        string `json:"mime_type"`
	UpdatedAt       string `json:"updated_at"`
	AbsPath         string `json:"abs_path"`
	Revision        int    `json:"revision"`
	RequestFeedback bool   `json:"request_feedback"`
}

// UpsertChatArtifactInput carries writable artifact fields. Scope defaults to
// "repo" when blank; MessageID/Title/Summary/AbsPath/MimeType left blank on a
// re-upsert keep their stored values instead of blanking them.
type UpsertChatArtifactInput struct {
	SessionID       string
	MessageID       string
	Kind            string
	Title           string
	Summary         string
	Path            string
	AbsPath         string
	Scope           string
	MimeType        string
	RequestFeedback bool
}

const chatArtifactSelectCols = `
	id, session_id, message_id, kind, title, summary, path, abs_path,
	scope, mime_type, request_feedback, revision, created_at, updated_at`

func chatArtifactFromRow(row interface{ Scan(...any) error }) (ChatArtifact, error) {
	var a ChatArtifact
	var requestFeedback int
	err := row.Scan(
		&a.ID, &a.SessionID, &a.MessageID, &a.Kind, &a.Title, &a.Summary,
		&a.Path, &a.AbsPath, &a.Scope, &a.MimeType, &requestFeedback,
		&a.Revision, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return ChatArtifact{}, err
	}
	a.RequestFeedback = requestFeedback == 1
	return a, nil
}

func scanChatArtifactRows(rows *sql.Rows) ([]ChatArtifact, error) {
	defer closeQuiet(rows)
	out := []ChatArtifact{}
	for rows.Next() {
		a, err := chatArtifactFromRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// normalizeArtifactScope lowercases/trims scope, defaulting empty to "repo".
func normalizeArtifactScope(scope string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(scope))
	if s == "" {
		return "repo", nil
	}
	switch s {
	case "repo", "external", "inline":
		return s, nil
	default:
		return "", fmt.Errorf("fabrik: invalid artifact scope %q (want repo|external|inline)", scope)
	}
}

// UpsertChatArtifact inserts an artifact or, on (session_id, path) conflict,
// bumps revision and refreshes the provided fields. Blank message_id, title,
// summary, abs_path and mime_type on a re-upsert keep their stored values.
func UpsertChatArtifact(ctx context.Context, in UpsertChatArtifactInput) (ChatArtifact, error) {
	sessionID := strings.TrimSpace(in.SessionID)
	if sessionID == "" {
		return ChatArtifact{}, errors.New("fabrik: session id is required")
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		return ChatArtifact{}, errors.New("fabrik: artifact kind is required")
	}
	artifactPath := strings.TrimSpace(in.Path)
	if artifactPath == "" {
		return ChatArtifact{}, errors.New("fabrik: artifact path is required")
	}
	scope, err := normalizeArtifactScope(in.Scope)
	if err != nil {
		return ChatArtifact{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatArtifact{}, err
	}
	defer releaseDB(db)

	if ok, existsErr := rowExists(ctx, db, "canvas_acp_sessions", sessionID); existsErr != nil {
		return ChatArtifact{}, existsErr
	} else if !ok {
		return ChatArtifact{}, fmt.Errorf("fabrik: acp session %s not found", sessionID)
	}

	id, err := store.NewHashID("cca-")
	if err != nil {
		return ChatArtifact{}, err
	}
	ts := nowRFC3339()

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return ChatArtifact{}, err
	}
	defer cleanup()

	if _, execErr := tx.ExecContext(ctx, `
		INSERT INTO canvas_chat_artifacts
			(id, session_id, message_id, kind, title, summary, path, abs_path,
			 scope, mime_type, request_feedback, revision, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
		ON CONFLICT(session_id, path) DO UPDATE SET
			message_id = CASE WHEN excluded.message_id <> '' THEN excluded.message_id ELSE canvas_chat_artifacts.message_id END,
			kind = excluded.kind,
			title = CASE WHEN excluded.title <> '' THEN excluded.title ELSE canvas_chat_artifacts.title END,
			summary = CASE WHEN excluded.summary <> '' THEN excluded.summary ELSE canvas_chat_artifacts.summary END,
			abs_path = CASE WHEN excluded.abs_path <> '' THEN excluded.abs_path ELSE canvas_chat_artifacts.abs_path END,
			scope = excluded.scope,
			mime_type = CASE WHEN excluded.mime_type <> '' THEN excluded.mime_type ELSE canvas_chat_artifacts.mime_type END,
			request_feedback = excluded.request_feedback,
			revision = canvas_chat_artifacts.revision + 1,
			updated_at = excluded.updated_at`,
		id, sessionID, strings.TrimSpace(in.MessageID), kind,
		strings.TrimSpace(in.Title), strings.TrimSpace(in.Summary), artifactPath,
		strings.TrimSpace(in.AbsPath), scope, strings.TrimSpace(in.MimeType),
		boolToInt(in.RequestFeedback), ts, ts); execErr != nil {
		return ChatArtifact{}, execErr
	}

	a, err := chatArtifactFromRow(tx.QueryRowContext(ctx, `
		SELECT `+chatArtifactSelectCols+`
		FROM canvas_chat_artifacts WHERE session_id = ? AND path = ?`, sessionID, artifactPath))
	if err != nil {
		return ChatArtifact{}, err
	}
	if err := commitWriteTx(tx, cleanup); err != nil {
		return ChatArtifact{}, err
	}
	return a, nil
}

// ListChatArtifacts returns a session's artifacts, most recently updated first.
func ListChatArtifacts(ctx context.Context, sessionID string) ([]ChatArtifact, error) {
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
		SELECT `+chatArtifactSelectCols+`
		FROM canvas_chat_artifacts WHERE session_id = ?
		ORDER BY updated_at DESC, rowid DESC`, sessionID)
	if err != nil {
		return nil, err
	}
	return scanChatArtifactRows(rows)
}

// GetChatArtifact returns one artifact, scoped strictly to its session.
func GetChatArtifact(ctx context.Context, sessionID, artifactID string) (ChatArtifact, bool, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return ChatArtifact{}, false, errors.New("fabrik: session id is required")
	}
	artifactID, err := requireID(artifactID, "chat artifact")
	if err != nil {
		return ChatArtifact{}, false, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatArtifact{}, false, err
	}
	defer releaseDB(db)

	a, err := chatArtifactFromRow(db.QueryRowContext(ctx, `
		SELECT `+chatArtifactSelectCols+`
		FROM canvas_chat_artifacts WHERE session_id = ? AND id = ?`, sessionID, artifactID))
	if errors.Is(err, sql.ErrNoRows) {
		return ChatArtifact{}, false, nil
	}
	if err != nil {
		return ChatArtifact{}, false, err
	}
	return a, true, nil
}

// DeleteChatArtifactsForSession removes every artifact of a session.
func DeleteChatArtifactsForSession(ctx context.Context, sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return errors.New("fabrik: session id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	_, err = db.ExecContext(ctx, `DELETE FROM canvas_chat_artifacts WHERE session_id = ?`, sessionID)
	return err
}
