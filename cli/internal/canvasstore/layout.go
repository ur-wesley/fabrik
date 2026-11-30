package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// SetPosition upserts a thought's viewport coordinate. Layout lives in its own
// table so moves never rewrite thought content.
func SetPosition(ctx context.Context, thoughtID string, x, y float64) (Position, error) {
	thoughtID, err := requireID(thoughtID, "thought")
	if err != nil {
		return Position{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Position{}, err
	}
	defer releaseDB(db)

	if ok, err := rowExists(ctx, db, "canvas_thoughts", thoughtID); err != nil {
		return Position{}, err
	} else if !ok {
		return Position{}, fmt.Errorf("fabrik: canvas thought %s not found", thoughtID)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO canvas_layout (thought_id, x, y) VALUES (?, ?, ?)
		ON CONFLICT(thought_id) DO UPDATE SET x = excluded.x, y = excluded.y`,
		thoughtID, x, y); err != nil {
		return Position{}, err
	}
	return Position{ThoughtID: thoughtID, X: x, Y: y}, nil
}

// SetPositions upserts multiple thought viewport coordinates in a single transaction.
func SetPositions(ctx context.Context, positions []Position) ([]Position, error) {
	if len(positions) == 0 {
		return []Position{}, nil
	}
	clean := make([]Position, 0, len(positions))
	for _, pos := range positions {
		id, err := requireID(pos.ThoughtID, "thought")
		if err != nil {
			return nil, err
		}
		clean = append(clean, Position{ThoughtID: id, X: pos.X, Y: pos.Y})
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer rollbackQuiet(tx)

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO canvas_layout (thought_id, x, y)
		SELECT ?, ?, ? WHERE EXISTS (SELECT 1 FROM canvas_thoughts WHERE id = ?)
		ON CONFLICT(thought_id) DO UPDATE SET x = excluded.x, y = excluded.y`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(stmt)

	saved := make([]Position, 0, len(clean))
	for _, pos := range clean {
		res, err := stmt.ExecContext(ctx, pos.ThoughtID, pos.X, pos.Y, pos.ThoughtID)
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err == nil && n > 0 {
			saved = append(saved, pos)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return saved, nil
}

// GetPosition fetches a thought's coordinate.
func GetPosition(ctx context.Context, thoughtID string) (Position, error) {
	thoughtID, err := requireID(thoughtID, "thought")
	if err != nil {
		return Position{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Position{}, err
	}
	defer releaseDB(db)

	var p Position
	const layoutByThoughtID = `SELECT thought_id, x, y FROM canvas_layout WHERE thought_id = ?`
	scanErr := db.QueryRowContext(ctx, layoutByThoughtID, thoughtID).Scan(&p.ThoughtID, &p.X, &p.Y)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return Position{}, fmt.Errorf("fabrik: no layout for thought %s", thoughtID)
	} else if scanErr != nil {
		return Position{}, scanErr
	}
	return p, nil
}

// ListLayout returns all positions of a board's thoughts.
func ListLayout(ctx context.Context, boardID string) ([]Position, error) {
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
		SELECT l.thought_id, l.x, l.y
		FROM canvas_layout l
		JOIN canvas_thoughts t ON t.id = l.thought_id
		WHERE t.board_id = ? ORDER BY l.thought_id ASC`, boardID)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Position
	for rows.Next() {
		var p Position
		if err := rows.Scan(&p.ThoughtID, &p.X, &p.Y); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if out == nil {
		out = []Position{}
	}
	return out, rows.Err()
}

// DeletePosition removes a thought's layout row (thought itself untouched).
func DeletePosition(ctx context.Context, thoughtID string) error {
	thoughtID, err := requireID(thoughtID, "thought")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := db.ExecContext(ctx, `DELETE FROM canvas_layout WHERE thought_id = ?`, thoughtID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: no layout for thought %s", thoughtID)
	}
	return nil
}
