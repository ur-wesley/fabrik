package mcpserver

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

const (
	// issuePoolEnv forces the pooled issue-store path on ("on"/"1") or off
	// ("off"/"0"). Unset keeps the automatic policy below.
	issuePoolEnv = "FABRIK_MCP_STORE_POOL"
	// issuePoolIdleConns is how many pooled connections stay warm per repo.
	// MaxOpenConns stays unlimited so concurrent tool calls never queue behind
	// each other on the shared handle.
	issuePoolIdleConns = 8
)

// pooledIssueDB is one migrated, schema-checked issues.db handle per repo root.
// Warm MCP calls borrow a connection from it instead of re-running
// ApplySQLite + sql.Open + Ping + checkMetaSchema on every tool call.
type pooledIssueDB struct {
	root string
	path string
	db   *sql.DB
	info os.FileInfo
}

var (
	//nolint:gochecknoglobals // process-wide pool keyed by repo root.
	issuePoolMu sync.Mutex
	//nolint:gochecknoglobals // guarded by issuePoolMu.
	issuePoolByRoot = map[string]*pooledIssueDB{}
)

func openIssueStore(ctx context.Context, projectPath string) (*issuestore.Store, error) {
	start := projectPath
	if start == "" {
		wd, err := sessionCwd(ctx)
		if err != nil {
			return nil, err
		}
		start = wd
	}
	//nolint:contextcheck // store.RequireRepo shells out to git; no context API exists upstream.
	root, err := store.RequireRepo(start)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	autoImportRepoBestEffort(ctx, root)
	if st, ok, perr := pooledIssueStore(ctx, root); perr != nil {
		return nil, mapStoreErr(perr)
	} else if ok {
		return st, nil
	}
	st, err := issuestore.Open(ctx, root)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	return st, nil
}

// pooledIssueStore hands out an *issuestore.Store whose DB is a thin connector
// over the shared pooled handle, so a handler's deferred st.Close() releases the
// borrowed connection instead of closing the shared *sql.DB. It reports ok=false
// when pooling is disabled for this repo, leaving the caller on the plain path.
func pooledIssueStore(ctx context.Context, root string) (*issuestore.Store, bool, error) {
	if !issueStorePoolEligible(root) {
		return nil, false, nil
	}
	pooled, err := acquirePooledIssueDB(ctx, root)
	if err != nil {
		return nil, false, err
	}
	return &issuestore.Store{Repo: root, DB: sql.OpenDB(borrowedConnector{pool: pooled.db})}, true, nil
}

// acquirePooledIssueDB returns the pooled handle for root, opening (and
// migrating) it once. A handle whose database file was deleted or replaced is
// dropped and rebuilt so a recreated repo never keeps serving a stale inode.
func acquirePooledIssueDB(ctx context.Context, root string) (*pooledIssueDB, error) {
	issuePoolMu.Lock()
	entry := issuePoolByRoot[root]
	issuePoolMu.Unlock()
	if entry != nil {
		if !entry.stale() {
			return entry, nil
		}
		dropPooledIssueDB(root, entry)
	}

	// Cold path: issuestore.Open migrates and validates the schema once; that
	// same *sql.DB becomes the pooled handle (no second open).
	st, err := issuestore.Open(ctx, root)
	if err != nil {
		return nil, err
	}
	db := st.DB
	db.SetMaxOpenConns(0)
	db.SetMaxIdleConns(issuePoolIdleConns)
	dbPath := store.IssuesDBPath(root)
	info, serr := os.Stat(dbPath)
	if serr != nil {
		closeQuiet(db)
		return nil, serr
	}
	fresh := &pooledIssueDB{root: root, path: dbPath, db: db, info: info}

	issuePoolMu.Lock()
	existing := issuePoolByRoot[root]
	if existing != nil && !existing.stale() {
		issuePoolMu.Unlock()
		// Another goroutine won the cold race; keep its handle.
		closeQuiet(fresh.db)
		return existing, nil
	}
	issuePoolByRoot[root] = fresh
	issuePoolMu.Unlock()
	if existing != nil {
		closeQuiet(existing.db)
	}
	return fresh, nil
}

// stale reports whether the pooled handle still points at the current db file.
func (p *pooledIssueDB) stale() bool {
	info, err := os.Stat(p.path)
	if err != nil {
		return true
	}
	return !os.SameFile(p.info, info)
}

func dropPooledIssueDB(root string, entry *pooledIssueDB) {
	issuePoolMu.Lock()
	if issuePoolByRoot[root] == entry {
		delete(issuePoolByRoot, root)
	}
	issuePoolMu.Unlock()
	closeQuiet(entry.db)
}

// CloseIssueStorePool drops every pooled issues.db handle. Long-lived hosts call
// it on shutdown; tests call it before deleting fixture directories, because an
// open SQLite handle blocks directory removal on Windows.
func CloseIssueStorePool() {
	issuePoolMu.Lock()
	pool := issuePoolByRoot
	issuePoolByRoot = map[string]*pooledIssueDB{}
	issuePoolMu.Unlock()
	for _, entry := range pool {
		closeQuiet(entry.db)
	}
}

// issueStorePoolEligible decides whether a repo may keep a pooled handle open
// between tool calls. Throwaway repositories (test fixtures, scratch dirs under
// the OS temp dir) are deliberately excluded: pinning their file would block
// deletion, and they never see a second call anyway.
func issueStorePoolEligible(root string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(issuePoolEnv))) {
	case "off", "0", "false", "no":
		return false
	case "on", "1", "true", "yes":
		return true
	}
	if strings.HasSuffix(strings.ToLower(os.Args[0]), ".test") ||
		strings.HasSuffix(strings.ToLower(os.Args[0]), ".test.exe") {
		return false
	}
	tmp := strings.TrimSpace(os.TempDir())
	if tmp == "" {
		return true
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	return !pathWithin(filepath.Clean(tmp), filepath.Clean(absRoot))
}

// pathWithin reports whether child is base itself or lives underneath it.
func pathWithin(base, child string) bool {
	rel, err := filepath.Rel(base, child)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// --- borrowed-connection shim ---------------------------------------------

// borrowedConnector builds *sql.DB handles whose connections are borrowed from a
// long-lived pooled *sql.DB. Closing the handle returns the connection to the
// pool instead of tearing the pool down, which is what keeps issuestore.Store's
// Close semantics intact for callers that pool nothing themselves.
type borrowedConnector struct {
	pool *sql.DB
}

func (c borrowedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.pool.Conn(ctx)
	if err != nil {
		return nil, err
	}
	return &borrowedConn{conn: conn}, nil
}

func (c borrowedConnector) Driver() driver.Driver { return c }

// Open exists only to satisfy driver.Driver; connections are always borrowed.
func (c borrowedConnector) Open(string) (driver.Conn, error) {
	return nil, errors.New("mcpserver: borrowed sqlite connections are connector-only")
}

type borrowedConn struct {
	conn *sql.Conn
}

func (c *borrowedConn) Prepare(query string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), query)
}

func (c *borrowedConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	stmt, err := c.conn.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return &borrowedStmt{stmt: stmt}, nil
}

// Close returns the borrowed connection to the pool.
func (c *borrowedConn) Close() error                   { return c.conn.Close() }
func (c *borrowedConn) Ping(ctx context.Context) error { return c.conn.PingContext(ctx) }

// ResetSession keeps the pooled connection reusable: the inner pool already
// resets state when it hands a connection out.
func (c *borrowedConn) ResetSession(context.Context) error { return nil }

func (c *borrowedConn) IsValid() bool { return true }

func (c *borrowedConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *borrowedConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.conn.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.IsolationLevel(opts.Isolation),
		ReadOnly:  opts.ReadOnly,
	})
	if err != nil {
		return nil, err
	}
	return &borrowedTx{tx: tx}, nil
}

func (c *borrowedConn) ExecContext(
	ctx context.Context, query string, args []driver.NamedValue,
) (driver.Result, error) {
	return c.conn.ExecContext(ctx, query, namedValuesToArgs(args)...)
}

func (c *borrowedConn) QueryContext(
	ctx context.Context, query string, args []driver.NamedValue,
) (driver.Rows, error) {
	rows, err := c.conn.QueryContext(ctx, query, namedValuesToArgs(args)...)
	if err != nil {
		return nil, err
	}
	return newBorrowedRows(rows)
}

type borrowedStmt struct {
	stmt *sql.Stmt
}

func (s *borrowedStmt) Close() error { return s.stmt.Close() }

// NumInput returns -1: the driver resolves the parameter count itself.
func (s *borrowedStmt) NumInput() int { return -1 }

func (s *borrowedStmt) Exec(args []driver.Value) (driver.Result, error) {
	return s.stmt.ExecContext(context.Background(), valuesToArgs(args)...)
}

func (s *borrowedStmt) Query(args []driver.Value) (driver.Rows, error) {
	rows, err := s.stmt.QueryContext(context.Background(), valuesToArgs(args)...)
	if err != nil {
		return nil, err
	}
	return newBorrowedRows(rows)
}

type borrowedTx struct {
	tx *sql.Tx
}

func (t *borrowedTx) Commit() error   { return t.tx.Commit() }
func (t *borrowedTx) Rollback() error { return t.tx.Rollback() }

// borrowedRows adapts *sql.Rows to driver.Rows, caching the column names so
// Columns never has to report an error.
type borrowedRows struct {
	rows *sql.Rows
	cols []string
}

func newBorrowedRows(rows *sql.Rows) (driver.Rows, error) {
	cols, err := rows.Columns()
	if err != nil {
		closeQuiet(rows)
		return nil, err
	}
	return &borrowedRows{rows: rows, cols: cols}, nil
}

func (r *borrowedRows) Columns() []string { return r.cols }

func (r *borrowedRows) Close() error { return r.rows.Close() }

func (r *borrowedRows) Next(dest []driver.Value) error {
	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			return err
		}
		return io.EOF
	}
	// driver.Value is a defined interface type; database/sql only scans into *any.
	scratch := make([]any, len(dest))
	ptrs := make([]any, len(dest))
	for i := range dest {
		ptrs[i] = &scratch[i]
	}
	if err := r.rows.Scan(ptrs...); err != nil {
		return err
	}
	for i := range dest {
		dest[i] = scratch[i]
	}
	return nil
}

// namedValuesToArgs re-wraps driver arguments for *sql.Conn, keeping named
// parameters intact so the shim never narrows what callers may send.
func namedValuesToArgs(args []driver.NamedValue) []any {
	if len(args) == 0 {
		return nil
	}
	out := make([]any, len(args))
	for i, arg := range args {
		if arg.Name != "" {
			out[i] = sql.Named(arg.Name, arg.Value)
			continue
		}
		out[i] = arg.Value
	}
	return out
}

func valuesToArgs(args []driver.Value) []any {
	if len(args) == 0 {
		return nil
	}
	out := make([]any, len(args))
	for i, arg := range args {
		out[i] = arg
	}
	return out
}

// --- repo auto-import -----------------------------------------------------

// autoImportRepoBestEffort merges changed .fabrik/export snapshots before a
// store read. Import failures must not block the MCP tool. Explicit
// FABRIK_MEMORY_DIR overrides stay isolated from repo snapshots.
func autoImportRepoBestEffort(ctx context.Context, root string) {
	if memoryDirOverride(ctx) {
		return
	}
	//nolint:errcheck // best-effort auto-import; store reads stay available.
	_, _ = export.ImportRepoIfChanged(ctx, root)
}

// memoryDirOverride reports whether an explicit memory directory override is in
// effect, either for this session or for the process.
func memoryDirOverride(ctx context.Context) bool {
	if strings.TrimSpace(sessionConfigOrEnv(ctx).MemoryDir) != "" {
		return true
	}
	return strings.TrimSpace(os.Getenv("FABRIK_MEMORY_DIR")) != ""
}

// afterMemoryWrite debounces a repo memory export when cwd is inside a repo.
func afterMemoryWrite(ctx context.Context) {
	if memoryDirOverride(ctx) {
		return
	}
	wd, err := sessionCwd(ctx)
	if err != nil {
		return
	}
	root, ok := store.RepoRootContext(ctx, wd)
	if !ok {
		return
	}
	//nolint:errcheck // best-effort debounced export.
	_ = export.PublishMemoryAfterSave(root)
}

func afterIssueWrite(ctx context.Context, st *issuestore.Store, issueID string, publish bool) error {
	if !publish {
		return nil
	}
	if err := export.PublishAfterSave(ctx, st, issueID, "write"); err != nil {
		return mapStoreErr(err)
	}
	return nil
}

func openGraphDB(ctx context.Context, projectPath string) (*graph.DB, error) {
	start := projectPath
	if start == "" {
		wd, err := sessionCwd(ctx)
		if err != nil {
			return nil, err
		}
		start = wd
	}
	db, err := graph.Open(ctx, start)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	return db, nil
}

func mapStoreErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, store.ErrNoStore) {
		return errors.New("no store (run fabrik init)")
	}
	if isStoreBusy(err) {
		return errors.New("store busy (another fabrik process holds the lock)")
	}
	var save *export.SaveExportError
	if errors.As(err, &save) {
		return save
	}
	return err
}

func isStoreBusy(err error) bool {
	if errors.Is(err, sql.ErrConnDone) {
		return false
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "database is locked") || strings.Contains(msg, "sqlite_busy") {
		return true
	}
	if strings.Contains(msg, "lock wait timeout") || strings.Contains(msg, "cannot acquire lock") {
		return true
	}
	return false
}
