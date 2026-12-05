package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

func syncQueueDeps(scalar string, list []string) ([]string, string) {
	seen := make(map[string]struct{}, len(list)+1)
	var out []string
	add := func(raw string) {
		v := strings.TrimSpace(raw)
		if v == "" {
			return
		}
		if _, ok := seen[v]; ok {
			return
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	add(scalar)
	for _, item := range list {
		add(item)
	}
	if len(out) == 0 {
		return nil, ""
	}
	return out, out[0]
}

func encodeQueueDepsJSON(deps []string) string {
	if len(deps) == 0 {
		return "[]"
	}
	b, err := json.Marshal(deps)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodeQueueDepsJSON(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil
	}
	return out
}

func encodeSubagentModelsJSON(models map[string]string) string {
	if len(models) == 0 {
		return "{}"
	}
	b, err := json.Marshal(models)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func decodeSubagentModelsJSON(raw string) map[string]string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" {
		return nil
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil
	}
	cleaned := SanitizeSubagentModels(out)
	if len(cleaned) == 0 {
		return nil
	}
	return cleaned
}

func pruneQueueDep(deps []string, removeID string) ([]string, string) {
	if len(deps) == 0 {
		return nil, ""
	}
	var out []string
	for _, d := range deps {
		if d != removeID && strings.TrimSpace(d) != "" {
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return nil, ""
	}
	return out, out[0]
}

func containsQueueDep(deps []string, scalar, target string) bool {
	if strings.TrimSpace(scalar) == target {
		return true
	}
	for _, d := range deps {
		if d == target {
			return true
		}
	}
	return false
}

func validateQueueDepsTx(ctx context.Context, tx *sql.Tx, boardID, jobID string, depIDs []string) error {
	if len(depIDs) == 0 {
		return nil
	}
	for _, dep := range depIDs {
		if dep == jobID {
			return fmt.Errorf("fabrik: queue job %s cannot depend on itself", jobID)
		}
		var depBoardID string
		err := tx.QueryRowContext(ctx, `SELECT board_id FROM canvas_queue_jobs WHERE id = ?`, dep).Scan(&depBoardID)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("fabrik: dependency queue job %s not found", dep)
		}
		if err != nil {
			return err
		}
		if depBoardID != boardID {
			return fmt.Errorf("fabrik: dependency queue job %s belongs to another board", dep)
		}
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT id, depends_on_job_id, depends_on_job_ids_json
		FROM canvas_queue_jobs WHERE board_id = ?`, boardID)
	if err != nil {
		return err
	}
	depsOf := make(map[string][]string)
	for rows.Next() {
		var rowID, scalarDep, jsonDeps string
		if scanErr := rows.Scan(&rowID, &scalarDep, &jsonDeps); scanErr != nil {
			closeQuiet(rows)
			return scanErr
		}
		depsOf[rowID], _ = syncQueueDeps(scalarDep, decodeQueueDepsJSON(jsonDeps))
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		closeQuiet(rows)
		return rowsErr
	}
	closeQuiet(rows)

	depsOf[jobID] = depIDs
	stack := append([]string(nil), depIDs...)
	visited := make(map[string]bool)
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if cur == jobID {
			return fmt.Errorf("fabrik: dependency cycle detected for queue job %s", jobID)
		}
		if visited[cur] {
			continue
		}
		visited[cur] = true
		for _, parent := range depsOf[cur] {
			if !visited[parent] {
				stack = append(stack, parent)
			}
		}
	}
	return nil
}

// DeleteQueueJob removes a queue job and prunes/blocks any dependent references inside a transaction.
func DeleteQueueJob(ctx context.Context, id string) error {
	id, err := requireID(id, "queue job")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	target, err := getQueueJobTx(ctx, tx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("fabrik: queue job %s not found", id)
	}
	if err != nil {
		return err
	}
	boardJobs, err := listQueueJobsTx(ctx, tx, target.BoardID)
	if err != nil {
		return err
	}
	if cascadeErr := cascadeDeleteDependentsTx(ctx, tx, target, boardJobs); cascadeErr != nil {
		return cascadeErr
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM canvas_queue_jobs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, rowsErr := res.RowsAffected(); rowsErr != nil {
		return rowsErr
	} else if n == 0 {
		return fmt.Errorf("fabrik: queue job %s not found", id)
	}
	return tx.Commit()
}

func cascadeDeleteDependentsTx(ctx context.Context, tx *sql.Tx, target QueueJob, boardJobs []QueueJob) error {
	var dependents []QueueJob
	for _, other := range boardJobs {
		if other.ID != target.ID && containsQueueDep(other.DependsOnJobIDs, other.DependsOnJobID, target.ID) {
			if target.Status != QueueStatusDone && other.Status == QueueStatusRunning {
				return fmt.Errorf("fabrik: cannot delete queue job %s: active dependent %s is running", target.ID, other.ID)
			}
			dependents = append(dependents, other)
		}
	}
	now := nowRFC3339()
	for _, other := range dependents {
		remaining, newPrimary := pruneQueueDep(other.DependsOnJobIDs, target.ID)
		remainingJSON := encodeQueueDepsJSON(remaining)
		if target.Status != QueueStatusDone && other.Status == QueueStatusQueued {
			cascadeStatus := QueueStatusFailed
			errMsg := fmt.Sprintf("blocked: dependency job %s deleted (was %s)", target.ID, target.Status)
			if target.Status == QueueStatusCancelled {
				cascadeStatus = QueueStatusCancelled
				errMsg = fmt.Sprintf("blocked: dependency job %s cancelled and deleted", target.ID)
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE canvas_queue_jobs
				SET depends_on_job_id = ?, depends_on_job_ids_json = ?, status = ?,
				    blocked_by_job_id = ?, error_text = CASE WHEN error_text != '' THEN error_text ELSE ? END,
				    finished_at = COALESCE(finished_at, ?), updated_at = ?
				WHERE id = ?`,
				newPrimary, remainingJSON, cascadeStatus, target.ID, errMsg, now, now, other.ID); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE canvas_queue_jobs
			SET depends_on_job_id = ?, depends_on_job_ids_json = ?, updated_at = ?
			WHERE id = ?`,
			newPrimary, remainingJSON, now, other.ID); err != nil {
			return err
		}
	}
	return nil
}

// ReorderQueueJobs reorders queued jobs for a board inside a transaction while preserving subset slots and DAG order.
func ReorderQueueJobs(ctx context.Context, boardID string, orderedIDs []string) ([]QueueJob, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, errors.New("fabrik: board id is required")
	}
	if len(orderedIDs) == 0 {
		return nil, errors.New("fabrik: ordered_ids must not be empty")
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

	boardJobs, err := listQueueJobsTx(ctx, tx, boardID)
	if err != nil {
		return nil, err
	}
	trimmedIDs, assigned, seen, err := assignReorderSlots(ctx, tx, boardJobs, orderedIDs)
	if err != nil {
		return nil, err
	}
	if dagErr := ensureReorderRespectsDAG(boardJobs, trimmedIDs, assigned, seen); dagErr != nil {
		return nil, dagErr
	}
	now := nowRFC3339()
	for i, jid := range trimmedIDs {
		slot := assigned[i]
		if _, execErr := tx.ExecContext(ctx,
			`UPDATE canvas_queue_jobs SET wave = ?, step_index = ?, `+
				`position = ?, updated_at = ? WHERE id = ?`,
			slot.wave, slot.stepIndex, slot.position, now, jid); execErr != nil {
			return nil, execErr
		}
	}
	out, err := listQueueJobsTx(ctx, tx, boardID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

type reorderSlot struct {
	wave      int
	stepIndex int
	position  int
}

func assignReorderSlots(
	ctx context.Context,
	tx *sql.Tx,
	boardJobs []QueueJob,
	orderedIDs []string,
) ([]string, []reorderSlot, map[string]bool, error) {
	byID := make(map[string]QueueJob, len(boardJobs))
	for _, j := range boardJobs {
		byID[j.ID] = j
	}
	trimmedIDs := make([]string, 0, len(orderedIDs))
	seen := make(map[string]bool, len(orderedIDs))
	subsetSlots := make([]reorderSlot, 0, len(orderedIDs))
	for i, rawID := range orderedIDs {
		jid := strings.TrimSpace(rawID)
		if jid == "" {
			return nil, nil, nil, fmt.Errorf("fabrik: queue job id is required (position %d)", i)
		}
		if seen[jid] {
			return nil, nil, nil, fmt.Errorf("fabrik: duplicate queue job id %s in reorder", jid)
		}
		seen[jid] = true
		job, ok := byID[jid]
		if !ok {
			var owner string
			qerr := tx.QueryRowContext(ctx, `SELECT board_id FROM canvas_queue_jobs WHERE id = ?`, jid).Scan(&owner)
			if errors.Is(qerr, sql.ErrNoRows) {
				return nil, nil, nil, fmt.Errorf("fabrik: queue job %s not found", jid)
			}
			if qerr != nil {
				return nil, nil, nil, qerr
			}
			return nil, nil, nil, fmt.Errorf("fabrik: queue job %s belongs to another board", jid)
		}
		if job.Status != QueueStatusQueued {
			return nil, nil, nil, fmt.Errorf(
				"fabrik: cannot reorder queue job %s with status %s (only queued jobs can be reordered)",
				jid, job.Status,
			)
		}
		trimmedIDs = append(trimmedIDs, jid)
		subsetSlots = append(subsetSlots, reorderSlot{
			wave:      job.Wave,
			stepIndex: job.StepIndex,
			position:  job.Position,
		})
	}
	sort.Slice(subsetSlots, func(i, k int) bool {
		if subsetSlots[i].wave != subsetSlots[k].wave {
			return subsetSlots[i].wave < subsetSlots[k].wave
		}
		if subsetSlots[i].stepIndex != subsetSlots[k].stepIndex {
			return subsetSlots[i].stepIndex < subsetSlots[k].stepIndex
		}
		return subsetSlots[i].position < subsetSlots[k].position
	})
	occupied := make(map[int]bool, len(boardJobs))
	for _, j := range boardJobs {
		if !seen[j.ID] {
			occupied[j.Position] = true
		}
	}
	assignedSlots := make([]reorderSlot, len(trimmedIDs))
	for i, slot := range subsetSlots {
		p := slot.position
		if i > 0 && p <= assignedSlots[i-1].position {
			p = assignedSlots[i-1].position + 1
		}
		for occupied[p] {
			p++
		}
		assignedSlots[i] = reorderSlot{
			wave:      slot.wave,
			stepIndex: slot.stepIndex,
			position:  p,
		}
	}
	return trimmedIDs, assignedSlots, seen, nil
}

func ensureReorderRespectsDAG(
	boardJobs []QueueJob, trimmedIDs []string, assignedSlots []reorderSlot, _ map[string]bool,
) error {
	slotMap := make(map[string]reorderSlot, len(boardJobs))
	queuedJobs := make([]QueueJob, 0, len(boardJobs))
	queuedByID := make(map[string]QueueJob, len(boardJobs))
	for _, j := range boardJobs {
		slotMap[j.ID] = reorderSlot{wave: j.Wave, stepIndex: j.StepIndex, position: j.Position}
		if j.Status == QueueStatusQueued {
			queuedJobs = append(queuedJobs, j)
			queuedByID[j.ID] = j
		}
	}
	for i, jid := range trimmedIDs {
		slotMap[jid] = assignedSlots[i]
	}
	sort.SliceStable(queuedJobs, func(i, k int) bool {
		si, sk := slotMap[queuedJobs[i].ID], slotMap[queuedJobs[k].ID]
		if si.wave != sk.wave {
			return si.wave < sk.wave
		}
		if si.stepIndex != sk.stepIndex {
			return si.stepIndex < sk.stepIndex
		}
		if si.position != sk.position {
			return si.position < sk.position
		}
		if queuedJobs[i].CreatedAt != queuedJobs[k].CreatedAt {
			return queuedJobs[i].CreatedAt < queuedJobs[k].CreatedAt
		}
		return queuedJobs[i].ID < queuedJobs[k].ID
	})
	rank := make(map[string]int, len(queuedJobs))
	for idx, j := range queuedJobs {
		rank[j.ID] = idx
	}
	for _, u := range queuedJobs {
		for _, depID := range u.DependsOnJobIDs {
			if _, ok := queuedByID[depID]; ok && rank[u.ID] <= rank[depID] {
				return fmt.Errorf("fabrik: cannot reorder queue job %s before dependency %s", u.ID, depID)
			}
		}
	}
	return nil
}
