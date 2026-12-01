package canvasthink

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// setupBoard isolates the global canvas DB in a temp dir and creates one
// project+board. Returns ctx, boardID and the temp canvas dir.
func setupBoard(t *testing.T) (context.Context, string, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
	ctx := context.Background()
	p, err := canvasstore.CreateProject(ctx, "T01 think ops", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "Board T01")
	require.NoError(t, err)
	return ctx, b.ID, dir
}

// repoRootForTest returns store.RepoRoot(wd) when an issues.db exists, or walks
// up to the repo checkout root (.git / .fabrik) so tests pass on clean CI clones.
func repoRootForTest(wd string) (string, bool) {
	if root, ok := store.RepoRoot(wd); ok {
		return root, true
	}
	dir := filepath.Clean(wd)
	for {
		for _, marker := range []string{".git", ".fabrik"} {
			if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
				return dir, true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// issuesSnapshot records the repo issues.db state so tests can prove think
// ops never touch tickets. Returns path + stat (nil stat when absent).
func issuesSnapshot(t *testing.T) (string, os.FileInfo) {
	t.Helper()
	wd, err := os.Getwd()
	require.NoError(t, err)
	root, ok := repoRootForTest(wd)
	require.True(t, ok, "test must run inside the fabrik repo")
	path := store.IssuesDBPath(root)
	fi, err := os.Stat(path)
	if err != nil {
		require.True(t, os.IsNotExist(err), "stat issues.db: %v", err)
		return path, nil
	}
	return path, fi
}

// assertIssuesUntouched fails when path was created/modified after before.
func assertIssuesUntouched(t *testing.T, path string, before os.FileInfo) {
	t.Helper()
	after, err := os.Stat(path)
	if before == nil {
		assert.True(t, os.IsNotExist(err), "think ops must not create issues.db at %s", path)
		return
	}
	require.NoError(t, err, "issues.db must still exist")
	assert.True(t, after.ModTime().Equal(before.ModTime()),
		"issues.db mtime changed: before %v after %v", before.ModTime(), after.ModTime())
	assert.Equal(t, before.Size(), after.Size(), "issues.db size changed")
}

// assertNoIssueDBInCanvas fails when an issues.db appears inside the canvas dir.
func assertNoIssueDBInCanvas(t *testing.T, canvasDir string) {
	t.Helper()
	for _, p := range []string{
		filepath.Join(canvasDir, "issues.db"),
		filepath.Join(canvasDir, ".fabrik", "issues.db"),
	} {
		_, err := os.Stat(p)
		assert.True(t, os.IsNotExist(err), "think ops must not create %s", p)
	}
}

func mkThought(t *testing.T, ctx context.Context, boardID, kind, title, body string) canvasstore.Thought {
	t.Helper()
	th, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind: kind, Title: title, Body: body,
	})
	require.NoError(t, err)
	time.Sleep(2 * time.Millisecond) // keep created_at ordering deterministic
	return th
}

func TestSplitCreatesChildrenAndEdges(t *testing.T) {
	ctx, boardID, canvasDir := setupBoard(t)
	issuesPath, before := issuesSnapshot(t)

	parent := mkThought(t, ctx, boardID, "idea", "Parent thought", "big idea")
	_, err := canvasstore.SetPosition(ctx, parent.ID, 10, 20)
	require.NoError(t, err)

	children, edges, err := SplitThought(ctx, parent.ID, []SplitPart{
		{Kind: "idea", Title: "Child A", Body: "first slice"},
		{Kind: "feature", Title: "Child B", Body: "second slice"},
	})
	require.NoError(t, err)
	require.Len(t, children, 2)
	require.Len(t, edges, 2)

	// Children live on the same board+branch, carry no issue linkage.
	for i, c := range children {
		assert.Equal(t, boardID, c.BoardID)
		assert.Nil(t, c.IssueID, "split must not link issues")
		assert.Nil(t, c.IssueRepo, "split must not link issues")
		if parent.BranchID == nil {
			assert.Nil(t, c.BranchID)
		} else {
			require.NotNil(t, c.BranchID)
			assert.Equal(t, *parent.BranchID, *c.BranchID)
		}
		assert.Equal(t, []string{"idea", "feature"}[i], c.Kind)
	}
	assert.Equal(t, "Child A", children[0].Title)
	assert.Equal(t, "Child B", children[1].Title)

	// Edges are parent->child leads_to.
	for i, e := range edges {
		assert.Equal(t, boardID, e.BoardID)
		assert.Equal(t, parent.ID, e.FromID)
		assert.Equal(t, children[i].ID, e.ToID)
		assert.Equal(t, canvasstore.EdgeKindLeadsTo, e.Kind)
	}

	// Children sit on the row below the parent: y=260, x spread around 10.
	pos0, err := canvasstore.GetPosition(ctx, children[0].ID)
	require.NoError(t, err)
	pos1, err := canvasstore.GetPosition(ctx, children[1].ID)
	require.NoError(t, err)
	assert.Equal(t, 260.0, pos0.Y)
	assert.Equal(t, 260.0, pos1.Y)
	assert.Equal(t, 10.0-140.0, pos0.X)
	assert.Equal(t, 10.0+140.0, pos1.X)

	// Parent itself is never rewritten.
	again, err := canvasstore.GetThought(ctx, parent.ID)
	require.NoError(t, err)
	assert.Equal(t, "Parent thought", again.Title)
	assert.Equal(t, "big idea", again.Body)
	assert.Equal(t, "idea", again.Kind)
	ppos, err := canvasstore.GetPosition(ctx, parent.ID)
	require.NoError(t, err)
	assert.Equal(t, 10.0, ppos.X)
	assert.Equal(t, 20.0, ppos.Y)

	all, err := canvasstore.ListThoughts(ctx, boardID)
	require.NoError(t, err)
	require.Len(t, all, 3)

	assertIssuesUntouched(t, issuesPath, before)
	assertNoIssueDBInCanvas(t, canvasDir)
}

func TestSplitKeepsBranch(t *testing.T) {
	ctx, boardID, canvasDir := setupBoard(t)
	issuesPath, before := issuesSnapshot(t)

	br, err := canvasstore.CreateBranch(ctx, boardID, "opt-1", "", "")
	require.NoError(t, err)
	parent, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		BranchID: br.ID, Kind: "decision", Title: "Branched", Body: "b",
	})
	require.NoError(t, err)

	children, edges, err := SplitThought(ctx, parent.ID, []SplitPart{
		{Kind: "", Title: "Kid one", Body: "k1"}, // empty kind defaults to idea
	})
	require.NoError(t, err)
	require.Len(t, children, 1)
	require.Len(t, edges, 1)
	require.NotNil(t, children[0].BranchID)
	assert.Equal(t, br.ID, *children[0].BranchID)
	assert.Equal(t, "idea", children[0].Kind)
	assert.Equal(t, parent.ID, edges[0].FromID)
	assert.Equal(t, children[0].ID, edges[0].ToID)

	assertIssuesUntouched(t, issuesPath, before)
	assertNoIssueDBInCanvas(t, canvasDir)
}

func TestSplitValidationWritesNothing(t *testing.T) {
	ctx, boardID, canvasDir := setupBoard(t)
	issuesPath, before := issuesSnapshot(t)

	parent := mkThought(t, ctx, boardID, "idea", "Parent", "p")

	_, _, err := SplitThought(ctx, parent.ID, nil)
	require.Error(t, err, "empty parts rejected")

	_, _, err = SplitThought(ctx, "missing-thought", []SplitPart{{Kind: "idea", Title: "X"}})
	require.Error(t, err, "missing parent rejected")

	_, _, err = SplitThought(ctx, parent.ID, []SplitPart{{Kind: "done", Title: "X"}})
	require.Error(t, err, "open|active|done kinds rejected")

	_, _, err = SplitThought(ctx, parent.ID, []SplitPart{{Kind: "idea", Title: "  "}})
	require.Error(t, err, "empty title rejected")

	_, _, err = SplitThought(ctx, "  ", []SplitPart{{Kind: "idea", Title: "X"}})
	require.Error(t, err, "empty id rejected")

	all, err := canvasstore.ListThoughts(ctx, boardID)
	require.NoError(t, err)
	require.Len(t, all, 1, "failed splits must not write children")
	edges, err := canvasstore.ListEdges(ctx, boardID)
	require.NoError(t, err)
	assert.Empty(t, edges, "failed splits must not write edges")

	assertIssuesUntouched(t, issuesPath, before)
	assertNoIssueDBInCanvas(t, canvasDir)
}

func TestClusterSortOnlyMoveLayout(t *testing.T) {
	ctx, boardID, canvasDir := setupBoard(t)
	issuesPath, before := issuesSnapshot(t)

	a := mkThought(t, ctx, boardID, "idea", "auth login flow", "sign in page")
	b := mkThought(t, ctx, boardID, "idea", "auth logout flow", "sign out page")
	c := mkThought(t, ctx, boardID, "feature", "billing page", "invoices view")

	beforeA, err := canvasstore.GetThought(ctx, a.ID)
	require.NoError(t, err)
	beforeB, err := canvasstore.GetThought(ctx, b.ID)
	require.NoError(t, err)
	beforeC, err := canvasstore.GetThought(ctx, c.ID)
	require.NoError(t, err)

	clusters, patch, err := ClusterThoughts(ctx, boardID)
	require.NoError(t, err)
	require.NotEmpty(t, clusters)
	require.Len(t, patch, 3)

	// Every thought appears exactly once across clusters.
	seen := map[string]int{}
	for _, cl := range clusters {
		assert.NotEmpty(t, cl.Label)
		for _, id := range cl.ThoughtIDs {
			seen[id]++
		}
	}
	assert.Equal(t, map[string]int{a.ID: 1, b.ID: 1, c.ID: 1}, seen)

	// Same-kind+keyword thoughts share a cluster (auth pair together).
	for _, cl := range clusters {
		has := map[string]bool{}
		for _, id := range cl.ThoughtIDs {
			has[id] = true
		}
		if has[a.ID] {
			assert.True(t, has[b.ID], "auth ideas share one cluster")
		}
	}

	// Cluster writes layout only: no edges, no content rewrites.
	edges, err := canvasstore.ListEdges(ctx, boardID)
	require.NoError(t, err)
	assert.Empty(t, edges, "cluster must not create edges")
	for _, want := range []canvasstore.Thought{beforeA, beforeB, beforeC} {
		got, gerr := canvasstore.GetThought(ctx, want.ID)
		require.NoError(t, gerr)
		assert.Equal(t, want.Title, got.Title)
		assert.Equal(t, want.Body, got.Body)
		assert.Equal(t, want.Kind, got.Kind)
		assert.Equal(t, want.UpdatedAt, got.UpdatedAt, "layout move must not touch updated_at")
		assert.Nil(t, got.IssueID)
	}
	layout, err := canvasstore.ListLayout(ctx, boardID)
	require.NoError(t, err)
	require.Len(t, layout, 3)

	// Grid sort: creation order, cols=ceil(sqrt(3))=2.
	grid, err := SortBoard(ctx, boardID, "grid")
	require.NoError(t, err)
	require.Len(t, grid, 3)
	byID := map[string]canvasstore.Position{}
	for _, p := range grid {
		byID[p.ThoughtID] = p
	}
	assert.Equal(t, canvasstore.Position{ThoughtID: a.ID, X: 0, Y: 0}, byID[a.ID])
	assert.Equal(t, canvasstore.Position{ThoughtID: b.ID, X: 280, Y: 0}, byID[b.ID])
	assert.Equal(t, canvasstore.Position{ThoughtID: c.ID, X: 0, Y: 220}, byID[c.ID])

	// Flow sort: single column, x always 0.
	flow, err := SortBoard(ctx, boardID, "flow")
	require.NoError(t, err)
	require.Len(t, flow, 3)
	assert.Equal(t, a.ID, flow[0].ThoughtID)
	assert.Equal(t, b.ID, flow[1].ThoughtID)
	assert.Equal(t, c.ID, flow[2].ThoughtID)
	for i, p := range flow {
		assert.Equal(t, 0.0, p.X)
		assert.Equal(t, float64(i)*220.0, p.Y)
	}

	// Empty mode defaults to grid; bogus mode rejected.
	def, err := SortBoard(ctx, boardID, "")
	require.NoError(t, err)
	require.Len(t, def, 3)
	assert.Equal(t, 0.0, def[0].X)
	_, err = SortBoard(ctx, boardID, "spiral")
	require.Error(t, err)
	_, _, err = ClusterThoughts(ctx, "  ")
	require.Error(t, err)

	// Sort also rewrites nothing but layout.
	edges, err = canvasstore.ListEdges(ctx, boardID)
	require.NoError(t, err)
	assert.Empty(t, edges, "sort must not create edges")
	afterA, err := canvasstore.GetThought(ctx, a.ID)
	require.NoError(t, err)
	assert.Equal(t, beforeA.UpdatedAt, afterA.UpdatedAt)

	assertIssuesUntouched(t, issuesPath, before)
	assertNoIssueDBInCanvas(t, canvasDir)
}

func TestClusterSortEmptyBoard(t *testing.T) {
	ctx, boardID, canvasDir := setupBoard(t)
	issuesPath, before := issuesSnapshot(t)

	clusters, patch, err := ClusterThoughts(ctx, boardID)
	require.NoError(t, err)
	assert.Empty(t, clusters)
	assert.Empty(t, patch)

	sorted, err := SortBoard(ctx, boardID, "grid")
	require.NoError(t, err)
	assert.Empty(t, sorted)

	assertIssuesUntouched(t, issuesPath, before)
	assertNoIssueDBInCanvas(t, canvasDir)
}

func TestProviderAssistedSuggestAndApply(t *testing.T) {
	ctx, boardID, canvasDir := setupBoard(t)
	issuesPath, before := issuesSnapshot(t)

	x := mkThought(t, ctx, boardID, "idea", "Alpha widget", "first")
	y := mkThought(t, ctx, boardID, "feature", "Beta gadget", "second")

	fake := canvasacp.NewFakeProvider("")
	const model = "fake-default"

	// SuggestSplit is read-only: thought count unchanged.
	nBefore, err := canvasstore.ListThoughts(ctx, boardID)
	require.NoError(t, err)
	parts, err := SuggestSplit(ctx, SplitSuggestRequest{
		Provider: fake, BoardID: boardID, ThoughtID: x.ID, Model: model,
		Instruction: "break it down",
	})
	require.NoError(t, err)
	require.NotEmpty(t, parts)
	for _, p := range parts {
		assert.NotEmpty(t, p.Title)
		_, kerr := canvasstore.NormalizeThoughtKind(p.Kind)
		require.NoError(t, kerr, "suggested kind must be a thought kind")
	}
	nAfter, err := canvasstore.ListThoughts(ctx, boardID)
	require.NoError(t, err)
	require.Len(t, nAfter, len(nBefore), "SuggestSplit must not write")

	// Applying the suggestion locally creates children + leads_to edges.
	kids, kedges, err := SplitThought(ctx, x.ID, parts)
	require.NoError(t, err)
	require.Len(t, kids, len(parts))
	require.Len(t, kedges, len(parts))
	for _, k := range kids {
		assert.Nil(t, k.IssueID)
	}

	// SuggestClusters is read-only; applying writes only layout.
	layoutBefore, err := canvasstore.ListLayout(ctx, boardID)
	require.NoError(t, err)
	sugs, err := SuggestClusters(ctx, fake, boardID, model, "group them")
	require.NoError(t, err)
	require.NotEmpty(t, sugs)
	layoutAfterSuggest, err := canvasstore.ListLayout(ctx, boardID)
	require.NoError(t, err)
	assert.Equal(t, layoutBefore, layoutAfterSuggest, "SuggestClusters must not write")

	appliedSugs, patch, err := ClusterThoughtsWithProvider(ctx, boardID, fake, model, "group them")
	require.NoError(t, err)
	require.Len(t, appliedSugs, len(sugs))
	require.NotEmpty(t, patch)
	edges, err := canvasstore.ListEdges(ctx, boardID)
	require.NoError(t, err)
	// Only the split edges exist; provider apply adds no edges.
	require.Len(t, edges, len(parts))
	for _, e := range edges {
		assert.Equal(t, canvasstore.EdgeKindLeadsTo, e.Kind)
	}

	// SuggestSortOrder is read-only; provider sort applies layout only.
	order, err := SuggestSortOrder(ctx, fake, boardID, model, "order them")
	require.NoError(t, err)
	require.Len(t, order, len(parts)+2, "order covers every thought exactly once")
	seen := map[string]bool{}
	for _, id := range order {
		assert.False(t, seen[id], "duplicate id in suggested order")
		seen[id] = true
	}
	assert.True(t, seen[x.ID] && seen[y.ID])

	spatch, err := SortBoardWithProvider(ctx, SortBoardRequest{
		BoardID: boardID, Provider: fake, Model: model,
		Instruction: "order them", Mode: "flow",
	})
	require.NoError(t, err)
	require.Len(t, spatch, len(parts)+2)
	for i, p := range spatch {
		assert.Equal(t, 0.0, p.X)
		assert.Equal(t, float64(i)*220.0, p.Y)
	}

	// Nothing ever linked an issue.
	all, err := canvasstore.ListThoughts(ctx, boardID)
	require.NoError(t, err)
	for _, th := range all {
		assert.Nil(t, th.IssueID, "provider ops must not link issues")
	}

	assertIssuesUntouched(t, issuesPath, before)
	assertNoIssueDBInCanvas(t, canvasDir)
}

func TestProviderValidation(t *testing.T) {
	ctx, boardID, _ := setupBoard(t)
	th := mkThought(t, ctx, boardID, "idea", "Solo", "s")
	fake := canvasacp.NewFakeProvider("")

	_, err := SuggestSplit(ctx, SplitSuggestRequest{
		Provider: nil, BoardID: boardID, ThoughtID: th.ID, Model: "fake-default",
	})
	require.Error(t, err)
	_, err = SuggestSplit(ctx, SplitSuggestRequest{
		Provider: fake, BoardID: boardID, ThoughtID: th.ID, Model: "unknown-model",
	})
	require.Error(t, err, "unknown model rejected")
	_, err = SuggestSplit(ctx, SplitSuggestRequest{
		Provider: fake, BoardID: boardID, ThoughtID: "missing", Model: "fake-default",
	})
	require.Error(t, err)

	_, err = SuggestClusters(ctx, nil, boardID, "fake-default", "")
	require.Error(t, err)
	_, err = SuggestSortOrder(ctx, nil, boardID, "fake-default", "")
	require.Error(t, err)
	_, err = SortBoardWithProvider(ctx, SortBoardRequest{
		BoardID: boardID, Provider: fake, Model: "fake-default", Mode: "spiral",
	})
	require.Error(t, err)
}

func TestParseSplitReplyPartsFallbacks(t *testing.T) {
	jsonReply := "Here are the tasks:\n```json\n" +
		`[{"kind":"task","title":"Add API","body":"Expose endpoint"},` +
		`{"title":"Add UI","body":"Wire button"}]` + "\n```"
	parts := parseSplitReplyParts(jsonReply, canvasstore.ThoughtKindTask)
	require.Len(t, parts, 2)
	assert.Equal(t, canvasstore.ThoughtKindTask, parts[0].Kind)
	assert.Equal(t, "Add API", parts[0].Title)
	assert.Equal(t, "Expose endpoint", parts[0].Body)
	assert.Equal(t, canvasstore.ThoughtKindTask, parts[1].Kind)
	assert.Equal(t, "Add UI", parts[1].Title)

	listReply := "1. Schema migration: add columns\n- Wire handler: parse request"
	listParts := parseSplitReplyParts(listReply, canvasstore.ThoughtKindTask)
	require.Len(t, listParts, 2)
	assert.Equal(t, "Schema migration", listParts[0].Title)
	assert.Equal(t, "add columns", listParts[0].Body)
	assert.Equal(t, "Wire handler", listParts[1].Title)
}

func TestSplitTwiceDoesNotStackChildren(t *testing.T) {
	ctx, boardID, _ := setupBoard(t)

	parent := mkThought(t, ctx, boardID, "idea", "Parent", "split twice")
	_, err := canvasstore.SetPosition(ctx, parent.ID, 100, 100)
	require.NoError(t, err)

	_, _, err = SplitThought(ctx, parent.ID, []SplitPart{
		{Kind: "task", Title: "First A"},
		{Kind: "task", Title: "First B"},
	})
	require.NoError(t, err)

	_, _, err = SplitThought(ctx, parent.ID, []SplitPart{
		{Kind: "task", Title: "Second A"},
		{Kind: "task", Title: "Second B"},
	})
	require.NoError(t, err)

	layout, err := canvasstore.ListLayout(ctx, boardID)
	require.NoError(t, err)
	require.Len(t, layout, 5)
	for i := 0; i < len(layout); i++ {
		for j := i + 1; j < len(layout); j++ {
			dx := math.Abs(layout[i].X - layout[j].X)
			dy := math.Abs(layout[i].Y - layout[j].Y)
			assert.True(t, dx >= canvasstore.MinClearanceX || dy >= canvasstore.MinClearanceY,
				"split nodes %s (%v,%v) and %s (%v,%v) collide",
				layout[i].ThoughtID, layout[i].X, layout[i].Y,
				layout[j].ThoughtID, layout[j].X, layout[j].Y)
		}
	}
}
