package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func scanBranch(row *sql.Row) (Branch, error) {
	var b Branch
	var parent sql.NullString
	if err := row.Scan(
		&b.ID, &b.BoardID, &parent, &b.Name, &b.Status,
		&b.CommitRationale, &b.CreatedAt, &b.UpdatedAt,
	); err != nil {
		return Branch{}, err
	}
	b.ParentBranchID = strPtr(parent)
	return b, nil
}

func scanBranchRows(rows *sql.Rows) ([]Branch, error) {
	defer closeQuiet(rows)
	var out []Branch
	for rows.Next() {
		var b Branch
		var parent sql.NullString
		if err := rows.Scan(
			&b.ID, &b.BoardID, &parent, &b.Name, &b.Status,
			&b.CommitRationale, &b.CreatedAt, &b.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if parent.Valid {
			v := parent.String
			b.ParentBranchID = &v
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// CreateBranch inserts a branch on a board. parentBranchID empty => root branch.
// status empty => draft.
func CreateBranch(ctx context.Context, boardID, name, parentBranchID, status string) (Branch, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return Branch{}, errors.New("fabrik: board id is required")
	}
	st, err := NormalizeBranchStatus(status)
	if err != nil {
		return Branch{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Branch{}, err
	}
	defer releaseDB(db)

	if ok, existsErr := rowExists(ctx, db, "canvas_boards", boardID); existsErr != nil {
		return Branch{}, existsErr
	} else if !ok {
		return Branch{}, fmt.Errorf("fabrik: canvas board %s not found", boardID)
	}
	var parent sql.NullString
	if strings.TrimSpace(parentBranchID) != "" {
		pid := strings.TrimSpace(parentBranchID)
		var parentBoard string
		qerr := db.QueryRowContext(ctx, `SELECT board_id FROM canvas_branches WHERE id = ?`, pid).Scan(&parentBoard)
		if errors.Is(qerr, sql.ErrNoRows) {
			return Branch{}, fmt.Errorf("fabrik: parent branch %s not found", pid)
		}
		if qerr != nil {
			return Branch{}, qerr
		}
		if parentBoard != boardID {
			return Branch{}, fmt.Errorf("fabrik: parent branch %s belongs to another board", pid)
		}
		parent = sql.NullString{String: pid, Valid: true}
	}
	id, err := store.NewHashID("cbr-")
	if err != nil {
		return Branch{}, err
	}
	ts := nowRFC3339()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_branches (id, board_id, parent_branch_id, name, status, commit_rationale, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, '', ?, ?)`,
		id, boardID, parent, strings.TrimSpace(name), st, ts, ts); err != nil {
		return Branch{}, err
	}
	var b Branch
	b.ID = id
	b.BoardID = boardID
	b.ParentBranchID = strPtr(parent)
	b.Name = strings.TrimSpace(name)
	b.Status = st
	b.CreatedAt = ts
	b.UpdatedAt = ts
	return b, nil
}

// GetBranch fetches a branch by id.
func GetBranch(ctx context.Context, id string) (Branch, error) {
	id, err := requireID(id, "branch")
	if err != nil {
		return Branch{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Branch{}, err
	}
	defer releaseDB(db)

	b, err := scanBranch(db.QueryRowContext(ctx, `
		SELECT id, board_id, parent_branch_id, name, status, commit_rationale, created_at, updated_at
		FROM canvas_branches WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Branch{}, fmt.Errorf("fabrik: canvas branch %s not found", id)
	}
	return b, err
}

// ListBranches returns all branches of a board ordered by creation time.
func ListBranches(ctx context.Context, boardID string) ([]Branch, error) {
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
		SELECT id, board_id, parent_branch_id, name, status, commit_rationale, created_at, updated_at
		FROM canvas_branches WHERE board_id = ? ORDER BY created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	out, err := scanBranchRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Branch{}
	}
	return out, nil
}

// UpdateBranch sets name, status and commit rationale (all validated).
func UpdateBranch(ctx context.Context, id, name, status, commitRationale string) (Branch, error) {
	id, err := requireID(id, "branch")
	if err != nil {
		return Branch{}, err
	}
	st, err := NormalizeBranchStatus(status)
	if err != nil {
		return Branch{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Branch{}, err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `
		UPDATE canvas_branches SET name = ?, status = ?, commit_rationale = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(name), st, commitRationale, nowRFC3339(), id)
	if err != nil {
		return Branch{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Branch{}, err
	}
	if n == 0 {
		return Branch{}, fmt.Errorf("fabrik: canvas branch %s not found", id)
	}
	return GetBranch(ctx, id)
}

// SetBranchStatus updates only the branch status.
func SetBranchStatus(ctx context.Context, id, status string) (Branch, error) {
	b, err := GetBranch(ctx, id)
	if err != nil {
		return Branch{}, err
	}
	return UpdateBranch(ctx, b.ID, b.Name, status, b.CommitRationale)
}

// DeleteBranch removes a branch (thoughts keep board, branch_id SET NULL).
func DeleteBranch(ctx context.Context, id string) error {
	id, err := requireID(id, "branch")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `DELETE FROM canvas_branches WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: canvas branch %s not found", id)
	}
	return nil
}
