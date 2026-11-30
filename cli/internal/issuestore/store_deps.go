package issuestore

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func (s *Store) depWouldCycle(ctx context.Context, blocked, blocker string) (string, error) {
	seen := map[string]bool{}
	var dfs func(string) (string, error)
	dfs = func(id string) (string, error) {
		if seen[id] {
			return "", nil
		}
		seen[id] = true
		rows, err := s.DB.QueryContext(ctx, `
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
	if kind == "" {
		kind = "blocks"
	}
	if err := validateDepKind(kind); err != nil {
		return DepResult{}, err
	}
	if blocked == blocker {
		return DepResult{}, &ErrDepSelf{}
	}
	if _, err := s.Get(ctx, blocked); err != nil {
		return DepResult{}, err
	}
	if _, err := s.Get(ctx, blocker); err != nil {
		return DepResult{}, err
	}
	var exists int
	err := s.DB.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM issue_deps WHERE blocker_id = ? AND blocked_id = ? AND kind = ?
	`, blocker, blocked, kind).Scan(&exists)
	if err != nil {
		return DepResult{}, err
	}
	if exists > 0 {
		blockedIssue, gerr := s.Get(ctx, blocked)
		if gerr != nil {
			return DepResult{}, gerr
		}
		return DepResult{Issue: blockedIssue, AlreadyExists: true}, nil
	}
	if kind == "blocks" {
		cyc, cerr := s.depWouldCycle(ctx, blocked, blocker)
		if cerr != nil {
			return DepResult{}, cerr
		}
		if cyc != "" {
			return DepResult{}, &ErrDepCycle{ID: cyc}
		}
	}
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO issue_deps (blocker_id, blocked_id, kind) VALUES (?, ?, ?)
	`, blocker, blocked, kind)
	if err != nil {
		return DepResult{}, err
	}
	ts := nowRFC3339()
	if kind == "blocks" {
		if merr := s.markBlockedOnDep(ctx, blocked, blocker, ts); merr != nil {
			return DepResult{}, merr
		}
	}
	if cerr := s.Commit(ctx, fmt.Sprintf("issue dep %s %s", blocked, blocker)); cerr != nil {
		return DepResult{}, cerr
	}
	inew, ierr := s.Get(ctx, blocked)
	if ierr != nil {
		return DepResult{}, ierr
	}
	return DepResult{Issue: inew, AlreadyExists: false}, nil
}

// statusByID reads a single issue status; kind and table are fixed.
const statusByID = `SELECT status FROM issues WHERE id = ?`

func (s *Store) markBlockedOnDep(ctx context.Context, blocked, blocker, ts string) error {
	var blockerStatus, blockedStatus string
	if err := s.DB.QueryRowContext(ctx, statusByID, blocker).Scan(&blockerStatus); err != nil {
		return err
	}
	if err := s.DB.QueryRowContext(ctx, statusByID, blocked).Scan(&blockedStatus); err != nil {
		return err
	}
	if blockerStatus == "done" || blockedStatus != "open" {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `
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
	if _, err := s.Get(ctx, issueID); err != nil {
		return Note{}, err
	}
	id, err := store.NewHashID("n-")
	if err != nil {
		return Note{}, err
	}
	ts := nowRFC3339()
	seq, err := s.nextSeq(ctx)
	if err != nil {
		return Note{}, err
	}
	if _, err = s.DB.ExecContext(ctx, `
		INSERT INTO issue_notes (id, issue_id, body, created_at, seq) VALUES (?, ?, ?, ?, ?)
	`, id, issueID, body, ts, seq); err != nil {
		return Note{}, err
	}
	if _, err = s.DB.ExecContext(ctx, `UPDATE issues SET updated_at = ? WHERE id = ?`, ts, issueID); err != nil {
		return Note{}, err
	}
	if cerr := s.Commit(ctx, fmt.Sprintf("issue note %s", id)); cerr != nil {
		return Note{}, cerr
	}
	return Note{ID: id, IssueID: issueID, Body: body, CreatedAt: ts}, nil
}
