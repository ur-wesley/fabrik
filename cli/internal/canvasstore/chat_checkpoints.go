package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// ChatCheckpoint is one turn's git snapshot anchor, keyed by the user message
// that started the turn. AfterSHA is empty until the turn ends.
type ChatCheckpoint struct {
	SessionID     string `json:"session_id"`
	UserMessageID string `json:"user_message_id"`
	RepoPath      string `json:"repo_path"`
	BeforeSHA     string `json:"before_sha"`
	AfterSHA      string `json:"after_sha"`
	CreatedAt     string `json:"created_at"`
}

const chatCheckpointSelectCols = `
	session_id, user_message_id, repo_path, before_sha, after_sha, created_at`

func chatCheckpointFromRow(row interface{ Scan(...any) error }) (ChatCheckpoint, error) {
	var cp ChatCheckpoint
	err := row.Scan(
		&cp.SessionID, &cp.UserMessageID, &cp.RepoPath,
		&cp.BeforeSHA, &cp.AfterSHA, &cp.CreatedAt,
	)
	return cp, err
}

func scanChatCheckpointRows(rows *sql.Rows) ([]ChatCheckpoint, error) {
	defer closeQuiet(rows)
	out := []ChatCheckpoint{}
	for rows.Next() {
		cp, err := chatCheckpointFromRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cp)
	}
	return out, rows.Err()
}

func chatCheckpointIDs(sessionID, userMessageID string) (string, string, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return "", "", errors.New("fabrik: session id is required")
	}
	userMessageID, err := requireID(userMessageID, "chat message")
	if err != nil {
		return "", "", err
	}
	return sessionID, userMessageID, nil
}

// PutChatCheckpointBefore records the pre-turn snapshot of a session's repo.
// Re-recording the same turn rewrites the before anchor and clears the after
// anchor, so a restarted turn never reports a stale post-turn snapshot.
func PutChatCheckpointBefore(ctx context.Context, sessionID, userMessageID, repoPath, beforeSHA string) error {
	sessionID, userMessageID, err := chatCheckpointIDs(sessionID, userMessageID)
	if err != nil {
		return err
	}
	repoPath = strings.TrimSpace(repoPath)
	if repoPath == "" {
		return errors.New("fabrik: checkpoint repo path is required")
	}
	beforeSHA = strings.TrimSpace(beforeSHA)
	if beforeSHA == "" {
		return errors.New("fabrik: checkpoint before sha is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	if ok, existsErr := rowExists(ctx, db, "canvas_acp_sessions", sessionID); existsErr != nil {
		return existsErr
	} else if !ok {
		return fmt.Errorf("fabrik: acp session %s not found", sessionID)
	}

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	if _, execErr := tx.ExecContext(ctx, `
		INSERT INTO canvas_chat_checkpoints
			(session_id, user_message_id, repo_path, before_sha, after_sha, created_at)
		VALUES (?, ?, ?, ?, '', ?)
		ON CONFLICT(session_id, user_message_id) DO UPDATE SET
			repo_path = excluded.repo_path,
			before_sha = excluded.before_sha,
			after_sha = '',
			created_at = excluded.created_at`,
		sessionID, userMessageID, repoPath, beforeSHA, nowRFC3339()); execErr != nil {
		return execErr
	}
	return commitWriteTx(tx, cleanup)
}

// SetChatCheckpointAfter stores the post-turn snapshot of a checkpointed turn.
func SetChatCheckpointAfter(ctx context.Context, sessionID, userMessageID, afterSHA string) error {
	sessionID, userMessageID, err := chatCheckpointIDs(sessionID, userMessageID)
	if err != nil {
		return err
	}
	afterSHA = strings.TrimSpace(afterSHA)
	if afterSHA == "" {
		return errors.New("fabrik: checkpoint after sha is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `
		UPDATE canvas_chat_checkpoints SET after_sha = ?
		WHERE session_id = ? AND user_message_id = ?`, afterSHA, sessionID, userMessageID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: chat checkpoint %s/%s not found", sessionID, userMessageID)
	}
	return nil
}

// GetChatCheckpoint returns one turn's checkpoint and whether it exists.
func GetChatCheckpoint(ctx context.Context, sessionID, userMessageID string) (ChatCheckpoint, bool, error) {
	sessionID, userMessageID, err := chatCheckpointIDs(sessionID, userMessageID)
	if err != nil {
		return ChatCheckpoint{}, false, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ChatCheckpoint{}, false, err
	}
	defer releaseDB(db)

	cp, err := chatCheckpointFromRow(db.QueryRowContext(ctx, `
		SELECT `+chatCheckpointSelectCols+`
		FROM canvas_chat_checkpoints WHERE session_id = ? AND user_message_id = ?`,
		sessionID, userMessageID))
	if errors.Is(err, sql.ErrNoRows) {
		return ChatCheckpoint{}, false, nil
	}
	if err != nil {
		return ChatCheckpoint{}, false, err
	}
	return cp, true, nil
}

// ListChatCheckpoints returns a session's checkpoints in turn order.
func ListChatCheckpoints(ctx context.Context, sessionID string) ([]ChatCheckpoint, error) {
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
		SELECT `+chatCheckpointSelectCols+`
		FROM canvas_chat_checkpoints WHERE session_id = ?
		ORDER BY created_at ASC, rowid ASC`, sessionID)
	if err != nil {
		return nil, err
	}
	return scanChatCheckpointRows(rows)
}
