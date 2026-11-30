package export

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type ObservationsResult struct {
	Path  string
	Count int
}

func Observations(ctx context.Context) (ObservationsResult, error) {
	db, err := memory.OpenReadOnly(ctx)
	if err != nil {
		return ObservationsResult{}, err
	}
	if db == nil {
		ddir, derr := store.FabrikDir()
		if derr != nil {
			return ObservationsResult{}, derr
		}
		path := filepath.Join(ddir, "export", "observations.jsonl")
		if merr := os.MkdirAll(filepath.Dir(path), fileutil.DirPerm); merr != nil {
			return ObservationsResult{}, merr
		}
		f, ferr := os.Create(filepath.Clean(path)) //nolint:gosec // path built from store dir + fixed filename
		if ferr != nil {
			return ObservationsResult{}, ferr
		}
		if cerr := f.Close(); cerr != nil {
			return ObservationsResult{}, cerr
		}
		return ObservationsResult{Count: 0, Path: path}, nil
	}
	defer closeQuiet(db)

	rows, err := db.QueryContext(ctx, `
		SELECT id, session_id, project, kind, title, body, topic_key, symbol_id, created_at
		FROM observations ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return ObservationsResult{}, err
	}
	defer closeQuiet(rows)

	dir, err := store.FabrikDir()
	if err != nil {
		return ObservationsResult{}, err
	}
	exportDir := filepath.Join(dir, "export")
	if merr := os.MkdirAll(exportDir, fileutil.DirPerm); merr != nil {
		return ObservationsResult{}, merr
	}
	path := filepath.Join(exportDir, "observations.jsonl")
	f, err := os.Create(filepath.Clean(path)) //nolint:gosec // path built from store dir + fixed filename
	if err != nil {
		return ObservationsResult{}, err
	}
	defer closeQuiet(f)
	enc := json.NewEncoder(f)
	count := 0
	for rows.Next() {
		var o memory.Observation
		var sessionID, topicKey, symbolID *string
		if err := rows.Scan(
			&o.ID, &sessionID, &o.Project, &o.Kind, &o.Title, &o.Body,
			&topicKey, &symbolID, &o.CreatedAt,
		); err != nil {
			return ObservationsResult{}, err
		}
		o.SessionID = sessionID
		o.TopicKey = topicKey
		o.SymbolID = symbolID
		if err := enc.Encode(o); err != nil {
			return ObservationsResult{}, err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return ObservationsResult{}, err
	}
	return ObservationsResult{Count: count, Path: path}, nil
}
