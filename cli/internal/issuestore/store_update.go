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

func (s *Store) insertNoteTx(ctx context.Context, q dbtx, issueID, body, ts string) (string, error) {
	noteID, err := store.NewHashID("n-")
	if err != nil {
		return "", err
	}
	seq, err := s.nextSeq(ctx, q)
	if err != nil {
		return "", err
	}
	if _, err = q.ExecContext(ctx, `
		INSERT INTO issue_notes (id, issue_id, body, created_at, seq) VALUES (?, ?, ?, ?, ?)
	`, noteID, issueID, body, ts, seq); err != nil {
		return "", err
	}
	return noteID, nil
}

func (s *Store) checkAssigneeGuard(i Issue, by string, force bool) error {
	if i.Status != "active" || force || i.Assignee == nil {
		return nil
	}
	actor := strings.TrimSpace(by)
	if actor == "" {
		actor = "fabrik"
	}
	if *i.Assignee != actor {
		return &ErrNotAssignee{ID: i.ID, Assignee: *i.Assignee}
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
func (s *Store) transitionNoteID(ctx context.Context, q dbtx, issueID, note, ts string) (string, error) {
	if note == "" {
		return "", nil
	}
	return s.insertNoteTx(ctx, q, issueID, note, ts)
}

// transitionStamps derives the lifecycle columns for a status transition.
func transitionStamps(cur Issue, targetStatus, by, ts string) (started, assignee, closed sql.NullString) {
	started = optNull(cur.StartedAt)
	assignee = optNull(cur.Assignee)
	if targetStatus == "active" && !started.Valid {
		started = sql.NullString{String: ts, Valid: true}
	}
	if targetStatus == "active" && !assignee.Valid && by != "" {
		assignee = sql.NullString{String: by, Valid: true}
	}
	if cur.Status == "active" && targetStatus == "open" {
		started = sql.NullString{}
		assignee = sql.NullString{}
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
	q dbtx,
	id, targetStatus, assigneeType string,
	started, assignee, closed sql.NullString,
	ts string,
) error {
	_, err := q.ExecContext(ctx, `
		UPDATE issues
		SET status = ?, assignee = ?, assignee_type = ?, started_at = ?, closed_at = ?, updated_at = ?
		WHERE id = ?
	`, targetStatus, assignee, assigneeType, started, closed, ts, id)
	return err
}

// Transition moves an issue to targetStatus, updating lifecycle timestamps,
// optional audit note, and downstream blocker unblocking on done.
func (s *Store) Transition(ctx context.Context, id, targetStatus, by, note string, force bool) (CloseResult, error) {
	targetStatus, note, by, terr := parseTransitionInput(id, targetStatus, note, by)
	if terr != nil {
		return CloseResult{}, terr
	}
	return s.transition(ctx, id, targetStatus, by, note, force, false)
}

// transition performs one status transition inside a single transaction.
// Callers validate inputs up front; rejectTerminal makes closing terminal
// issues fail atomically with the status check inside the same transaction.
func (s *Store) transition(
	ctx context.Context, id, targetStatus, by, note string, force, rejectTerminal bool,
) (CloseResult, error) {
	var res CloseResult
	txErr := s.withTx(ctx, func(tx *sql.Tx) error {
		i, err := s.getWith(ctx, tx, id)
		if err != nil {
			return err
		}
		if rejectTerminal && IsTerminalStatus(i.Status) {
			return &ErrIssueStatus{ID: id, Status: i.Status}
		}
		if gerr := s.checkAssigneeGuard(i, by, force); gerr != nil {
			return gerr
		}

		ts := nowRFC3339()
		noteID, nerr := s.transitionNoteID(ctx, tx, id, note, ts)
		if nerr != nil {
			return nerr
		}

		started, assignee, closed := transitionStamps(i, targetStatus, by, ts)
		assigneeType := i.AssigneeType
		if !assignee.Valid {
			assigneeType = ""
		}
		if eerr := s.execTransition(ctx, tx, id, targetStatus, assigneeType, started, assignee, closed, ts); eerr != nil {
			return eerr
		}

		if targetStatus == "done" {
			if uerr := s.unblockDependents(ctx, tx, id, ts); uerr != nil {
				return uerr
			}
		}
		updated, uerr := s.getWith(ctx, tx, id)
		if uerr != nil {
			return uerr
		}
		res = CloseResult{Issue: updated, NoteID: noteID}
		return nil
	})
	if txErr != nil {
		return CloseResult{}, txErr
	}
	return res, nil
}

func (s *Store) parentWouldCycle(ctx context.Context, q dbtx, childID, parentID string) error {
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
		err := q.QueryRowContext(ctx, `SELECT parent_id FROM issues WHERE id = ?`, cur).Scan(&next)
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

func (s *Store) resolveUpdateParent(
	ctx context.Context, q dbtx, id string, cur Issue, in UpdateInput,
) (sql.NullString, error) {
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
	if _, gerr := s.getWith(ctx, q, p); gerr != nil {
		if errors.Is(gerr, ErrNotFound) {
			return sql.NullString{}, &ErrParentNotFound{ID: p}
		}
		return sql.NullString{}, gerr
	}
	if cerr := s.parentWouldCycle(ctx, q, id, p); cerr != nil {
		if errors.Is(cerr, ErrNotFound) {
			return sql.NullString{}, &ErrParentNotFound{ID: p}
		}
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

func resolveUpdateAssignee(cur Issue, in UpdateInput) (sql.NullString, string, error) {
	if in.ClearAssignee {
		return sql.NullString{}, "", nil
	}
	if in.Assignee == nil && in.AssigneeType == nil {
		return optNull(cur.Assignee), cur.AssigneeType, nil
	}
	a := ""
	if in.Assignee != nil {
		a = strings.TrimSpace(*in.Assignee)
		if aerr := validateAssignee(a); aerr != nil {
			return sql.NullString{}, "", aerr
		}
	} else if cur.Assignee != nil {
		a = *cur.Assignee
	}
	at := cur.AssigneeType
	if in.AssigneeType != nil {
		at = normalizeAssigneeType(*in.AssigneeType)
	}
	aval, typ := assigneeColumns(a, at)
	return aval, typ, nil
}

func resolveUpdateReporter(cur Issue, in UpdateInput) (sql.NullString, error) {
	if in.Reporter == nil {
		return optNull(cur.Reporter), nil
	}
	r := strings.TrimSpace(*in.Reporter)
	if utf8.RuneCountInString(r) > 128 {
		return sql.NullString{}, Validationf("reporter is too long")
	}
	return optNull(&r), nil
}

// Update applies partial edits to an existing issue atomically.
func (s *Store) Update(ctx context.Context, id string, in UpdateInput) (Issue, error) {
	if verr := validateIssueID(id); verr != nil {
		return Issue{}, verr
	}
	var out Issue
	txErr := s.withTx(ctx, func(tx *sql.Tx) error {
		cur, err := s.getWith(ctx, tx, id)
		if err != nil {
			return err
		}

		title, terr := resolveUpdateTitle(cur, in)
		if terr != nil {
			return terr
		}
		body := cur.Body
		if in.Body != nil {
			body = *in.Body
		}
		if berr := validateBody(body); berr != nil {
			return berr
		}
		acceptance := cur.Acceptance
		if in.Acceptance != nil {
			acceptance = *in.Acceptance
		}
		if aerr := validateAcceptance(acceptance); aerr != nil {
			return aerr
		}
		priority, perr := resolveUpdatePriority(cur, in)
		if perr != nil {
			return perr
		}
		kind, kerr := resolveUpdateKind(cur, in)
		if kerr != nil {
			return kerr
		}
		parent, paerr := s.resolveUpdateParent(ctx, tx, id, cur, in)
		if paerr != nil {
			return paerr
		}
		labels, lerr := resolveUpdateLabels(cur, in)
		if lerr != nil {
			return lerr
		}
		assignee, assigneeType, aerr := resolveUpdateAssignee(cur, in)
		if aerr != nil {
			return aerr
		}
		reporter, rerr := resolveUpdateReporter(cur, in)
		if rerr != nil {
			return rerr
		}
		stage := cur.Stage
		if in.Stage != nil {
			stage = *in.Stage
			if stage < 0 {
				stage = 0
			}
		}

		targetStatus := ""
		if in.Status != nil {
			targetStatus = strings.TrimSpace(*in.Status)
			if targetStatus != "" {
				if serr := validateStatus(targetStatus); serr != nil {
					return serr
				}
			}
		}
		transitioning := targetStatus != "" && targetStatus != cur.Status
		if transitioning {
			if gerr := s.checkAssigneeGuard(cur, in.By, in.Force); gerr != nil {
				return gerr
			}
		}

		ts := nowRFC3339()
		status := cur.Status
		started := optNull(cur.StartedAt)
		closed := optNull(cur.ClosedAt)
		if transitioning {
			curForStamps := cur
			curForStamps.Assignee = nullableStr(assignee)
			started, assignee, closed = transitionStamps(curForStamps, targetStatus, in.By, ts)
			status = targetStatus
			if !assignee.Valid {
				assigneeType = ""
			}
		}

		if _, eerr := tx.ExecContext(ctx, `
			UPDATE issues
			SET title = ?, body = ?, acceptance = ?, priority = ?, kind = ?,
				parent_id = ?, labels = ?, assignee = ?, assignee_type = ?, reporter = ?,
				updated_at = ?, stage = ?, status = ?, started_at = ?, closed_at = ?
			WHERE id = ?
		`, title, body, acceptance, priority, kind, parent,
			encodeLabelsJSON(labels), assignee, assigneeType, reporter, ts, stage,
			status, started, closed, id); eerr != nil {
			return eerr
		}
		if transitioning && targetStatus == "done" {
			if uerr := s.unblockDependents(ctx, tx, id, ts); uerr != nil {
				return uerr
			}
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
