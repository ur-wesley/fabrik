package issuestore

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func (s *Store) depWouldCycle(ctx context.Context, q dbtx, blocked, blocker string) (string, error) {
	seen := map[string]bool{}
	var dfs func(string) (string, error)
	dfs = func(id string) (string, error) {
		if seen[id] {
			return "", nil
		}
		seen[id] = true
		rows, err := q.QueryContext(ctx, `
			SELECT blocker_id FROM issue_deps WHERE blocked_id = ? AND kind = 'blocks'
		`, id)
		if err != nil {
			return "", err
		}
		var next []string
		for rows.Next() {
			var bid string
			if serr := rows.Scan(&bid); serr != nil {
				closeQuiet(rows)
				return "", serr
			}
			next = append(next, bid)
		}
		if rerr := rows.Err(); rerr != nil {
			closeQuiet(rows)
			return "", rerr
		}
		closeQuiet(rows)
		for _, bid := range next {
			if bid == blocked {
				return blocked, nil
			}
			c, cerr := dfs(bid)
			if cerr != nil {
				return "", cerr
			}
			if c != "" {
				return c, nil
			}
		}
		return "", nil
	}
	return dfs(blocker)
}

func (s *Store) Dep(ctx context.Context, blocked, blocker, kind string) (DepResult, error) {
	if err := validateIssueID(blocked); err != nil {
		return DepResult{}, err
	}
	if err := validateIssueID(blocker); err != nil {
		return DepResult{}, err
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "blocks"
	}
	if err := validateDepKind(kind); err != nil {
		return DepResult{}, err
	}
	if blocked == blocker {
		return DepResult{}, &ErrDepSelf{}
	}

	var res DepResult
	txErr := s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := s.getWith(ctx, tx, blocked); err != nil {
			return err
		}
		if _, err := s.getWith(ctx, tx, blocker); err != nil {
			return err
		}
		var exists int
		err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM issue_deps WHERE blocker_id = ? AND blocked_id = ? AND kind = ?
		`, blocker, blocked, kind).Scan(&exists)
		if err != nil {
			return err
		}
		if exists > 0 {
			blockedIssue, gerr := s.getWith(ctx, tx, blocked)
			if gerr != nil {
				return gerr
			}
			res = DepResult{Issue: blockedIssue, AlreadyExists: true}
			return nil
		}
		if kind == "blocks" {
			cyc, cerr := s.depWouldCycle(ctx, tx, blocked, blocker)
			if cerr != nil {
				return cerr
			}
			if cyc != "" {
				return &ErrDepCycle{ID: cyc}
			}
		}
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO issue_deps (blocker_id, blocked_id, kind) VALUES (?, ?, ?)
		`, blocker, blocked, kind); err != nil {
			return err
		}
		ts := nowRFC3339()
		if kind == "blocks" {
			if merr := s.markBlockedOnDep(ctx, tx, blocked, blocker, ts); merr != nil {
				return merr
			}
		}
		inew, ierr := s.getWith(ctx, tx, blocked)
		if ierr != nil {
			return ierr
		}
		res = DepResult{Issue: inew, AlreadyExists: false}
		return nil
	})
	if txErr != nil {
		return DepResult{}, txErr
	}
	return res, nil
}

// RemoveDep deletes a dependency edge and reopens a blocked issue when no
// incomplete blockers remain.
func (s *Store) RemoveDep(ctx context.Context, blocked, blocker, kind string) (DepResult, error) {
	if err := validateIssueID(blocked); err != nil {
		return DepResult{}, err
	}
	if err := validateIssueID(blocker); err != nil {
		return DepResult{}, err
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		kind = "blocks"
	}
	if err := validateDepKind(kind); err != nil {
		return DepResult{}, err
	}
	if blocked == blocker {
		return DepResult{}, &ErrDepSelf{}
	}

	var res DepResult
	txErr := s.withTx(ctx, func(tx *sql.Tx) error {
		del, err := tx.ExecContext(ctx, `
			DELETE FROM issue_deps WHERE blocker_id = ? AND blocked_id = ? AND kind = ?
		`, blocker, blocked, kind)
		if err != nil {
			return err
		}
		n, rerr := del.RowsAffected()
		if rerr != nil {
			return rerr
		}
		if n == 0 {
			return &ErrDepNotFound{BlockedID: blocked, BlockerID: blocker, Kind: kind}
		}
		ts := nowRFC3339()
		if kind == "blocks" {
			if reopenErr := s.reopenBlockedIssueAfterRemoval(ctx, tx, blocked, ts); reopenErr != nil {
				return reopenErr
			}
		}
		inew, ierr := s.getWith(ctx, tx, blocked)
		if ierr != nil {
			return ierr
		}
		res = DepResult{Issue: inew, AlreadyExists: false}
		return nil
	})
	if txErr != nil {
		return DepResult{}, txErr
	}
	return res, nil
}

// reopenBlockedIssueAfterRemoval reopens a blocked issue once its last
// blocking dependency has been removed.
func (s *Store) reopenBlockedIssueAfterRemoval(ctx context.Context, tx *sql.Tx, blocked, ts string) error {
	var status string
	serr := tx.QueryRowContext(ctx, `SELECT status FROM issues WHERE id = ?`, blocked).Scan(&status)
	if serr != nil {
		if errors.Is(serr, sql.ErrNoRows) {
			return nil //nolint:nilerr // missing issue row is not an error for dependency removal
		}
		return serr
	}
	if status != "blocked" {
		return nil
	}
	ok, berr := s.allBlockersDone(ctx, tx, blocked)
	if berr != nil {
		return berr
	}
	if !ok {
		return nil
	}
	_, uerr := tx.ExecContext(ctx, `
		UPDATE issues SET status = 'open', started_at = NULL, updated_at = ?
		WHERE id = ?
	`, ts, blocked)
	return uerr
}

// statusByID reads a single issue status; kind and table are fixed.
const statusByID = `SELECT status FROM issues WHERE id = ?`

func (s *Store) markBlockedOnDep(ctx context.Context, q dbtx, blocked, blocker, ts string) error {
	var blockerStatus, blockedStatus string
	if err := q.QueryRowContext(ctx, statusByID, blocker).Scan(&blockerStatus); err != nil {
		return err
	}
	if err := q.QueryRowContext(ctx, statusByID, blocked).Scan(&blockedStatus); err != nil {
		return err
	}
	if blockerStatus == "done" || blockedStatus != "open" {
		return nil
	}
	_, err := q.ExecContext(ctx, `
		UPDATE issues SET status = 'blocked', updated_at = ? WHERE id = ?
	`, ts, blocked)
	return err
}

func (s *Store) Note(ctx context.Context, issueID, body string) (Note, error) {
	if err := validateIssueID(issueID); err != nil {
		return Note{}, err
	}
	body = strings.TrimSpace(body)
	if err := validateNoteBody(body); err != nil {
		return Note{}, err
	}
	id, err := store.NewHashID("n-")
	if err != nil {
		return Note{}, err
	}
	var out Note
	txErr := s.withTx(ctx, func(tx *sql.Tx) error {
		if _, gerr := s.getWith(ctx, tx, issueID); gerr != nil {
			return gerr
		}
		ts := nowRFC3339()
		seq, serr := s.nextSeq(ctx, tx)
		if serr != nil {
			return serr
		}
		if _, ierr := tx.ExecContext(ctx, `
			INSERT INTO issue_notes (id, issue_id, body, created_at, seq) VALUES (?, ?, ?, ?, ?)
		`, id, issueID, body, ts, seq); ierr != nil {
			return ierr
		}
		if _, uerr := tx.ExecContext(ctx, `UPDATE issues SET updated_at = ? WHERE id = ?`, ts, issueID); uerr != nil {
			return uerr
		}
		out = Note{ID: id, IssueID: issueID, Body: body, CreatedAt: ts}
		return nil
	})
	if txErr != nil {
		return Note{}, txErr
	}
	return out, nil
}
