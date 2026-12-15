package issuestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *Store) Ready(ctx context.Context) ([]Issue, error) {
	q := `SELECT i.id, i.title, i.body, i.acceptance, i.status, i.priority, i.kind, i.assignee,
			i.parent_id, i.labels, i.reporter, i.created_at, i.updated_at, i.started_at, i.closed_at, 1 AS ready_flag,
			i.assignee_type, i.stage
		FROM issues i
		WHERE ` + issueReadyWhere + `
		ORDER BY i.priority ASC, i.id ASC`
	rows, err := s.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Issue
	for rows.Next() {
		i, serr := scanIssueWithReady(rows)
		if serr != nil {
			return nil, serr
		}
		out = append(out, i)
	}
	if out == nil {
		out = []Issue{}
	}
	return out, rows.Err()
}

func (s *Store) firstIncompleteBlocker(ctx context.Context, q dbtx, blockedID string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `
		SELECT b.id FROM issue_deps d
		INNER JOIN issues b ON b.id = d.blocker_id
		WHERE d.blocked_id = ? AND d.kind = 'blocks' AND b.status <> 'done'
		ORDER BY b.id ASC
		LIMIT 1
	`, blockedID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *Store) firstBlockerID(ctx context.Context, q dbtx, blockedID string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `
		SELECT b.id FROM issue_deps d
		INNER JOIN issues b ON b.id = d.blocker_id
		WHERE d.blocked_id = ? AND d.kind = 'blocks'
		ORDER BY b.id ASC
		LIMIT 1
	`, blockedID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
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
	_, err := s.DB.ExecContext(ctx, `
		UPDATE issues SET status = 'open', assignee = NULL, assignee_type = '',
			started_at = NULL, updated_at = ?
		WHERE status = 'active' AND updated_at < ?
	`, nowRFC3339(), cutoff)
	return err
}

func (s *Store) firstReadyID(ctx context.Context) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `
		SELECT i.id FROM issues i
		WHERE `+issueReadyWhere+`
		ORDER BY i.priority ASC, i.id ASC
		LIMIT 1
	`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoReady
	}
	return id, err
}

func (s *Store) ClaimNext(ctx context.Context, by string) (Issue, error) {
	if rerr := s.ReclaimStaleActive(ctx, defaultStaleActive); rerr != nil {
		return Issue{}, rerr
	}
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
	if verr := validateIssueID(id); verr != nil {
		return Issue{}, verr
	}
	by = strings.TrimSpace(by)
	if by == "" {
		by = "fabrik"
	}
	if aerr := validateAssignee(by); aerr != nil {
		return Issue{}, aerr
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
		return Issue{}, s.blockedErr(ctx, s.DB, id, i.Status)
	}
	ts := nowRFC3339()
	started := ts
	if i.StartedAt != nil && *i.StartedAt != "" {
		started = *i.StartedAt
	}
	assigneeVal, assigneeType := assigneeColumns(by, "")
	res, err := s.DB.ExecContext(ctx, `
		UPDATE issues SET status = 'active', assignee = ?, assignee_type = ?, started_at = ?, updated_at = ?
		WHERE id = ? AND status = 'open'
	`, assigneeVal, assigneeType, started, ts, id)
	if err != nil {
		return Issue{}, err
	}
	n, rerr := res.RowsAffected()
	if rerr != nil {
		return Issue{}, rerr
	}
	if n == 0 {
		return Issue{}, &ErrClaimLost{ID: id}
	}
	i.Status = "active"
	i.Assignee = &by
	i.AssigneeType = assigneeType
	i.StartedAt = &started
	i.UpdatedAt = ts
	i.Ready = false
	return i, nil
}

// blockedErr resolves why a not-ready issue cannot be claimed.
func (s *Store) blockedErr(ctx context.Context, q dbtx, id, status string) error {
	blocker, err := s.firstIncompleteBlocker(ctx, q, id)
	if err != nil {
		return err
	}
	if blocker == "" {
		var ferr error
		blocker, ferr = s.firstBlockerID(ctx, q, id)
		if ferr != nil {
			return ferr
		}
	}
	if blocker == "" && status == "blocked" {
		return &ErrIssueStatus{ID: id, Status: "blocked"}
	}
	return &ErrIssueBlocked{ID: id, BlockerID: blocker}
}

func (s *Store) Unclaim(ctx context.Context, id, by string, force bool) (Issue, error) {
	if verr := validateIssueID(id); verr != nil {
		return Issue{}, verr
	}
	by = strings.TrimSpace(by)
	if by == "" {
		by = "fabrik"
	}
	var out Issue
	txErr := s.withTx(ctx, func(tx *sql.Tx) error {
		i, err := s.getWith(ctx, tx, id)
		if err != nil {
			return err
		}
		if i.Status != "active" {
			return &ErrIssueStatus{ID: id, Status: i.Status}
		}
		if !force && i.Assignee != nil && *i.Assignee != by {
			return &ErrNotAssignee{ID: id, Assignee: *i.Assignee}
		}
		ts := nowRFC3339()
		res, xerr := tx.ExecContext(ctx, `
			UPDATE issues SET status = 'open', assignee = NULL, assignee_type = '',
				started_at = NULL, updated_at = ?
			WHERE id = ? AND status = 'active'
		`, ts, id)
		if xerr != nil {
			return xerr
		}
		n, rerr := res.RowsAffected()
		if rerr != nil {
			return rerr
		}
		if n == 0 {
			return &ErrClaimLost{ID: id}
		}
		updated, uerr := s.getWith(ctx, tx, id)
		if uerr != nil {
			return uerr
		}
		out = updated
		return nil
	})
	if txErr != nil {
		return Issue{}, txErr
	}
	return out, nil
}

func (s *Store) allBlockersDone(ctx context.Context, q dbtx, blockedID string) (bool, error) {
	blocker, err := s.firstIncompleteBlocker(ctx, q, blockedID)
	if err != nil {
		return false, err
	}
	return blocker == "", nil
}

func (s *Store) unblockDependents(ctx context.Context, q dbtx, blockerID string, ts string) error {
	rows, err := q.QueryContext(ctx, `
		SELECT d.blocked_id FROM issue_deps d
		WHERE d.blocker_id = ? AND d.kind = 'blocks'
	`, blockerID)
	if err != nil {
		return err
	}
	var dependents []string
	for rows.Next() {
		var id string
		if serr := rows.Scan(&id); serr != nil {
			closeQuiet(rows)
			return serr
		}
		dependents = append(dependents, id)
	}
	if rerr := rows.Err(); rerr != nil {
		closeQuiet(rows)
		return rerr
	}
	closeQuiet(rows)
	for _, depID := range dependents {
		var status string
		if qerr := q.QueryRowContext(ctx, `SELECT status FROM issues WHERE id = ?`, depID).Scan(&status); qerr != nil {
			return qerr
		}
		if status != "blocked" {
			continue
		}
		ok, derr := s.allBlockersDone(ctx, q, depID)
		if derr != nil {
			return derr
		}
		if !ok {
			continue
		}
		if _, err = q.ExecContext(ctx, `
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
	reason = strings.TrimSpace(reason)
	if err := validateCloseReason(reason); err != nil {
		return CloseResult{}, err
	}
	by = strings.TrimSpace(by)
	if err := validateAssignee(by); err != nil {
		return CloseResult{}, err
	}
	return s.transition(ctx, id, "done", by, reason, force, true)
}
