package export

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type ObservationsResult struct {
	Path  string
	Count int
}

const observationsQuery = `
	SELECT id, session_id, project, kind, title, body, topic_key, symbol_id,
	       created_at, updated_at, deleted_at
	FROM observations
	ORDER BY created_at ASC, id ASC`

// Observations writes the global observations JSONL snapshot. Project values
// are portable keys: local repo paths resolve to their remote/slug identity,
// already-portable keys are preserved.
func Observations(ctx context.Context) (ObservationsResult, error) {
	dir, err := store.FabrikDir()
	if err != nil {
		return ObservationsResult{}, err
	}
	path := filepath.Join(dir, "export", "observations.jsonl")

	records, err := loadObservations(ctx, observationsQuery)
	if err != nil {
		return ObservationsResult{}, err
	}
	for i := range records {
		records[i].Project = portableProjectKey(ctx, records[i].Project)
	}

	if werr := writeObservationsAtomic(path, records); werr != nil {
		return ObservationsResult{}, werr
	}
	return ObservationsResult{Count: len(records), Path: path}, nil
}

// ObservationsForRepo writes <repoRoot>/.fabrik/export/observations.jsonl with
// the repo's observations, including deleted_at tombstones and excluding
// prompt captures. Project is rewritten to the portable "repo" key.
func ObservationsForRepo(ctx context.Context, repoRoot string) (ObservationsResult, error) {
	root := strings.TrimSpace(repoRoot)
	if root == "" {
		return ObservationsResult{}, os.ErrInvalid
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = filepath.Clean(abs)
	}
	return observationsForRepoTo(ctx, root, filepath.Join(root, ".fabrik", "export", "observations.jsonl"))
}

// ObservationsForRepoTo writes the repo-scoped snapshot to an explicit path.
func ObservationsForRepoTo(ctx context.Context, repoRoot, path string) (ObservationsResult, error) {
	root := strings.TrimSpace(repoRoot)
	if root == "" {
		return ObservationsResult{}, os.ErrInvalid
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = filepath.Clean(abs)
	}
	return observationsForRepoTo(ctx, root, path)
}

func observationsForRepoTo(ctx context.Context, root, path string) (ObservationsResult, error) {
	records, err := loadObservations(ctx, observationsQuery)
	if err != nil {
		return ObservationsResult{}, err
	}
	rootKey := memory.NormalizeProjectKey(root)
	matched := make([]memory.Observation, 0, len(records))
	for _, rec := range records {
		if rec.Kind == "prompt" {
			continue
		}
		if memory.NormalizeProjectKey(rec.Project) != rootKey {
			continue
		}
		rec.Project = "repo"
		matched = append(matched, rec)
	}

	if werr := writeObservationsAtomic(path, matched); werr != nil {
		return ObservationsResult{}, werr
	}
	return ObservationsResult{Count: len(matched), Path: path}, nil
}

func loadObservations(ctx context.Context, query string) ([]memory.Observation, error) {
	db, err := memory.OpenReadOnly(ctx)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []memory.Observation{}, nil
	}
	defer memory.CloseDB(db)

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)

	out := make([]memory.Observation, 0)
	for rows.Next() {
		var o memory.Observation
		var sessionID, topicKey, symbolID, deletedAt sql.NullString
		if scanErr := rows.Scan(
			&o.ID, &sessionID, &o.Project, &o.Kind, &o.Title, &o.Body,
			&topicKey, &symbolID, &o.CreatedAt, &o.UpdatedAt, &deletedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		if sessionID.Valid {
			v := sessionID.String
			o.SessionID = &v
		}
		if topicKey.Valid {
			v := topicKey.String
			o.TopicKey = &v
		}
		if symbolID.Valid {
			v := symbolID.String
			o.SymbolID = &v
		}
		if deletedAt.Valid {
			v := deletedAt.String
			o.DeletedAt = &v
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func portableProjectKey(ctx context.Context, project string) string {
	p := strings.TrimSpace(project)
	if p == "" || p == "repo" {
		return p
	}
	if !isLocalPath(p) {
		return p
	}
	identity := store.ResolveProjectIdentity(ctx, p)
	if identity.Remote != "" {
		return identity.Remote
	}
	if identity.Slug != "" {
		return identity.Slug
	}
	return p
}

func isLocalPath(p string) bool {
	if filepath.IsAbs(p) {
		return true
	}
	return len(p) >= 2 && p[1] == ':' // Windows drive path
}

// writeObservationsAtomic writes the JSONL snapshot through a temp file in the
// destination directory and renames it into place, so readers never observe a
// partial snapshot and repeated exports are byte-identical.
func writeObservationsAtomic(path string, records []memory.Observation) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, fileutil.DirPerm); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".observations-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName) //nolint:errcheck // best-effort temp cleanup
		}
	}()

	enc := json.NewEncoder(tmp)
	for i := range records {
		if encErr := enc.Encode(records[i]); encErr != nil {
			closeQuiet(tmp)
			return encErr
		}
	}
	if closeErr := tmp.Close(); closeErr != nil {
		return closeErr
	}
	if renameErr := os.Rename(tmpName, filepath.Clean(path)); renameErr != nil {
		return renameErr
	}
	cleanup = false
	return nil
}
