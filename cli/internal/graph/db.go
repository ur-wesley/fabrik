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
	"sync"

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
	// shared marks a handle owned by the process-wide pool: Close leaves it
	// open so the next Open for the same path reuses warm connections.
	shared bool
}

var (
	//nolint:gochecknoglobals // process-wide shared pool state, intentionally package-level.
	poolShared bool
	poolDBs    = map[string]*sql.DB{} //nolint:gochecknoglobals // guarded by poolMu.
	poolMu     sync.Mutex             //nolint:gochecknoglobals // guards poolShared/poolDBs.
	// ddlReady caches, per db path, the file identity observed right after the
	// in-v3 DDL + hot-path indexes were applied. A matching stat means a
	// repeated Open can skip 8+ idempotent ALTER/CREATE statements.
	ddlReady sync.Map //nolint:gochecknoglobals // map[dbPath]ddlFingerprint, process-wide by design.
)

// ddlFingerprint identifies the graph.db file state the DDL cache was built for.
type ddlFingerprint struct {
	size    int64
	modNano int64
}

// EnableSharedPool toggles the shared connection pool (used by long-lived
// hosts that open the graph store repeatedly).
func EnableSharedPool(v bool) {
	poolMu.Lock()
	poolShared = v
	poolMu.Unlock()
}

// ResetSharedPoolForTest drops pooled handles and the DDL cache so tests can
// point at fresh temp dirs.
func ResetSharedPoolForTest() {
	poolMu.Lock()
	for _, db := range poolDBs {
		closeSQLDB(db)
	}
	poolDBs = map[string]*sql.DB{}
	poolShared = false
	poolMu.Unlock()
	ddlReady.Range(func(key, _ any) bool {
		ddlReady.Delete(key)
		return true
	})
}

// invalidatePath drops any pooled handle and DDL cache entry for dbPath.
func invalidatePath(dbPath string) {
	poolMu.Lock()
	if db := poolDBs[dbPath]; db != nil {
		closeSQLDB(db)
		delete(poolDBs, dbPath)
	}
	poolMu.Unlock()
	ddlReady.Delete(dbPath)
}

// acquireDB opens (or reuses, under the shared pool) the graph database handle
// and applies connection pragmas.
func acquireDB(ctx context.Context, dbPath string) (*sql.DB, bool, error) {
	poolMu.Lock()
	if poolShared {
		if db := poolDBs[dbPath]; db != nil {
			poolMu.Unlock()
			return db, true, nil
		}
	}
	poolMu.Unlock()
	sqlDB, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		return nil, false, err
	}
	// Allow nested lookups while iterating *sql.Rows without unbounded
	// connection pooling.
	sqlDB.SetMaxOpenConns(4)
	if pingErr := sqlDB.PingContext(ctx); pingErr != nil {
		closeSQLDB(sqlDB)
		return nil, false, pingErr
	}
	if pragmaErr := setPragmas(ctx, sqlDB); pragmaErr != nil {
		closeSQLDB(sqlDB)
		return nil, false, pragmaErr
	}
	poolMu.Lock()
	defer poolMu.Unlock()
	if !poolShared {
		return sqlDB, false, nil
	}
	if db := poolDBs[dbPath]; db != nil {
		// Lost an open race: keep the pooled handle.
		closeSQLDB(sqlDB)
		return db, true, nil
	}
	poolDBs[dbPath] = sqlDB
	return sqlDB, true, nil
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
	sqlDB, shared, err := acquireDB(ctx, dbPath)
	if err != nil {
		return nil, err
	}
	have, err := readSchemaVersion(ctx, sqlDB)
	if err != nil {
		closeIfOwned(sqlDB, shared)
		return nil, err
	}
	if have != SchemaVersion {
		closeIfOwned(sqlDB, shared)
		return nil, UnsupportedSchemaErr(have)
	}
	// In-v3 column additions (ret/pkg/qname/file_imports landed after the
	// first v3 stores) and the hot-path indexes: idempotent DDL on every open
	// keeps dev stores usable without a version bump. Cached per db path so
	// repeated opens skip the statements entirely.
	if err := ensureV3Schema(ctx, dbPath, sqlDB); err != nil {
		closeIfOwned(sqlDB, shared)
		return nil, err
	}
	return &DB{Repo: root, sql: sqlDB, shared: shared}, nil
}

// closeIfOwned closes a non-pooled handle after a failed Open.
func closeIfOwned(db *sql.DB, shared bool) {
	if !shared {
		closeSQLDB(db)
	}
}

// ensureV3Schema applies the in-v3 column/index DDL once per db file state.
func ensureV3Schema(ctx context.Context, dbPath string, db *sql.DB) error {
	fp, ok := ddlStat(dbPath)
	if ok {
		if cached, hit := ddlReady.Load(dbPath); hit {
			if have, castOK := cached.(ddlFingerprint); castOK && have == fp {
				return nil
			}
		}
	}
	if err := ensureV3Columns(ctx, db); err != nil {
		return err
	}
	if err := ensureV3Indexes(ctx, db); err != nil {
		return err
	}
	if post, statOK := ddlStat(dbPath); statOK {
		ddlReady.Store(dbPath, post)
	}
	return nil
}

func ddlStat(dbPath string) (ddlFingerprint, bool) {
	st, err := os.Stat(dbPath)
	if err != nil {
		return ddlFingerprint{}, false
	}
	return ddlFingerprint{size: st.Size(), modNano: st.ModTime().UnixNano()}, true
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
	// Close any pooled handle and drop the DDL cache before the files vanish.
	invalidatePath(dbPath)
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
	if err := ensureV3Columns(ctx, sqlDB); err != nil {
		return err
	}
	return ensureV3Indexes(ctx, sqlDB)
}

// ensureV3Indexes creates the hot-path indexes added after the first v3
// stores. Idempotent: existing stores pick them up on the next Open.
func ensureV3Indexes(ctx context.Context, db *sql.DB) error {
	for _, ddl := range []string{
		`CREATE INDEX IF NOT EXISTS idx_edge_candidates_dst ON edge_candidates(dst)`,
		`CREATE INDEX IF NOT EXISTS idx_process_members_node ON process_members(node_id)`,
		`CREATE INDEX IF NOT EXISTS idx_nodes_name_lower ON nodes(lower(name)) WHERE kind != 'file'`,
	} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			return fmt.Errorf("fabrik: graph: ensure v3 index: %w", err)
		}
	}
	return nil
}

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
		`PRAGMA cache_size=-16000`,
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
	if d.shared {
		// Pooled handle: the process-wide pool owns the lifetime.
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
