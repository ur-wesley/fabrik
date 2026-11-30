// Beads SQLite persistence into .fabrik/issues.db for `fabrik migrate`.
package migrater

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// beadsImportID derives a stable Fabrik issue id from a Beads id so repeated
// imports reuse rows instead of duplicating them.
func beadsImportID(old string) string {
	sum := sha256.Sum256([]byte("fabrik-migrate-beads-v1:" + old))
	return "f-" + hex.EncodeToString(sum[:4])
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// beadsImportResult counts one importBeads run. Issues carry their own
// already-present count; deps and notes likewise; skippedDeps counts edges
// whose endpoints are outside the import set (reported as a notice).
type beadsImportResult struct {
	issues, issuesPresent int
	deps, depsPresent     int
	notes, notesPresent   int
	skippedDeps           int
}

// importBeads is the one-time legacy path (`fabrik migrate` only): it inserts
// detected Beads issues into .fabrik/issues.db, skipping ids
// that already exist, then edges (issue_deps) and notes (issue_notes) with
// the same idempotency. A new blocks edge flips an open blocked issue to
// blocked, mirroring `fabrik issue dep`.
func importBeads(ctx context.Context, abs string, issues []beadsIssue) (beadsImportResult, error) {
	var res beadsImportResult
	if len(issues) == 0 {
		return res, nil
	}
	st, err := issuestore.Open(ctx, abs)
	if err != nil {
		return res, err
	}
	defer closeQuiet(st)
	fabID := map[string]string{}
	for _, iss := range issues {
		fabID[iss.ID] = beadsImportID(iss.ID)
	}
	if err := insertBeadsIssues(ctx, st.DB, issues, fabID, &res); err != nil {
		return res, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := insertBeadsDeps(ctx, st.DB, issues, fabID, now, &res); err != nil {
		return res, err
	}
	if err := insertBeadsNotes(ctx, st.DB, issues, fabID, now, &res); err != nil {
		return res, err
	}
	return res, nil
}

func insertBeadsIssues(
	ctx context.Context, db *sql.DB, issues []beadsIssue, fabID map[string]string, res *beadsImportResult,
) error {
	for _, iss := range issues {
		id := fabID[iss.ID]
		var have string
		if err := db.QueryRowContext(ctx, `SELECT id FROM issues WHERE id = ?`, id).Scan(&have); err == nil {
			res.issuesPresent++
			continue
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO issues (id, title, body, acceptance, status, priority, kind, assignee,
				created_at, updated_at, started_at, closed_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, iss.Title, iss.Body, iss.Acceptance, iss.Status, iss.Priority, iss.Kind,
			nullIfEmpty(iss.Assignee), iss.CreatedAt, iss.UpdatedAt,
			nullIfEmpty(iss.StartedAt), nullIfEmpty(iss.ClosedAt),
		); err != nil {
			return fmt.Errorf("import beads issue %s: %w", iss.ID, err)
		}
		res.issues++
	}
	return nil
}

func insertBeadsDeps(
	ctx context.Context, db *sql.DB, issues []beadsIssue, fabID map[string]string, now string, res *beadsImportResult,
) error {
	for _, iss := range issues {
		for _, d := range iss.Deps {
			blocker, okB := fabID[d.BlockerBeadsID]
			blocked, okD := fabID[d.BlockedBeadsID]
			if !okB || !okD {
				res.skippedDeps++
				continue
			}
			var have int
			if err := db.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM issue_deps WHERE blocker_id = ? AND blocked_id = ? AND kind = ?`,
				blocker, blocked, d.Kind).Scan(&have); err != nil {
				return err
			}
			if have > 0 {
				res.depsPresent++
				continue
			}
			if _, err := db.ExecContext(ctx, `
				INSERT INTO issue_deps (blocker_id, blocked_id, kind) VALUES (?, ?, ?)`,
				blocker, blocked, d.Kind); err != nil {
				return fmt.Errorf("import beads dep %s -> %s: %w", d.BlockerBeadsID, d.BlockedBeadsID, err)
			}
			res.deps++
			if d.Kind == "blocks" {
				if err := applyImportedBlock(ctx, db, blocked, blocker, now); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func insertBeadsNotes(
	ctx context.Context, db *sql.DB, issues []beadsIssue, fabID map[string]string, now string, res *beadsImportResult,
) error {
	for _, iss := range issues {
		id := fabID[iss.ID]
		for i, n := range iss.Notes {
			if strings.TrimSpace(n.Body) == "" {
				continue
			}
			nid := beadsNoteID(iss.ID, i, n.Body, n.CreatedAt)
			var have string
			if err := db.QueryRowContext(ctx, `SELECT id FROM issue_notes WHERE id = ?`, nid).Scan(&have); err == nil {
				res.notesPresent++
				continue
			}
			when := n.CreatedAt
			if when == "" {
				when = now
			}
			seq, err := nextIssueNoteSeq(ctx, db)
			if err != nil {
				return err
			}
			if _, err := db.ExecContext(ctx, `
				INSERT INTO issue_notes (id, issue_id, body, created_at, seq) VALUES (?, ?, ?, ?, ?)`,
				nid, id, n.Body, when, seq); err != nil {
				return fmt.Errorf("import beads note for %s: %w", iss.ID, err)
			}
			res.notes++
		}
	}
	return nil
}

// nextIssueNoteSeq allocates the next issue_notes.seq value (SQLite
// emulates the old AUTO_INCREMENT with max(seq)+1).
func nextIssueNoteSeq(ctx context.Context, db *sql.DB) (int64, error) {
	var n sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT MAX(seq) FROM issue_notes`).Scan(&n); err != nil {
		return 0, err
	}
	if !n.Valid {
		return 1, nil
	}
	return n.Int64 + 1, nil
}

// applyImportedBlock mirrors issuestore Dep for kind=blocks: when the insert
// is new and the blocker is not done and the blocked issue is open, the
// blocked issue becomes blocked.
func applyImportedBlock(ctx context.Context, db *sql.DB, blocked, blocker, now string) error {
	var blockerStatus, blockedStatus string
	if err := db.QueryRowContext(ctx, `SELECT status FROM issues WHERE id = ?`, blocker).Scan(&blockerStatus); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, `SELECT status FROM issues WHERE id = ?`, blocked).Scan(&blockedStatus); err != nil {
		return err
	}
	if blockerStatus != "done" && blockedStatus == "open" {
		_, err := db.ExecContext(ctx, `UPDATE issues SET status = 'blocked', updated_at = ? WHERE id = ?`, now, blocked)
		return err
	}
	return nil
}
