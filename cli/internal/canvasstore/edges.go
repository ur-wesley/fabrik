package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func scanEdge(row *sql.Row) (Edge, error) {
	var e Edge
	var auto int
	if err := row.Scan(&e.ID, &e.BoardID, &e.FromID, &e.ToID, &e.Kind, &auto, &e.Confidence, &e.CreatedAt); err != nil {
		return Edge{}, err
	}
	e.AutoLinked = auto == 1
	return e, nil
}

func scanEdgeRows(rows *sql.Rows) ([]Edge, error) {
	defer closeQuiet(rows)
	var out []Edge
	for rows.Next() {
		var e Edge
		var auto int
		if err := rows.Scan(&e.ID, &e.BoardID, &e.FromID, &e.ToID, &e.Kind, &auto, &e.Confidence, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.AutoLinked = auto == 1
		out = append(out, e)
	}
	return out, rows.Err()
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CreateEdge links two thoughts on the same board. Both endpoints must belong
// to boardID; self-loops are rejected.
func CreateEdge(
	ctx context.Context,
	boardID, fromID, toID, kind string,
	autoLinked bool,
	confidence float64,
) (Edge, error) {
	boardID = strings.TrimSpace(boardID)
	fromID = strings.TrimSpace(fromID)
	toID = strings.TrimSpace(toID)
	if boardID == "" {
		return Edge{}, errors.New("fabrik: board id is required")
	}
	if fromID == "" || toID == "" {
		return Edge{}, errors.New("fabrik: from_id and to_id are required")
	}
	if fromID == toID {
		return Edge{}, errors.New("fabrik: from_id and to_id must differ (no self-loops)")
	}
	k, err := NormalizeEdgeKind(kind)
	if err != nil {
		return Edge{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Edge{}, err
	}
	defer releaseDB(db)

	if ok, existsErr := rowExists(ctx, db, "canvas_boards", boardID); existsErr != nil {
		return Edge{}, existsErr
	} else if !ok {
		return Edge{}, fmt.Errorf("fabrik: canvas board %s not found", boardID)
	}
	for _, tid := range []string{fromID, toID} {
		var owner string
		const ownerByThoughtID = `SELECT board_id FROM canvas_thoughts WHERE id = ?`
		qerr := db.QueryRowContext(ctx, ownerByThoughtID, tid).Scan(&owner)
		if errors.Is(qerr, sql.ErrNoRows) {
			return Edge{}, fmt.Errorf("fabrik: canvas thought %s not found", tid)
		} else if qerr != nil {
			return Edge{}, qerr
		}
		if owner != boardID {
			return Edge{}, fmt.Errorf("fabrik: thought %s belongs to another board", tid)
		}
	}

	// Idempotent deduplication: reuse an exact existing edge, and never add a
	// soft/auto-linked `relates` edge between two thoughts that already have
	// a relationship in either direction.
	if existing, found, qerr := findExistingEdge(ctx, db, edgeLookup{
		boardID: boardID, fromID: fromID, toID: toID, kind: k, autoLinked: autoLinked,
	}); qerr != nil {
		return Edge{}, qerr
	} else if found {
		return existing, nil
	}

	id, err := store.NewHashID("ce-")
	if err != nil {
		return Edge{}, err
	}
	ts := nowRFC3339()
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_edges (id, board_id, from_id, to_id, kind, auto_linked, confidence, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, boardID, fromID, toID, k, boolToInt(autoLinked), confidence, ts); err != nil {
		return Edge{}, err
	}
	recordChangeBestEffort(ctx, boardID, "edge", id, "create", "{}")
	return Edge{
		ID: id, BoardID: boardID, FromID: fromID, ToID: toID,
		Kind: k, AutoLinked: autoLinked, Confidence: confidence, CreatedAt: ts,
	}, nil
}

type edgeLookup struct {
	boardID, fromID, toID, kind string
	autoLinked                  bool
}

func findExistingEdge(ctx context.Context, db *sql.DB, q edgeLookup) (Edge, bool, error) {
	e, err := scanEdge(db.QueryRowContext(ctx, `
		SELECT id, board_id, from_id, to_id, kind, auto_linked, confidence, created_at
		FROM canvas_edges
		WHERE board_id = ? AND from_id = ? AND to_id = ? AND kind = ?
		LIMIT 1`, q.boardID, q.fromID, q.toID, q.kind))
	if err == nil {
		return e, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Edge{}, false, err
	}
	if q.autoLinked || q.kind == EdgeKindRelates {
		e, err = scanEdge(db.QueryRowContext(ctx, `
			SELECT id, board_id, from_id, to_id, kind, auto_linked, confidence, created_at
			FROM canvas_edges
			WHERE board_id = ? AND ((from_id = ? AND to_id = ?) OR (from_id = ? AND to_id = ?))
			LIMIT 1`, q.boardID, q.fromID, q.toID, q.toID, q.fromID))
		if err == nil {
			return e, true, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Edge{}, false, err
		}
	}
	return Edge{}, false, nil
}

// GetEdge fetches an edge by id.
func GetEdge(ctx context.Context, id string) (Edge, error) {
	id, err := requireID(id, "edge")
	if err != nil {
		return Edge{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Edge{}, err
	}
	defer releaseDB(db)

	e, err := scanEdge(db.QueryRowContext(ctx, `
		SELECT id, board_id, from_id, to_id, kind, auto_linked, confidence, created_at
		FROM canvas_edges WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Edge{}, fmt.Errorf("fabrik: canvas edge %s not found", id)
	}
	return e, err
}

// ListEdges returns all edges of a board ordered by creation time.
func ListEdges(ctx context.Context, boardID string) ([]Edge, error) {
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
		SELECT id, board_id, from_id, to_id, kind, auto_linked, confidence, created_at
		FROM canvas_edges WHERE board_id = ? ORDER BY created_at ASC`, boardID)
	if err != nil {
		return nil, err
	}
	out, err := scanEdgeRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Edge{}
	}
	return out, nil
}

// ListEdgesForThought returns edges touching a thought (either direction).
func ListEdgesForThought(ctx context.Context, thoughtID string) ([]Edge, error) {
	thoughtID, err := requireID(thoughtID, "thought")
	if err != nil {
		return nil, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT id, board_id, from_id, to_id, kind, auto_linked, confidence, created_at
		FROM canvas_edges WHERE from_id = ? OR to_id = ? ORDER BY created_at ASC`,
		thoughtID, thoughtID)
	if err != nil {
		return nil, err
	}
	out, err := scanEdgeRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Edge{}
	}
	return out, nil
}

// UpdateEdge rewrites kind/flags of an existing edge.
func UpdateEdge(ctx context.Context, id, kind string, autoLinked bool, confidence float64) (Edge, error) {
	id, err := requireID(id, "edge")
	if err != nil {
		return Edge{}, err
	}
	k, err := NormalizeEdgeKind(kind)
	if err != nil {
		return Edge{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Edge{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_edges SET kind = ?, auto_linked = ?, confidence = ? WHERE id = ?`,
		k, boolToInt(autoLinked), confidence, id)
	if err != nil {
		return Edge{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Edge{}, err
	}
	if n == 0 {
		return Edge{}, fmt.Errorf("fabrik: canvas edge %s not found", id)
	}
	updated, err := GetEdge(ctx, id)
	if err != nil {
		return Edge{}, err
	}
	recordChangeBestEffort(ctx, updated.BoardID, "edge", id, "update", "{}")
	return updated, nil
}

// DeleteEdge removes an edge.
func DeleteEdge(ctx context.Context, id string) error {
	id, err := requireID(id, "edge")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	var boardID string
	if berr := db.QueryRowContext(ctx, `SELECT board_id FROM canvas_edges WHERE id = ?`,
		id).Scan(&boardID); berr != nil && !errors.Is(berr, sql.ErrNoRows) {
		return berr
	}
	res, err := execWrite(ctx, db, `DELETE FROM canvas_edges WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: canvas edge %s not found", id)
	}
	recordChangeBestEffort(ctx, boardID, "edge", id, "delete", "{}")
	return nil
}
