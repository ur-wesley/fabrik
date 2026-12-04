package canvasstore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSetWorkflowEnabledAndTriggerEvents(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ctx := context.Background()
	require.NoError(t, SeedPresetWorkflows(ctx))

	wf, err := GetWorkflowBySlug(ctx, "", "local-ci-gate")
	require.NoError(t, err)
	require.False(t, wf.Enabled)

	updated, err := SetWorkflowEnabled(ctx, wf.ID, true)
	require.NoError(t, err)
	require.True(t, updated.Enabled)

	enabledList, err := ListEnabledWorkflows(ctx)
	require.NoError(t, err)
	require.Len(t, enabledList, 1)
	require.Equal(t, wf.ID, enabledList[0].ID)

	// Re-seeding presets must preserve enabled state.
	require.NoError(t, SeedPresetWorkflows(ctx))
	reseeded, err := GetWorkflowByID(ctx, wf.ID)
	require.NoError(t, err)
	require.True(t, reseeded.Enabled)

	run, err := CreateWorkflowRunDetailed(ctx, WorkflowRunCreateInput{
		WorkflowID:         wf.ID,
		RepoPath:           t.TempDir(),
		TriggerKind:        "trigger.webhook_event",
		TriggerRef:         "/hooks/test",
		InputsJSON:         `{"env":"prod"}`,
		TriggerPayloadJSON: `{"branch":"main"}`,
	})
	require.NoError(t, err)
	require.Equal(t, `{"env":"prod"}`, run.InputsJSON)
	require.Equal(t, `{"branch":"main"}`, run.TriggerPayloadJSON)

	ev, err := RecordTriggerEvent(ctx, WorkflowTriggerEvent{
		WorkflowID:   wf.ID,
		WorkflowSlug: wf.Slug,
		RepoPath:     run.RepoPath,
		TriggerKind:  "trigger.webhook_event",
		EventName:    "/hooks/test",
		Outcome:      "fired",
		RunID:        run.ID,
	})
	require.NoError(t, err)
	require.NotEmpty(t, ev.ID)

	events, err := ListTriggerEvents(ctx, wf.ID, 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, "fired", events[0].Outcome)
}
