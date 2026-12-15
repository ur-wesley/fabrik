package issuestore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func nullableStr(ns sql.NullString) *string {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	return &ns.String
}

func parseLabelsJSON(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" || raw == "null" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil || len(out) == 0 {
		return nil
	}
	return out
}

func encodeLabelsJSON(labels []string) string {
	if len(labels) == 0 {
		return "[]"
	}
	b, err := json.Marshal(labels)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func scanIssue(row interface{ Scan(...any) error }, ready bool) (Issue, error) {
	var i Issue
	var assignee, parentID, reporter, started, closed sql.NullString
	var labelsRaw string
	var assigneeType sql.NullString
	var stage sql.NullInt64
	err := row.Scan(
		&i.ID, &i.Title, &i.Body, &i.Acceptance, &i.Status, &i.Priority, &i.Kind,
		&assignee, &parentID, &labelsRaw, &reporter, &i.CreatedAt, &i.UpdatedAt, &started, &closed,
		&assigneeType, &stage,
	)
	if err != nil {
		return Issue{}, err
	}
	i.Assignee = nullableStr(assignee)
	i.ParentID = nullableStr(parentID)
	i.Labels = parseLabelsJSON(labelsRaw)
	i.Reporter = nullableStr(reporter)
	i.StartedAt = nullableStr(started)
	i.ClosedAt = nullableStr(closed)
	i.AssigneeType = strings.TrimSpace(assigneeType.String)
	if stage.Valid {
		i.Stage = int(stage.Int64)
	}
	i.Ready = ready
	return i, nil
}

func scanIssueWithReady(row interface{ Scan(...any) error }) (Issue, error) {
	var i Issue
	var assignee, parentID, reporter, started, closed sql.NullString
	var labelsRaw string
	var assigneeType sql.NullString
	var stage sql.NullInt64
	var ready int
	err := row.Scan(
		&i.ID, &i.Title, &i.Body, &i.Acceptance, &i.Status, &i.Priority, &i.Kind,
		&assignee, &parentID, &labelsRaw, &reporter, &i.CreatedAt, &i.UpdatedAt, &started, &closed, &ready,
		&assigneeType, &stage,
	)
	if err != nil {
		return Issue{}, err
	}
	i.Assignee = nullableStr(assignee)
	i.ParentID = nullableStr(parentID)
	i.Labels = parseLabelsJSON(labelsRaw)
	i.Reporter = nullableStr(reporter)
	i.StartedAt = nullableStr(started)
	i.ClosedAt = nullableStr(closed)
	i.AssigneeType = strings.TrimSpace(assigneeType.String)
	if stage.Valid {
		i.Stage = int(stage.Int64)
	}
	i.Ready = ready != 0
	return i, nil
}

const issueReadySQL = `CASE WHEN i.status = 'open' AND i.kind <> 'epic' AND NOT EXISTS (
	SELECT 1 FROM issue_deps d
	INNER JOIN issues b ON b.id = d.blocker_id
	WHERE d.blocked_id = i.id AND d.kind = 'blocks' AND b.status <> 'done'
) THEN 1 ELSE 0 END`

const issueReadyWhere = `i.status = 'open' AND i.kind <> 'epic' AND NOT EXISTS (
	SELECT 1 FROM issue_deps d
	INNER JOIN issues b ON b.id = d.blocker_id
	WHERE d.blocked_id = i.id AND d.kind = 'blocks' AND b.status <> 'done'
)`

const defaultStaleActive = 6 * time.Hour

func (s *Store) computeReady(ctx context.Context, q dbtx, id, status, kind string) (bool, error) {
	if status != "open" || kind == "epic" {
		return false, nil
	}
	var n int
	err := q.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM issue_deps d
		INNER JOIN issues b ON b.id = d.blocker_id
		WHERE d.blocked_id = ? AND d.kind = 'blocks' AND b.status <> 'done'
	`, id).Scan(&n)
	if err != nil {
		return false, err
	}
	return n == 0, nil
}

func (s *Store) enrichReady(ctx context.Context, q dbtx, i Issue) (Issue, error) {
	r, err := s.computeReady(ctx, q, i.ID, i.Status, i.Kind)
	if err != nil {
		return Issue{}, err
	}
	i.Ready = r
	return i, nil
}

// nextSeq allocates the next issue_notes.seq value.
func (s *Store) nextSeq(ctx context.Context, q dbtx) (int64, error) {
	var n sql.NullInt64
	if err := q.QueryRowContext(ctx, `SELECT MAX(seq) FROM issue_notes`).Scan(&n); err != nil {
		return 0, err
	}
	if !n.Valid {
		return 1, nil
	}
	return n.Int64 + 1, nil
}

func (s *Store) List(ctx context.Context, statusFilter string) ([]Issue, error) {
	return s.ListFiltered(ctx, ListFilter{Status: statusFilter})
}

// ListFiltered returns issues matching all non-empty fields of f.
func (s *Store) ListFiltered(ctx context.Context, f ListFilter) ([]Issue, error) {
	q := `SELECT i.id, i.title, i.body, i.acceptance, i.status, i.priority, i.kind, i.assignee,
			i.parent_id, i.labels, i.reporter, i.created_at, i.updated_at, i.started_at, i.closed_at, ` +
		issueReadySQL + ` AS ready_flag, i.assignee_type, i.stage
		FROM issues i`
	var clauses []string
	var args []any
	if f.Status != "" {
		clauses = append(clauses, `i.status = ?`)
		args = append(args, f.Status)
	}
	if f.Kind != "" {
		clauses = append(clauses, `i.kind = ?`)
		args = append(args, f.Kind)
	}
	if f.ParentID != "" {
		clauses = append(clauses, `i.parent_id = ?`)
		args = append(args, f.ParentID)
	}
	if f.Assignee != "" {
		clauses = append(clauses, `i.assignee = ?`)
		args = append(args, f.Assignee)
	}
	switch f.Tier {
	case "human":
		clauses = append(clauses, `i.kind IN ('epic', 'feature', 'bug')`)
	case "agent":
		clauses = append(clauses, `i.kind IN ('task', 'chore')`)
	}
	if len(clauses) > 0 {
		//nolint:gosec // G202: clauses are fixed literals; values stay in `?` parameters.
		q += ` WHERE ` + strings.Join(clauses, ` AND `)
	}
	q += ` ORDER BY i.priority ASC, i.id ASC`

	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)

	wantLabel := strings.ToLower(strings.TrimSpace(f.Label))
	var out []Issue
	for rows.Next() {
		i, serr := scanIssueWithReady(rows)
		if serr != nil {
			return nil, serr
		}
		if wantLabel != "" && !hasLabel(i.Labels, wantLabel) {
			continue
		}
		out = append(out, i)
	}
	if out == nil {
		out = []Issue{}
	}
	return out, rows.Err()
}

func hasLabel(labels []string, target string) bool {
	for _, l := range labels {
		if strings.EqualFold(l, target) {
			return true
		}
	}
	return false
}

func (s *Store) Create(ctx context.Context, in CreateInput) (Issue, error) {
	if err := normalizeCreateInput(&in); err != nil {
		return Issue{}, err
	}
	id, err := store.NewHashID("f-")
	if err != nil {
		return Issue{}, err
	}
	if in.RequestKey != "" {
		digest := sha256.Sum256([]byte("issue:" + in.RequestKey))
		id = fmt.Sprintf("f-%x", digest[:10])
	}

	var out Issue
	txErr := s.withTx(ctx, func(tx *sql.Tx) error {
		var parentPtr, reporterPtr *string
		var parentVal, reporterVal sql.NullString
		if in.ParentID != "" {
			if _, gerr := s.getWith(ctx, tx, in.ParentID); gerr != nil {
				if errors.Is(gerr, ErrNotFound) {
					return &ErrParentNotFound{ID: in.ParentID}
				}
				return gerr
			}
			p := in.ParentID
			parentPtr = &p
			parentVal = sql.NullString{String: p, Valid: true}
		}
		if in.Reporter != "" {
			r := in.Reporter
			reporterPtr = &r
			reporterVal = sql.NullString{String: r, Valid: true}
		}

		ts := nowRFC3339()
		priority := *in.Priority
		labelsJSON := encodeLabelsJSON(in.Labels)
		var closedAt *string
		var closedVal sql.NullString
		if IsTerminalStatus(in.Status) {
			closedAt = &ts
			closedVal = sql.NullString{String: ts, Valid: true}
		}
		var startedAt *string
		var startedVal sql.NullString
		if in.Status == "active" {
			startedAt = &ts
			startedVal = sql.NullString{String: ts, Valid: true}
		}
		assigneeVal, assigneeType := assigneeColumns(in.Assignee, in.AssigneeType)
		var assigneePtr *string
		if assigneeVal.Valid {
			a := assigneeVal.String
			assigneePtr = &a
		}

		res, xerr := tx.ExecContext(ctx, `
			INSERT INTO issues (id, title, body, acceptance, status, priority, kind,
				parent_id, labels, reporter, created_at, updated_at, started_at, closed_at,
				assignee, assignee_type, stage)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO NOTHING
		`, id, in.Title, in.Body, in.Acceptance, in.Status, priority, in.Kind,
			parentVal, labelsJSON, reporterVal, ts, ts, startedVal, closedVal,
			assigneeVal, assigneeType, in.Stage)
		if xerr != nil {
			return xerr
		}
		n, rerr := res.RowsAffected()
		if rerr != nil {
			return rerr
		}
		if n == 0 {
			if in.RequestKey == "" {
				return fmt.Errorf("issue ID collision: %s", id)
			}
			existing, gerr := s.getWith(ctx, tx, id)
			if gerr != nil {
				return gerr
			}
			if existing.Title != in.Title || existing.Kind != in.Kind {
				return &ErrRequestKeyConflict{Key: in.RequestKey, ID: id}
			}
			out = existing
			return nil
		}
		out = Issue{
			ID: id, Title: in.Title, Body: in.Body, Acceptance: in.Acceptance,
			Status: in.Status, Priority: priority, Kind: in.Kind,
			ParentID: parentPtr, Labels: in.Labels, Reporter: reporterPtr,
			Assignee: assigneePtr, AssigneeType: assigneeType, Stage: in.Stage,
			CreatedAt: ts, UpdatedAt: ts, StartedAt: startedAt, ClosedAt: closedAt,
			Ready: in.Status == "open" && in.Kind != "epic",
		}
		return nil
	})
	if txErr != nil {
		return Issue{}, txErr
	}
	return out, nil
}

func (s *Store) getWith(ctx context.Context, q dbtx, id string) (Issue, error) {
	row := q.QueryRowContext(ctx, `
		SELECT id, title, body, acceptance, status, priority, kind, assignee,
			parent_id, labels, reporter, created_at, updated_at, started_at, closed_at,
			assignee_type, stage
		FROM issues WHERE id = ?
	`, id)
	i, err := scanIssue(row, false)
	if errors.Is(err, sql.ErrNoRows) {
		return Issue{}, ErrNotFound
	}
	if err != nil {
		return Issue{}, err
	}
	return s.enrichReady(ctx, q, i)
}

func (s *Store) Get(ctx context.Context, id string) (Issue, error) {
	return s.getWith(ctx, s.DB, id)
}

func (s *Store) Show(ctx context.Context, id string) (Issue, error) {
	i, err := s.Get(ctx, id)
	if err != nil {
		return Issue{}, err
	}
	blockers, err := s.loadBlockers(ctx, s.DB, id)
	if err != nil {
		return Issue{}, err
	}
	blocking, err := s.loadBlocking(ctx, s.DB, id)
	if err != nil {
		return Issue{}, err
	}
	children, err := s.loadChildren(ctx, s.DB, id)
	if err != nil {
		return Issue{}, err
	}
	notes, err := s.loadNotes(ctx, s.DB, id)
	if err != nil {
		return Issue{}, err
	}
	comments, err := s.listComments(ctx, s.DB, id)
	if err != nil {
		return Issue{}, err
	}
	i.Blockers = blockers
	i.Blocking = blocking
	i.Children = children
	i.Notes = notes
	i.Comments = comments
	return i, nil
}

func (s *Store) loadRefs(ctx context.Context, q dbtx, query, id string) ([]IssueRef, error) {
	rows, err := q.QueryContext(ctx, query, id)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []IssueRef
	for rows.Next() {
		var r IssueRef
		if serr := rows.Scan(&r.ID, &r.Title, &r.Status, &r.Priority, &r.Kind, &r.DepKind); serr != nil {
			return nil, serr
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) loadBlockers(ctx context.Context, q dbtx, id string) ([]IssueRef, error) {
	return s.loadRefs(ctx, q, `
		SELECT i.id, i.title, i.status, i.priority, i.kind, d.kind
		FROM issue_deps d
		INNER JOIN issues i ON i.id = d.blocker_id
		WHERE d.blocked_id = ?
		ORDER BY i.id ASC
	`, id)
}

func (s *Store) loadBlocking(ctx context.Context, q dbtx, id string) ([]IssueRef, error) {
	return s.loadRefs(ctx, q, `
		SELECT i.id, i.title, i.status, i.priority, i.kind, d.kind
		FROM issue_deps d
		INNER JOIN issues i ON i.id = d.blocked_id
		WHERE d.blocker_id = ?
		ORDER BY i.id ASC
	`, id)
}

func (s *Store) loadChildren(ctx context.Context, q dbtx, id string) ([]IssueRef, error) {
	return s.loadRefs(ctx, q, `
		SELECT id, title, status, priority, kind, ''
		FROM issues
		WHERE parent_id = ?
		ORDER BY priority ASC, id ASC
	`, id)
}

func (s *Store) loadNotes(ctx context.Context, q dbtx, id string) ([]Note, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, body, created_at FROM issue_notes
		WHERE issue_id = ?
		ORDER BY created_at ASC, seq ASC
	`, id)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Note
	for rows.Next() {
		var n Note
		if serr := rows.Scan(&n.ID, &n.Body, &n.CreatedAt); serr != nil {
			return nil, serr
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// IssueNotes returns the notes of one issue in display order.
func (s *Store) IssueNotes(ctx context.Context, issueID string) ([]Note, error) {
	return s.loadNotes(ctx, s.DB, issueID)
}

// IssueDeps returns every dependency edge with its kind.
func (s *Store) IssueDeps(ctx context.Context) ([]Dep, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT blocker_id, blocked_id, kind FROM issue_deps
		ORDER BY blocked_id ASC, blocker_id ASC, kind ASC
	`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Dep
	for rows.Next() {
		var d Dep
		if serr := rows.Scan(&d.BlockerID, &d.BlockedID, &d.Kind); serr != nil {
			return nil, serr
		}
		out = append(out, d)
	}
	if out == nil {
		out = []Dep{}
	}
	return out, rows.Err()
}

// CountIssues returns counts of unfinished (not done/cancelled) and finished issues.
func (s *Store) CountIssues(ctx context.Context) (unfinished, done int, err error) {
	err = s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM issues WHERE status NOT IN ('done', 'cancelled')`).Scan(&unfinished)
	if err != nil {
		return 0, 0, err
	}
	err = s.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM issues WHERE status IN ('done', 'cancelled')`).Scan(&done)
	return unfinished, done, err
}
