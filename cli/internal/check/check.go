// Package check implements `fabrik check`.
package check

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/plugin"
	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type ExitError struct {
	Code int
	// Msg overrides the default stderr text. Empty keeps the legacy
	// "store not ready" message used by `fabrik check`.
	Msg string
}

func (e *ExitError) Error() string {
	if e.Msg != "" {
		return e.Msg
	}
	return "fabrik check: store not ready"
}

type RepoResult struct {
	IssuesStore  string `json:"issues_store"`
	IssuesPath   string `json:"issues_path"`
	Graph        string `json:"graph"`
	GraphPath    string `json:"graph_path"`
	SchemaIssues int    `json:"schema_issues"`
	SchemaGraph  int    `json:"schema_graph"`
	Issues       int    `json:"issues"`
	GraphFiles   int    `json:"graph_files"`
	// Memory stats are text-output only (spec v2/check.md: repo JSON has
	// issues/graph only; mem check JSON is separate). json:"-" keeps
	// PrintJSONTo output unchanged.
	Memory       string `json:"-"`
	Observations int    `json:"-"`
	Sessions     int    `json:"-"`
	Projects     int    `json:"-"`
}

func Run(ctx context.Context, repoRoot string) (RepoResult, int) {
	if repoRoot == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return RepoResult{}, 1
		}
		repoRoot = cwd
	}
	abs, err := filepath.Abs(repoRoot)
	if err != nil {
		return RepoResult{}, 1
	}

	res := RepoResult{
		IssuesPath: store.IssuesDBPath(abs),
		GraphPath:  store.GraphDBPath(abs),
	}

	if !fileExists(res.IssuesPath) {
		res.IssuesStore = "missing"
		res.Graph = "missing"
		fillMemory(ctx, &res)
		return res, 1
	}
	res.IssuesStore = "ok"

	st, err := issuestore.Open(ctx, abs)
	if err != nil {
		res.IssuesStore = "missing"
		res.Graph = "missing"
		fillMemory(ctx, &res)
		return res, 1
	}
	defer st.Close()
	if v, err := sqlmigrate.CurrentVersion(ctx, st.DB); err == nil {
		res.SchemaIssues = v
	}
	if err := countTable(ctx, st.DB, "issues", &res.Issues); err != nil {
		res.Issues = 0
	}

	if _, err := os.Stat(res.GraphPath); err != nil {
		res.Graph = "missing"
		fillMemory(ctx, &res)
		return res, 0
	}
	res.Graph = "ok"

	db, err := sql.Open("sqlite", res.GraphPath)
	if err != nil {
		res.Graph = "missing"
		fillMemory(ctx, &res)
		return res, 0
	}
	defer db.Close()
	if v, err := graphSchemaVersion(ctx, db); err == nil {
		res.SchemaGraph = v
	}
	_ = countTable(ctx, db, "files", &res.GraphFiles)
	fillMemory(ctx, &res)
	return res, 0
}

// fillMemory populates the text-only memory stats via memory.Check.
// Errors are ignored: an unavailable memory.db prints as "memory missing".
func fillMemory(ctx context.Context, res *RepoResult) {
	res.Memory = "missing"
	if mem, err := memory.Check(ctx); err == nil {
		res.Memory = mem.Memory
		res.Observations = mem.Observations
		res.Sessions = mem.Sessions
		res.Projects = len(mem.Projects)
	}
}

func countTable(ctx context.Context, db *sql.DB, table string, out *int) error {
	return db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(out)
}

// graphSchemaVersion reads the v3 meta.schema_version, falling back to the
// legacy sqlmigrate generation for pre-v3 stores (0 when unreadable).
func graphSchemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var tables int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sqlite_master WHERE name = 'meta'`).Scan(&tables); err != nil {
		return 0, err
	}
	if tables > 0 {
		var raw string
		if err := db.QueryRowContext(ctx,
			`SELECT value FROM meta WHERE key = 'schema_version'`).Scan(&raw); err == nil {
			var n int
			if _, err := fmt.Sscanf(raw, "%d", &n); err == nil {
				return n, nil
			}
		}
	}
	if v, err := sqlmigrate.CurrentVersion(ctx, db); err == nil {
		return v, nil
	}
	return 0, fmt.Errorf("fabrik: graph schema version unreadable")
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func Print(out io.Writer, r RepoResult) {
	fmt.Fprintf(out, "issues %s  schema %d  issues %d\n", r.IssuesStore, r.SchemaIssues, r.Issues)
	fmt.Fprintf(out, "graph %s  graph_files %d\n", r.Graph, r.GraphFiles)
	if r.Memory == "ok" {
		fmt.Fprintf(out, "memory ok  observations %d  projects %d\n", r.Observations, r.Projects)
	} else {
		fmt.Fprintln(out, "memory missing")
	}
}

func PrintJSONTo(out io.Writer, r RepoResult) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// PrintPluginAdvisory prints a machine-level freshness warning when the
// global Antigravity/Gemini CLI plugin copy (~/.gemini/config/plugins/fabrik)
// is missing or older than the embedded source. Advisory only: it never
// affects the check exit code. Unresolvable home is silently skipped.
func PrintPluginAdvisory(out io.Writer) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	if adv := plugin.Advisory(home); adv != "" {
		fmt.Fprintln(out, adv)
	}
}
