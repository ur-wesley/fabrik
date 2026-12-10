package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

//nolint:gochecknoglobals // test seam: tests lower the retention cap to verify pruning fast.
var maxChangesPerBoard = 5000

// Change is one entry in the per-board change outbox.
type Change struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	Seq         int64  `json:"seq"`
	BoardID     string `json:"board_id"`
	Entity      string `json:"entity"`
	EntityID    string `json:"entity_id"`
	Op          string `json:"op"`
	PayloadJSON string `json:"payload_json"`
	At          string `json:"at"`
}

// AppendChange records a change for boardID and prunes the outbox past 5,000 rows.
func AppendChange(ctx context.Context, boardID, entity, entityID, op, payloadJSON string) (Change, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return Change{}, errors.New("fabrik: board id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Change{}, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return Change{}, err
	}
	defer cleanup()

	c, err := appendChangeTx(ctx, tx, boardID, entity, entityID, op, payloadJSON)
	if err != nil {
		return Change{}, err
	}
	if err := commitWriteTx(tx, cleanup); err != nil {
		return Change{}, err
	}
	return c, nil
}

func appendChangeTx(ctx context.Context, tx *sql.Tx, boardID, entity, entityID, op,
	payloadJSON string) (Change, error) {
	boardID = strings.TrimSpace(boardID)
	entity = strings.TrimSpace(entity)
	entityID = strings.TrimSpace(entityID)
	op = strings.TrimSpace(op)
	if payloadJSON == "" {
		payloadJSON = "{}"
	}
	if _, err := normalizeJSONDoc(payloadJSON, "{}"); err != nil {
		return Change{}, err
	}
	ts := nowRFC3339()
	res, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_changes (board_id, entity, entity_id, op, payload_json, at)
		VALUES (?, ?, ?, ?, ?, ?)`, boardID, entity, entityID, op, payloadJSON, ts)
	if err != nil {
		return Change{}, err
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return Change{}, err
	}
	if err := pruneChangesTx(ctx, tx, boardID); err != nil {
		return Change{}, err
	}
	return Change{
		Seq: seq, BoardID: boardID, Entity: entity, EntityID: entityID,
		Op: op, PayloadJSON: payloadJSON, At: ts,
	}, nil
}

// mustAppendChangeTx records a minimal "{}"-payload change inside the caller's
// transaction. It never fails: a missing board id or a change-table error is
// swallowed so the outbox can never break the mutation it observes.
func mustAppendChangeTx(ctx context.Context, tx *sql.Tx, boardID, entity, entityID, op string) error {
	if strings.TrimSpace(boardID) == "" {
		return nil
	}
	_, err := appendChangeTx(ctx, tx, boardID, entity, entityID, op, "{}")
	return err
}

func pruneChangesTx(ctx context.Context, tx *sql.Tx, boardID string) error {
	var cutoff sql.NullInt64
	err := tx.QueryRowContext(ctx, `
		SELECT seq FROM canvas_changes WHERE board_id = ?
		ORDER BY seq DESC LIMIT 1 OFFSET ?`, boardID, maxChangesPerBoard-1).Scan(&cutoff)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !cutoff.Valid {
		return nil
	}
	_, err = tx.ExecContext(ctx, `
		DELETE FROM canvas_changes WHERE board_id = ? AND seq < ?`, boardID, cutoff.Int64)
	return err
}

// ListChangesSince returns up to limit changes for boardID with seq > afterSeq.
func ListChangesSince(ctx context.Context, boardID string, afterSeq int64, limit int) ([]Change, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, errors.New("fabrik: board id is required")
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT seq, board_id, entity, entity_id, op, payload_json, at
		FROM canvas_changes WHERE board_id = ? AND seq > ?
		ORDER BY seq ASC LIMIT ?`, boardID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Change
	for rows.Next() {
		var c Change
		if err := rows.Scan(&c.Seq, &c.BoardID, &c.Entity, &c.EntityID, &c.Op, &c.PayloadJSON, &c.At); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if out == nil {
		out = []Change{}
	}
	return out, rows.Err()
}

// LatestChangeSeq returns the highest seq across all boards (0 when empty).
func LatestChangeSeq(ctx context.Context) (int64, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)

	var seq sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT MAX(seq) FROM canvas_changes`).Scan(&seq); err != nil {
		return 0, err
	}
	if !seq.Valid {
		return 0, nil
	}
	return seq.Int64, nil
}

// ListChangesSinceAll returns up to limit changes across all boards with
// seq > afterSeq, oldest first. The host changes watcher tails the outbox
// with this so one poll covers every board without per-board round trips.
func ListChangesSinceAll(ctx context.Context, afterSeq int64, limit int) ([]Change, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT seq, board_id, entity, entity_id, op, payload_json, at
		FROM canvas_changes WHERE seq > ?
		ORDER BY seq ASC LIMIT ?`, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Change
	for rows.Next() {
		var c Change
		if err := rows.Scan(&c.Seq, &c.BoardID, &c.Entity, &c.EntityID, &c.Op, &c.PayloadJSON, &c.At); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if out == nil {
		out = []Change{}
	}
	return out, rows.Err()
}

// recordChangeBestEffort appends a change without ever failing the caller.
// Used to wire the outbox into existing mutations without changing their errors.
func recordChangeBestEffort(ctx context.Context, boardID, entity, entityID, op, payloadJSON string) {
	if strings.TrimSpace(boardID) == "" {
		return
	}
	if _, err := AppendChange(ctx, boardID, entity, entityID, op, payloadJSON); err != nil {
		// The caller's write already succeeded; a failed change-log entry is dropped.
		return
	}
}
