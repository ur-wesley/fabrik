package graph

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

//go:embed schema.sql
var schemaSQL string

// SchemaVersion is the graph schema version this binary writes and reads.
// Older databases are refused (no migration path); see UnsupportedSchemaErr.
const SchemaVersion = 3

// UnsupportedSchemaErr is returned by Open when the on-disk graph.db has a
// schema version other than SchemaVersion. The fix is always a fresh build.
func UnsupportedSchemaErr(have int) error {
	return fmt.Errorf("graph schema v%d unsupported, run: fabrik graph build --fresh", have)
}

// ParseUnsupportedSchema reports the on-disk schema version when Open refused
// a legacy store.
func ParseUnsupportedSchema(err error) (version int, ok bool) {
	if err == nil {
		return 0, false
	}
	msg := err.Error()
	const prefix = "graph schema v"
	if !strings.HasPrefix(msg, prefix) || !strings.Contains(msg, "unsupported") {
		return 0, false
	}
	rest := strings.TrimPrefix(msg, prefix)
	if _, err := fmt.Sscanf(rest, "%d", &version); err != nil {
		return 0, false
	}
	return version, true
}

type DB struct {
	sql  *sql.DB
	Repo string
}

func Open(ctx context.Context, repoRoot string) (*DB, error) {
	//nolint:contextcheck // RequireRepo has no ctx API.
	root, err := store.RequireRepo(repoRoot)
	if err != nil {
		return nil, err
	}
	dbPath := store.GraphDBPath(root)
	if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
		if createErr := createV3(ctx, dbPath); createErr != nil {
			return nil, createErr
		}
	}
	sqlDB, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		return nil, err
	}
	// Do not clamp graph.db to 1 open connection: read queries (Context360, Rename, etc.)
	// execute nested lookups while iterating *sql.Rows.
	if pingErr := sqlDB.PingContext(ctx); pingErr != nil {
		closeSQLDB(sqlDB)
		return nil, pingErr
	}
	if pragmaErr := setPragmas(ctx, sqlDB); pragmaErr != nil {
		closeSQLDB(sqlDB)
		return nil, pragmaErr
	}
	have, err := readSchemaVersion(ctx, sqlDB)
	if err != nil {
		closeSQLDB(sqlDB)
		return nil, err
	}
	if have != SchemaVersion {
		closeSQLDB(sqlDB)
		return nil, UnsupportedSchemaErr(have)
	}
	// In-v3 column additions (ret/pkg/qname/file_imports landed after the
	// first v3 stores): idempotent ALTERs on every open keep dev stores
	// usable without a version bump. EnsureV3 runs the same set for
	// greenfields; the schema.sql DDL stays authoritative.
	if err := ensureV3Columns(ctx, sqlDB); err != nil {
		closeSQLDB(sqlDB)
		return nil, err
	}
	return &DB{Repo: root, sql: sqlDB}, nil
}

// FreshBuild deletes graph.db* sidecars and rebuilds the v3 store from
// zero. It never tries to open an old database first, so it also repairs
// v1/v2 stores that Open would refuse.
func FreshBuild(ctx context.Context, repoRoot string) (BuildResult, error) {
	//nolint:contextcheck // RequireRepo has no ctx API.
	root, err := store.RequireRepo(repoRoot)
	if err != nil {
		return BuildResult{}, err
	}
	dbPath := store.GraphDBPath(root)
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm", dbPath + "-journal", dbPath + ".bak"} {
		removeFileQuietly(p)
	}
	db, err := Open(ctx, root)
	if err != nil {
		return BuildResult{}, err
	}
	defer closeGraphDB(db)
	res, err := db.Build(ctx)
	if err != nil {
		return BuildResult{}, err
	}
	res.Fresh = true
	return res, nil
}

func createV3(ctx context.Context, dbPath string) error {
	return EnsureV3(ctx, dbPath)
}

// EnsureV3 applies the v3 DDL to dbPath (creating the file when missing)
// and stamps meta.schema_version. It never deletes existing tables or
// rows: use FreshBuild for a clean break from v1/v2 stores.
func EnsureV3(ctx context.Context, dbPath string) error {
	if err := os.MkdirAll(filepath.Dir(dbPath), fileutil.DirPerm); err != nil {
		return err
	}
	sqlDB, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		return err
	}
	defer closeSQLDB(sqlDB)
	if err := sqlDB.PingContext(ctx); err != nil {
		return err
	}
	if _, err := sqlDB.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("fabrik: graph: create v3 schema: %w", err)
	}
	return ensureV3Columns(ctx, sqlDB)
}

// ensureV3Columns applies idempotent in-v3 additions (new columns since
// the first v3 stores, plus the file_imports table) so older v3 files
// keep working without a version bump or a --fresh rebuild.

// ensureV3Columns applies idempotent in-v3 additions (new columns since
// the first v3 stores, plus the file_imports table) so older v3 files
// keep working without a version bump or a --fresh rebuild.
func ensureV3Columns(ctx context.Context, db *sql.DB) error {
	for _, ddl := range []string{
		`ALTER TABLE nodes ADD COLUMN ret TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE nodes ADD COLUMN qname TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE files ADD COLUMN pkg TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE nodes ADD COLUMN x REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE nodes ADD COLUMN y REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE communities ADD COLUMN x REAL NOT NULL DEFAULT 0`,
		`ALTER TABLE communities ADD COLUMN y REAL NOT NULL DEFAULT 0`,
		`CREATE TABLE IF NOT EXISTS file_imports (
			path TEXT NOT NULL,
			alias TEXT NOT NULL DEFAULT '',
			orig TEXT NOT NULL DEFAULT '',
			target TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (path, alias, target)
		)`,
	} {
		if err := execIgnDupColumn(ctx, db, ddl); err != nil {
			return err
		}
	}
	return nil
}

// execIgnDupColumn runs a schema ALTER, ignoring "duplicate column"
// when the store already carries it.
func execIgnDupColumn(ctx context.Context, db *sql.DB, ddl string) error {
	if _, err := db.ExecContext(ctx, ddl); err != nil {
		if strings.Contains(err.Error(), "duplicate column name") {
			return nil
		}
		return err
	}
	return nil
}

func setPragmas(ctx context.Context, db *sql.DB) error {
	for _, p := range []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA synchronous=NORMAL`,
		`PRAGMA cache_size=-64000`,
		`PRAGMA busy_timeout=5000`,
		`PRAGMA foreign_keys=ON`,
	} {
		if _, err := db.ExecContext(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// readSchemaVersion returns the store's schema generation: meta.schema_version
// for v3 stores, the max sqlmigrate version for v1 stores, or 1 when the
// file has neither (legacy or foreign content).
func readSchemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var tables int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE name = 'meta'`).Scan(&tables); err != nil {
		return 0, err
	}
	if tables > 0 {
		var v string
		queryErr := db.QueryRowContext(ctx,
			`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&v)
		if queryErr == nil {
			var n int
			if _, scanErr := fmt.Sscanf(v, "%d", &n); scanErr == nil && n > 0 {
				return n, nil
			}
		} else if !errors.Is(queryErr, sql.ErrNoRows) {
			return 0, queryErr
		}
		// meta exists but carries no version: treat as v1 legacy.
		return 1, nil
	}
	var mig int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE name = 'schema_migrations'`).Scan(&mig); err != nil {
		return 0, err
	}
	if mig > 0 {
		var max sql.NullInt64
		if err := db.QueryRowContext(ctx,
			`SELECT MAX(version) FROM schema_migrations`).Scan(&max); err != nil {
			return 0, err
		}
		if max.Valid && max.Int64 > 0 {
			return int(max.Int64), nil
		}
		return 1, nil
	}
	return 1, nil
}

func (d *DB) Close() error {
	if d == nil || d.sql == nil {
		return nil
	}
	return d.sql.Close()
}

func (d *DB) requireIndexed(ctx context.Context) error {
	var n int
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM files`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrEmpty
	}
	return nil
}

func (d *DB) indexed(ctx context.Context) (bool, error) {
	var n int
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM files`).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

func (d *DB) loadNode(ctx context.Context, id string) (Node, error) {
	var n Node
	var kind string
	var community sql.NullInt64
	err := d.sql.QueryRowContext(ctx, `
		SELECT id, kind, name, path, signature, lang, line, endline, doc,
		       community, pagerank, godnode
		FROM nodes WHERE id = ?`, id).
		Scan(&n.ID, &kind, &n.Name, &n.Path, &n.Signature, &n.Lang,
			&n.Line, &n.Endline, &n.Doc, &community, &n.Pagerank, &n.Godnode)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Node{}, fmt.Errorf("fabrik: node %s not found", id)
		}
		return Node{}, err
	}
	n.Kind = kind
	if community.Valid {
		n.Community = int(community.Int64)
	}
	return n, nil
}
