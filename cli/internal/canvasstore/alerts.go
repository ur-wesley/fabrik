package canvasstore

import (
	"context"
	"strings"
	"time"
)

// NowKey returns the current UTC time in tokenUsageTimeLayout.
func NowKey() string {
	return time.Now().UTC().Format(tokenUsageTimeLayout)
}

// ListFailedJobsForAlerts returns recent failed queue jobs for the Next inbox.
func ListFailedJobsForAlerts(ctx context.Context, repoPath, since string) ([]QueueJob, error) {
	db, err := OpenReadOnly(ctx)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []QueueJob{}, nil
	}
	defer releaseDB(db)
	repoPath = strings.TrimSpace(repoPath)
	var query string
	var args []any
	if repoPath != "" {
		query = `SELECT ` + queueJobSelectCols +
			` FROM canvas_queue_jobs WHERE status = 'failed' AND repo_path = ? ORDER BY created_at DESC LIMIT 100`
		args = []any{repoPath}
	} else {
		query = `SELECT ` + queueJobSelectCols +
			` FROM canvas_queue_jobs WHERE status = 'failed' ORDER BY created_at DESC LIMIT 100`
	}
	rws, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return []QueueJob{}, nil
	}
	jobs, err := scanQueueJobRows(rws)
	if err != nil {
		return []QueueJob{}, nil
	}
	var out []QueueJob
	for _, j := range jobs {
		if since != "" && strings.TrimSpace(j.CreatedAt) < since {
			continue
		}
		out = append(out, j)
	}
	if out == nil {
		out = []QueueJob{}
	}
	return out, nil
}

// ListRecentEscalations returns recent escalated squad activity rows.
func ListRecentEscalations(ctx context.Context, repoPath, since string) ([]SquadActivity, error) {
	db, err := OpenReadOnly(ctx)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []SquadActivity{}, nil
	}
	defer releaseDB(db)
	repoPath = strings.TrimSpace(repoPath)
	var query string
	var args []any
	if repoPath != "" {
		query = `SELECT id, squad_id, issue_id, repo_path, run_id, verdict, reason,
			from_member_id, to_member_id, round, created_at
			FROM canvas_squad_activity WHERE verdict = 'escalated' AND repo_path = ? ORDER BY created_at DESC LIMIT 100`
		args = []any{repoPath}
	} else {
		query = `SELECT id, squad_id, issue_id, repo_path, run_id, verdict, reason,
			from_member_id, to_member_id, round, created_at
			FROM canvas_squad_activity WHERE verdict = 'escalated' ORDER BY created_at DESC LIMIT 100`
	}
	rws, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return []SquadActivity{}, nil
		}
		return nil, err
	}
	defer closeQuiet(rws)
	var out []SquadActivity
	for rws.Next() {
		var a SquadActivity
		if serr := rws.Scan(&a.ID, &a.SquadID, &a.IssueID, &a.RepoPath, &a.RunID, &a.Verdict, &a.Reason,
			&a.FromMemberID, &a.ToMemberID, &a.Round, &a.CreatedAt); serr != nil {
			return nil, serr
		}
		if since != "" && strings.TrimSpace(a.CreatedAt) < since {
			continue
		}
		out = append(out, a)
	}
	if out == nil {
		out = []SquadActivity{}
	}
	return out, rws.Err()
}
