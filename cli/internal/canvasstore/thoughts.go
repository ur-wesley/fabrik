package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// ThoughtInput carries writable thought fields.
type ThoughtInput struct {
	BranchID     string
	Kind         string
	Title        string
	Body         string
	FileRefsJSON string
	MetaJSON     string
}

func scanThought(row *sql.Row) (Thought, error) {
	var t Thought
	var branch, issueID, issueRepo sql.NullString
	if err := row.Scan(&t.ID, &t.BoardID, &branch, &t.Kind, &t.Title, &t.Body,
		&issueID, &issueRepo, &t.FileRefsJSON, &t.MetaJSON, &t.ArchivedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return Thought{}, err
	}
	t.BranchID = strPtr(branch)
	t.IssueID = strPtr(issueID)
	t.IssueRepo = strPtr(issueRepo)
	return t, nil
}

func scanThoughtRows(rows *sql.Rows) ([]Thought, error) {
	defer closeQuiet(rows)
	var out []Thought
	for rows.Next() {
		var t Thought
		var branch, issueID, issueRepo sql.NullString
		if err := rows.Scan(&t.ID, &t.BoardID, &branch, &t.Kind, &t.Title, &t.Body,
			&issueID, &issueRepo, &t.FileRefsJSON, &t.MetaJSON, &t.ArchivedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.BranchID = strPtr(branch)
		t.IssueID = strPtr(issueID)
		t.IssueRepo = strPtr(issueRepo)
		out = append(out, t)
	}
	return out, rows.Err()
}

// validateThoughtRefs checks board exists and branch (if set) belongs to it.
// Returns the normalized branch NULL wrapper.
func validateThoughtRefs(ctx context.Context, db *sql.DB, boardID, branchID string) (sql.NullString, error) {
	if ok, err := rowExists(ctx, db, "canvas_boards", boardID); err != nil {
		return sql.NullString{}, err
	} else if !ok {
		return sql.NullString{}, fmt.Errorf("fabrik: canvas board %s not found", boardID)
	}
	if strings.TrimSpace(branchID) == "" {
		return sql.NullString{}, nil
	}
	bid := strings.TrimSpace(branchID)
	var branchBoard string
	const branchBoardQuery = `SELECT board_id FROM canvas_branches WHERE id = ?`
	scanErr := db.QueryRowContext(ctx, branchBoardQuery, bid).Scan(&branchBoard)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return sql.NullString{}, fmt.Errorf("fabrik: canvas branch %s not found", bid)
	} else if scanErr != nil {
		return sql.NullString{}, scanErr
	}
	if branchBoard != boardID {
		return sql.NullString{}, fmt.Errorf("fabrik: branch %s belongs to another board", bid)
	}
	return sql.NullString{String: bid, Valid: true}, nil
}

// CreateThought inserts a thought. Kind is validated (open|active|done rejected).
func CreateThought(ctx context.Context, boardID string, in ThoughtInput) (Thought, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return Thought{}, errors.New("fabrik: board id is required")
	}
	kind, err := NormalizeThoughtKind(in.Kind)
	if err != nil {
		return Thought{}, err
	}
	fileRefs, err := normalizeJSONDoc(in.FileRefsJSON, "[]")
	if err != nil {
		return Thought{}, fmt.Errorf("fabrik: invalid file_refs_json: %w", err)
	}
	meta, err := normalizeJSONDoc(in.MetaJSON, "{}")
	if err != nil {
		return Thought{}, fmt.Errorf("fabrik: invalid meta_json: %w", err)
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Thought{}, err
	}
	defer releaseDB(db)

	branch, err := validateThoughtRefs(ctx, db, boardID, in.BranchID)
	if err != nil {
		return Thought{}, err
	}
	id, err := store.NewHashID("ct-")
	if err != nil {
		return Thought{}, err
	}
	ts := nowRFC3339()
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_thoughts
		  (id, board_id, branch_id, kind, title, body, file_refs_json, meta_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, boardID, branch, kind, strings.TrimSpace(in.Title), in.Body, fileRefs, meta, ts, ts); err != nil {
		return Thought{}, err
	}
	t := Thought{
		ID: id, BoardID: boardID, BranchID: strPtr(branch), Kind: kind,
		Title: strings.TrimSpace(in.Title), Body: in.Body,
		FileRefsJSON: fileRefs, MetaJSON: meta, CreatedAt: ts, UpdatedAt: ts,
	}
	recordChangeBestEffort(ctx, boardID, "thought", id, "create", "{}")
	return t, nil
}

// GetThought fetches a thought by id.
func GetThought(ctx context.Context, id string) (Thought, error) {
	id, err := requireID(id, "thought")
	if err != nil {
		return Thought{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Thought{}, err
	}
	defer releaseDB(db)

	return getThoughtQ(ctx, db, id)
}

func getThoughtQ(ctx context.Context, db *sql.DB, id string) (Thought, error) {
	t, err := scanThought(db.QueryRowContext(ctx, `
		SELECT id, board_id, branch_id, kind, title, body, issue_id, issue_repo,
		       file_refs_json, meta_json, archived_at, created_at, updated_at
		FROM canvas_thoughts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Thought{}, fmt.Errorf("fabrik: canvas thought %s not found", id)
	}
	return t, err
}

// ListThoughts returns all thoughts of a board ordered by creation time.
func ListThoughts(ctx context.Context, boardID string) ([]Thought, error) {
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
		SELECT id, board_id, branch_id, kind, title, body, issue_id, issue_repo,
		       file_refs_json, meta_json, archived_at, created_at, updated_at
		FROM canvas_thoughts WHERE board_id = ? ORDER BY created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	out, err := scanThoughtRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Thought{}
	}
	return out, nil
}

// ListThoughtsByBranch returns thoughts of one branch on a board.
func ListThoughtsByBranch(ctx context.Context, boardID, branchID string) ([]Thought, error) {
	boardID = strings.TrimSpace(boardID)
	branchID = strings.TrimSpace(branchID)
	if boardID == "" {
		return nil, errors.New("fabrik: board id is required")
	}
	if branchID == "" {
		return nil, errors.New("fabrik: branch id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT id, board_id, branch_id, kind, title, body, issue_id, issue_repo,
		       file_refs_json, meta_json, archived_at, created_at, updated_at
		FROM canvas_thoughts WHERE board_id = ? AND branch_id = ? ORDER BY created_at ASC`,
		boardID, branchID)
	if err != nil {
		return nil, err
	}
	out, err := scanThoughtRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Thought{}
	}
	return out, nil
}

// UpdateThought rewrites content fields (title/body/kind/branch/file_refs/meta).
// Position moves never go through here — use SetPosition (layout table).
func UpdateThought(ctx context.Context, id string, in ThoughtInput) (Thought, error) {
	id, err := requireID(id, "thought")
	if err != nil {
		return Thought{}, err
	}
	kind, err := NormalizeThoughtKind(in.Kind)
	if err != nil {
		return Thought{}, err
	}
	fileRefs, err := normalizeJSONDoc(in.FileRefsJSON, "[]")
	if err != nil {
		return Thought{}, fmt.Errorf("fabrik: invalid file_refs_json: %w", err)
	}
	meta, err := normalizeJSONDoc(in.MetaJSON, "{}")
	if err != nil {
		return Thought{}, fmt.Errorf("fabrik: invalid meta_json: %w", err)
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Thought{}, err
	}
	defer releaseDB(db)

	cur, err := scanThought(db.QueryRowContext(ctx, `
		SELECT id, board_id, branch_id, kind, title, body, issue_id, issue_repo,
		       file_refs_json, meta_json, archived_at, created_at, updated_at
		FROM canvas_thoughts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Thought{}, fmt.Errorf("fabrik: canvas thought %s not found", id)
	}
	if err != nil {
		return Thought{}, err
	}
	// Empty BranchID in the input keeps the current branch; pass explicit
	// handling via MoveThoughtToBranch to clear it. Here: if input carries a
	// branch, validate + set it; otherwise keep current.
	branch := sql.NullString{}
	if cur.BranchID != nil {
		branch = sql.NullString{String: *cur.BranchID, Valid: true}
	}
	if strings.TrimSpace(in.BranchID) != "" {
		branch, err = validateThoughtRefs(ctx, db, cur.BoardID, in.BranchID)
		if err != nil {
			return Thought{}, err
		}
	}
	if _, err3 := execWrite(ctx, db, `
		UPDATE canvas_thoughts
		SET branch_id = ?, kind = ?, title = ?, body = ?,
		    file_refs_json = ?, meta_json = ?, updated_at = ?
		WHERE id = ?`,
		branch, kind, strings.TrimSpace(in.Title), in.Body, fileRefs, meta, nowRFC3339(), id); err3 != nil {
		return Thought{}, err3
	}
	updated, err := getThoughtQ(ctx, db, id)
	if err != nil {
		return Thought{}, err
	}
	recordChangeBestEffort(ctx, updated.BoardID, "thought", id, "update", "{}")
	return updated, nil
}

// MoveThoughtToBranch reassigns (or clears with empty branchID) a thought's branch.
func MoveThoughtToBranch(ctx context.Context, id, branchID string) (Thought, error) {
	id, err := requireID(id, "thought")
	if err != nil {
		return Thought{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Thought{}, err
	}
	defer releaseDB(db)

	var boardID string
	const thoughtBoardQuery = `SELECT board_id FROM canvas_thoughts WHERE id = ?`
	scanErr := db.QueryRowContext(ctx, thoughtBoardQuery, id).Scan(&boardID)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return Thought{}, fmt.Errorf("fabrik: canvas thought %s not found", id)
	} else if scanErr != nil {
		return Thought{}, scanErr
	}
	branch, err := validateThoughtRefs(ctx, db, boardID, branchID)
	if err != nil {
		return Thought{}, err
	}
	if _, err2 := execWrite(ctx, db, `
		UPDATE canvas_thoughts SET branch_id = ?, updated_at = ? WHERE id = ?`,
		branch, nowRFC3339(), id); err2 != nil {
		return Thought{}, err2
	}
	moved, err := getThoughtQ(ctx, db, id)
	if err != nil {
		return Thought{}, err
	}
	recordChangeBestEffort(ctx, moved.BoardID, "thought", id, "move", "{}")
	return moved, nil
}

// LinkThoughtIssue records the promoted issue (written only by the P01 promote
// wizard; thoughts never own open|active|done status themselves).
func LinkThoughtIssue(ctx context.Context, id, issueID, issueRepo string) (Thought, error) {
	id, err := requireID(id, "thought")
	if err != nil {
		return Thought{}, err
	}
	if strings.TrimSpace(issueID) == "" {
		return Thought{}, errors.New("fabrik: issue id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Thought{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_thoughts SET issue_id = ?, issue_repo = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(issueID), nullIfEmpty(issueRepo), nowRFC3339(), id)
	if err != nil {
		return Thought{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Thought{}, err
	}
	if n == 0 {
		return Thought{}, fmt.Errorf("fabrik: canvas thought %s not found", id)
	}
	linked, err := getThoughtQ(ctx, db, id)
	if err != nil {
		return Thought{}, err
	}
	recordChangeBestEffort(ctx, linked.BoardID, "thought", id, "link", "{}")
	return linked, nil
}

// DeleteThought removes a thought (layout/decisions/edges cascade via FK).
func DeleteThought(ctx context.Context, id string) error {
	id, err := requireID(id, "thought")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	var boardID string
	if berr := db.QueryRowContext(ctx, `SELECT board_id FROM canvas_thoughts WHERE id = ?`,
		id).Scan(&boardID); berr != nil && !errors.Is(berr, sql.ErrNoRows) {
		return berr
	}
	res, err := execWrite(ctx, db, `DELETE FROM canvas_thoughts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: canvas thought %s not found", id)
	}
	recordChangeBestEffort(ctx, boardID, "thought", id, "delete", "{}")
	return nil
}
