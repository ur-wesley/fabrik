package issuestore

import (
	"context"
	"database/sql"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type Store struct {
	DB   *sql.DB
	Repo string
}

// dbtx is the query surface shared by *sql.DB and *sql.Tx so store helpers can
// run either standalone or inside a real SQLite transaction.
type dbtx interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// withTx runs fn inside a SQLite transaction, rolling back on error and
// committing only when fn returns nil.
func (s *Store) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackQuiet(tx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Open opens (creating on demand) the .fabrik/issues.db SQLite store under
// repoRoot and applies pending sql/issues migrations.
func Open(ctx context.Context, repoRoot string) (*Store, error) {
	dbPath := store.IssuesDBPath(repoRoot)
	if _, err := sqlmigrate.ApplySQLite(ctx, "issues", dbPath); err != nil {
		return nil, StoreErr(err)
	}
	db, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	if err != nil {
		return nil, StoreErr(err)
	}
	db.SetMaxOpenConns(1)
	if perr := db.PingContext(ctx); perr != nil {
		closeQuiet(db)
		return nil, StoreErr(perr)
	}
	if merr := checkMetaSchema(ctx, db); merr != nil {
		closeQuiet(db)
		return nil, merr
	}
	return &Store{Repo: repoRoot, DB: db}, nil
}

// Close releases the store handle. sql.DB.Close is idempotent, so deferred
// double-close after an explicit Close is safe.
func (s *Store) Close() error {
	if s == nil || s.DB == nil {
		return nil
	}
	return s.DB.Close()
}

// RepoPath returns the repo root owning this store.
func (s *Store) RepoPath() string {
	if s == nil {
		return ""
	}
	return s.Repo
}

func checkMetaSchema(ctx context.Context, db *sql.DB) error {
	var val string
	err := db.QueryRowContext(ctx, `SELECT value FROM meta WHERE name = 'schema_version'`).Scan(&val)
	if err != nil {
		if isNoTable(err) {
			return nil
		}
		return StoreErr(err)
	}
	max, err := sqlmigrate.MaxVersion("issues")
	if err != nil {
		return StoreErr(err)
	}
	have, _ := parseInt(val)
	if have > max {
		return &sqlmigrate.ErrSchemaNewer{Store: "issues", Have: have, Binary: max}
	}
	return nil
}

// SupportedSchemaVersion returns the highest issues schema version this binary
// reads and writes. It lets long-lived hosts (the shared MCP daemon) detect a
// schema-capability upgrade that a semver comparison cannot see, e.g. two dev
// rebuilds reporting the same version string. Returns 0 when the embedded
// migration set cannot be inspected.
func SupportedSchemaVersion() int {
	max, err := sqlmigrate.MaxVersion("issues")
	if err != nil {
		return 0
	}
	return max
}

func parseInt(s string) (int, bool) {
	var n int
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func isNoTable(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "doesn't exist") ||
		strings.Contains(msg, "not found")
}
