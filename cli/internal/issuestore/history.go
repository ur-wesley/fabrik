package issuestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// HistoryVersion is one row snapshot. SQLite keeps no per-commit version
// history (legacy engines had per-table history), so History returns
// the current row as the single version; the shape stays compatible with the
// `fabrik history` text/JSON output.
type HistoryVersion map[string]interface{}

// HistoryResult mirrors issuestore.HistoryResult.
type HistoryResult struct {
	ID       string           `json:"id"`
	Table    string           `json:"table"`
	Versions []HistoryVersion `json:"versions"`
}

// History returns the current row for an issue (f-) or note (n-) id.
func (s *Store) History(ctx context.Context, id string) (HistoryResult, error) {
	table, err := historyTable(id)
	if err != nil {
		return HistoryResult{}, err
	}
	cur, err := s.historyCurrent(ctx, id, table)
	if err != nil {
		return HistoryResult{}, err
	}
	return HistoryResult{ID: id, Table: table, Versions: []HistoryVersion{cur}}, nil
}

func (s *Store) historyCurrent(ctx context.Context, id, table string) (HistoryVersion, error) {
	if table == "issues" {
		i, err := s.Get(ctx, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil, fmt.Errorf("fabrik: %s not found", id)
			}
			return nil, err
		}
		return HistoryVersion{
			"id": i.ID, "title": i.Title, "status": i.Status, "priority": i.Priority,
		}, nil
	}
	var n Note
	err := s.DB.QueryRowContext(ctx, `SELECT id, issue_id, body, created_at FROM issue_notes WHERE id = ?`, id).
		Scan(&n.ID, &n.IssueID, &n.Body, &n.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("fabrik: %s not found", id)
	}
	if err != nil {
		return nil, err
	}
	return HistoryVersion{
		"id": n.ID, "issue_id": n.IssueID, "body": n.Body, "created_at": n.CreatedAt,
	}, nil
}

func historyTable(id string) (string, error) {
	if strings.HasPrefix(id, "f-") {
		return "issues", nil
	}
	if strings.HasPrefix(id, "n-") {
		return "issue_notes", nil
	}
	return "", fmt.Errorf("fabrik: history expects f- or n- id")
}

// HistoryExists reports whether an issue or note row exists.
func HistoryExists(ctx context.Context, db *sql.DB, id string) (bool, error) {
	table, err := historyTable(id)
	if err != nil {
		return false, err
	}
	// Table and column come from the historyTable allow-list only, so the
	// query shape is fixed; only the id travels as a parameter.
	var q string
	switch table {
	case "issues":
		q = `SELECT COUNT(*) FROM issues WHERE id = ?`
	case "issue_notes":
		q = `SELECT COUNT(*) FROM issue_notes WHERE id = ?`
	default:
		return false, fmt.Errorf("fabrik: history expects f- or n- id")
	}
	var n int
	if err = db.QueryRowContext(ctx, q, id).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}
