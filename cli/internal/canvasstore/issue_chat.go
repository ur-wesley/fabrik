package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// IssueSessionID returns the oldest active chat thread linked to issueID in the
// matching projects. Build and verify children never win, so reopening a ticket returns
// the original conversation rather than work it spawned.
func IssueSessionID(ctx context.Context, projectIDs []string, issueID string) (string, error) {
	if len(projectIDs) == 0 {
		return "", nil
	}
	projects, err := json.Marshal(projectIDs)
	if err != nil {
		return "", err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return "", err
	}
	defer releaseDB(db)
	var id string
	err = db.QueryRowContext(ctx, `SELECT s.id FROM canvas_acp_sessions s JOIN canvas_boards b ON b.id=s.board_id
 WHERE b.project_id IN (SELECT value FROM json_each(?)) AND s.archived_at=''
 AND COALESCE(s.thread_kind,'') NOT IN ('build','verify')
 AND EXISTS (
  SELECT 1 FROM json_each(s.tools_config_json,'$.linked_issues') WHERE value=?)
 ORDER BY s.rowid LIMIT 1`, string(projects), issueID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func LastChatRequest(ctx context.Context, sessionID string) (id, body string, err error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return "", "", err
	}
	defer releaseDB(db)
	err = db.QueryRowContext(ctx, `SELECT id,body FROM canvas_chat_messages WHERE session_id=? AND role='user' ORDER BY rowid DESC LIMIT 1`, sessionID).Scan(&id, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	return
}

// LinkChatIssue appends to the current document so concurrent tool calls cannot lose links.
func LinkChatIssue(ctx context.Context, sid, id string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = execWrite(ctx, db, `UPDATE canvas_acp_sessions SET tools_config_json=json_set(tools_config_json,'$.linked_issues',
 json_insert(COALESCE(json_extract(tools_config_json,'$.linked_issues'),'[]'),'$[#]',?)) WHERE id=? AND NOT EXISTS
 (SELECT 1 FROM json_each(tools_config_json,'$.linked_issues') WHERE value=?)`, id, sid, id)
	return err
}
