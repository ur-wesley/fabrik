package canvasstore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// TaskSupplement is one live steering supplement for a job.
type TaskSupplement struct {
	ID        string `json:"id"`
	JobID     string `json:"job_id"`
	SessionID string `json:"session_id"`
	CommentID string `json:"comment_id"`
	Body      string `json:"body"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	ReadAt    string `json:"read_at"`
}

// CreateSupplement inserts a pending supplement.
func CreateSupplement(ctx context.Context, jobID, sessionID, commentID, body string) (TaskSupplement, error) {
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return TaskSupplement{}, fmt.Errorf("fabrik: job id is required")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return TaskSupplement{}, fmt.Errorf("fabrik: supplement body is required")
	}
	id, err := store.NewHashID("sup-")
	if err != nil {
		return TaskSupplement{}, err
	}
	ts := nowRFC3339()
	db, err := ensureDB(ctx)
	if err != nil {
		return TaskSupplement{}, err
	}
	defer releaseDB(db)
	if _, err := execWrite(ctx, db,
		`INSERT INTO canvas_task_supplements (id, job_id, session_id, comment_id, body, status,
				created_at, read_at) VALUES (?, ?, ?, ?, ?, 'pending', ?, '')`,
		id, jobID, strings.TrimSpace(sessionID), strings.TrimSpace(commentID), body, ts); err != nil {
		return TaskSupplement{}, err
	}
	return TaskSupplement{ID: id, JobID: jobID, SessionID: strings.TrimSpace(sessionID),
		CommentID: strings.TrimSpace(commentID), Body: body, Status: "pending", CreatedAt: ts}, nil
}

// ListSupplements returns supplements for a job.
func ListSupplements(ctx context.Context, jobID string) ([]TaskSupplement, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx,
		`SELECT id, job_id, session_id, comment_id, body, status, created_at, read_at FROM
				canvas_task_supplements WHERE job_id = ? ORDER BY created_at ASC`, strings.TrimSpace(jobID))
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []TaskSupplement
	for rows.Next() {
		var s TaskSupplement
		if serr := rows.Scan(&s.ID, &s.JobID, &s.SessionID, &s.CommentID, &s.Body, &s.Status, &s.CreatedAt,
			&s.ReadAt); serr != nil {
			return nil, serr
		}
		out = append(out, s)
	}
	if out == nil {
		out = []TaskSupplement{}
	}
	return out, rows.Err()
}

// MarkSupplement updates supplement status.
func MarkSupplement(ctx context.Context, id, status string) error {
	status = strings.TrimSpace(status)
	if status == "" {
		return nil
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	readAt := ""
	if status == "delivered" || status == "read" {
		readAt = nowRFC3339()
	}
	if readAt != "" {
		_, err = execWrite(ctx, db, `UPDATE canvas_task_supplements SET status = ?, read_at = ? WHERE id = ?`,
			status, readAt, strings.TrimSpace(id))
	} else {
		_, err = execWrite(ctx, db, `UPDATE canvas_task_supplements SET status = ? WHERE id = ?`,
			status, strings.TrimSpace(id))
	}
	return err
}

// ListQueueJobsByIssue returns jobs for (repoPath, issueID).
func ListQueueJobsByIssue(ctx context.Context, repoPath, issueID string) ([]QueueJob, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT `+queueJobSelectCols+`
		FROM canvas_queue_jobs WHERE repo_path = ? AND issue_id = ?
		ORDER BY created_at ASC`, strings.TrimSpace(repoPath), strings.TrimSpace(issueID))
	if err != nil {
		return nil, err
	}
	return scanQueueJobRows(rows)
}

// CoalesceOrEnqueueIssueJob atomically appends commentID into a queued job for
// (repoPath, issueID, agentProfileID), or enqueues a new job via fn when none exists.
func CoalesceOrEnqueueIssueJob(ctx context.Context, repoPath, issueID, agentProfileID,
	commentID string, enqueue func() (QueueJob, error)) (QueueJob, bool, error) {
	repoPath = strings.TrimSpace(repoPath)
	issueID = strings.TrimSpace(issueID)
	agentProfileID = strings.TrimSpace(agentProfileID)
	commentID = strings.TrimSpace(commentID)
	db, err := ensureDB(ctx)
	if err != nil {
		return QueueJob{}, false, err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return QueueJob{}, false, err
	}
	defer cleanup()
	var targetID string
	var coalescedRaw string
	if agentProfileID != "" {
		err = tx.QueryRowContext(ctx, `
			SELECT id, coalesced_comment_ids_json FROM canvas_queue_jobs
			WHERE status = 'queued' AND repo_path = ? AND issue_id = ? AND agent_profile_id = ?
			ORDER BY created_at ASC LIMIT 1`, repoPath, issueID, agentProfileID).Scan(&targetID, &coalescedRaw)
	} else {
		err = tx.QueryRowContext(ctx, `
			SELECT id, coalesced_comment_ids_json FROM canvas_queue_jobs
			WHERE status = 'queued' AND repo_path = ? AND issue_id = ?
			ORDER BY created_at ASC LIMIT 1`, repoPath, issueID).Scan(&targetID, &coalescedRaw)
	}
	if err == nil {
		job, cerr := coalesceIntoQueuedJob(ctx, tx, targetID, coalescedRaw, commentID)
		if cerr != nil {
			return QueueJob{}, false, cerr
		}
		if cerr := tx.Commit(); cerr != nil {
			return QueueJob{}, false, cerr
		}
		return job, true, nil
	}
	// No queued job: release tx before enqueue (which opens its own tx).
	cleanup()
	j, err := enqueue()
	if err != nil {
		return QueueJob{}, false, err
	}
	return j, false, nil
}

// coalesceIntoQueuedJob folds a comment into the queued job's coalesced list and
// re-reads the job so the caller can return it.
func coalesceIntoQueuedJob(
	ctx context.Context, tx *sql.Tx, targetID, coalescedRaw, commentID string,
) (QueueJob, error) {
	ids := decodeQueueDepsJSON(coalescedRaw)
	if commentID != "" && !slices.Contains(ids, commentID) {
		ids = append(ids, commentID)
	}
	if _, uerr := tx.ExecContext(ctx,
		`UPDATE canvas_queue_jobs SET coalesced_comment_ids_json = ?, updated_at = ? WHERE id = ?`,
		encodeQueueDepsJSON(ids), nowRFC3339(), targetID); uerr != nil {
		return QueueJob{}, uerr
	}
	return getQueueJobTx(ctx, tx, targetID)
}
