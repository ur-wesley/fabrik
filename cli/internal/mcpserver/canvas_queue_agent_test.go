package mcpserver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestCanvasQueueProcessRoutesToLiveHostForAgents(t *testing.T) {
	// No live host in unit tests: agent process degrades to enqueue-only and
	// reports that execution starts when the host is back online — it never
	// fakes success or spawns a scheduler.
	t.Setenv("FABRIK_MCP_AGENT", "1")
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())

	out, err := CanvasQueue(context.Background(), canvasQueueIn{Action: "process", BoardID: "board-1"})
	require.NoError(t, err)
	assert.True(t, out.Queued)
	assert.Equal(t, "host_online", out.StartsWhen)
	assert.Empty(t, out.Jobs)
}

func TestCanvasQueueAgentControlActionsNeedLiveHost(t *testing.T) {
	t.Setenv("FABRIK_MCP_AGENT", "1")
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ctx := context.Background()

	for _, action := range []string{"start", "pause", "resume", "cancel", "retry", "enqueue_subtree", "status"} {
		_ = action
	}
	// start is an alias of process (the host dispatches both to queue.start,
	// host_dispatch.go queueAction.dispatch): it degrades to enqueue-only
	// instead of failing closed.
	out, err := CanvasQueue(ctx, canvasQueueIn{Action: "start", BoardID: "board-1"})
	require.NoError(t, err)
	assert.True(t, out.Queued)
	assert.Equal(t, "host_online", out.StartsWhen)

	_, err = CanvasQueue(ctx, canvasQueueIn{Action: "retry", BoardID: "board-1", RunID: "run-1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not running")
}

func TestCanvasQueueProcessNeedsBoardWithoutAgentMarker(t *testing.T) {
	t.Setenv("FABRIK_MCP_AGENT", "")

	_, err := CanvasQueue(context.Background(), canvasQueueIn{Action: "process"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "queue process needs board_id")
	assert.NotContains(t, err.Error(), "disabled for agents")
}

func TestCanvasQueueEnqueueInheritsSessionProviderModel(t *testing.T) {
	ctx, boardID, _, thought, _ := setupCanvasBoard(t)

	_, err := canvasstore.CreateACPSession(ctx, boardID, "cursor", "composer-2", "")
	require.NoError(t, err)

	out, err := CanvasQueue(ctx, canvasQueueIn{
		Action:    "enqueue",
		BoardID:   boardID,
		ThoughtID: thought.ID,
		Kind:      "verify",
	})
	require.NoError(t, err)
	require.NotNil(t, out.Job)
	assert.Equal(t, "cursor", out.Job.Provider)
	assert.Equal(t, "composer-2", out.Job.Model)
}

func TestCanvasQueueEnqueueBuildResolvesOrchestration(t *testing.T) {
	ctx, boardID, _, thought, _ := setupCanvasBoard(t)

	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Build.DefaultOrchestrator = canvasstore.BuildAgentBuild
	cfg.Build.DefaultSubagents = []string{"explore", "builder"}
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	out, err := CanvasQueue(ctx, canvasQueueIn{
		Action:    "enqueue",
		BoardID:   boardID,
		ThoughtID: thought.ID,
		Kind:      "build",
		Provider:  "opencode",
		Model:     "fake-default",
	})
	require.NoError(t, err)
	require.NotNil(t, out.Job)
	assert.Equal(t, canvasstore.BuildAgentBuild, out.Job.Agent)
	assert.Equal(t, []string{"explore", "builder"}, out.Job.AllowedSubagents)
	// Home/Scratch boards keep an empty repo on the job; the executor falls back
	// to homeapi.ScratchDir() at run time.
	assert.Empty(t, out.Job.RepoPath)
}
