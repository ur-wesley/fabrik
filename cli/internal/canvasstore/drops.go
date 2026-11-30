package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// DropItem is one raw capture in the Drop scratchpad.
type DropItem struct {
	ID              string  `json:"id"`
	ProjectID       string  `json:"project_id"`
	BoardID         *string `json:"board_id,omitempty"`
	Body            string  `json:"body"`
	Kind            string  `json:"kind"`
	Source          string  `json:"source"`
	TagsJSON        string  `json:"tags_json"`
	Status          string  `json:"status"`
	TargetThoughtID *string `json:"target_thought_id,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

// DropItemInput carries writable drop fields. BoardID/TargetThoughtID empty => NULL.
type DropItemInput struct {
	ProjectID       string
	BoardID         string
	Body            string
	Kind            string
	Source          string
	TagsJSON        string
	Status          string
	TargetThoughtID string
	ClearProject    bool
}

type normalizedDropInput struct {
	kind   string
	source string
	tags   string
	status string
	board  sql.NullString
	target sql.NullString
}

func scanDropItem(scan func(dest ...any) error) (DropItem, error) {
	var d DropItem
	var project, board, target sql.NullString
	if err := scan(&d.ID, &project, &board, &d.Body, &d.Kind,
		&d.Source, &d.TagsJSON, &d.Status, &target, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return DropItem{}, err
	}
	d.ProjectID = project.String
	d.BoardID = optStr(board)
	d.TargetThoughtID = optStr(target)
	return d, nil
}

func scanDropItemRows(rows *sql.Rows) ([]DropItem, error) {
	defer closeQuiet(rows)
	var out []DropItem
	for rows.Next() {
		d, err := scanDropItem(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []DropItem{}
	}
	return out, nil
}

func normalizeDropInput(in DropItemInput) (normalizedDropInput, error) {
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "note"
	}
	tags, err := normalizeJSONDoc(in.TagsJSON, "[]")
	if err != nil {
		return normalizedDropInput{}, fmt.Errorf("fabrik: invalid tags_json: %w", err)
	}
	status, err := NormalizeDropStatus(in.Status)
	if err != nil {
		return normalizedDropInput{}, err
	}
	return normalizedDropInput{
		board:  nullTrimmed(in.BoardID),
		target: nullTrimmed(in.TargetThoughtID),
		kind:   kind,
		source: strings.TrimSpace(in.Source),
		tags:   tags,
		status: status,
	}, nil
}

// CreateDropItem inserts a scratchpad item. Empty project means unscoped (global).
func CreateDropItem(ctx context.Context, projectID string, in DropItemInput) (DropItem, error) {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		pid = strings.TrimSpace(in.ProjectID)
	}
	if strings.TrimSpace(in.Body) == "" {
		return DropItem{}, errors.New("fabrik: body is required")
	}
	norm, err := normalizeDropInput(in)
	if err != nil {
		return DropItem{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return DropItem{}, err
	}
	defer releaseDB(db)

	proj := nullTrimmed(pid)
	if reqErr := requireNullExists(ctx, db, "canvas_projects", "canvas project", proj); reqErr != nil {
		return DropItem{}, reqErr
	}
	if reqErr := requireNullExists(ctx, db, "canvas_boards", "canvas board", norm.board); reqErr != nil {
		return DropItem{}, reqErr
	}
	if reqErr := requireNullExists(ctx, db, "canvas_thoughts", "canvas thought", norm.target); reqErr != nil {
		return DropItem{}, reqErr
	}
	id, err := store.NewHashID("cd-")
	if err != nil {
		return DropItem{}, err
	}
	ts := nowRFC3339()
	body := strings.TrimSpace(in.Body)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_drop_items
		  (id, project_id, board_id, body, kind, source, tags_json, status, target_thought_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, proj, norm.board, body, norm.kind, norm.source, norm.tags, norm.status, norm.target, ts, ts); err != nil {
		return DropItem{}, err
	}
	return DropItem{
		ID: id, ProjectID: pid, BoardID: optStr(norm.board), Body: body,
		Kind: norm.kind, Source: norm.source, TagsJSON: norm.tags, Status: norm.status,
		TargetThoughtID: optStr(norm.target), CreatedAt: ts, UpdatedAt: ts,
	}, nil
}

func getDropItemQ(ctx context.Context, q sqlQuerier, id string) (DropItem, error) {
	d, err := scanDropItem(q.QueryRowContext(ctx, `
		SELECT id, project_id, board_id, body, kind, source, tags_json, status, target_thought_id, created_at, updated_at
		FROM canvas_drop_items WHERE id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return DropItem{}, fmt.Errorf("fabrik: drop item %s not found", id)
	}
	return d, err
}

// GetDropItem fetches a drop item by id.
func GetDropItem(ctx context.Context, id string) (DropItem, error) {
	id, err := requireID(id, "drop item")
	if err != nil {
		return DropItem{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return DropItem{}, err
	}
	defer releaseDB(db)
	return getDropItemQ(ctx, db, id)
}

// ListDropItems returns unscoped drops when projectID is empty; otherwise
// drops scoped to projectID plus unscoped drops (creation order).
func ListDropItems(ctx context.Context, projectID string) ([]DropItem, error) {
	projectID = strings.TrimSpace(projectID)
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	var rows *sql.Rows
	if projectID == "" {
		rows, err = db.QueryContext(ctx, `
			SELECT id, project_id, board_id, body, kind, source, tags_json, status, target_thought_id, created_at, updated_at
			FROM canvas_drop_items WHERE project_id IS NULL ORDER BY created_at ASC`)
	} else {
		rows, err = db.QueryContext(ctx, `
			SELECT id, project_id, board_id, body, kind, source, tags_json, status, target_thought_id, created_at, updated_at
			FROM canvas_drop_items WHERE project_id = ? OR project_id IS NULL ORDER BY created_at ASC`, projectID)
	}
	if err != nil {
		return nil, err
	}
	return scanDropItemRows(rows)
}

// ListDropItemsByBoard returns drop items of one board.
func ListDropItemsByBoard(ctx context.Context, boardID string) ([]DropItem, error) {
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
		SELECT id, project_id, board_id, body, kind, source, tags_json, status, target_thought_id, created_at, updated_at
		FROM canvas_drop_items WHERE board_id = ? ORDER BY created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	return scanDropItemRows(rows)
}

// UpdateDropItem rewrites body/kind/source/tags/status/board/target/project of a drop item.
func UpdateDropItem(ctx context.Context, id string, in DropItemInput) (DropItem, error) {
	id, err := requireID(id, "drop item")
	if err != nil {
		return DropItem{}, err
	}
	if strings.TrimSpace(in.Body) == "" {
		return DropItem{}, errors.New("fabrik: body is required")
	}
	norm, err := normalizeDropInput(in)
	if err != nil {
		return DropItem{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return DropItem{}, err
	}
	defer releaseDB(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return DropItem{}, err
	}
	defer rollbackQuiet(tx)

	existing, err := getDropItemQ(ctx, tx, id)
	if err != nil {
		return DropItem{}, err
	}
	var proj sql.NullString
	if !in.ClearProject {
		if trimmed := strings.TrimSpace(in.ProjectID); trimmed != "" {
			proj = sql.NullString{String: trimmed, Valid: true}
			if reqErr := requireNullExists(ctx, tx, "canvas_projects", "canvas project", proj); reqErr != nil {
				return DropItem{}, reqErr
			}
		} else {
			proj = nullTrimmed(existing.ProjectID)
		}
	}
	if reqErr := requireNullExists(ctx, tx, "canvas_boards", "canvas board", norm.board); reqErr != nil {
		return DropItem{}, reqErr
	}
	if reqErr := requireNullExists(ctx, tx, "canvas_thoughts", "canvas thought", norm.target); reqErr != nil {
		return DropItem{}, reqErr
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE canvas_drop_items
		SET project_id = ?, board_id = ?, body = ?, kind = ?,
		    source = ?, tags_json = ?, status = ?,
		    target_thought_id = ?, updated_at = ?
		WHERE id = ?`,
		proj, norm.board, strings.TrimSpace(in.Body), norm.kind, norm.source,
		norm.tags, norm.status, norm.target, nowRFC3339(), id)
	if err != nil {
		return DropItem{}, err
	}
	if n, rowsErr := res.RowsAffected(); rowsErr != nil {
		return DropItem{}, rowsErr
	} else if n == 0 {
		return DropItem{}, fmt.Errorf("fabrik: drop item %s not found", id)
	}
	updated, err := getDropItemQ(ctx, tx, id)
	if err != nil {
		return DropItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return DropItem{}, err
	}
	return updated, nil
}

// DeleteDropItem removes a drop item.
func DeleteDropItem(ctx context.Context, id string) error {
	id, err := requireID(id, "drop item")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `DELETE FROM canvas_drop_items WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return fmt.Errorf("fabrik: drop item %s not found", id)
	}
	return nil
}
