package issuestore

import (
	"context"
	"database/sql"
	"errors"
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

// parseTransitionInput trims and validates the Transition arguments.
func parseTransitionInput(id, targetStatus, note, by string) (string, string, string, error) {
	if verr := validateIssueID(id); verr != nil {
		return "", "", "", verr
	}
	targetStatus = strings.TrimSpace(targetStatus)
	if serr := validateStatus(targetStatus); serr != nil {
		return "", "", "", serr
	}
	note = strings.TrimSpace(note)
	if nerr := validateCloseReason(note); nerr != nil {
		return "", "", "", nerr
	}
	by = strings.TrimSpace(by)
	if aerr := validateAssignee(by); aerr != nil {
		return "", "", "", aerr
	}
	return targetStatus, note, by, nil
}

// transitionNoteID inserts the audit note for a transition, if any.
func (s *Store) transitionNoteID(ctx context.Context, issueID, note, ts string) (string, error) {
	if note == "" {
		return "", nil
	}
	return s.insertNoteTx(ctx, issueID, note, ts)
}

// transitionStamps derives the lifecycle columns for a status transition.
func transitionStamps(cur Issue, targetStatus, by, ts string) (started, assignee, closed sql.NullString) {
	if cur.StartedAt != nil && *cur.StartedAt != "" {
		started = sql.NullString{String: *cur.StartedAt, Valid: true}
	}
	if targetStatus == "active" && !started.Valid {
		started = sql.NullString{String: ts, Valid: true}
	}
	if cur.Assignee != nil && *cur.Assignee != "" {
		assignee = sql.NullString{String: *cur.Assignee, Valid: true}
	}
	if targetStatus == "active" && !assignee.Valid && by != "" {
		assignee = sql.NullString{String: by, Valid: true}
	}
	if IsTerminalStatus(targetStatus) {
		closed = sql.NullString{String: ts, Valid: true}
		if cur.ClosedAt != nil && *cur.ClosedAt != "" && cur.Status == targetStatus {
			closed = sql.NullString{String: *cur.ClosedAt, Valid: true}
		}
	}
	return started, assignee, closed
}

func (s *Store) execTransition(
	ctx context.Context,
	id, targetStatus string,
	started, assignee, closed sql.NullString,
	ts string,
) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE issues
		SET status = ?, assignee = ?, started_at = ?, closed_at = ?, updated_at = ?
		WHERE id = ?
	`, targetStatus, assignee, started, closed, ts, id)
	return err
}

// Transition moves an issue to targetStatus, updating lifecycle timestamps,
// optional audit note, and downstream blocker unblocking on done.
func (s *Store) Transition(ctx context.Context, id, targetStatus, by, note string, force bool) (CloseResult, error) {
	targetStatus, note, by, terr := parseTransitionInput(id, targetStatus, note, by)
	if terr != nil {
		return CloseResult{}, terr
	}

	i, err := s.Get(ctx, id)
	if err != nil {
		return CloseResult{}, err
	}
	if gerr := s.checkAssigneeGuard(i, by, force); gerr != nil {
		return CloseResult{}, gerr
	}

	ts := nowRFC3339()
	noteID, nerr := s.transitionNoteID(ctx, id, note, ts)
	if nerr != nil {
		return CloseResult{}, nerr
	}

	started, assignee, closed := transitionStamps(i, targetStatus, by, ts)
	if eerr := s.execTransition(ctx, id, targetStatus, started, assignee, closed, ts); eerr != nil {
		return CloseResult{}, eerr
	}

	if targetStatus == "done" {
		if uerr := s.unblockDependents(ctx, id, ts); uerr != nil {
			return CloseResult{}, uerr
		}
	}
	if cerr := s.Commit(ctx, fmt.Sprintf("issue transition %s %s", id, targetStatus)); cerr != nil {
		return CloseResult{}, cerr
	}
	updated, uerr := s.Get(ctx, id)
	if uerr != nil {
		return CloseResult{}, uerr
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
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		cur = next.String
	}
	return nil
}

// optNull maps an optional string to its nullable column value.
func optNull(v *string) sql.NullString {
	if v != nil && *v != "" {
		return sql.NullString{String: *v, Valid: true}
	}
	return sql.NullString{}
}

func resolveUpdateTitle(cur Issue, in UpdateInput) (string, error) {
	if in.Title == nil {
		return cur.Title, nil
	}
	return validateTitle(*in.Title)
}

func resolveUpdatePriority(cur Issue, in UpdateInput) (int, error) {
	if in.Priority == nil {
		return cur.Priority, nil
	}
	if perr := validatePriority(*in.Priority); perr != nil {
		return 0, perr
	}
	return *in.Priority, nil
}

func resolveUpdateKind(cur Issue, in UpdateInput) (string, error) {
	if in.Kind == nil {
		return cur.Kind, nil
	}
	k := strings.TrimSpace(*in.Kind)
	if kerr := validateKind(k); kerr != nil {
		return "", kerr
	}
	return k, nil
}

func (s *Store) resolveUpdateParent(ctx context.Context, id string, cur Issue, in UpdateInput) (sql.NullString, error) {
	if in.ClearParent {
		return sql.NullString{}, nil
	}
	if in.ParentID == nil {
		return optNull(cur.ParentID), nil
	}
	p := strings.TrimSpace(*in.ParentID)
	if p == "" {
		return sql.NullString{}, nil
	}
	if verr := validateIssueID(p); verr != nil {
		return sql.NullString{}, verr
	}
	if _, gerr := s.Get(ctx, p); gerr != nil {
		return sql.NullString{}, gerr
	}
	if cerr := s.parentWouldCycle(ctx, id, p); cerr != nil {
		return sql.NullString{}, cerr
	}
	return sql.NullString{String: p, Valid: true}, nil
}

func resolveUpdateLabels(cur Issue, in UpdateInput) ([]string, error) {
	if in.Labels == nil {
		return cur.Labels, nil
	}
	return NormalizeLabels(*in.Labels)
}

func resolveUpdateAssignee(cur Issue, in UpdateInput) (sql.NullString, error) {
	if in.ClearAssignee {
		return sql.NullString{}, nil
	}
	if in.Assignee == nil {
		return optNull(cur.Assignee), nil
	}
	a := strings.TrimSpace(*in.Assignee)
	if aerr := validateAssignee(a); aerr != nil {
		return sql.NullString{}, aerr
	}
	return optNull(&a), nil
}

func resolveUpdateReporter(cur Issue, in UpdateInput) (sql.NullString, error) {
	if in.Reporter == nil {
		return optNull(cur.Reporter), nil
	}
	r := strings.TrimSpace(*in.Reporter)
	if utf8.RuneCountInString(r) > 128 {
		return sql.NullString{}, fmt.Errorf("fabrik: reporter is too long")
	}
	return optNull(&r), nil
}

func (s *Store) applyUpdateStatus(ctx context.Context, id string, cur Issue, in UpdateInput) error {
	if in.Status == nil || strings.TrimSpace(*in.Status) == "" ||
		strings.TrimSpace(*in.Status) == cur.Status {
		return s.Commit(ctx, fmt.Sprintf("issue update %s", id))
	}
	_, err := s.Transition(ctx, id, *in.Status, in.By, "", in.Force)
	return err
}

// Update applies partial edits to an existing issue.
func (s *Store) Update(ctx context.Context, id string, in UpdateInput) (Issue, error) {
	if verr := validateIssueID(id); verr != nil {
		return Issue{}, verr
	}
	cur, err := s.Get(ctx, id)
	if err != nil {
		return Issue{}, err
	}

	title, terr := resolveUpdateTitle(cur, in)
	if terr != nil {
		return Issue{}, terr
	}
	body := cur.Body
	if in.Body != nil {
		body = *in.Body
	}
	acceptance := cur.Acceptance
	if in.Acceptance != nil {
		acceptance = *in.Acceptance
	}
	priority, perr := resolveUpdatePriority(cur, in)
	if perr != nil {
		return Issue{}, perr
	}
	kind, kerr := resolveUpdateKind(cur, in)
	if kerr != nil {
		return Issue{}, kerr
	}
	parent, paerr := s.resolveUpdateParent(ctx, id, cur, in)
	if paerr != nil {
		return Issue{}, paerr
	}
	labels, lerr := resolveUpdateLabels(cur, in)
	if lerr != nil {
		return Issue{}, lerr
	}
	assignee, aerr := resolveUpdateAssignee(cur, in)
	if aerr != nil {
		return Issue{}, aerr
	}
	reporter, rerr := resolveUpdateReporter(cur, in)
	if rerr != nil {
		return Issue{}, rerr
	}
	assigneeType := cur.AssigneeType
	if in.AssigneeType != nil {
		assigneeType = normalizeAssigneeType(*in.AssigneeType)
	}
	stage := cur.Stage
	if in.Stage != nil {
		stage = *in.Stage
		if stage < 0 {
			stage = 0
		}
	}

	ts := nowRFC3339()
	if _, eerr := s.DB.ExecContext(ctx, `
		UPDATE issues
		SET title = ?, body = ?, acceptance = ?, priority = ?, kind = ?,
			parent_id = ?, labels = ?, assignee = ?, reporter = ?, updated_at = ?,
			assignee_type = ?, stage = ?
		WHERE id = ?
	`, title, body, acceptance, priority, kind, parent,
		encodeLabelsJSON(labels), assignee, reporter, ts, assigneeType, stage, id); eerr != nil {
		return Issue{}, eerr
	}

	if serr := s.applyUpdateStatus(ctx, id, cur, in); serr != nil {
		return Issue{}, serr
	}
	return s.Get(ctx, id)
}
