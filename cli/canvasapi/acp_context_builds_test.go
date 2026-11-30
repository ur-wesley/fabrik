package canvasapi

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func strPtr(s string) *string { return &s }

func TestFormatScopedBuildsEmptyReturnsEmpty(t *testing.T) {
	if got := formatScopedBuilds(nil, map[string]bool{"t1": true}, 8); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestFormatScopedBuildsExcludesJobsOutsideSubtree(t *testing.T) {
	jobs := []canvasstore.QueueJob{
		{ID: "j1", Kind: "build", Status: "done", Title: "in", ThoughtID: strPtr("t1"), CreatedAt: "2026-01-01T00:00:00Z"},
		{
			ID: "j2", Kind: "build", Status: "done", Title: "out",
			ThoughtID: strPtr("other"), CreatedAt: "2026-01-02T00:00:00Z",
		},
		{ID: "j3", Kind: "build", Status: "done", Title: "nil", ThoughtID: nil, CreatedAt: "2026-01-03T00:00:00Z"},
	}
	got := formatScopedBuilds(jobs, map[string]bool{"t1": true}, 8)
	if !strings.Contains(got, "job=j1") {
		t.Fatalf("missing in-subtree job: %q", got)
	}
	if strings.Contains(got, "job=j2") || strings.Contains(got, "job=j3") {
		t.Fatalf("out-of-subtree job leaked: %q", got)
	}
}

func TestFormatScopedBuildsNoQualifyingJobsReturnsEmpty(t *testing.T) {
	jobs := []canvasstore.QueueJob{
		{ID: "j1", Kind: "build", Status: "done", ThoughtID: strPtr("other"), CreatedAt: "2026-01-01T00:00:00Z"},
	}
	if got := formatScopedBuilds(jobs, map[string]bool{"t1": true}, 8); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestFormatScopedBuildsOrdersNewestFirst(t *testing.T) {
	jobs := []canvasstore.QueueJob{
		{ID: "old", Kind: "build", Status: "done", ThoughtID: strPtr("t1"), CreatedAt: "2026-01-01T00:00:00Z"},
		{ID: "new", Kind: "build", Status: "done", ThoughtID: strPtr("t1"), CreatedAt: "2026-03-01T00:00:00Z"},
		{ID: "mid", Kind: "verify", Status: "queued", ThoughtID: strPtr("t1"), CreatedAt: "2026-02-01T00:00:00Z"},
	}
	got := formatScopedBuilds(jobs, map[string]bool{"t1": true}, 8)
	iNew := strings.Index(got, "job=new")
	iMid := strings.Index(got, "job=mid")
	iOld := strings.Index(got, "job=old")
	if iNew < 0 || iNew >= iMid || iMid >= iOld {
		t.Fatalf("wrong order: %q", got)
	}
}

func TestFormatScopedBuildsHonorsLimit(t *testing.T) {
	var jobs []canvasstore.QueueJob
	for i := 0; i < 10; i++ {
		jobs = append(jobs, canvasstore.QueueJob{
			ID:        fmt.Sprintf("j%02d", i),
			Kind:      "build",
			Status:    "done",
			ThoughtID: strPtr("t1"),
			CreatedAt: fmt.Sprintf("2026-01-%02dT00:00:00Z", i+1),
		})
	}
	got := formatScopedBuilds(jobs, map[string]bool{"t1": true}, 8)
	if n := strings.Count(got, "- ["); n != 8 {
		t.Fatalf("expected 8 rows, got %d in %q", n, got)
	}
	if !strings.Contains(got, "job=j09") || strings.Contains(got, "job=j01 ") {
		t.Fatalf("expected newest kept and oldest dropped: %q", got)
	}
}

func TestFormatScopedBuildsFormatsRowAndEmptyRunID(t *testing.T) {
	jobs := []canvasstore.QueueJob{
		{
			ID: "j1", Kind: "build", Status: "running", Title: "  Ship it  ",
			ThoughtID: strPtr("t1"), CreatedAt: "2026-01-01T00:00:00Z", RunID: "r9",
		},
		{ID: "j2", Kind: "task", Status: "done", Title: "Plain", ThoughtID: strPtr("t1"), CreatedAt: "2025-01-01T00:00:00Z"},
	}
	got := formatScopedBuilds(jobs, map[string]bool{"t1": true}, 8)
	want := "Recent builds for scoped work (newest first):\n" +
		"- [running] build \"Ship it\" job=j1 run=r9\n" +
		"- [done] task \"Plain\" job=j2 run=\n"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFormatScopedBuildsFailedErrorFirstLineTruncated(t *testing.T) {
	long := strings.Repeat("é", 200)
	jobs := []canvasstore.QueueJob{
		{ID: "j1", Kind: "build", Status: "failed", ThoughtID: strPtr("t1"), CreatedAt: "2026-01-01T00:00:00Z",
			ErrorText: "  " + long + "\nsecond line should be dropped"},
	}
	got := formatScopedBuilds(jobs, map[string]bool{"t1": true}, 8)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d: %q", len(lines), got)
	}
	if strings.Contains(got, "second line") {
		t.Fatalf("second error line leaked: %q", got)
	}
	errLine := strings.TrimPrefix(lines[2], "    error: ")
	if utf8.RuneCountInString(errLine) != 160 {
		t.Fatalf("error rune length = %d, want 160", utf8.RuneCountInString(errLine))
	}
}

func TestFormatScopedBuildsErrorOnlyForFailedWithText(t *testing.T) {
	jobs := []canvasstore.QueueJob{
		{
			ID: "j1", Kind: "build", Status: "done",
			ThoughtID: strPtr("t1"), CreatedAt: "2026-01-02T00:00:00Z", ErrorText: "stale",
		},
		{
			ID: "j2", Kind: "build", Status: "failed",
			ThoughtID: strPtr("t1"), CreatedAt: "2026-01-01T00:00:00Z", ErrorText: "   ",
		},
	}
	got := formatScopedBuilds(jobs, map[string]bool{"t1": true}, 8)
	if strings.Contains(got, "error:") {
		t.Fatalf("unexpected error line: %q", got)
	}
}

// A large plan (long spec body, many connected nodes, many builds) must keep the
// "Recent builds" section: it is the most actionable context for the next turn.
func TestBuildScopedContextKeepsRecentBuildsOnLargePlan(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)

	ctx := context.Background()
	proj, err := canvasstore.CreateProject(ctx, "Large plan", "")
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	require.NoError(t, err)

	spec, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindSpec,
		Title: "Big spec",
		Body:  strings.Repeat("spec body text ", 150),
	})
	require.NoError(t, err)

	var taskIDs []string
	for i := 0; i < 9; i++ {
		task, err := canvasstore.CreateThought(ctx, board.ID, canvasstore.ThoughtInput{
			Kind:  canvasstore.ThoughtKindTask,
			Title: fmt.Sprintf("Task %d", i),
			Body:  strings.Repeat("task acceptance detail ", 6),
		})
		require.NoError(t, err)
		_, err = canvasstore.CreateEdge(ctx, board.ID, spec.ID, task.ID, canvasstore.EdgeKindLeadsTo, false, 1)
		require.NoError(t, err)
		taskIDs = append(taskIDs, task.ID)
	}
	for i, taskID := range taskIDs {
		_, err := canvasstore.CreateQueueJob(ctx, board.ID, canvasstore.QueueJobInput{
			ThoughtID: taskID,
			Title:     fmt.Sprintf("Build task %d %s", i, strings.Repeat("x", 100)),
			Kind:      "build",
			Status:    canvasstore.QueueStatusDone,
		})
		require.NoError(t, err)
	}

	got := buildScopedContext(ctx, board.ID, []string{spec.ID})
	assert.Contains(t, got, "Recent builds for scoped work")
	assert.Equal(t, maxScopedBuildRows, strings.Count(got, " job=cq-"), "all build rows must survive truncation")
}
