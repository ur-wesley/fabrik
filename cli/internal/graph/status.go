package graph

import (
	"context"
	"strconv"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// RepoStatus is status health for repoRoot. Legacy schema stores return
// needs_fresh instead of an Open error (graph status / GUI banner).
func RepoStatus(ctx context.Context, repoRoot string) (StatusResult, error) {
	//nolint:contextcheck // RequireRepo has no ctx API.
	root, err := store.RequireRepo(repoRoot)
	if err != nil {
		return StatusResult{}, err
	}
	db, err := Open(ctx, root)
	if err != nil {
		if v, ok := ParseUnsupportedSchema(err); ok {
			return StatusResult{
				Indexed:       false,
				SchemaVersion: v,
				NeedsFresh:    true,
			}, nil
		}
		return StatusResult{}, err
	}
	defer closeGraphDB(db)
	return db.Status(ctx)
}

func (d *DB) Status(ctx context.Context) (StatusResult, error) {
	idx, err := d.indexed(ctx)
	if err != nil {
		return StatusResult{}, err
	}
	if !idx {
		return StatusResult{Indexed: false, SchemaVersion: SchemaVersion}, nil
	}
	res := StatusResult{Indexed: true, SchemaVersion: SchemaVersion}
	if countErr := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM files`).Scan(&res.Files); countErr != nil {
		return StatusResult{}, countErr
	}
	if countErr := d.sql.QueryRowContext(
		ctx, `SELECT COUNT(*) FROM nodes WHERE kind != 'file'`,
	).Scan(&res.Symbols); countErr != nil {
		return StatusResult{}, countErr
	}
	if countErr := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM edges`).Scan(&res.Edges); countErr != nil {
		return StatusResult{}, countErr
	}
	res.FTSOk = d.ftsHealthy(ctx, res.Symbols)
	if n, countErr := countAll(ctx, d, `SELECT COUNT(*) FROM communities`); countErr == nil {
		res.Communities = n
	}
	if n, countErr := countAll(ctx, d, `SELECT COUNT(*) FROM processes`); countErr == nil {
		res.Processes = n
	}
	stale, err := d.countStale(ctx)
	if err != nil {
		return StatusResult{}, err
	}
	res.StaleFiles = stale
	res.Stale = stale > 0
	var last string
	lastQuery := `SELECT value FROM meta WHERE key = 'last_build'`
	if queryErr := d.sql.QueryRowContext(ctx, lastQuery).Scan(&last); queryErr != nil {
		last = ""
	}
	if last != "" {
		if unix, parseErr := parseUnix(last); parseErr == nil {
			res.LastBuildAt = unix.UTC().Format(time.RFC3339)
		} else {
			res.LastBuildAt = last
		}
	}
	return res, nil
}

// ftsHealthy reports whether the FTS5 seed table mirrors the symbol nodes
// (spec section 1.1 fts_ok). Read tools never block on it; status surfaces
// the signal.
func (d *DB) ftsHealthy(ctx context.Context, symbols int) bool {
	var n int
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM fts_symbols`).Scan(&n); err != nil {
		return false
	}
	if symbols == 0 {
		return true
	}
	return n == symbols
}

func countAll(ctx context.Context, d *DB, q string) (int, error) {
	var n int
	if err := d.sql.QueryRowContext(ctx, q).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func parseUnix(s string) (time.Time, error) {
	sec, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(sec, 0), nil
}

func (d *DB) countStale(ctx context.Context) (int, error) {
	paths, err := d.stalePaths(ctx)
	if err != nil {
		return 0, err
	}
	return len(paths), nil
}
