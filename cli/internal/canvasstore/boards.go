package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func scanBoard(row *sql.Row) (Board, error) {
	var b Board
	if err := row.Scan(&b.ID, &b.ProjectID, &b.Title, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return Board{}, err
	}
	return b, nil
}

func scanBoardRows(rows *sql.Rows) ([]Board, error) {
	defer closeQuiet(rows)
	var out []Board
	for rows.Next() {
		var b Board
		if err := rows.Scan(&b.ID, &b.ProjectID, &b.Title, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// CreateBoard inserts a board under an existing project.
func CreateBoard(ctx context.Context, projectID, title string) (Board, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Board{}, errors.New("fabrik: project id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Board{}, err
	}
	defer releaseDB(db)

	if ok, existsErr := rowExists(ctx, db, "canvas_projects", projectID); existsErr != nil {
		return Board{}, existsErr
	} else if !ok {
		return Board{}, fmt.Errorf("fabrik: canvas project %s not found", projectID)
	}
	id, err := store.NewHashID("cb-")
	if err != nil {
		return Board{}, err
	}
	ts := nowRFC3339()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_boards (id, project_id, title, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)`, id, projectID, strings.TrimSpace(title), ts, ts); err != nil {
		return Board{}, err
	}
	return Board{ID: id, ProjectID: projectID, Title: strings.TrimSpace(title), CreatedAt: ts, UpdatedAt: ts}, nil
}

// GetBoard fetches a board by id.
func GetBoard(ctx context.Context, id string) (Board, error) {
	id, err := requireID(id, "board")
	if err != nil {
		return Board{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Board{}, err
	}
	defer releaseDB(db)
	return getBoardWithDB(ctx, db, id)
}

func getBoardWithDB(ctx context.Context, db *sql.DB, id string) (Board, error) {
	b, err := scanBoard(db.QueryRowContext(ctx, `
		SELECT id, project_id, title, created_at, updated_at
		FROM canvas_boards WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Board{}, fmt.Errorf("fabrik: canvas board %s not found", id)
	}
	return b, err
}

// ListBoards returns all boards of a project ordered by creation time.
func ListBoards(ctx context.Context, projectID string) ([]Board, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return nil, errors.New("fabrik: project id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT id, project_id, title, created_at, updated_at
		FROM canvas_boards WHERE project_id = ? ORDER BY created_at ASC`, projectID)
	if err != nil {
		return nil, err
	}
	out, err := scanBoardRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Board{}
	}
	return out, nil
}

// RenameBoard updates a board title (and bumps updated_at).
func RenameBoard(ctx context.Context, id, title string) (Board, error) {
	id, err := requireID(id, "board")
	if err != nil {
		return Board{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Board{}, err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `
		UPDATE canvas_boards SET title = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(title), nowRFC3339(), id)
	if err != nil {
		return Board{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Board{}, err
	}
	if n == 0 {
		return Board{}, fmt.Errorf("fabrik: canvas board %s not found", id)
	}
	return getBoardWithDB(ctx, db, id)
}

// TouchBoard bumps updated_at to now.
func TouchBoard(ctx context.Context, id string) (Board, error) {
	id, err := requireID(id, "board")
	if err != nil {
		return Board{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Board{}, err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `
		UPDATE canvas_boards SET updated_at = ? WHERE id = ?`, nowRFC3339(), id)
	if err != nil {
		return Board{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Board{}, err
	}
	if n == 0 {
		return Board{}, fmt.Errorf("fabrik: canvas board %s not found", id)
	}
	return getBoardWithDB(ctx, db, id)
}

// DeleteBoard removes a board (thoughts/edges cascade via FK).
func DeleteBoard(ctx context.Context, id string) error {
	id, err := requireID(id, "board")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `DELETE FROM canvas_boards WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: canvas board %s not found", id)
	}
	return nil
}
