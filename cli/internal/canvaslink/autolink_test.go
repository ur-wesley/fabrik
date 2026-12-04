package canvaslink

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/sqliteutil"
)

func useTempCanvas(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
}

func seedGraphRepo(t *testing.T, paths ...string) string {
	t.Helper()
	repo := t.TempDir()
	ctx := context.Background()
	st, err := issuestore.Open(ctx, repo)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	dbPath := filepath.Join(repo, ".fabrik", "graph.db")
	require.NoError(t, graph.EnsureV3(ctx, dbPath))
	sqlDB, err := sql.Open("sqlite", sqliteutil.DSN(dbPath))
	require.NoError(t, err)
	t.Cleanup(func() { closeQuiet(sqlDB) })
	for _, p := range paths {
		abs := filepath.Join(repo, filepath.FromSlash(p))
		require.NoError(t, os.MkdirAll(filepath.Dir(abs), 0o755))
		require.NoError(t, os.WriteFile(abs, []byte("package x"), 0o644))
		_, err = sqlDB.ExecContext(ctx,
			`INSERT INTO files (path, lang, mtime, size, hash) VALUES (?, 'go', 1, 1, 'h')`,
			p)
		require.NoError(t, err)
		_, err = sqlDB.ExecContext(ctx,
			`INSERT INTO nodes (id, kind, name, path, lang, line, endline) VALUES (?, 'file', ?, ?, 'go', 1, 0)`,
			"file:"+p, filepath.Base(p), p)
		require.NoError(t, err)
		sym := "sym:" + p + ":Fn"
		_, err = sqlDB.ExecContext(ctx,
			`INSERT INTO nodes (id, kind, name, path, lang, line, endline, signature)`+
				` VALUES (?, 'func', 'Fn', ?, 'go', 1, 1, 'func Fn()')`,
			sym, p)
		require.NoError(t, err)
	}
	return repo
}

func TestAutoLinkBoard_virtual_strips_and_suggests(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	p, err := canvasstore.CreateProject(ctx, "virtual", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "B")
	require.NoError(t, err)
	br, err := canvasstore.CreateBranch(ctx, b.ID, "main", "", "")
	require.NoError(t, err)

	_, err = canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "idea", Title: "A",
		FileRefsJSON: `["cli/internal/foo.go","not valid","bogus sym"]`,
		Body:         "see cli/internal/foo.go",
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "idea", Title: "B",
		FileRefsJSON: `["cli/internal/bar.go"]`,
	})
	require.NoError(t, err)

	res, err := AutoLinkBoard(ctx, b.ID, false)
	require.NoError(t, err)
	assert.True(t, res.Virtual)
	assert.Equal(t, 2, res.ThoughtsScanned)
	assert.GreaterOrEqual(t, res.RefsStripped, 1)
	assert.GreaterOrEqual(t, res.EdgeSuggestions, 1)
	assert.GreaterOrEqual(t, res.EdgesApplied, 1)

	thoughts, err := canvasstore.ListThoughts(ctx, b.ID)
	require.NoError(t, err)
	found := false
	for _, th := range thoughts {
		if th.Title == "A" {
			assert.Contains(t, th.FileRefsJSON, "cli/internal/foo.go")
			assert.NotContains(t, th.FileRefsJSON, "not valid")
			found = true
		}
	}
	assert.True(t, found)
}

func TestAutoLinkBoard_dryRun_no_writes(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	p, err := canvasstore.CreateProject(ctx, "virtual", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "B")
	require.NoError(t, err)
	br, err := canvasstore.CreateBranch(ctx, b.ID, "main", "", "")
	require.NoError(t, err)
	t1, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "todo-draft", Title: "T1",
		FileRefsJSON: `["pkg/a.go"]`,
	})
	require.NoError(t, err)
	t2, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "todo-draft", Title: "T2",
		FileRefsJSON: `["pkg/a.go"]`,
	})
	require.NoError(t, err)

	res, err := AutoLinkBoard(ctx, b.ID, true)
	require.NoError(t, err)
	assert.True(t, res.DryRun)
	assert.GreaterOrEqual(t, res.EdgeSuggestions, 1)
	assert.Equal(t, 0, res.EdgesApplied)

	edges, err := canvasstore.ListEdges(ctx, b.ID)
	require.NoError(t, err)
	assert.Empty(t, edges)

	th1, err := canvasstore.GetThought(ctx, t1.ID)
	require.NoError(t, err)
	assert.Contains(t, th1.FileRefsJSON, "pkg/a.go")
	_ = t2
}

func TestAutoLinkBoard_graph_validates_refs(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	repo := seedGraphRepo(t, "cli/internal/real.go")
	p, err := canvasstore.CreateProject(ctx, "linked", "")
	require.NoError(t, err)
	_, err = canvasstore.LinkRepo(ctx, p.ID, repo)
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "B")
	require.NoError(t, err)
	br, err := canvasstore.CreateBranch(ctx, b.ID, "main", "", "")
	require.NoError(t, err)

	_, err = canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID:     br.ID,
		Kind:         "todo-draft",
		Title:        "G",
		FileRefsJSON: `["cli/internal/real.go","cli/missing.go","sym:cli/internal/real.go:Fn"]`,
	})
	require.NoError(t, err)

	res, err := AutoLinkBoard(ctx, b.ID, false)
	require.NoError(t, err)
	assert.False(t, res.Virtual)
	assert.GreaterOrEqual(t, res.RefsStripped, 1)
	assert.Equal(t, 1, res.RefsUpdated)
}

func TestAutoLinkBoard_skips_intra_tree_and_doc_cliques(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	p, err := canvasstore.CreateProject(ctx, "virtual", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "B")
	require.NoError(t, err)
	br, err := canvasstore.CreateBranch(ctx, b.ID, "main", "", "")
	require.NoError(t, err)

	spec1, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "spec", Title: "Improve Tab",
		FileRefsJSON: `["docs/CANVAS.md","cli/internal/scheduler/pool.go"]`,
	})
	require.NoError(t, err)
	c1, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "context", Title: "Constraint 1",
		FileRefsJSON: `["docs/CANVAS.md","cli/internal/scheduler/pool.go"]`,
	})
	require.NoError(t, err)
	t1, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "task", Title: "Task 1",
		FileRefsJSON: `["docs/CANVAS.md","cli/internal/scheduler/pool.go"]`,
	})
	require.NoError(t, err)
	t2, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "task", Title: "Task 2",
		FileRefsJSON: `["docs/CANVAS.md","cli/internal/scheduler/pool.go"]`,
	})
	require.NoError(t, err)

	_, err = canvasstore.CreateEdge(ctx, b.ID, spec1.ID, c1.ID, canvasstore.EdgeKindContext, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, b.ID, spec1.ID, t1.ID, canvasstore.EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, b.ID, spec1.ID, t2.ID, canvasstore.EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)

	// Unrelated second feature citing only the same doc (docs/CANVAS.md) + different code files.
	spec2, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "spec", Title: "Chat Scroll",
		FileRefsJSON: `["docs/CANVAS.md","gui/frontend/src/features/chats/chats-view.tsx"]`,
	})
	require.NoError(t, err)
	c2, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "context", Title: "Never yank scroll",
		FileRefsJSON: `["docs/CANVAS.md","gui/frontend/src/features/chats/chats-view.tsx"]`,
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, b.ID, spec2.ID, c2.ID, canvasstore.EdgeKindContext, false, 1)
	require.NoError(t, err)

	res, err := AutoLinkBoard(ctx, b.ID, false)
	require.NoError(t, err)
	assert.Equal(t, 0, res.EdgeSuggestions)
	assert.Equal(t, 0, res.EdgesApplied)
}

func TestAutoLinkBoard_bridges_disconnected_trees_at_most_once(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	p, err := canvasstore.CreateProject(ctx, "virtual", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "B")
	require.NoError(t, err)
	br, err := canvasstore.CreateBranch(ctx, b.ID, "main", "", "")
	require.NoError(t, err)

	s1, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "spec", Title: "Feature A",
		FileRefsJSON: `["gui/frontend/src/features/tasks/task-board.tsx"]`,
	})
	require.NoError(t, err)
	a1, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "task", Title: "Task A1",
		FileRefsJSON: `["gui/frontend/src/features/tasks/task-board.tsx"]`,
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, b.ID, s1.ID, a1.ID, canvasstore.EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)

	s2, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "spec", Title: "Feature B",
		FileRefsJSON: `["gui/frontend/src/features/tasks/task-board.tsx"]`,
	})
	require.NoError(t, err)
	b1, err := canvasstore.CreateThought(ctx, b.ID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "task", Title: "Task B1",
		FileRefsJSON: `["gui/frontend/src/features/tasks/task-board.tsx"]`,
	})
	require.NoError(t, err)
	_, err = canvasstore.CreateEdge(ctx, b.ID, s2.ID, b1.ID, canvasstore.EdgeKindLeadsTo, false, 1)
	require.NoError(t, err)

	res, err := AutoLinkBoard(ctx, b.ID, false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.EdgeSuggestions)
	assert.Equal(t, 1, res.EdgesApplied)
	assert.Equal(t, s1.ID, res.Suggestions[0].FromID)
	assert.Equal(t, s2.ID, res.Suggestions[0].ToID)
}
