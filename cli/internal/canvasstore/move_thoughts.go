package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// MoveThoughtsToBoard moves a cluster of thoughts onto another board in a
// single transaction: thoughts are retargeted (branch cleared), internal
// edges (both ends in the set) follow, crossing edges are deleted, and the
// cluster keeps its relative layout, re-homed onto free space on the
// destination. canvas_acp_sessions, decisions, outcomes and queue jobs are
// never rewritten — a referenced queue job aborts the move instead.
func MoveThoughtsToBoard(ctx context.Context, ids []string, destBoardID string) ([]Thought, error) {
	destBoardID = strings.TrimSpace(destBoardID)
	if destBoardID == "" {
		return nil, errors.New("fabrik: board id is required")
	}
	seen := make(map[string]bool, len(ids))
	clean := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return nil, errors.New("fabrik: thought ids are required")
	}

	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	if ok, err := rowExistsTx(ctx, tx, "canvas_boards", destBoardID); err != nil {
		return nil, err
	} else if !ok {
		return nil, fmt.Errorf("fabrik: canvas board %s not found", destBoardID)
	}

	for _, id := range clean {
		var boardID string
		var branch, issue sql.NullString
		if err := tx.QueryRowContext(ctx, `
			SELECT board_id, branch_id, issue_id FROM canvas_thoughts WHERE id = ?`, id,
		).Scan(&boardID, &branch, &issue); errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("fabrik: canvas thought %s not found", id)
		} else if err != nil {
			return nil, err
		}
		if issue.Valid && strings.TrimSpace(issue.String) != "" {
			return nil, fmt.Errorf("fabrik: thought %s is linked to an issue and cannot move boards", id)
		}
	}

	list := moveInList(len(clean))
	args := make([]any, 0, len(clean))
	for _, id := range clean {
		args = append(args, id)
	}
	var queued int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM canvas_queue_jobs WHERE thought_id IN (`+list+`)`, args...,
	).Scan(&queued); err != nil {
		return nil, err
	}
	if queued > 0 {
		return nil, fmt.Errorf("fabrik: %d queue job(s) reference these thoughts", queued)
	}

	srcPos, err := moveSourceLayoutTx(ctx, tx, args, list)
	if err != nil {
		return nil, err
	}
	moving := make(map[string]bool, len(clean))
	for _, id := range clean {
		moving[id] = true
	}
	occupied, err := moveDestOccupiedTx(ctx, tx, destBoardID, moving)
	if err != nil {
		return nil, err
	}
	placed := placeMovedCluster(srcPos, clean, occupied)

	now := nowRFC3339()
	if _, err := tx.ExecContext(ctx,
		`UPDATE canvas_thoughts SET board_id = ?, branch_id = NULL, updated_at = ? WHERE id IN (`+list+`)`,
		append([]any{destBoardID, now}, args...)...); err != nil {
		return nil, err
	}
	edgeArgs := append(append([]any{destBoardID}, args...), args...)
	if _, err := tx.ExecContext(ctx,
		`UPDATE canvas_edges SET board_id = ? WHERE from_id IN (`+list+`) AND to_id IN (`+list+`)`,
		edgeArgs...); err != nil {
		return nil, err
	}
	crossArgs := append(append(append([]any{}, args...), args...), append(args, args...)...)
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM canvas_edges
		WHERE (from_id IN (`+list+`) AND to_id NOT IN (`+list+`))
		   OR (from_id NOT IN (`+list+`) AND to_id IN (`+list+`))`, crossArgs...); err != nil {
		return nil, err
	}

	upVals := make([]string, 0, len(clean))
	upArgs := make([]any, 0, len(clean)*3)
	for _, id := range clean {
		p := placed[id]
		upVals = append(upVals, "(?, ?, ?)")
		upArgs = append(upArgs, id, p.X, p.Y)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_layout (thought_id, x, y) VALUES `+strings.Join(upVals, ", ")+`
		ON CONFLICT(thought_id) DO UPDATE SET x = excluded.x, y = excluded.y`, upArgs...); err != nil {
		return nil, err
	}

	if err := commitWriteTx(tx, cleanup); err != nil {
		return nil, err
	}

	out := make([]Thought, 0, len(clean))
	for _, id := range clean {
		th, err := GetThought(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, th)
	}
	return out, nil
}

func moveInList(n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = "?"
	}
	return strings.Join(parts, ", ")
}

// moveSourceLayoutTx loads existing layout rows for the moving set.
func moveSourceLayoutTx(ctx context.Context, tx *sql.Tx, args []any, list string) (map[string]Position, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT thought_id, x, y FROM canvas_layout WHERE thought_id IN (`+list+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]Position, len(args))
	for rows.Next() {
		var p Position
		if err := rows.Scan(&p.ThoughtID, &p.X, &p.Y); err != nil {
			return nil, err
		}
		out[p.ThoughtID] = p
	}
	return out, rows.Err()
}

// moveDestOccupiedTx mirrors occupiedBoardPositions for the destination board
// inside the move transaction (archived thoughts excluded, legacy fallback
// slots for unpositioned thoughts). Thoughts in the moving set are excluded
// so a same-board re-home never collides with their stale slots.
func moveDestOccupiedTx(ctx context.Context, tx *sql.Tx, destBoardID string, moving map[string]bool) ([]Position, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, archived_at FROM canvas_thoughts WHERE board_id = ? ORDER BY created_at ASC`, destBoardID)
	if err != nil {
		return nil, err
	}
	type thoughtSlot struct {
		id       string
		archived bool
	}
	var order []thoughtSlot
	for rows.Next() {
		var s thoughtSlot
		var arch string
		if err := rows.Scan(&s.id, &arch); err != nil {
			rows.Close()
			return nil, err
		}
		s.archived = strings.TrimSpace(arch) != "" || moving[s.id]
		order = append(order, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	lrows, err := tx.QueryContext(ctx, `
		SELECT l.thought_id, l.x, l.y
		FROM canvas_layout l
		JOIN canvas_thoughts t ON t.id = l.thought_id
		WHERE t.board_id = ?`, destBoardID)
	if err != nil {
		return nil, err
	}
	raw := make(map[string]Position)
	for lrows.Next() {
		var p Position
		if err := lrows.Scan(&p.ThoughtID, &p.X, &p.Y); err != nil {
			lrows.Close()
			return nil, err
		}
		raw[p.ThoughtID] = p
	}
	if err := lrows.Err(); err != nil {
		lrows.Close()
		return nil, err
	}
	lrows.Close()

	occupied := make([]Position, 0, len(order))
	slot := 0
	for _, s := range order {
		curSlot := slot
		slot++
		if s.archived {
			continue
		}
		pos, ok := raw[s.id]
		if !ok {
			pos = Position{
				ThoughtID: s.id,
				X:         float64(curSlot%4) * 300.0,
				Y:         float64(curSlot/4) * 230.0,
			}
		}
		occupied = append(occupied, pos)
	}
	return occupied, nil
}

// placeMovedCluster maps source-relative offsets onto a free origin on the
// destination so the moved cards keep their shape and never stack: the whole
// cluster uses MinClearanceX/MinClearanceY against destination cards, with
// PlacementStepX/PlacementStepY grid rhythm for each card.
func placeMovedCluster(srcPos map[string]Position, ids []string, occupied []Position) map[string]Position {
	anchorX, anchorY := 0.0, 0.0
	haveAnchor := false
	for _, p := range srcPos {
		if !haveAnchor || p.X < anchorX || (p.X == anchorX && p.Y < anchorY) {
			anchorX, anchorY = p.X, p.Y
			haveAnchor = true
		}
	}
	rel := make(map[string][2]float64, len(ids))
	missing := 0
	for _, id := range ids {
		if p, ok := srcPos[id]; ok && haveAnchor {
			rel[id] = [2]float64{p.X - anchorX, p.Y - anchorY}
		} else {
			rel[id] = [2]float64{float64(missing%4) * PlacementStepX, float64(missing/4) * PlacementStepY}
			missing++
		}
	}
	var ox, oy float64
	if len(occupied) == 0 {
		ox, oy = PlacementOriginX, PlacementOriginY
	} else {
		ox, oy = findClusterOrigin(occupied, rel, ids)
	}
	out := make(map[string]Position, len(ids))
	growing := append([]Position(nil), occupied...)
	for _, id := range ids {
		nx, ny := ox+rel[id][0], oy+rel[id][1]
		if collidesAny(nx, ny, growing) {
			nx, ny = searchFromSeed(growing, nx, ny, "right")
		}
		out[id] = Position{ThoughtID: id, X: nx, Y: ny}
		growing = append(growing, Position{ThoughtID: id, X: nx, Y: ny})
	}
	return out
}

func findClusterOrigin(occupied []Position, rel map[string][2]float64, ids []string) (float64, float64) {
	seedX, seedY := findFreeSlot(occupied, nil, PlacementHint{})
	if clusterFits(seedX, seedY, occupied, rel, ids) {
		return seedX, seedY
	}
	minX, minY := occupied[0].X, occupied[0].Y
	for _, p := range occupied[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
	}
	span := len(occupied) + len(ids) + 64
	for row := 0; row <= span; row++ {
		for col := 0; col <= span; col++ {
			x := minX + float64(col)*PlacementStepX
			y := minY + float64(row)*PlacementStepY
			if clusterFits(x, y, occupied, rel, ids) {
				return x, y
			}
		}
	}
	return seedX, seedY
}

func clusterFits(ox, oy float64, occupied []Position, rel map[string][2]float64, ids []string) bool {
	for _, id := range ids {
		if collidesAny(ox+rel[id][0], oy+rel[id][1], occupied) {
			return false
		}
	}
	return true
}
