package canvasstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

func yamlMarshal(v any) ([]byte, error) {
	return yaml.Marshal(v)
}

func TestWorkflowSaveAndSeed(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	ctx := context.Background()
	require.NoError(t, SeedPresetWorkflows(ctx))
	list, err := ListWorkflows(ctx, "")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(list), 6)
	var foundCI bool
	for _, w := range list {
		if w.Slug == "local-ci-gate" {
			foundCI = true
			require.Equal(t, WorkflowScopePreset, w.Scope)
			require.NotEmpty(t, w.Description)
		}
	}
	require.True(t, foundCI)
}

func TestWorkflowRunAndStepPersistence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	ctx := context.Background()
	require.NoError(t, SeedPresetWorkflows(ctx))
	wf, err := GetWorkflowBySlug(ctx, "", "local-ci-gate")
	require.NoError(t, err)

	run, err := CreateWorkflowRun(ctx, wf.ID, dir, "manual", "", "")
	require.NoError(t, err)
	require.NoError(t, UpdateWorkflowRunStatus(ctx, run.ID, "running", "n_gate", false))
	require.NoError(t, UpsertWorkflowStepRun(ctx, WorkflowStepRun{
		RunID:    run.ID,
		NodeID:   "n_gate",
		NodeKind: "control.quality_gate",
		Title:    "Auto-Detect Stack Gates",
		Status:   "passed",
		Attempt:  1,
	}))
	require.NoError(t, UpdateWorkflowRunStatus(ctx, run.ID, "passed", "n_notify_pass", true))

	runs, err := ListWorkflowRuns(ctx, wf.ID, 10)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	require.Equal(t, "passed", runs[0].Status)
	require.NotEmpty(t, runs[0].FinishedAt)

	steps, err := ListWorkflowStepRuns(ctx, run.ID)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	require.Equal(t, "n_gate", steps[0].NodeID)
	require.Equal(t, "passed", steps[0].Status)
}

func TestSyncRepoWorkflowYAML(t *testing.T) {
	repo := t.TempDir()
	canvasDir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)
	flows := filepath.Join(repo, ".fabrik", "flows")
	require.NoError(t, os.MkdirAll(flows, 0o755))
	preset := flowcatalog.PresetDefinition{
		ID: "flow-custom-sandbox", Slug: "custom-sandbox", Title: "Custom", Description: "test",
		Nodes: []flowcatalog.PresetNode{{ID: "n1", Kind: "sandbox.unkernel", Title: "Alpine"}},
	}
	b, err := yamlMarshal(preset)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(flows, "custom-sandbox.yaml"), b, 0o644))
	ctx := context.Background()
	synced, err := SyncRepoWorkflows(ctx, repo, "")
	require.NoError(t, err)
	require.Len(t, synced, 1)
	require.Equal(t, "custom-sandbox", synced[0].Slug)
}

func TestListActiveWorkflowRuns(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	ctx := context.Background()
	require.NoError(t, SeedPresetWorkflows(ctx))
	wfA, err := GetWorkflowBySlug(ctx, "", "local-ci-gate")
	require.NoError(t, err)
	wfB, err := GetWorkflowBySlug(ctx, "", "pre-push-hygiene")
	require.NoError(t, err)
	require.NotEqual(t, wfA.ID, wfB.ID)

	queued, err := CreateWorkflowRun(ctx, wfA.ID, dir, "manual", "", "")
	require.NoError(t, err)
	running, err := CreateWorkflowRun(ctx, wfB.ID, dir, "manual", "", "")
	require.NoError(t, err)
	require.NoError(t, UpdateWorkflowRunStatus(ctx, running.ID, "running", "n_gate", false))
	waiting, err := CreateWorkflowRun(ctx, wfA.ID, dir, "manual", "", "")
	require.NoError(t, err)
	require.NoError(t, UpdateWorkflowRunStatus(ctx, waiting.ID, "waiting_human", "n_cta", false))
	passed, err := CreateWorkflowRun(ctx, wfA.ID, dir, "manual", "", "")
	require.NoError(t, err)
	require.NoError(t, UpdateWorkflowRunStatus(ctx, passed.ID, "passed", "", true))
	failed, err := CreateWorkflowRun(ctx, wfB.ID, dir, "manual", "", "")
	require.NoError(t, err)
	require.NoError(t, UpdateWorkflowRunStatus(ctx, failed.ID, "failed", "", true))
	cancelled, err := CreateWorkflowRun(ctx, wfB.ID, dir, "manual", "", "")
	require.NoError(t, err)
	require.NoError(t, UpdateWorkflowRunStatus(ctx, cancelled.ID, "cancelled", "", true))

	got, err := ListActiveWorkflowRuns(ctx)
	require.NoError(t, err)
	ids := make(map[string]string, len(got))
	for _, r := range got {
		ids[r.ID] = r.Status
	}
	require.Equal(t, map[string]string{
		queued.ID:  "queued",
		running.ID: "running",
		waiting.ID: "waiting_human",
	}, ids)
}
