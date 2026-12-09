package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

func setupSubagentMCPTest(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_HOME_DIR", filepath.Join(t.TempDir(), "home"))
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Setenv("FABRIK_PARENT_PROVIDER", "")
	t.Setenv("FABRIK_ACCESS_MODE", "")
	t.Setenv("FABRIK_ALLOWED_SUBAGENTS", "")
	t.Setenv("FABRIK_SUBAGENT_MODELS", "")
	t.Setenv("FABRIK_FAST_SUBAGENT_MODEL", "")
	t.Setenv("FABRIK_SUBAGENT_DEPTH", "")
	canvasstore.ResetSharedPoolForTest()
	t.Cleanup(canvasstore.ResetSharedPoolForTest)
}

func TestSubagentRunToolRegistered(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	srv := NewServer()
	cs := connectTestClient(t, srv)
	assert.Contains(t, listToolNames(t, cs), "subagent_run")
}

func TestSubagentRunToolDelegates(t *testing.T) {
	setupSubagentMCPTest(t)

	out, err := SubagentRun(context.Background(), subagentRunIn{
		Agent:    "explore",
		Prompt:   "scan the workspace",
		RepoPath: t.TempDir(),
	})
	require.NoError(t, err)
	assert.Equal(t, "done", out.Status)
	assert.Equal(t, "explore", out.Agent)
	assert.NotEmpty(t, out.Output)
	assert.NotEmpty(t, out.Provider)
}

func TestSubagentRunToolRejectsWriteOnReadOnly(t *testing.T) {
	setupSubagentMCPTest(t)
	t.Setenv("FABRIK_ACCESS_MODE", "read-only")

	_, err := SubagentRun(context.Background(), subagentRunIn{Agent: "builder", Prompt: "edit files"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires write access")
}

func TestNewHostSubagentEventSinkNilWithoutHostToken(t *testing.T) {
	setupSubagentMCPTest(t)
	t.Setenv("FABRIK_HOST_TOKEN", "")

	onEvent, closeSink := newHostSubagentEventSink(context.Background())
	require.NotNil(t, closeSink)
	assert.Nil(t, onEvent, "without a host token there is nothing to stream to")
	closeSink()
	closeSink() // idempotent: the deferred close always runs
}

func TestNewHostSubagentEventSinkDeliversToLiveHost(t *testing.T) {
	setupSubagentMCPTest(t)
	t.Setenv("FABRIK_HOST_TOKEN", "")

	type received struct {
		sessionID string
		boardID   string
		payload   map[string]any
	}
	got := make(chan received, 4)
	handlers := hostipc.Handlers{
		SubagentEvent: func(sessionID, boardID string, _ bool, body []byte) (int, any) {
			var payload map[string]any
			_ = json.Unmarshal(body, &payload)
			got <- received{sessionID: sessionID, boardID: boardID, payload: payload}
			return 200, map[string]any{"ok": true}
		},
	}
	srv, err := hostipc.NewServer(os.Getenv("FABRIK_CANVAS_DIR"), &handlers)
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	ctx := WithSessionConfig(context.Background(), SessionConfig{
		HostToken: srv.MintSession("cas-1", "brd-1"),
		SessionID: "cas-1",
		BoardID:   "brd-1",
		TurnID:    "turn-9",
	})
	onEvent, closeSink := newHostSubagentEventSink(ctx)
	require.NotNil(t, onEvent, "a configured host token must open a sink")

	onEvent(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolStart, TaskID: "sub:1:t1", Title: "read"})
	closeSink()

	select {
	case r := <-got:
		assert.Equal(t, "cas-1", r.sessionID, "the session comes from the verified host token")
		assert.Equal(t, "brd-1", r.boardID)
		assert.Equal(t, "turn-9", r.payload["turn_id"])
		ev, ok := r.payload["event"].(map[string]any)
		require.True(t, ok, "payload: %v", r.payload)
		assert.Equal(t, canvasacp.EventKindToolStart, ev["kind"])
		assert.Equal(t, "sub:1:t1", ev["task_id"])
	case <-time.After(3 * time.Second):
		t.Fatal("live host never received the subagent event")
	}
}
