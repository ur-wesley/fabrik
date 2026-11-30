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
	clean := dedupeMoveIDs(ids)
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

	placed, planErr := planThoughtMoveTx(ctx, tx, clean, destBoardID)
	if planErr != nil {
		return nil, planErr
	}
	if applyErr := applyThoughtMoveTx(ctx, tx, clean, destBoardID, placed); applyErr != nil {
		return nil, applyErr
	}
	if cerr := commitWriteTx(tx, cleanup); cerr != nil {
		return nil, cerr
	}
	return reloadMovedThoughts(ctx, clean)
}

// dedupeMoveIDs trims, drops empties and dedupes ids preserving order.
func dedupeMoveIDs(ids []string) []string {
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
	return clean
}

// moveIDsAsArgs converts ids to query args.
func moveIDsAsArgs(ids []string) []any {
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	return args
}

// planThoughtMoveTx validates the move and computes destination coordinates.
func planThoughtMoveTx(
	ctx context.Context,
	tx *sql.Tx,
	clean []string,
	destBoardID string,
) (map[string]Position, error) {
	if ok, existsErr := rowExistsTx(ctx, tx, "canvas_boards", destBoardID); existsErr != nil {
		return nil, existsErr
	} else if !ok {
		return nil, fmt.Errorf("fabrik: canvas board %s not found", destBoardID)
	}
	if checkErr := checkMoveThoughtsClearTx(ctx, tx, clean); checkErr != nil {
		return nil, checkErr
	}
	list := moveInList(len(clean))
	args := moveIDsAsArgs(clean)
	var queued int
	if qerr := tx.QueryRowContext(ctx, moveQueueRefQuery(list), args...).Scan(&queued); qerr != nil {
		return nil, qerr
	}
	if queued > 0 {
		return nil, fmt.Errorf("fabrik: %d queue job(s) reference these thoughts", queued)
	}
	srcPos, srcErr := moveSourceLayoutTx(ctx, tx, args, list)
	if srcErr != nil {
		return nil, srcErr
	}
	moving := make(map[string]bool, len(clean))
	for _, id := range clean {
		moving[id] = true
	}
	occupied, occErr := moveDestOccupiedTx(ctx, tx, destBoardID, moving)
	if occErr != nil {
		return nil, occErr
	}
	return placeMovedCluster(srcPos, clean, occupied), nil
}

// checkMoveThoughtsClearTx rejects unknown thoughts and thoughts linked to issues.
func checkMoveThoughtsClearTx(ctx context.Context, tx *sql.Tx, clean []string) error {
	const thoughtBoardQuery = `SELECT board_id, branch_id, issue_id FROM canvas_thoughts WHERE id = ?`
	for _, id := range clean {
		var boardID string
		var branch, issue sql.NullString
		scanErr := tx.QueryRowContext(ctx, thoughtBoardQuery, id).Scan(&boardID, &branch, &issue)
		if errors.Is(scanErr, sql.ErrNoRows) {
			return fmt.Errorf("fabrik: canvas thought %s not found", id)
		}
		if scanErr != nil {
			return scanErr
		}
		if issue.Valid && strings.TrimSpace(issue.String) != "" {
			return fmt.Errorf("fabrik: thought %s is linked to an issue and cannot move boards", id)
		}
	}
	return nil
}

// applyThoughtMoveTx retargets thoughts, rewires edges and writes new layout rows.
func applyThoughtMoveTx(
	ctx context.Context,
	tx *sql.Tx,
	clean []string,
	destBoardID string,
	placed map[string]Position,
) error {
	list := moveInList(len(clean))
	args := moveIDsAsArgs(clean)
	now := nowRFC3339()
	retargetArgs := append([]any{destBoardID, now}, args...)
	if _, execErr := tx.ExecContext(ctx, moveRetargetThoughtsQuery(list), retargetArgs...); execErr != nil {
		return execErr
	}
	edgeArgs := append(append([]any{destBoardID}, args...), args...)
	if _, execErr := tx.ExecContext(ctx, moveFollowEdgesQuery(list), edgeArgs...); execErr != nil {
		return execErr
	}
	crossArgs := append(append(append([]any{}, args...), args...), append(args, args...)...)
	if _, execErr := tx.ExecContext(ctx, moveDropCrossEdgesQuery(list), crossArgs...); execErr != nil {
		return execErr
	}
	upArgs := make([]any, 0, len(clean)*3)
	for _, id := range clean {
		p := placed[id]
		upArgs = append(upArgs, id, p.X, p.Y)
	}
	if _, execErr := tx.ExecContext(ctx, moveLayoutUpsertQuery(len(clean)), upArgs...); execErr != nil {
		return execErr
	}
	return nil
}

// reloadMovedThoughts re-reads moved thoughts in request order.
func reloadMovedThoughts(ctx context.Context, clean []string) ([]Thought, error) {
	out := make([]Thought, 0, len(clean))
	for _, id := range clean {
		th, thErr := GetThought(ctx, id)
		if thErr != nil {
			return nil, thErr
		}
		out = append(out, th)
	}
	return out, nil
}

// The move*Query builders assemble statements whose only dynamic text is a
// run of "?" placeholders minted by moveInList. Values always travel as query
// args, so no caller input ever enters SQL text.
func moveQueueRefQuery(list string) string {
	return `SELECT COUNT(*) FROM canvas_queue_jobs WHERE thought_id IN (` + list + `)`
}

func moveRetargetThoughtsQuery(list string) string {
	return `UPDATE canvas_thoughts SET board_id = ?, branch_id = NULL, updated_at = ? WHERE id IN (` + list + `)`
}

func moveFollowEdgesQuery(list string) string {
	return `UPDATE canvas_edges SET board_id = ? WHERE from_id IN (` + list + `) AND to_id IN (` + list + `)`
}

func moveDropCrossEdgesQuery(list string) string {
	return `DELETE FROM canvas_edges WHERE (from_id IN (` + list + `) AND to_id NOT IN (` + list + `)) ` +
		`OR (from_id NOT IN (` + list + `) AND to_id IN (` + list + `))`
}

func moveLayoutValuesQuery(list string) string {
	return `SELECT thought_id, x, y FROM canvas_layout WHERE thought_id IN (` + list + `)`
}

func moveLayoutUpsertQuery(n int) string {
	upVals := make([]string, n)
	for i := range upVals {
		upVals[i] = "(?, ?, ?)"
	}
	return `INSERT INTO canvas_layout (thought_id, x, y) VALUES ` + strings.Join(upVals, ", ") + `
		ON CONFLICT(thought_id) DO UPDATE SET x = excluded.x, y = excluded.y`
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
	rows, err := tx.QueryContext(ctx, moveLayoutValuesQuery(list), args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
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
func moveDestOccupiedTx(
	ctx context.Context,
	tx *sql.Tx,
	destBoardID string,
	moving map[string]bool,
) ([]Position, error) {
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
		if scanErr := rows.Scan(&s.id, &arch); scanErr != nil {
			closeQuiet(rows)
			return nil, scanErr
		}
		s.archived = strings.TrimSpace(arch) != "" || moving[s.id]
		order = append(order, s)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		closeQuiet(rows)
		return nil, rowsErr
	}
	closeQuiet(rows)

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
		if scanErr := lrows.Scan(&p.ThoughtID, &p.X, &p.Y); scanErr != nil {
			closeQuiet(lrows)
			return nil, scanErr
		}
		raw[p.ThoughtID] = p
	}
	if rowsErr := lrows.Err(); rowsErr != nil {
		closeQuiet(lrows)
		return nil, rowsErr
	}
	closeQuiet(lrows)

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
