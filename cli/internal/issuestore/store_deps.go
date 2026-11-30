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
			if err := rows.Scan(&bid); err != nil {
				_ = rows.Close()
				return "", err
			}
			next = append(next, bid)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return "", err
		}
		for _, bid := range next {
			if bid == blocked {
				return blocked, nil
			}
			c, err := dfs(bid)
			if err != nil {
				return "", err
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
		i, err := s.Get(ctx, blocked)
		if err != nil {
			return DepResult{}, err
		}
		return DepResult{Issue: i, AlreadyExists: true}, nil
	}
	if kind == "blocks" {
		c, err := s.depWouldCycle(ctx, blocked, blocker)
		if err != nil {
			return DepResult{}, err
		}
		if c != "" {
			return DepResult{}, &ErrDepCycle{ID: c}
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
		var blockerStatus, blockedStatus string
		if err = s.DB.QueryRowContext(ctx, `SELECT status FROM issues WHERE id = ?`, blocker).Scan(&blockerStatus); err != nil {
			return DepResult{}, err
		}
		if err = s.DB.QueryRowContext(ctx, `SELECT status FROM issues WHERE id = ?`, blocked).Scan(&blockedStatus); err != nil {
			return DepResult{}, err
		}
		if blockerStatus != "done" && blockedStatus == "open" {
			if _, err = s.DB.ExecContext(ctx, `
				UPDATE issues SET status = 'blocked', updated_at = ? WHERE id = ?
			`, ts, blocked); err != nil {
				return DepResult{}, err
			}
		}
	}
	if err := s.Commit(ctx, fmt.Sprintf("issue dep %s %s", blocked, blocker)); err != nil {
		return DepResult{}, err
	}
	i, err := s.Get(ctx, blocked)
	if err != nil {
		return DepResult{}, err
	}
	return DepResult{Issue: i, AlreadyExists: false}, nil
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
	if err := s.Commit(ctx, fmt.Sprintf("issue note %s", id)); err != nil {
		return Note{}, err
	}
	return Note{ID: id, IssueID: issueID, Body: body, CreatedAt: ts}, nil
}
