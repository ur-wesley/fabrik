package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// Outcome is the compressed result of a Discuss/Thread session.
type Outcome struct {
	ID              string  `json:"id"`
	BoardID         string  `json:"board_id"`
	ThoughtID       *string `json:"thought_id,omitempty"`
	SessionID       *string `json:"session_id,omitempty"`
	Summary         string  `json:"summary"`
	Status          string  `json:"status"`
	TargetThoughtID *string `json:"target_thought_id,omitempty"`
	MemObsID        *string `json:"mem_obs_id,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

// OutcomeInput carries writable outcome fields.
type OutcomeInput struct {
	ThoughtID       string
	SessionID       string
	Summary         string
	Status          string
	TargetThoughtID string
	MemObsID        string
}

func scanOutcome(scan func(dest ...any) error) (Outcome, error) {
	var o Outcome
	var thought, session, target, memObs sql.NullString
	if err := scan(
		&o.ID, &o.BoardID, &thought, &session, &o.Summary,
		&o.Status, &target, &memObs, &o.CreatedAt, &o.UpdatedAt,
	); err != nil {
		return Outcome{}, err
	}
	o.ThoughtID = optStr(thought)
	o.SessionID = optStr(session)
	o.TargetThoughtID = optStr(target)
	o.MemObsID = optStr(memObs)
	return o, nil
}

func scanOutcomeRows(rows *sql.Rows) ([]Outcome, error) {
	defer closeQuiet(rows)
	var out []Outcome
	for rows.Next() {
		o, err := scanOutcome(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Outcome{}
	}
	return out, nil
}

func getOutcomeQ(ctx context.Context, q sqlQuerier, id string) (Outcome, error) {
	o, err := scanOutcome(q.QueryRowContext(ctx, `
		SELECT id, board_id, thought_id, session_id, summary, status, target_thought_id, mem_obs_id, created_at, updated_at
		FROM canvas_outcomes WHERE id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Outcome{}, fmt.Errorf("fabrik: outcome %s not found", id)
	}
	return o, err
}

// CreateOutcome inserts a discuss/thread outcome on a board.
func CreateOutcome(ctx context.Context, boardID string, in OutcomeInput) (Outcome, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return Outcome{}, errors.New("fabrik: board id is required")
	}
	status, err := NormalizeOutcomeStatus(in.Status)
	if err != nil {
		return Outcome{}, err
	}
	thought := nullTrimmed(in.ThoughtID)
	session := nullTrimmed(in.SessionID)
	target := nullTrimmed(in.TargetThoughtID)
	memObs := nullTrimmed(in.MemObsID)

	db, err := ensureDB(ctx)
	if err != nil {
		return Outcome{}, err
	}
	defer releaseDB(db)

	boardRef := sql.NullString{String: boardID, Valid: true}
	if reqErr := requireNullExists(ctx, db, "canvas_boards", "canvas board", boardRef); reqErr != nil {
		return Outcome{}, reqErr
	}
	if reqErr := requireNullExists(ctx, db, "canvas_thoughts", "canvas thought", thought); reqErr != nil {
		return Outcome{}, reqErr
	}
	if reqErr := requireNullExists(ctx, db, "canvas_acp_sessions", "acp session", session); reqErr != nil {
		return Outcome{}, reqErr
	}
	if reqErr := requireNullExists(ctx, db, "canvas_thoughts", "canvas thought", target); reqErr != nil {
		return Outcome{}, reqErr
	}
	id, err := store.NewHashID("co-")
	if err != nil {
		return Outcome{}, err
	}
	ts := nowRFC3339()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_outcomes
		  (id, board_id, thought_id, session_id, summary, status, target_thought_id, mem_obs_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, boardID, thought, session, in.Summary, status, target, memObs, ts, ts); err != nil {
		return Outcome{}, err
	}
	return Outcome{
		ID: id, BoardID: boardID, ThoughtID: optStr(thought), SessionID: optStr(session),
		Summary: in.Summary, Status: status, TargetThoughtID: optStr(target), MemObsID: optStr(memObs),
		CreatedAt: ts, UpdatedAt: ts,
	}, nil
}

// GetOutcome fetches an outcome by id.
func GetOutcome(ctx context.Context, id string) (Outcome, error) {
	id, err := requireID(id, "outcome")
	if err != nil {
		return Outcome{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Outcome{}, err
	}
	defer releaseDB(db)
	return getOutcomeQ(ctx, db, id)
}

// ListOutcomes returns all outcomes of a board (creation order).
func ListOutcomes(ctx context.Context, boardID string) ([]Outcome, error) {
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
		SELECT id, board_id, thought_id, session_id, summary, status, target_thought_id, mem_obs_id, created_at, updated_at
		FROM canvas_outcomes WHERE board_id = ? ORDER BY created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	return scanOutcomeRows(rows)
}

// UpdateOutcome rewrites summary/status/target/mem of an outcome.
func UpdateOutcome(ctx context.Context, id string, in OutcomeInput) (Outcome, error) {
	id, err := requireID(id, "outcome")
	if err != nil {
		return Outcome{}, err
	}
	status, err := NormalizeOutcomeStatus(in.Status)
	if err != nil {
		return Outcome{}, err
	}
	thought := nullTrimmed(in.ThoughtID)
	session := nullTrimmed(in.SessionID)
	target := nullTrimmed(in.TargetThoughtID)
	memObs := nullTrimmed(in.MemObsID)

	db, err := ensureDB(ctx)
	if err != nil {
		return Outcome{}, err
	}
	defer releaseDB(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Outcome{}, err
	}
	defer rollbackQuiet(tx)

	cur, err := getOutcomeQ(ctx, tx, id)
	if err != nil {
		return Outcome{}, err
	}
	if !thought.Valid && cur.ThoughtID != nil {
		thought = sql.NullString{String: *cur.ThoughtID, Valid: true}
	}
	if !session.Valid && cur.SessionID != nil {
		session = sql.NullString{String: *cur.SessionID, Valid: true}
	}
	if reqErr := requireNullExists(ctx, tx, "canvas_thoughts", "canvas thought", thought); reqErr != nil {
		return Outcome{}, reqErr
	}
	if reqErr := requireNullExists(ctx, tx, "canvas_acp_sessions", "acp session", session); reqErr != nil {
		return Outcome{}, reqErr
	}
	if reqErr := requireNullExists(ctx, tx, "canvas_thoughts", "canvas thought", target); reqErr != nil {
		return Outcome{}, reqErr
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE canvas_outcomes
		SET thought_id = ?, session_id = ?, summary = ?, status = ?, target_thought_id = ?, mem_obs_id = ?, updated_at = ?
		WHERE id = ?`,
		thought, session, in.Summary, status, target, memObs, nowRFC3339(), id)
	if err != nil {
		return Outcome{}, err
	}
	if n, rowsErr := res.RowsAffected(); rowsErr != nil {
		return Outcome{}, rowsErr
	} else if n == 0 {
		return Outcome{}, fmt.Errorf("fabrik: outcome %s not found", id)
	}
	updated, err := getOutcomeQ(ctx, tx, id)
	if err != nil {
		return Outcome{}, err
	}
	if err := tx.Commit(); err != nil {
		return Outcome{}, err
	}
	return updated, nil
}

// DeleteOutcome removes an outcome.
func DeleteOutcome(ctx context.Context, id string) error {
	id, err := requireID(id, "outcome")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `DELETE FROM canvas_outcomes WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, rowsErr := res.RowsAffected(); rowsErr != nil {
		return rowsErr
	} else if n == 0 {
		return fmt.Errorf("fabrik: outcome %s not found", id)
	}
	return nil
}
