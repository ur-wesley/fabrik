package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// ImproveItem is one async-improve suggestion.
type ImproveItem struct {
	RootThoughtID *string `json:"root_thought_id,omitempty"`
	IssueID       *string `json:"issue_id,omitempty"`
	FilePath      string  `json:"file_path"`
	Category      string  `json:"category"`
	Title         string  `json:"title"`
	Rationale     string  `json:"rationale"`
	ID            string  `json:"id"`
	CodeSnippet   string  `json:"code_snippet"`
	Status        string  `json:"status"`
	RepoPath      string  `json:"repo_path"`
	BoardID       string  `json:"board_id"`
	CreatedAt     string  `json:"created_at"`
	UpdatedAt     string  `json:"updated_at"`
	LineStart     int     `json:"line_start"`
	LineEnd       int     `json:"line_end"`
}

// ImproveItemInput carries writable improve fields.
type ImproveItemInput struct {
	RepoPath      string
	Category      string
	Title         string
	Rationale     string
	FilePath      string
	CodeSnippet   string
	Status        string
	RootThoughtID string
	IssueID       string
	LineStart     int
	LineEnd       int
}

func scanImproveItem(scan func(dest ...any) error) (ImproveItem, error) {
	var it ImproveItem
	var root, issue sql.NullString
	if err := scan(&it.ID, &it.BoardID, &it.RepoPath, &it.Category, &it.Title, &it.Rationale,
		&it.FilePath, &it.LineStart, &it.LineEnd, &it.CodeSnippet, &it.Status, &root, &issue,
		&it.CreatedAt, &it.UpdatedAt); err != nil {
		return ImproveItem{}, err
	}
	it.RootThoughtID = optStr(root)
	it.IssueID = optStr(issue)
	return it, nil
}

func scanImproveItemRows(rows *sql.Rows) ([]ImproveItem, error) {
	defer closeQuiet(rows)
	var out []ImproveItem
	for rows.Next() {
		it, err := scanImproveItem(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []ImproveItem{}
	}
	return out, nil
}

func getImproveItemQ(ctx context.Context, q sqlQuerier, id string) (ImproveItem, error) {
	it, err := scanImproveItem(q.QueryRowContext(ctx, `
		SELECT id, board_id, repo_path, category, title, rationale, file_path, line_start, line_end,
		       code_snippet, status, root_thought_id, issue_id, created_at, updated_at
		FROM canvas_improve_items WHERE id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return ImproveItem{}, fmt.Errorf("fabrik: improve item %s not found", id)
	}
	return it, err
}

// CreateImproveItem inserts one async-improve suggestion on a board.
func CreateImproveItem(ctx context.Context, boardID string, in ImproveItemInput) (ImproveItem, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return ImproveItem{}, errors.New("fabrik: board id is required")
	}
	if strings.TrimSpace(in.Title) == "" {
		return ImproveItem{}, errors.New("fabrik: title is required")
	}
	category, err := NormalizeImproveCategory(in.Category)
	if err != nil {
		return ImproveItem{}, err
	}
	status, err := NormalizeImproveStatus(in.Status)
	if err != nil {
		return ImproveItem{}, err
	}
	root := nullTrimmed(in.RootThoughtID)
	issue := nullTrimmed(in.IssueID)

	db, err := ensureDB(ctx)
	if err != nil {
		return ImproveItem{}, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return ImproveItem{}, err
	}
	defer cleanup()

	boardRef := sql.NullString{String: boardID, Valid: true}
	if reqErr := requireNullExists(ctx, tx, "canvas_boards", "canvas board", boardRef); reqErr != nil {
		return ImproveItem{}, reqErr
	}
	if reqErr := requireNullExists(ctx, tx, "canvas_thoughts", "canvas thought", root); reqErr != nil {
		return ImproveItem{}, reqErr
	}
	id, err := store.NewHashID("ci-")
	if err != nil {
		return ImproveItem{}, err
	}
	ts := nowRFC3339()
	repoPath := strings.TrimSpace(in.RepoPath)
	title := strings.TrimSpace(in.Title)
	filePath := strings.TrimSpace(in.FilePath)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_improve_items
		  (id, board_id, repo_path, category, title, rationale, file_path, line_start, line_end,
		   code_snippet, status, root_thought_id, issue_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, boardID, repoPath, category, title, in.Rationale, filePath, in.LineStart, in.LineEnd,
		in.CodeSnippet, status, root, issue, ts, ts); err != nil {
		return ImproveItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return ImproveItem{}, err
	}
	return ImproveItem{
		ID: id, BoardID: boardID, RepoPath: repoPath,
		Category: category, Title: title, Rationale: in.Rationale,
		FilePath: filePath, LineStart: in.LineStart, LineEnd: in.LineEnd,
		CodeSnippet: in.CodeSnippet, Status: status, RootThoughtID: optStr(root), IssueID: optStr(issue),
		CreatedAt: ts, UpdatedAt: ts,
	}, nil
}

// GetImproveItem fetches an improve item by id.
func GetImproveItem(ctx context.Context, id string) (ImproveItem, error) {
	id, err := requireID(id, "improve item")
	if err != nil {
		return ImproveItem{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ImproveItem{}, err
	}
	defer releaseDB(db)
	return getImproveItemQ(ctx, db, id)
}

// ListImproveItems returns all improve items of a board (creation order).
func ListImproveItems(ctx context.Context, boardID string) ([]ImproveItem, error) {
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
		SELECT id, board_id, repo_path, category, title, rationale, file_path, line_start, line_end,
		       code_snippet, status, root_thought_id, issue_id, created_at, updated_at
		FROM canvas_improve_items WHERE board_id = ? ORDER BY created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	return scanImproveItemRows(rows)
}

// UpdateImproveItem rewrites content/category/status/links of an improve item.
func UpdateImproveItem(ctx context.Context, id string, in ImproveItemInput) (ImproveItem, error) {
	id, err := requireID(id, "improve item")
	if err != nil {
		return ImproveItem{}, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return ImproveItem{}, errors.New("fabrik: title is required")
	}
	category, err := NormalizeImproveCategory(in.Category)
	if err != nil {
		return ImproveItem{}, err
	}
	status, err := NormalizeImproveStatus(in.Status)
	if err != nil {
		return ImproveItem{}, err
	}
	root := nullTrimmed(in.RootThoughtID)
	issue := nullTrimmed(in.IssueID)

	db, err := ensureDB(ctx)
	if err != nil {
		return ImproveItem{}, err
	}
	defer releaseDB(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ImproveItem{}, err
	}
	defer rollbackQuiet(tx)

	if reqErr := requireNullExists(ctx, tx, "canvas_thoughts", "canvas thought", root); reqErr != nil {
		return ImproveItem{}, reqErr
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE canvas_improve_items
		SET repo_path = ?, category = ?, title = ?, rationale = ?, file_path = ?,
		    line_start = ?, line_end = ?, code_snippet = ?, status = ?,
		    root_thought_id = ?, issue_id = ?, updated_at = ?
		WHERE id = ?`,
		strings.TrimSpace(in.RepoPath), category, strings.TrimSpace(in.Title), in.Rationale,
		strings.TrimSpace(in.FilePath), in.LineStart, in.LineEnd, in.CodeSnippet, status,
		root, issue, nowRFC3339(), id)
	if err != nil {
		return ImproveItem{}, err
	}
	if n, rowsErr := res.RowsAffected(); rowsErr != nil {
		return ImproveItem{}, rowsErr
	} else if n == 0 {
		return ImproveItem{}, fmt.Errorf("fabrik: improve item %s not found", id)
	}
	updated, err := getImproveItemQ(ctx, tx, id)
	if err != nil {
		return ImproveItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return ImproveItem{}, err
	}
	return updated, nil
}

// DeleteImproveItem removes an improve item.
func DeleteImproveItem(ctx context.Context, id string) error {
	id, err := requireID(id, "improve item")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `DELETE FROM canvas_improve_items WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, rowsErr := res.RowsAffected(); rowsErr != nil {
		return rowsErr
	} else if n == 0 {
		return fmt.Errorf("fabrik: improve item %s not found", id)
	}
	return nil
}
