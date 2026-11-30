package issuestore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func (s *Store) Ready(ctx context.Context) ([]Issue, error) {
	q := `SELECT i.id, i.title, i.body, i.acceptance, i.status, i.priority, i.kind, i.assignee,
			i.parent_id, i.labels, i.reporter, i.created_at, i.updated_at, i.started_at, i.closed_at, 1 AS ready_flag
		FROM issues i
		WHERE ` + issueReadyWhere + `
		ORDER BY i.priority ASC, i.id ASC`
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Issue
	for rows.Next() {
		i, err := scanIssueWithReady(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	if out == nil {
		out = []Issue{}
	}
	return out, rows.Err()
}

func (s *Store) firstIncompleteBlocker(ctx context.Context, blockedID string) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `
		SELECT b.id FROM issue_deps d
		INNER JOIN issues b ON b.id = d.blocker_id
		WHERE d.blocked_id = ? AND d.kind = 'blocks' AND b.status <> 'done'
		ORDER BY b.id ASC
		LIMIT 1
	`, blockedID).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *Store) firstBlockerID(ctx context.Context, blockedID string) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `
		SELECT b.id FROM issue_deps d
		INNER JOIN issues b ON b.id = d.blocker_id
		WHERE d.blocked_id = ? AND d.kind = 'blocks'
		ORDER BY b.id ASC
		LIMIT 1
	`, blockedID).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *Store) ReclaimStaleActive(ctx context.Context, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = defaultStaleActive
	}
	cutoff := time.Now().UTC().Add(-ttl).Format(time.RFC3339)
	res, err := s.DB.ExecContext(ctx, `
		UPDATE issues SET status = 'open', assignee = NULL, updated_at = ?
		WHERE status = 'active' AND updated_at < ?
	`, nowRFC3339(), cutoff)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil
	}
	return s.Commit(ctx, "issue reclaim stale active")
}

func (s *Store) firstReadyID(ctx context.Context) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `
		SELECT i.id FROM issues i
		WHERE `+issueReadyWhere+`
		ORDER BY i.priority ASC, i.id ASC
		LIMIT 1
	`).Scan(&id)
	if err == sql.ErrNoRows {
		return "", ErrNoReady
	}
	return id, err
}

func (s *Store) ClaimNext(ctx context.Context, by string) (Issue, error) {
	_ = s.ReclaimStaleActive(ctx, defaultStaleActive)
	id, err := s.firstReadyID(ctx)
	if err != nil {
		return Issue{}, err
	}
	return s.Claim(ctx, id, by)
}

func (s *Store) Claim(ctx context.Context, id, by string) (Issue, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return s.ClaimNext(ctx, by)
	}
	if err := validateIssueID(id); err != nil {
		return Issue{}, err
	}
	by = strings.TrimSpace(by)
	if by == "" {
		by = "fabrik"
	}
	if err := validateAssignee(by); err != nil {
		return Issue{}, err
	}
	i, err := s.Get(ctx, id)
	if err != nil {
		return Issue{}, err
	}
	if i.Status != "open" && i.Status != "blocked" {
		return Issue{}, &ErrIssueStatus{ID: id, Status: i.Status}
	}
	if i.Kind == "epic" {
		return Issue{}, fmt.Errorf("fabrik: issue %s is an epic; break it into tasks to claim", id)
	}
	if !i.Ready {
		blocker, err := s.firstIncompleteBlocker(ctx, id)
		if err != nil {
			return Issue{}, err
		}
		if blocker == "" {
			blocker, err = s.firstBlockerID(ctx, id)
			if err != nil {
				return Issue{}, err
			}
		}
		if blocker == "" && i.Status == "blocked" {
			return Issue{}, &ErrIssueStatus{ID: id, Status: "blocked"}
		}
		return Issue{}, &ErrIssueBlocked{ID: id, BlockerID: blocker}
	}
	ts := nowRFC3339()
	started := ts
	if i.StartedAt != nil && *i.StartedAt != "" {
		started = *i.StartedAt
	}
	res, err := s.DB.ExecContext(ctx, `
		UPDATE issues SET status = 'active', assignee = ?, started_at = ?, updated_at = ?
		WHERE id = ? AND status = 'open'
	`, by, started, ts, id)
	if err != nil {
		return Issue{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Issue{}, &ErrClaimLost{ID: id}
	}
	if err := s.Commit(ctx, fmt.Sprintf("issue claim %s", id)); err != nil {
		return Issue{}, err
	}
	i.Status = "active"
	i.Assignee = &by
	i.StartedAt = &started
	i.UpdatedAt = ts
	i.Ready = false
	return i, nil
}

func (s *Store) Unclaim(ctx context.Context, id, by string, force bool) (Issue, error) {
	if err := validateIssueID(id); err != nil {
		return Issue{}, err
	}
	by = strings.TrimSpace(by)
	if by == "" {
		by = "fabrik"
	}
	i, err := s.Get(ctx, id)
	if err != nil {
		return Issue{}, err
	}
	if i.Status != "active" {
		return Issue{}, &ErrIssueStatus{ID: id, Status: i.Status}
	}
	if !force && i.Assignee != nil && *i.Assignee != by {
		return Issue{}, &ErrNotAssignee{ID: id, Assignee: *i.Assignee}
	}
	ts := nowRFC3339()
	res, err := s.DB.ExecContext(ctx, `
		UPDATE issues SET status = 'open', assignee = NULL, updated_at = ?
		WHERE id = ? AND status = 'active'
	`, ts, id)
	if err != nil {
		return Issue{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Issue{}, &ErrClaimLost{ID: id}
	}
	if err := s.Commit(ctx, fmt.Sprintf("issue unclaim %s", id)); err != nil {
		return Issue{}, err
	}
	return s.Get(ctx, id)
}

func (s *Store) allBlockersDone(ctx context.Context, blockedID string) (bool, error) {
	blocker, err := s.firstIncompleteBlocker(ctx, blockedID)
	if err != nil {
		return false, err
	}
	return blocker == "", nil
}

func (s *Store) unblockDependents(ctx context.Context, blockerID string, ts string) error {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT d.blocked_id FROM issue_deps d
		WHERE d.blocker_id = ? AND d.kind = 'blocks'
	`, blockerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var dependents []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		dependents = append(dependents, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, depID := range dependents {
		var status string
		if err := s.DB.QueryRowContext(ctx, `SELECT status FROM issues WHERE id = ?`, depID).Scan(&status); err != nil {
			return err
		}
		if status != "blocked" {
			continue
		}
		ok, err := s.allBlockersDone(ctx, depID)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if _, err = s.DB.ExecContext(ctx, `
			UPDATE issues SET status = 'open', started_at = NULL, updated_at = ? WHERE id = ?
		`, ts, depID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CloseIssue(ctx context.Context, id string, reason string) (CloseResult, error) {
	return s.CloseIssueBy(ctx, id, reason, "", false)
}

func (s *Store) CloseIssueBy(ctx context.Context, id, reason, by string, force bool) (CloseResult, error) {
	if err := validateIssueID(id); err != nil {
		return CloseResult{}, err
	}
	i, err := s.Get(ctx, id)
	if err != nil {
		return CloseResult{}, err
	}
	if i.Status == "done" {
		return CloseResult{}, &ErrIssueStatus{ID: id, Status: "done"}
	}
	return s.Transition(ctx, id, "done", by, reason, force)
}
