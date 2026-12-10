package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// DecisionInput carries writable decision-record fields.
type DecisionInput struct {
	Reversibility        string
	WorkingBackwardsJSON string
	CriteriaJSON         string
	OptionsJSON          string
	SelectedBranchID     string
	DisagreeAndCommit    string
	DecidedBy            string
	DecidedAt            string
	InfoConfidence       int
}

func scanDecision(row *sql.Row) (DecisionRecord, error) {
	var d DecisionRecord
	var sel, decidedAt sql.NullString
	if err := row.Scan(&d.ThoughtID, &d.Reversibility, &d.InfoConfidence,
		&d.WorkingBackwardsJSON, &d.CriteriaJSON, &d.OptionsJSON,
		&sel, &d.DisagreeAndCommit, &d.DecidedBy, &decidedAt); err != nil {
		return DecisionRecord{}, err
	}
	d.SelectedBranchID = strPtr(sel)
	d.DecidedAt = strPtr(decidedAt)
	return d, nil
}

// normalizeDecision validates JSON docs and the selected branch (if set).
func normalizeDecision(ctx context.Context, db *sql.DB, thoughtID string, in DecisionInput) (DecisionRecord, error) {
	wb, err := normalizeJSONDoc(in.WorkingBackwardsJSON, "{}")
	if err != nil {
		return DecisionRecord{}, fmt.Errorf("fabrik: invalid working_backwards_json: %w", err)
	}
	criteria, err := normalizeJSONDoc(in.CriteriaJSON, "[]")
	if err != nil {
		return DecisionRecord{}, fmt.Errorf("fabrik: invalid criteria_json: %w", err)
	}
	options, err := normalizeJSONDoc(in.OptionsJSON, "[]")
	if err != nil {
		return DecisionRecord{}, fmt.Errorf("fabrik: invalid options_json: %w", err)
	}
	if in.InfoConfidence < 0 || in.InfoConfidence > 100 {
		return DecisionRecord{}, fmt.Errorf("fabrik: info_confidence must be 0..100 (got %d)", in.InfoConfidence)
	}
	d := DecisionRecord{
		ThoughtID:            thoughtID,
		Reversibility:        strings.TrimSpace(in.Reversibility),
		InfoConfidence:       in.InfoConfidence,
		WorkingBackwardsJSON: wb,
		CriteriaJSON:         criteria,
		OptionsJSON:          options,
		DisagreeAndCommit:    in.DisagreeAndCommit,
		DecidedBy:            strings.TrimSpace(in.DecidedBy),
	}
	sel, selErr := resolveSelectedBranchID(ctx, db, thoughtID, in.SelectedBranchID)
	if selErr != nil {
		return DecisionRecord{}, selErr
	}
	d.SelectedBranchID = sel
	if strings.TrimSpace(in.DecidedAt) != "" {
		v := strings.TrimSpace(in.DecidedAt)
		d.DecidedAt = &v
	}
	return d, nil
}

// resolveSelectedBranchID validates that a selected branch lives on the same
// board as the thought. Empty input returns nil without validation.
func resolveSelectedBranchID(
	ctx context.Context,
	db *sql.DB,
	thoughtID, branchID string,
) (*string, error) {
	branchID = strings.TrimSpace(branchID)
	if branchID == "" {
		return nil, nil
	}
	var thoughtBoard, branchBoard string
	const boardByID = `SELECT board_id FROM canvas_thoughts WHERE id = ?`
	qerr := db.QueryRowContext(ctx, boardByID, thoughtID).Scan(&thoughtBoard)
	if errors.Is(qerr, sql.ErrNoRows) {
		return nil, fmt.Errorf("fabrik: canvas thought %s not found", thoughtID)
	}
	if qerr != nil {
		return nil, qerr
	}
	const branchBoardByID = `SELECT board_id FROM canvas_branches WHERE id = ?`
	qerr = db.QueryRowContext(ctx, branchBoardByID, branchID).Scan(&branchBoard)
	if errors.Is(qerr, sql.ErrNoRows) {
		return nil, fmt.Errorf("fabrik: canvas branch %s not found", branchID)
	}
	if qerr != nil {
		return nil, qerr
	}
	if thoughtBoard != branchBoard {
		return nil, fmt.Errorf("fabrik: branch %s belongs to another board", branchID)
	}
	return &branchID, nil
}

// UpsertDecision creates or replaces the decision record for a thought.
func UpsertDecision(ctx context.Context, thoughtID string, in DecisionInput) (DecisionRecord, error) {
	thoughtID, err := requireID(thoughtID, "thought")
	if err != nil {
		return DecisionRecord{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return DecisionRecord{}, err
	}
	defer releaseDB(db)

	if ok, existsErr := rowExists(ctx, db, "canvas_thoughts", thoughtID); existsErr != nil {
		return DecisionRecord{}, existsErr
	} else if !ok {
		return DecisionRecord{}, fmt.Errorf("fabrik: canvas thought %s not found", thoughtID)
	}
	d, err := normalizeDecision(ctx, db, thoughtID, in)
	if err != nil {
		return DecisionRecord{}, err
	}
	var sel, decidedAt sql.NullString
	if d.SelectedBranchID != nil {
		sel = sql.NullString{String: *d.SelectedBranchID, Valid: true}
	}
	if d.DecidedAt != nil {
		decidedAt = sql.NullString{String: *d.DecidedAt, Valid: true}
	}
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_decisions
		  (thought_id, reversibility, info_confidence, working_backwards_json, criteria_json,
		   options_json, selected_branch_id, disagree_and_commit, decided_by, decided_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(thought_id) DO UPDATE SET
		  reversibility = excluded.reversibility,
		  info_confidence = excluded.info_confidence,
		  working_backwards_json = excluded.working_backwards_json,
		  criteria_json = excluded.criteria_json,
		  options_json = excluded.options_json,
		  selected_branch_id = excluded.selected_branch_id,
		  disagree_and_commit = excluded.disagree_and_commit,
		  decided_by = excluded.decided_by,
		  decided_at = excluded.decided_at`,
		thoughtID, d.Reversibility, d.InfoConfidence, d.WorkingBackwardsJSON, d.CriteriaJSON,
		d.OptionsJSON, sel, d.DisagreeAndCommit, d.DecidedBy, decidedAt); err != nil {
		return DecisionRecord{}, err
	}
	var boardID string
	if berr := db.QueryRowContext(ctx, `SELECT board_id FROM canvas_thoughts WHERE id = ?`,
		thoughtID).Scan(&boardID); berr == nil {
		recordChangeBestEffort(ctx, boardID, "decision", thoughtID, "upsert", "{}")
	}
	return d, nil
}

// GetDecision fetches the decision record for a thought.
func GetDecision(ctx context.Context, thoughtID string) (DecisionRecord, error) {
	thoughtID, err := requireID(thoughtID, "thought")
	if err != nil {
		return DecisionRecord{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return DecisionRecord{}, err
	}
	defer releaseDB(db)

	d, err := scanDecision(db.QueryRowContext(ctx, `
		SELECT thought_id, reversibility, info_confidence, working_backwards_json, criteria_json,
		       options_json, selected_branch_id, disagree_and_commit, decided_by, decided_at
		FROM canvas_decisions WHERE thought_id = ?`, thoughtID))
	if errors.Is(err, sql.ErrNoRows) {
		return DecisionRecord{}, fmt.Errorf("fabrik: no decision record for thought %s", thoughtID)
	}
	return d, err
}

// DeleteDecision removes the decision record (thought itself untouched).
func DeleteDecision(ctx context.Context, thoughtID string) error {
	thoughtID, err := requireID(thoughtID, "thought")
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
		thoughtID).Scan(&boardID); berr != nil && !errors.Is(berr, sql.ErrNoRows) {
		return berr
	}
	res, err := execWrite(ctx, db, `DELETE FROM canvas_decisions WHERE thought_id = ?`, thoughtID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: no decision record for thought %s", thoughtID)
	}
	recordChangeBestEffort(ctx, boardID, "decision", thoughtID, "delete", "{}")
	return nil
}
