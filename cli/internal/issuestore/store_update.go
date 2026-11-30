package issuestore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func (s *Store) insertNoteTx(ctx context.Context, issueID, body, ts string) (string, error) {
	noteID, err := store.NewHashID("n-")
	if err != nil {
		return "", err
	}
	seq, err := s.nextSeq(ctx)
	if err != nil {
		return "", err
	}
	if _, err = s.DB.ExecContext(ctx, `
		INSERT INTO issue_notes (id, issue_id, body, created_at, seq) VALUES (?, ?, ?, ?, ?)
	`, noteID, issueID, body, ts, seq); err != nil {
		return "", err
	}
	return noteID, nil
}

func (s *Store) checkAssigneeGuard(i Issue, by string, force bool) error {
	if i.Status != "active" || by == "" || force {
		return nil
	}
	if i.Assignee == nil || *i.Assignee != by {
		assignee := ""
		if i.Assignee != nil {
			assignee = *i.Assignee
		}
		return &ErrNotAssignee{ID: i.ID, Assignee: assignee}
	}
	return nil
}

// Transition moves an issue to targetStatus, updating lifecycle timestamps,
// optional audit note, and downstream blocker unblocking on done.
func (s *Store) Transition(ctx context.Context, id, targetStatus, by, note string, force bool) (CloseResult, error) {
	if err := validateIssueID(id); err != nil {
		return CloseResult{}, err
	}
	targetStatus = strings.TrimSpace(targetStatus)
	if err := validateStatus(targetStatus); err != nil {
		return CloseResult{}, err
	}
	note = strings.TrimSpace(note)
	if err := validateCloseReason(note); err != nil {
		return CloseResult{}, err
	}
	by = strings.TrimSpace(by)
	if err := validateAssignee(by); err != nil {
		return CloseResult{}, err
	}

	i, err := s.Get(ctx, id)
	if err != nil {
		return CloseResult{}, err
	}
	if err := s.checkAssigneeGuard(i, by, force); err != nil {
		return CloseResult{}, err
	}

	ts := nowRFC3339()
	noteID := ""
	if note != "" {
		noteID, err = s.insertNoteTx(ctx, id, note, ts)
		if err != nil {
			return CloseResult{}, err
		}
	}

	started := sql.NullString{}
	if i.StartedAt != nil && *i.StartedAt != "" {
		started = sql.NullString{String: *i.StartedAt, Valid: true}
	}
	if targetStatus == "active" && !started.Valid {
		started = sql.NullString{String: ts, Valid: true}
	}

	assignee := sql.NullString{}
	if i.Assignee != nil && *i.Assignee != "" {
		assignee = sql.NullString{String: *i.Assignee, Valid: true}
	}
	if targetStatus == "active" && !assignee.Valid && by != "" {
		assignee = sql.NullString{String: by, Valid: true}
	}

	closed := sql.NullString{}
	if IsTerminalStatus(targetStatus) {
		if i.ClosedAt != nil && *i.ClosedAt != "" && i.Status == targetStatus {
			closed = sql.NullString{String: *i.ClosedAt, Valid: true}
		} else {
			closed = sql.NullString{String: ts, Valid: true}
		}
	}

	if _, err = s.DB.ExecContext(ctx, `
		UPDATE issues
		SET status = ?, assignee = ?, started_at = ?, closed_at = ?, updated_at = ?
		WHERE id = ?
	`, targetStatus, assignee, started, closed, ts, id); err != nil {
		return CloseResult{}, err
	}

	if targetStatus == "done" {
		if err := s.unblockDependents(ctx, id, ts); err != nil {
			return CloseResult{}, err
		}
	}
	if err := s.Commit(ctx, fmt.Sprintf("issue transition %s %s", id, targetStatus)); err != nil {
		return CloseResult{}, err
	}
	updated, err := s.Get(ctx, id)
	if err != nil {
		return CloseResult{}, err
	}
	return CloseResult{Issue: updated, NoteID: noteID}, nil
}

func (s *Store) parentWouldCycle(ctx context.Context, childID, parentID string) error {
	if childID == parentID {
		return fmt.Errorf("fabrik: issue %s cannot be its own parent", childID)
	}
	seen := map[string]bool{childID: true}
	cur := parentID
	for cur != "" {
		if seen[cur] {
			return fmt.Errorf("fabrik: parent hierarchy would cycle at %s", cur)
		}
		seen[cur] = true
		var next sql.NullString
		err := s.DB.QueryRowContext(ctx, `SELECT parent_id FROM issues WHERE id = ?`, cur).Scan(&next)
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		cur = next.String
	}
	return nil
}

// Update applies partial edits to an existing issue.
func (s *Store) Update(ctx context.Context, id string, in UpdateInput) (Issue, error) {
	if err := validateIssueID(id); err != nil {
		return Issue{}, err
	}
	cur, err := s.Get(ctx, id)
	if err != nil {
		return Issue{}, err
	}

	title := cur.Title
	if in.Title != nil {
		title, err = validateTitle(*in.Title)
		if err != nil {
			return Issue{}, err
		}
	}
	body := cur.Body
	if in.Body != nil {
		body = *in.Body
	}
	acceptance := cur.Acceptance
	if in.Acceptance != nil {
		acceptance = *in.Acceptance
	}
	priority := cur.Priority
	if in.Priority != nil {
		if err := validatePriority(*in.Priority); err != nil {
			return Issue{}, err
		}
		priority = *in.Priority
	}
	kind := cur.Kind
	if in.Kind != nil {
		k := strings.TrimSpace(*in.Kind)
		if err := validateKind(k); err != nil {
			return Issue{}, err
		}
		kind = k
	}

	parent := sql.NullString{}
	if cur.ParentID != nil && *cur.ParentID != "" {
		parent = sql.NullString{String: *cur.ParentID, Valid: true}
	}
	if in.ClearParent {
		parent = sql.NullString{}
	} else if in.ParentID != nil {
		p := strings.TrimSpace(*in.ParentID)
		if p == "" {
			parent = sql.NullString{}
		} else {
			if err := validateIssueID(p); err != nil {
				return Issue{}, err
			}
			if _, err := s.Get(ctx, p); err != nil {
				return Issue{}, err
			}
			if err := s.parentWouldCycle(ctx, id, p); err != nil {
				return Issue{}, err
			}
			parent = sql.NullString{String: p, Valid: true}
		}
	}

	labels := cur.Labels
	if in.Labels != nil {
		labels, err = NormalizeLabels(*in.Labels)
		if err != nil {
			return Issue{}, err
		}
	}

	assignee := sql.NullString{}
	if cur.Assignee != nil && *cur.Assignee != "" {
		assignee = sql.NullString{String: *cur.Assignee, Valid: true}
	}
	if in.ClearAssignee {
		assignee = sql.NullString{}
	} else if in.Assignee != nil {
		a := strings.TrimSpace(*in.Assignee)
		if err := validateAssignee(a); err != nil {
			return Issue{}, err
		}
		if a == "" {
			assignee = sql.NullString{}
		} else {
			assignee = sql.NullString{String: a, Valid: true}
		}
	}

	reporter := sql.NullString{}
	if cur.Reporter != nil && *cur.Reporter != "" {
		reporter = sql.NullString{String: *cur.Reporter, Valid: true}
	}
	if in.Reporter != nil {
		r := strings.TrimSpace(*in.Reporter)
		if utf8.RuneCountInString(r) > 128 {
			return Issue{}, fmt.Errorf("fabrik: reporter is too long")
		}
		if r == "" {
			reporter = sql.NullString{}
		} else {
			reporter = sql.NullString{String: r, Valid: true}
		}
	}

	ts := nowRFC3339()
	if _, err := s.DB.ExecContext(ctx, `
		UPDATE issues
		SET title = ?, body = ?, acceptance = ?, priority = ?, kind = ?,
			parent_id = ?, labels = ?, assignee = ?, reporter = ?, updated_at = ?
		WHERE id = ?
	`, title, body, acceptance, priority, kind, parent, encodeLabelsJSON(labels), assignee, reporter, ts, id); err != nil {
		return Issue{}, err
	}

	if in.Status != nil && strings.TrimSpace(*in.Status) != "" && strings.TrimSpace(*in.Status) != cur.Status {
		if _, err := s.Transition(ctx, id, *in.Status, in.By, "", in.Force); err != nil {
			return Issue{}, err
		}
	} else {
		if err := s.Commit(ctx, fmt.Sprintf("issue update %s", id)); err != nil {
			return Issue{}, err
		}
	}
	return s.Get(ctx, id)
}
