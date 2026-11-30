package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/check"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// setupGraphCheckRepo builds a fresh graph index on the callgraph fixture
// and points the CLI at it via -C.
func setupGraphCheckRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join("..", "..", "internal", "graph", "testdata", "callgraph")
	var copy func(s, d string)
	copy = func(s, d string) {
		es, err := os.ReadDir(s)
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(d, 0o755))
		for _, e := range es {
			sp, dp := filepath.Join(s, e.Name()), filepath.Join(d, e.Name())
			if e.IsDir() {
				copy(sp, dp)
				continue
			}
			data, err := os.ReadFile(sp)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(dp, data, 0o644))
		}
	}
	copy(src, dir)
	st, err := issuestore.Open(context.Background(), dir)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	db, err := graph.Open(context.Background(), dir)
	require.NoError(t, err)
	_, err = db.Build(context.Background())
	require.NoError(t, err)
	require.NoError(t, db.Close())
	return dir
}

// TestGraphBuildCheckFresh pins --check on a fresh index: exit 0,
// "fresh" human output, empty stale list in JSON.
func TestGraphBuildCheckFresh(t *testing.T) {
	repo := setupGraphCheckRepo(t)
	out, err := run(t, "-C", repo, "graph", "build", "--check", "--json")
	require.NoError(t, err)
	assert.Contains(t, out, `"stale_files":0`)

	out, err = run(t, "-C", repo, "graph", "build", "--check")
	require.NoError(t, err)
	assert.Contains(t, out, "fresh")
}

// TestGraphBuildCheckStaleExit2 pins the CI hook: touching a file makes
// --check exit with code 2 via check.ExitError, and the stale path is
// listed in both human and JSON output.
func TestGraphBuildCheckStaleExit2(t *testing.T) {
	repo := setupGraphCheckRepo(t)
	appGo := filepath.Join(repo, "pkg", "app", "app.go")
	future := time.Now().Add(5 * time.Second)
	require.NoError(t, os.Chtimes(appGo, future, future))

	out, err := run(t, "-C", repo, "graph", "build", "--check")
	require.Error(t, err)
	var ee *check.ExitError
	require.ErrorAs(t, err, &ee)
	assert.Equal(t, 2, ee.Code, "stale --check must exit 2")
	assert.Contains(t, ee.Error(), "stale")
	assert.Contains(t, out, "pkg/app/app.go")

	out, err = run(t, "-C", repo, "graph", "build", "--check", "--json")
	require.Error(t, err)
	require.ErrorAs(t, err, &ee)
	assert.Equal(t, 2, ee.Code)
	assert.Contains(t, out, "pkg/app/app.go")

	// Rebuild heals staleness; --check goes green again.
	_, err = run(t, "-C", repo, "graph", "build")
	require.NoError(t, err)
	_, err = run(t, "-C", repo, "graph", "build", "--check")
	require.NoError(t, err)
}

// TestGraphRepairFTSCLI pins repair-fts at the CLI layer: JSON output
// carries repaired/row counters.
func TestGraphRepairFTSCLI(t *testing.T) {
	repo := setupGraphCheckRepo(t)
	out, err := run(t, "-C", repo, "graph", "repair-fts", "--json")
	require.NoError(t, err)
	assert.Contains(t, out, `"repaired"`)
	assert.Contains(t, out, `"fts_rows"`)

	out, err = run(t, "-C", repo, "graph", "repair-fts")
	require.NoError(t, err)
	assert.Contains(t, out, "fts")
}

// TestGraphBuildJobsFlag pins --jobs plumbing at the CLI layer: the
// resolved worker count is reported in build JSON.
func TestGraphBuildJobsFlag(t *testing.T) {
	repo := setupGraphCheckRepo(t)
	out, err := run(t, "-C", repo, "graph", "build", "--jobs", "7", "--json")
	require.NoError(t, err)
	assert.Contains(t, out, `"jobs":7`)
}
