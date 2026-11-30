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
