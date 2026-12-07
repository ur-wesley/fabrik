package canvasstore

import (
	"context"
	"errors"
	"strings"
)

// SetACPSessionWorktree binds a worktree path/branch (and base branch) to a session.
func SetACPSessionWorktree(ctx context.Context, id, wtPath, wtBranch, baseBranch string) (ACPSession, error) {
	id, err := requireID(id, "acp session")
	if err != nil {
		return ACPSession{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ACPSession{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_acp_sessions SET worktree_path = ?, worktree_branch = ?, base_branch = ?
		WHERE id = ?`,
		strings.TrimSpace(wtPath), strings.TrimSpace(wtBranch), strings.TrimSpace(baseBranch), id)
	if err != nil {
		return ACPSession{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return ACPSession{}, err
	}
	if n == 0 {
		return ACPSession{}, errors.New("fabrik: acp session " + id + " not found")
	}
	return getACPSessionWithDB(ctx, db, id)
}

// SetACPSessionAutoContinue toggles automatic continuation wakes for a session.
func SetACPSessionAutoContinue(ctx context.Context, id string, enabled bool) error {
	id, err := requireID(id, "acp session")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db,
		`UPDATE canvas_acp_sessions SET auto_continue = ? WHERE id = ?`, boolToInt(enabled), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("fabrik: acp session " + id + " not found")
	}
	return nil
}

// IncrementACPSessionAutoContinueCount bumps the consecutive auto-turn counter.
func IncrementACPSessionAutoContinueCount(ctx context.Context, id string) error {
	id, err := requireID(id, "acp session")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db,
		`UPDATE canvas_acp_sessions SET auto_continue_count = auto_continue_count + 1 WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("fabrik: acp session " + id + " not found")
	}
	return nil
}

// ResetACPSessionAutoContinueCount clears the consecutive auto-turn counter.
func ResetACPSessionAutoContinueCount(ctx context.Context, id string) error {
	id, err := requireID(id, "acp session")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db,
		`UPDATE canvas_acp_sessions SET auto_continue_count = 0 WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("fabrik: acp session " + id + " not found")
	}
	return nil
}

// ListActiveWorktreeSessions returns non-archived sessions bound to a worktree under repoPath.
func ListActiveWorktreeSessions(ctx context.Context, repoPath string) ([]ACPSession, error) {
	repoPath = strings.TrimSpace(repoPath)
	if repoPath == "" {
		return nil, errors.New("fabrik: repo path is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT `+acpSessionSelectCols+`
		FROM canvas_acp_sessions s LEFT JOIN canvas_chat_messages m ON m.session_id = s.id
		WHERE s.archived_at = '' AND s.worktree_path != ''
		  AND (s.worktree_path = ? OR s.worktree_path LIKE ? ESCAPE '\')
		GROUP BY s.id ORDER BY s.created_at ASC`, repoPath, repoPath+"/%")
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
