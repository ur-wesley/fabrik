package issuestore

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxImportScanToken = 16 * 1024 * 1024

// ImportResult counts one ImportRecords run. Issues carry their own
// already-present count (losing last-write-wins comparisons); deps, notes and
// comments likewise; skipped counts rows outside the valid id shapes.
type ImportResult struct {
	Issues          int `json:"issues"`
	IssuesPresent   int `json:"issues_present"`
	Deps            int `json:"deps"`
	DepsPresent     int `json:"deps_present"`
	Notes           int `json:"notes"`
	NotesPresent    int `json:"notes_present"`
	Comments        int `json:"comments"`
	CommentsPresent int `json:"comments_present"`
}

// ImportFile merges a .fabrik/export/issues.jsonl snapshot into the store.
// Transport is git (the file is git-tracked); merge rules are:
//   - issues: upsert by id, last-write-wins on max(updated_at)
//   - deps: union by (blocker_id, blocked_id, kind) triple
//   - notes: union by id
func (s *Store) ImportFile(ctx context.Context, path string) (ImportResult, error) {
	//nolint:gosec // G304: path is our own export snapshot or a caller-provided import file.
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return ImportResult{}, err
	}
	defer closeQuiet(f)
	var records []Record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), maxImportScanToken)
	line := 0
	for sc.Scan() {
		line++
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var rec Record
		if uerr := json.Unmarshal([]byte(raw), &rec); uerr != nil {
			return ImportResult{}, fmt.Errorf("fabrik: import %s line %d: %w", path, line, uerr)
		}
		if strings.TrimSpace(rec.ID) == "" {
			return ImportResult{}, fmt.Errorf("fabrik: import %s line %d: record without id", path, line)
		}
		records = append(records, rec)
	}
	if serr := sc.Err(); serr != nil {
		return ImportResult{}, serr
	}
	return s.ImportRecords(ctx, records)
}

// ImportRecords merges decoded snapshot records in one transaction with the
// same rules as ImportFile: issues first, then the edges and rows that point
// at them.
func (s *Store) ImportRecords(ctx context.Context, records []Record) (ImportResult, error) {
	var res ImportResult
	now := nowRFC3339()
	txErr := s.withTx(ctx, func(tx *sql.Tx) error {
		if err := s.importIssueRecords(ctx, tx, records, &res); err != nil {
			return err
		}
		if err := s.importDepRecords(ctx, tx, records, &res); err != nil {
			return err
		}
		if err := s.importNoteRecords(ctx, tx, records, now, &res); err != nil {
			return err
		}
		if err := s.importCommentRecords(ctx, tx, records, now, &res); err != nil {
			return err
		}
		return nil
	})
	if txErr != nil {
		return ImportResult{}, txErr
	}
	return res, nil
}

// importIssueRecords upserts the records themselves.
func (s *Store) importIssueRecords(ctx context.Context, q dbtx, records []Record, res *ImportResult) error {
	for _, rec := range records {
		applied, err := s.importIssue(ctx, q, rec)
		if err != nil {
			return err
		}
		if applied {
			res.Issues++
		} else {
			res.IssuesPresent++
		}
	}
	return nil
}

// importDepRecords merges dependency edges and applies their blocking effect.
func (s *Store) importDepRecords(ctx context.Context, q dbtx, records []Record, res *ImportResult) error {
	for _, rec := range records {
		for _, d := range rec.Deps {
			blocker := strings.TrimSpace(d.BlockerID)
			blocked := strings.TrimSpace(d.BlockedID)
			kind := strings.TrimSpace(d.Kind)
			if kind == "" {
				kind = "blocks"
			}
			if blocker == "" || blocked == "" {
				continue
			}
			var have int
			if err := q.QueryRowContext(ctx, `
				SELECT COUNT(*) FROM issue_deps WHERE blocker_id = ? AND blocked_id = ? AND kind = ?`,
				blocker, blocked, kind).Scan(&have); err != nil {
				return err
			}
			if have > 0 {
				res.DepsPresent++
				continue
			}
			if blocked == blocker {
				continue
			}
			if kind == "blocks" {
				cyc, cerr := s.depWouldCycle(ctx, q, blocked, blocker)
				if cerr != nil {
					return cerr
				}
				if cyc != "" {
					// Never import a cyclic blocking edge from a peer snapshot.
					continue
				}
			}
			if _, err := q.ExecContext(ctx, `
				INSERT INTO issue_deps (blocker_id, blocked_id, kind) VALUES (?, ?, ?)`,
				blocker, blocked, kind); err != nil {
				return fmt.Errorf("fabrik: import dep %s -> %s: %w", blocker, blocked, err)
			}
			res.Deps++
			if kind == "blocks" {
				if err := applyImportedBlock(ctx, q, blocked, blocker); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// importNoteRecords merges the legacy per-issue notes.
func (s *Store) importNoteRecords(
	ctx context.Context, q dbtx, records []Record, now string, res *ImportResult,
) error {
	for _, rec := range records {
		for _, n := range rec.Notes {
			if strings.TrimSpace(n.Body) == "" || strings.TrimSpace(n.ID) == "" {
				continue
			}
			issueID := strings.TrimSpace(n.IssueID)
			if issueID == "" {
				issueID = rec.ID
			}
			var have string
			serr := q.QueryRowContext(ctx,
				`SELECT id FROM issue_notes WHERE id = ?`, n.ID).Scan(&have)
			if serr == nil {
				res.NotesPresent++
				continue
			}
			if !errors.Is(serr, sql.ErrNoRows) {
				return serr
			}
			when := strings.TrimSpace(n.CreatedAt)
			if when == "" {
				when = now
			}
			seq, err := s.nextSeq(ctx, q)
			if err != nil {
				return err
			}
			if _, err := q.ExecContext(ctx, `
				INSERT INTO issue_notes (id, issue_id, body, created_at, seq) VALUES (?, ?, ?, ?, ?)`,
				n.ID, issueID, n.Body, when, seq); err != nil {
				return fmt.Errorf("fabrik: import note for %s: %w", issueID, err)
			}
			res.Notes++
		}
	}
	return nil
}

// steerStatusRank orders comment steering progress monotonically so importing
// an older snapshot cannot regress a comment that already progressed.
func steerStatusRank(status string) int {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "":
		return 0
	case "queued":
		return 1
	case "coalesced":
		return 2
	case "delivering":
		return 3
	case "delivered":
		return 4
	case "read":
		return 5
	default:
		return 1
	}
}

// importCommentRecords merges the threaded comments.
func (s *Store) importCommentRecords(
	ctx context.Context, q dbtx, records []Record, now string, res *ImportResult,
) error {
	for _, rec := range records {
		for _, c := range rec.Comments {
			if strings.TrimSpace(c.Body) == "" || strings.TrimSpace(c.ID) == "" {
				continue
			}
			issueID := strings.TrimSpace(c.IssueID)
			if issueID == "" {
				issueID = rec.ID
			}
			var have, existingSteer string
			serr := q.QueryRowContext(ctx,
				`SELECT id, steer_status FROM issue_comments WHERE id = ?`, c.ID).Scan(&have, &existingSteer)
			if serr == nil {
				res.CommentsPresent++
				steer := strings.TrimSpace(c.SteerStatus)
				delivery := strings.TrimSpace(c.DeliveryMode)
				mergedSteer := existingSteer
				if steerStatusRank(steer) > steerStatusRank(existingSteer) {
					mergedSteer = steer
				}
				if mergedSteer != existingSteer || delivery != "" {
					if _, uerr := q.ExecContext(ctx, `
						UPDATE issue_comments
						SET steer_status = ?,
							delivery_mode = CASE WHEN ? <> '' THEN ? ELSE delivery_mode END
						WHERE id = ?`,
						mergedSteer, delivery, delivery, c.ID); uerr != nil {
						return fmt.Errorf("fabrik: merge comment %s: %w", c.ID, uerr)
					}
				}
				continue
			}
			if !errors.Is(serr, sql.ErrNoRows) {
				if strings.Contains(serr.Error(), "no such table") {
					continue
				}
				return serr
			}
			when := strings.TrimSpace(c.CreatedAt)
			if when == "" {
				when = now
			}
			isNote := 0
			if c.IsNote {
				isNote = 1
			}
			if _, err := q.ExecContext(ctx, `
				INSERT INTO issue_comments (id, issue_id, thread_id, author_type, author_id, author_name,
					body, is_note, source_run_id, mentions_json, delivery_mode, steer_status, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				c.ID, issueID, c.ThreadID, c.AuthorType, c.AuthorID, c.AuthorName,
				c.Body, isNote, c.SourceRunID, encodeMentions(c.Mentions),
				strings.TrimSpace(c.DeliveryMode), strings.TrimSpace(c.SteerStatus), when); err != nil {
				if strings.Contains(err.Error(), "no such table") {
					continue
				}
				return fmt.Errorf("fabrik: import comment for %s: %w", issueID, err)
			}
			res.Comments++
		}
	}
	return nil
}

// importIssue upserts one record by id with last-write-wins on
// max(updated_at). It reports true when the row was inserted or replaced.
func (s *Store) importIssue(ctx context.Context, q dbtx, rec Record) (bool, error) {
	e := rec.ExportIssue
	assigneeID := ""
	if e.Assignee != nil {
		assigneeID = strings.TrimSpace(*e.Assignee)
	}
	assignee, assigneeType := assigneeColumns(assigneeID, e.AssigneeType)
	parentID := sql.NullString{}
	if e.ParentID != nil && strings.TrimSpace(*e.ParentID) != "" {
		parentID = sql.NullString{String: strings.TrimSpace(*e.ParentID), Valid: true}
	}
	reporter := sql.NullString{}
	if e.Reporter != nil && strings.TrimSpace(*e.Reporter) != "" {
		reporter = sql.NullString{String: strings.TrimSpace(*e.Reporter), Valid: true}
	}
	labels, err := NormalizeLabels(e.Labels)
	if err != nil {
		labels = nil
	}
	labelsJSON := encodeLabelsJSON(labels)
	started := sql.NullString{}
	if e.StartedAt != nil && strings.TrimSpace(*e.StartedAt) != "" {
		started = sql.NullString{String: strings.TrimSpace(*e.StartedAt), Valid: true}
	}
	closed := sql.NullString{}
	if e.ClosedAt != nil && strings.TrimSpace(*e.ClosedAt) != "" {
		closed = sql.NullString{String: strings.TrimSpace(*e.ClosedAt), Valid: true}
	}
	var have string
	var haveUpdated string
	err = q.QueryRowContext(ctx, `SELECT id, updated_at FROM issues WHERE id = ?`, e.ID).Scan(&have, &haveUpdated)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = q.ExecContext(ctx, `
			INSERT INTO issues (id, title, body, acceptance, status, priority, kind, assignee,
				parent_id, labels, reporter, created_at, updated_at, started_at, closed_at, assignee_type, stage)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.ID, e.Title, e.Body, e.Acceptance, e.Status, e.Priority, e.Kind,
			assignee, parentID, labelsJSON, reporter, e.CreatedAt, e.UpdatedAt, started, closed,
			assigneeType, e.Stage,
		)
		if err != nil {
			return false, fmt.Errorf("fabrik: import issue %s: %w", e.ID, err)
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !newerThan(e.UpdatedAt, haveUpdated) {
		return false, nil
	}
	_, err = q.ExecContext(ctx, `
		UPDATE issues SET title = ?, body = ?, acceptance = ?, status = ?, priority = ?,
			kind = ?, assignee = ?, parent_id = ?, labels = ?, reporter = ?,
			created_at = ?, updated_at = ?, started_at = ?, closed_at = ?,
			assignee_type = ?, stage = ? WHERE id = ?`,
		e.Title, e.Body, e.Acceptance, e.Status, e.Priority, e.Kind,
		assignee, parentID, labelsJSON, reporter, e.CreatedAt, e.UpdatedAt, started, closed,
		assigneeType, e.Stage, e.ID,
	)
	if err != nil {
		return false, fmt.Errorf("fabrik: import issue %s: %w", e.ID, err)
	}
	return true, nil
}

// newerThan reports whether a is strictly newer than b. RFC3339 timestamps
// compare directly; unparsable values fall back to lexicographic order.
func newerThan(a, b string) bool {
	ta, ea := time.Parse(time.RFC3339, a)
	tb, eb := time.Parse(time.RFC3339, b)
	if ea == nil && eb == nil {
		return ta.After(tb)
	}
	return a > b
}

// applyImportedBlock mirrors Dep for kind=blocks: when the edge is new and
// the blocker is not done and the blocked issue is open, the blocked issue
// becomes blocked. Missing endpoints are skipped (the edge row is still
// kept for the union). The issue's updated_at is preserved so local import
// wall-clock never wins a later last-write-wins merge.
func applyImportedBlock(ctx context.Context, q dbtx, blocked, blocker string) error {
	var blockerStatus, blockedStatus string
	if err := q.QueryRowContext(ctx, `SELECT status FROM issues WHERE id = ?`, blocker).Scan(&blockerStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if err := q.QueryRowContext(ctx, `SELECT status FROM issues WHERE id = ?`, blocked).Scan(&blockedStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if blockerStatus != "done" && blockedStatus == "open" {
		_, err := q.ExecContext(ctx, `UPDATE issues SET status = 'blocked' WHERE id = ?`, blocked)
		return err
	}
	return nil
}
