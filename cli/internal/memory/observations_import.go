package memory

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

	"github.com/ur-wesley/fabrik/cli/internal/listen"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// ImportResult counts one observations snapshot import. Observations counts
// inserts and replacements; ObservationsPresent counts records that lost the
// last-write-wins comparison; Deleted counts applied tombstones.
type ImportResult struct {
	Observations        int `json:"observations"`
	ObservationsPresent int `json:"observations_present"`
	Deleted             int `json:"deleted"`
}

// ImportObservationsFile merges a portable observations JSONL snapshot into the
// machine memory DB. localRepoRoot is non-empty for repo-scoped snapshots and
// empty for global snapshots.
func ImportObservationsFile(
	ctx context.Context, path, localRepoRoot string,
) (ImportResult, error) {
	//nolint:gosec // G304: path is our own export snapshot or a caller-provided import file.
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return ImportResult{}, err
	}
	defer closeQuiet(f)

	var records []Observation
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	line := 0
	for sc.Scan() {
		line++
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var rec Observation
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
	return ImportObservationsRecords(ctx, records, localRepoRoot)
}

// ImportObservationsRecords merges decoded observations with last-write-wins on
// max(updated_at, deleted_at, created_at). Live records are re-indexed in
// observations_fts; tombstones are removed from the index.
func ImportObservationsRecords(
	ctx context.Context, records []Observation, localRepoRoot string,
) (ImportResult, error) {
	if len(records) == 0 {
		return ImportResult{}, nil
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return ImportResult{}, err
	}
	defer releaseDB(db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ImportResult{}, err
	}
	defer rollbackQuiet(tx)

	mapProject := observationProjectMapper(ctx, localRepoRoot)
	var res ImportResult
	for i := range records {
		applied, deleted, applyErr := importObservationRecord(ctx, tx, records[i], mapProject)
		if applyErr != nil {
			return res, applyErr
		}
		if !applied {
			res.ObservationsPresent++
			continue
		}
		res.Observations++
		if deleted {
			res.Deleted++
		}
	}
	if commitErr := tx.Commit(); commitErr != nil {
		return res, commitErr
	}
	listen.SignalMemory() //nolint:contextcheck // no ctx API.
	return res, nil
}

func importObservationRecord(
	ctx context.Context,
	tx *sql.Tx,
	rec Observation,
	mapProject func(string) string,
) (applied, deleted bool, err error) {
	id := strings.TrimSpace(rec.ID)
	project := mapProject(rec.Project)
	recDeleted := rec.DeletedAt != nil && strings.TrimSpace(*rec.DeletedAt) != ""
	incomingTS := observationTimestamp(rec)

	var haveUpdated, haveDeleted, haveCreated string
	scanErr := tx.QueryRowContext(ctx, `
		SELECT updated_at, COALESCE(deleted_at, ''), created_at FROM observations WHERE id = ?`, id,
	).Scan(&haveUpdated, &haveDeleted, &haveCreated)
	switch {
	case errors.Is(scanErr, sql.ErrNoRows):
		insertedDeleted, insertErr := insertImportedObservation(ctx, tx, rec, project, recDeleted)
		if insertErr != nil {
			return false, false, insertErr
		}
		return true, insertedDeleted, nil
	case scanErr != nil:
		return false, false, scanErr
	}

	if !timestampAfter(incomingTS, maxTimestamp(haveUpdated, haveDeleted, haveCreated)) {
		return false, false, nil
	}
	if updateErr := updateImportedObservation(
		ctx, tx, rec, project, recDeleted, haveCreated,
	); updateErr != nil {
		return false, false, updateErr
	}
	return true, recDeleted, nil
}

func insertImportedObservation(
	ctx context.Context, tx *sql.Tx, rec Observation, project string, deleted bool,
) (bool, error) {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO observations
		  (id, session_id, project, kind, title, body, topic_key, symbol_id,
		   deleted_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		strings.TrimSpace(rec.ID), nullStringPtr(rec.SessionID), project, rec.Kind,
		rec.Title, rec.Body, nullStringPtr(rec.TopicKey), nullStringPtr(rec.SymbolID),
		deletedAtValue(rec), rec.CreatedAt, observationUpdatedAt(rec),
	); err != nil {
		return false, fmt.Errorf("fabrik: import observation %s: %w", rec.ID, err)
	}
	if deleted {
		return true, nil
	}
	if err := insertFTS(ctx, tx, strings.TrimSpace(rec.ID), rec.Title, rec.Body); err != nil {
		return false, err
	}
	return false, nil
}

func updateImportedObservation(
	ctx context.Context, tx *sql.Tx, rec Observation, project string, deleted bool, haveCreated string,
) error {
	created := rec.CreatedAt
	if strings.TrimSpace(created) == "" {
		created = haveCreated
	}
	// Drop the old index entry before mutating the content row.
	if err := removeFTS(ctx, tx, strings.TrimSpace(rec.ID)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE observations
		SET session_id = ?, project = ?, kind = ?, title = ?, body = ?,
		    topic_key = ?, symbol_id = ?, deleted_at = ?, created_at = ?, updated_at = ?
		WHERE id = ?`,
		nullStringPtr(rec.SessionID), project, rec.Kind, rec.Title, rec.Body,
		nullStringPtr(rec.TopicKey), nullStringPtr(rec.SymbolID), deletedAtValue(rec),
		created, observationUpdatedAt(rec), strings.TrimSpace(rec.ID),
	); err != nil {
		return fmt.Errorf("fabrik: import observation %s: %w", rec.ID, err)
	}
	if deleted {
		return nil
	}
	return insertFTS(ctx, tx, strings.TrimSpace(rec.ID), rec.Title, rec.Body)
}

// observationProjectMapper maps portable project keys back to a machine-local
// path. Repo imports rewrite "repo" (and the remote/slug identity) to
// localRepoRoot; global imports resolve via the local project registry.
func observationProjectMapper(ctx context.Context, localRepoRoot string) func(string) string {
	if strings.TrimSpace(localRepoRoot) != "" {
		root := localRepoRoot
		if abs, err := filepath.Abs(root); err == nil {
			root = filepath.Clean(abs)
		}
		identity := store.ResolveProjectIdentity(ctx, root)
		accepted := map[string]bool{
			"repo": true, root: true, identity.Remote: true, identity.Slug: true, identity.LocalPath: true,
		}
		rootKey := normalizeProjectKey(root)
		return func(project string) string {
			p := strings.TrimSpace(project)
			if p == "" {
				return ""
			}
			if accepted[p] || normalizeProjectKey(p) == rootKey {
				return root
			}
			return p
		}
	}
	return func(project string) string {
		p := strings.TrimSpace(project)
		if p == "" || p == "repo" {
			return ""
		}
		if local, ok, err := store.LookupLocalProject(p, lastPathSegment(p)); err == nil && ok {
			if strings.TrimSpace(local.LocalPath) != "" {
				return local.LocalPath
			}
		}
		if local, ok, err := store.LookupLocalProject("", p); err == nil && ok {
			if strings.TrimSpace(local.LocalPath) != "" {
				return local.LocalPath
			}
		}
		return p
	}
}

func lastPathSegment(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), `\`, "/")
	s = strings.TrimRight(s, "/")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

func nullStringPtr(v *string) sql.NullString {
	if v == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *v, Valid: true}
}

func deletedAtValue(rec Observation) sql.NullString {
	if rec.DeletedAt == nil || strings.TrimSpace(*rec.DeletedAt) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *rec.DeletedAt, Valid: true}
}

// observationUpdatedAt returns the row's updated_at, falling back to
// created_at for snapshots written before the column existed.
func observationUpdatedAt(rec Observation) string {
	if strings.TrimSpace(rec.UpdatedAt) != "" {
		return rec.UpdatedAt
	}
	return rec.CreatedAt
}

// observationTimestamp is the LWW clock for one record.
func observationTimestamp(rec Observation) string {
	ts := observationUpdatedAt(rec)
	if rec.DeletedAt != nil && strings.TrimSpace(*rec.DeletedAt) != "" {
		ts = maxTimestamp(ts, *rec.DeletedAt)
	}
	return maxTimestamp(ts, rec.CreatedAt)
}

func maxTimestamp(values ...string) string {
	best := ""
	for _, v := range values {
		if v == "" {
			continue
		}
		if best == "" || timestampAfter(v, best) {
			best = v
		}
	}
	return best
}

// timestampAfter reports whether a is strictly later than b. RFC3339 values
// compare by instant; unparsable values fall back to lexicographic order.
func timestampAfter(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" {
		return false
	}
	if b == "" {
		return true
	}
	ta, ea := time.Parse(time.RFC3339, a)
	tb, eb := time.Parse(time.RFC3339, b)
	if ea == nil && eb == nil {
		return ta.After(tb)
	}
	return a > b
}

// GetSyncHash returns the recorded SHA-256 for sourceKey, or "" when absent.
func GetSyncHash(ctx context.Context, sourceKey string) (string, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return "", err
	}
	defer releaseDB(db)
	var sum string
	scanErr := db.QueryRowContext(ctx,
		`SELECT sha256 FROM sync_state WHERE source_key = ?`, strings.TrimSpace(sourceKey),
	).Scan(&sum)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return "", nil
	}
	if scanErr != nil {
		return "", scanErr
	}
	return sum, nil
}

// SetSyncHash records the SHA-256 of the last imported sourceKey snapshot.
func SetSyncHash(ctx context.Context, sourceKey, sha256Hex string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = db.ExecContext(ctx, `
		INSERT INTO sync_state (source_key, sha256, imported_at) VALUES (?, ?, ?)
		ON CONFLICT(source_key) DO UPDATE SET
		  sha256 = excluded.sha256, imported_at = excluded.imported_at`,
		strings.TrimSpace(sourceKey), sha256Hex, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}
