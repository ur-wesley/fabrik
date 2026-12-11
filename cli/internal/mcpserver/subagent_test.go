package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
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
		payload   map[string]any
		sessionID string
		boardID   string
	}
	got := make(chan received, 4)
	handlers := hostipc.Handlers{
		SubagentEvent: func(sessionID, boardID string, _ bool, body []byte) (int, any) {
			var payload map[string]any
			if uerr := json.Unmarshal(body, &payload); uerr != nil {
				t.Errorf("decode subagent event: %v", uerr)
			}
			got <- received{sessionID: sessionID, boardID: boardID, payload: payload}
			return 200, map[string]any{"ok": true}
		},
	}
	srv, err := hostipc.NewServer(os.Getenv("FABRIK_CANVAS_DIR"), &handlers)
	require.NoError(t, err)
	t.Cleanup(func() {
		if cerr := srv.Close(); cerr != nil {
			t.Logf("close host server: %v", cerr)
		}
	})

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

// TestHostSubagentEventSinkRetriesTerminalEvents: a terminal child event
// (activity done) is retried with a short backoff when the host answers 5xx,
// so a persist-path store failure actually leads to delivery via the
// tail-dedupe. The stub fails twice, then succeeds; the sink must post three
// times and the host must finally see the event.
func TestHostSubagentEventSinkRetriesTerminalEvents(t *testing.T) {
	setupSubagentMCPTest(t)
	t.Setenv("FABRIK_HOST_TOKEN", "")

	var calls atomic.Int32
	handlers := hostipc.Handlers{
		SubagentEvent: func(_, _ string, _ bool, body []byte) (int, any) {
			n := calls.Add(1)
			if n < 3 {
				return 500, map[string]any{"ok": false, "error": "store failed"}
			}
			return 200, map[string]any{"ok": true}
		},
	}
	srv, err := hostipc.NewServer(os.Getenv("FABRIK_CANVAS_DIR"), &handlers)
	require.NoError(t, err)
	t.Cleanup(func() {
		if cerr := srv.Close(); cerr != nil {
			t.Logf("close host server: %v", cerr)
		}
	})

	ctx := WithSessionConfig(context.Background(), SessionConfig{
		HostToken: srv.MintSession("cas-1", "brd-1"),
		SessionID: "cas-1",
		BoardID:   "brd-1",
		TurnID:    "turn-9",
	})
	onEvent, closeSink := newHostSubagentEventSink(ctx)
	require.NotNil(t, onEvent)

	onEvent(canvasacp.PatchEvent{Kind: canvasacp.EventKindActivity, Status: "done", Title: "deep search"})
	closeSink()

	require.Equal(t, int32(3), calls.Load(), "terminal events must be retried until the host acks")
}

// TestHostSubagentEventSinkDoesNotRetryProgressEvents: non-terminal progress
// stays best-effort — one POST, no retry storm when the host is down.
func TestHostSubagentEventSinkDoesNotRetryProgressEvents(t *testing.T) {
	setupSubagentMCPTest(t)
	t.Setenv("FABRIK_HOST_TOKEN", "")

	var calls atomic.Int32
	handlers := hostipc.Handlers{
		SubagentEvent: func(_, _ string, _ bool, _ []byte) (int, any) {
			calls.Add(1)
			return 500, map[string]any{"ok": false, "error": "down"}
		},
	}
	srv, err := hostipc.NewServer(os.Getenv("FABRIK_CANVAS_DIR"), &handlers)
	require.NoError(t, err)
	t.Cleanup(func() {
		if cerr := srv.Close(); cerr != nil {
			t.Logf("close host server: %v", cerr)
		}
	})

	ctx := WithSessionConfig(context.Background(), SessionConfig{
		HostToken: srv.MintSession("cas-1", "brd-1"),
		SessionID: "cas-1",
		BoardID:   "brd-1",
		TurnID:    "turn-9",
	})
	onEvent, closeSink := newHostSubagentEventSink(ctx)
	require.NotNil(t, onEvent)

	onEvent(canvasacp.PatchEvent{Kind: canvasacp.EventKindToolStart, TaskID: "sub:1:t1", Title: "read"})
	closeSink()

	require.Equal(t, int32(1), calls.Load(), "progress events must not be retried")
}

// TestSubagentTargetsToolRegistered: the read-only target listing is part of
// the tool table, and subagent_run documents the target argument in its schema.
func TestSubagentTargetsToolRegistered(t *testing.T) {
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	srv := NewServer()
	cs := connectTestClient(t, srv)

	names := listToolNames(t, cs)
	assert.Contains(t, names, "subagent_targets")

	res, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	var runSchema string
	for _, tool := range res.Tools {
		if tool.Name != "subagent_run" {
			continue
		}
		assert.Contains(t, tool.Description, "target", "the description teaches the target syntax")
		raw, merr := json.Marshal(tool.InputSchema)
		require.NoError(t, merr)
		runSchema = string(raw)
	}
	require.NotEmpty(t, runSchema, "subagent_run is registered")
	assert.Contains(t, runSchema, `"target"`, "the input schema carries target: %s", runSchema)
}

// TestSubagentTargetsToolListsInstances: the tool reports the configured
// instances an agent may address.
func TestSubagentTargetsToolListsInstances(t *testing.T) {
	setupSubagentMCPTest(t)
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
		"vibe": {
			ID: "vibe", Driver: "exec", Output: "jsonl", PromptMode: "file",
			Command:      []string{"vibe", "--model", "{model}"},
			DefaultModel: "deepseek-v4-1-flash-1017", Enabled: true,
		},
	}
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	srv := NewServer()
	cs := connectTestClient(t, srv)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "subagent_targets",
		Arguments: map[string]any{},
	})
	require.NoError(t, err)
	require.False(t, res.IsError, toolResultJSON(t, res))
	body := toolResultJSON(t, res)
	assert.Contains(t, body, `"vibe"`)
	assert.Contains(t, body, "deepseek-v4-1-flash-1017")
	assert.Contains(t, body, `"healthy"`)
}

// TestSubagentRunToolReturnsTypedTargetError: a bad target comes back as a tool
// error carrying the machine code and the suggestions, not just a message.
func TestSubagentRunToolReturnsTypedTargetError(t *testing.T) {
	setupSubagentMCPTest(t)
	t.Setenv("FABRIK_MCP_TOOLS", "all")
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.ACP.Instances = map[string]canvasstore.ProviderInstanceConfig{
		"vibe": {
			ID: "vibe", Driver: "exec", Output: "jsonl", PromptMode: "file",
			Command:      []string{"vibe", "--model", "{model}"},
			DefaultModel: "deepseek-v4-1-flash-1017", Enabled: true,
		},
	}
	_, err := canvasstore.SaveCanvasConfig(t.Context(), canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	srv := NewServer()
	cs := connectTestClient(t, srv)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "subagent_run",
		Arguments: map[string]any{
			"agent":  "explore",
			"prompt": "scan",
			"target": "vibee",
		},
	})
	require.NoError(t, err)
	require.True(t, res.IsError, "an unknown target is a tool error: %s", toolResultJSON(t, res))
	body := toolResultJSON(t, res)
	assert.Contains(t, body, `"error_code":"not_found"`, body)
	assert.Contains(t, body, `"suggestions":["vibe"]`, body)
}
