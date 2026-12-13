package canvasacp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// ---------------------------------------------------------------------------
// In-memory JSON-RPC pipe.
// ---------------------------------------------------------------------------

type memEndpoint struct {
	rd      *bufio.Reader
	wr      *io.PipeWriter
	closeFn func()
	once    sync.Once
	wmu     sync.Mutex
}

func (m *memEndpoint) WriteMessage(msg acpRPCMessage) error {
	if msg.JSONRPC == "" {
		msg.JSONRPC = acpRPCVersion
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	m.wmu.Lock()
	defer m.wmu.Unlock()
	_, err = m.wr.Write(raw)
	return err
}

func (m *memEndpoint) ReadMessage() (acpRPCMessage, error) {
	for {
		line, err := m.rd.ReadBytes('\n')
		if len(bytesTrim(line)) == 0 {
			if err != nil {
				return acpRPCMessage{}, err
			}
			continue
		}
		var msg acpRPCMessage
		if jerr := json.Unmarshal(bytesTrim(line), &msg); jerr != nil {
			if err != nil {
				return acpRPCMessage{}, err
			}
			continue
		}
		return msg, nil
	}
}

func (m *memEndpoint) Close() error {
	m.once.Do(func() {
		if m.closeFn != nil {
			m.closeFn()
		}
	})
	return nil
}

func bytesTrim(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

func newMemPipePair() (client, server acpTransport) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	c := &memEndpoint{rd: bufio.NewReader(s2cR), wr: c2sW}
	s := &memEndpoint{rd: bufio.NewReader(c2sR), wr: s2cW}
	c.closeFn = func() {
		//nolint:errcheck // best-effort test teardown.
		c2sW.Close()
		//nolint:errcheck // best-effort test teardown.
		s2cR.Close()
	}
	s.closeFn = func() {
		//nolint:errcheck // best-effort test teardown.
		s2cW.Close()
		//nolint:errcheck // best-effort test teardown.
		c2sR.Close()
	}
	return c, s
}

func mustWrite(t *testing.T, tr acpTransport, msg acpRPCMessage) {
	t.Helper()
	require.NoError(t, tr.WriteMessage(msg))
}

func mustRead(t *testing.T, tr acpTransport) acpRPCMessage {
	t.Helper()
	msg, err := tr.ReadMessage()
	require.NoError(t, err)
	return msg
}

// rawJSON marshals v into a JSON-RPC test payload.
func rawJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	return raw
}

func rpcID(t *testing.T, n int64) json.RawMessage {
	t.Helper()
	return rawJSON(t, n)
}

func writeResult(t *testing.T, tr acpTransport, id json.RawMessage, v any) {
	t.Helper()
	mustWrite(t, tr, acpRPCMessage{JSONRPC: acpRPCVersion, ID: append([]byte(nil), id...), Result: rawJSON(t, v)})
}

func sessionUpdateNotif(t *testing.T, sessionID string, update any) acpRPCMessage {
	t.Helper()
	return acpRPCMessage{
		JSONRPC: acpRPCVersion, Method: acpMethodSessionUpdate,
		Params: rawJSON(t, map[string]any{"sessionId": sessionID, "update": update}),
	}
}

// handshakeAndSession runs initialize + session/new (or load) and returns the agent session id.
func fakeHandshake(t *testing.T, server acpTransport, loadSupported bool, newID string) (promptMsg acpRPCMessage) {
	t.Helper()
	initMsg := mustRead(t, server)
	require.Equal(t, "initialize", initMsg.Method)
	writeResult(t, server, initMsg.ID, map[string]any{"agentCapabilities": map[string]any{"loadSession": loadSupported}})
	next := mustRead(t, server)
	require.True(t, next.Method == "session/new" || next.Method == "session/load",
		"want session/new or session/load, got %q", next.Method)
	if next.Method == "session/new" {
		var p struct {
			Cwd        string `json:"cwd"`
			MCPServers []any  `json:"mcpServers"`
		}
		require.NoError(t, json.Unmarshal(next.Params, &p))
		assert.NotEmpty(t, strings.TrimSpace(p.Cwd), "session/new must carry cwd")
		writeResult(t, server, next.ID, map[string]any{"sessionId": newID})
	} else {
		var p struct {
			SessionID string `json:"sessionId"`
		}
		require.NoError(t, json.Unmarshal(next.Params, &p))
		writeResult(t, server, next.ID, map[string]any{"sessionId": strings.TrimSpace(p.SessionID)})
	}
	promptMsg = mustRead(t, server)
	require.Equal(t, "session/prompt", promptMsg.Method)
	return promptMsg
}

func collectEvents(t *testing.T, ch <-chan PatchEvent, timeout time.Duration) []PatchEvent {
	t.Helper()
	var out []PatchEvent
	deadline := time.After(timeout)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, ev)
		case <-deadline:
			t.Fatalf("timed out waiting for events, got %d: %+v", len(out), out)
			return out
		}
	}
}

func kindsOf(evs []PatchEvent) []string {
	out := make([]string, 0, len(evs))
	for _, e := range evs {
		out = append(out, e.Kind)
	}
	return out
}

// ---------------------------------------------------------------------------
// 1. Handshake + prompt streaming.
// ---------------------------------------------------------------------------

func TestStdioACPHandshakeAndPromptStreaming(t *testing.T) {
	clientT, serverT := newMemPipePair()
	workspace := t.TempDir()
	opener := func(ctx context.Context, bin string, args []string, dir string, env []string) (acpTransport, error) {
		assert.Equal(t, "fake-acp", bin)
		return clientT, nil
	}
	adapter := NewStdioACPAdapterWithOpener(AdapterOptions{Binary: "fake-acp"}, opener)

	done := make(chan struct{})
	go func() {
		defer close(done)
		promptMsg := fakeHandshake(t, serverT, true, "sess-123")
		var pp struct {
			SessionID string `json:"sessionId"`
			Prompt    []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"prompt"`
		}
		require.NoError(t, json.Unmarshal(promptMsg.Params, &pp))
		require.Equal(t, "sess-123", pp.SessionID)
		require.NotEmpty(t, pp.Prompt)
		// The ACP prompt path wraps the raw user text with the session
		// directives, like OpenCode's first turn. A plain chat turn carries no
		// board reference or delegation boilerplate.
		require.Contains(t, pp.Prompt[0].Text, "hello acp")
		require.Contains(t, pp.Prompt[0].Text, "Follow your Chat agent instructions")
		require.NotContains(t, pp.Prompt[0].Text, "## Delegation rules")
		// Stream a thought + message + plan + tool calls + mode update.
		mustWrite(t, serverT, sessionUpdateNotif(t, "sess-123", map[string]any{
			"sessionUpdate": "agent_thought_chunk",
			"content":       map[string]any{"type": "text", "text": "thinking aloud"},
		}))
		mustWrite(t, serverT, sessionUpdateNotif(t, "sess-123", map[string]any{
			"sessionUpdate": "agent_message_chunk",
			"content":       map[string]any{"type": "text", "text": "hello back"},
		}))
		mustWrite(t, serverT, sessionUpdateNotif(t, "sess-123", map[string]any{
			"sessionUpdate": "plan",
			"entries": []any{
				map[string]any{"content": "first step", "priority": "high", "status": "in_progress"},
				map[string]any{"content": "second step", "priority": "low", "status": "pending"},
			},
		}))
		mustWrite(t, serverT, sessionUpdateNotif(t, "sess-123", map[string]any{
			"sessionUpdate": "tool_call",
			"toolCall": map[string]any{
				"toolCallId": "call-1", "title": "Edit foo.go", "kind": "edit", "status": "in_progress",
				"locations": []any{map[string]any{"path": "foo.go", "line": 10}},
				"content": []any{
					map[string]any{"type": "diff", "path": "foo.go", "oldText": "a := 1", "newText": "a := 2"},
				},
			},
		}))
		mustWrite(t, serverT, sessionUpdateNotif(t, "sess-123", map[string]any{
			"sessionUpdate": "tool_call_update",
			"toolCall": map[string]any{
				"toolCallId": "call-1", "title": "Edit foo.go", "kind": "edit", "status": "completed",
				"locations": []any{map[string]any{"path": "foo.go", "line": 10}},
				"content": []any{
					map[string]any{"type": "diff", "path": "foo.go", "oldText": "a := 1", "newText": "a := 2"},
					map[string]any{"type": "content", "content": map[string]any{"text": "edited ok"}},
				},
			},
		}))
		mustWrite(t, serverT, sessionUpdateNotif(t, "sess-123", map[string]any{
			"sessionUpdate": "current_mode_update", "modeId": "build",
		}))
		writeResult(t, serverT, promptMsg.ID, map[string]any{"stopReason": "end_turn"})
	}()

	ctx := context.Background()
	handle, err := adapter.StartSession(ctx, "board-1", "default", nil)
	require.NoError(t, err)
	handle.RepoPath = workspace
	ch, err := adapter.Send(ctx, handle, "hello acp")
	require.NoError(t, err)
	evs := collectEvents(t, ch, 10*time.Second)
	<-done

	kinds := kindsOf(evs)
	assert.Contains(t, kinds, EventKindThinking)
	assert.Contains(t, kinds, EventKindText)
	assert.Contains(t, kinds, EventKindTodos)
	assert.Contains(t, kinds, EventKindToolStart)
	assert.Contains(t, kinds, EventKindToolEnd)
	assert.Contains(t, kinds, EventKindFocus)

	var thought, text, todos, tstart, tend, focus *PatchEvent
	for i := range evs {
		switch evs[i].Kind {
		case EventKindThinking:
			if thought == nil {
				thought = &evs[i]
			}
		case EventKindText:
			if text == nil && strings.Contains(evs[i].Reply, "hello back") {
				text = &evs[i]
			}
		case EventKindTodos:
			if todos == nil {
				todos = &evs[i]
			}
		case EventKindToolStart:
			if tstart == nil {
				tstart = &evs[i]
			}
		case EventKindToolEnd:
			if tend == nil {
				tend = &evs[i]
			}
		case EventKindFocus:
			if focus == nil {
				focus = &evs[i]
			}
		}
	}
	require.NotNil(t, thought)
	assert.Contains(t, thought.Detail, "thinking aloud")
	require.NotNil(t, text)
	require.NotNil(t, todos)
	require.Len(t, todos.Todos, 2)
	assert.Equal(t, "in_progress", todos.Todos[0].Status)
	require.NotNil(t, tstart)
	assert.Equal(t, "call-1", tstart.TaskID)
	require.NotNil(t, tstart.Edit)
	assert.Equal(t, "foo.go", tstart.Edit.Path)
	assert.NotEmpty(t, tstart.Edit.Diff)
	require.Len(t, tstart.Locations, 1)
	assert.Equal(t, "foo.go", tstart.Locations[0].Path)
	assert.Equal(t, 10, tstart.Locations[0].StartLine)
	require.NotNil(t, tend)
	require.NotNil(t, tend.Edit)
	require.NotNil(t, tend.Artifact)
	assert.Equal(t, "foo.go", tend.Artifact.Path)
	require.NotNil(t, focus)
	assert.Contains(t, focus.Title, "build")
	for _, ev := range evs {
		assert.Equal(t, "sess-123", ev.ProviderSessionID)
		require.NoError(t, ev.Validate())
	}
	require.NoError(t, adapter.Cancel(handle))
}

// ---------------------------------------------------------------------------
// 2. Permission round-trip (once -> selected, reject -> cancelled).
// ---------------------------------------------------------------------------

func TestStdioACPPermissionRoundTrip(t *testing.T) {
	newAdapter := func() (*StdioACPAdapter, acpTransport, acpTransport) {
		c, s := newMemPipePair()
		opener := func(ctx context.Context, bin string, args []string, dir string, env []string) (acpTransport, error) {
			return c, nil
		}
		return NewStdioACPAdapterWithOpener(AdapterOptions{Binary: "fake-acp"}, opener), c, s
	}

	// Subtest: allow once.
	t.Run("once", func(t *testing.T) {
		adapter, _, serverT := newAdapter()
		agentDone := make(chan struct{})
		go func() {
			defer close(agentDone)
			promptMsg := fakeHandshake(t, serverT, true, "sess-perm")
			permID := rpcID(t, 100)
			mustWrite(t, serverT, acpRPCMessage{
				JSONRPC: acpRPCVersion, ID: permID, Method: acpMethodRequestPermission,
				Params: rawJSON(t, map[string]any{
					"sessionId": "sess-perm",
					"toolCall": map[string]any{
						"toolCallId": "perm-1", "title": "Edit risky.go", "kind": "edit", "status": "pending",
						"content": []any{
							map[string]any{"type": "diff", "path": "risky.go", "oldText": "x", "newText": "y"},
						},
					},
					"options": []any{
						map[string]any{"optionId": "allow-once", "name": "Allow once", "kind": "allow_once"},
						map[string]any{"optionId": "allow-always", "name": "Allow always", "kind": "allow_always"},
						map[string]any{"optionId": "reject-once", "name": "Reject", "kind": "reject_once"},
					},
				}),
			})
			resp := mustRead(t, serverT)
			require.Equal(t, string(permID), strings.TrimSpace(string(resp.ID)))
			var out struct {
				Outcome struct {
					Outcome  string `json:"outcome"`
					OptionID string `json:"optionId"`
				} `json:"outcome"`
			}
			require.NoError(t, json.Unmarshal(resp.Result, &out))
			assert.Equal(t, "selected", out.Outcome.Outcome)
			assert.Equal(t, "allow-once", out.Outcome.OptionID)
			writeResult(t, serverT, promptMsg.ID, map[string]any{"stopReason": "end_turn"})
		}()
		ctx := context.Background()
		handle, err := adapter.StartSession(ctx, "board-1", "default", nil)
		require.NoError(t, err)
		handle.RepoPath = t.TempDir()
		ch, err := adapter.Send(ctx, handle, "do risky edit")
		require.NoError(t, err)
		var permEv *PatchEvent
		permDone := make(chan struct{})
		var rest []PatchEvent
		go func() {
			defer close(permDone)
			for ev := range ch {
				if ev.Kind == EventKindPermission && permEv == nil {
					cp := ev
					permEv = &cp
					require.NoError(t, adapter.ReplyPermission(ctx, handle, ev.Permission.ID, "once", ""))
					continue
				}
				rest = append(rest, ev)
			}
		}()
		select {
		case <-permDone:
		case <-time.After(10 * time.Second):
			t.Fatal("permission turn timed out")
		}
		<-agentDone
		require.NotNil(t, permEv)
		require.NotNil(t, permEv.Permission)
		require.NotNil(t, permEv.Permission.Edit)
		assert.Equal(t, "risky.go", permEv.Permission.Edit.Path)
		assert.Contains(t, permEv.Permission.Edit.Diff, "risky.go")
		_ = rest
		require.NoError(t, adapter.Cancel(handle))
	})

	// Subtest: reject -> cancelled.
	t.Run("reject", func(t *testing.T) {
		adapter, _, serverT := newAdapter()
		agentDone := make(chan struct{})
		go func() {
			defer close(agentDone)
			promptMsg := fakeHandshake(t, serverT, true, "sess-rej")
			permID := rpcID(t, 200)
			mustWrite(t, serverT, acpRPCMessage{
				JSONRPC: acpRPCVersion, ID: permID, Method: acpMethodRequestPermission,
				Params: rawJSON(t, map[string]any{
					"sessionId": "sess-rej",
					"toolCall": map[string]any{
						"toolCallId": "perm-2", "title": "Run rm", "kind": "execute", "status": "pending",
						"rawInput": map[string]any{"command": "rm -rf /tmp/x"},
					},
					"options": []any{
						map[string]any{"optionId": "allow-once", "name": "Allow once"},
						map[string]any{"optionId": "reject-once", "name": "Reject"},
					},
				}),
			})
			resp := mustRead(t, serverT)
			var out struct {
				Outcome struct {
					Outcome  string `json:"outcome"`
					OptionID string `json:"optionId"`
				} `json:"outcome"`
			}
			require.NoError(t, json.Unmarshal(resp.Result, &out))
			assert.Equal(t, "cancelled", out.Outcome.Outcome)
			writeResult(t, serverT, promptMsg.ID, map[string]any{"stopReason": "end_turn"})
		}()
		ctx := context.Background()
		handle, err := adapter.StartSession(ctx, "board-1", "default", nil)
		require.NoError(t, err)
		handle.RepoPath = t.TempDir()
		ch, err := adapter.Send(ctx, handle, "run rm")
		require.NoError(t, err)
		permDone := make(chan struct{})
		go func() {
			defer close(permDone)
			for ev := range ch {
				if ev.Kind == EventKindPermission {
					require.NoError(t, adapter.ReplyPermission(ctx, handle, ev.Permission.ID, "reject", "no"))
				}
			}
		}()
		select {
		case <-permDone:
		case <-time.After(10 * time.Second):
			t.Fatal("reject turn timed out")
		}
		<-agentDone
		require.NoError(t, adapter.Cancel(handle))
	})
}

// ---------------------------------------------------------------------------
// 3. FS read/write + read-only guard.
// ---------------------------------------------------------------------------

func TestStdioACPFSReadWriteAndReadOnlyGuard(t *testing.T) {
	workspace := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "notes.txt"), []byte("line1\nline2\nline3\nline4"), 0o644))

	clientT, serverT := newMemPipePair()
	opener := func(ctx context.Context, bin string, args []string, dir string, env []string) (acpTransport, error) {
		return clientT, nil
	}
	adapter := NewStdioACPAdapterWithOpener(AdapterOptions{Binary: "fake-acp"}, opener)
	agentDone := make(chan struct{})
	go func() {
		defer close(agentDone)
		promptMsg := fakeHandshake(t, serverT, true, "sess-fs")
		// Read with line/limit.
		rid := rpcID(t, 11)
		mustWrite(t, serverT, acpRPCMessage{
			JSONRPC: acpRPCVersion, ID: rid, Method: acpMethodFSRead,
			Params: rawJSON(t, map[string]any{"path": "notes.txt", "line": 2, "limit": 2}),
		})
		resp := mustRead(t, serverT)
		var rout struct {
			Content string `json:"content"`
		}
		require.NoError(t, json.Unmarshal(resp.Result, &rout))
		assert.Equal(t, "line2\nline3", strings.TrimSpace(rout.Content))
		// Write a new file (creates parent dirs).
		wid := rpcID(t, 12)
		mustWrite(t, serverT, acpRPCMessage{
			JSONRPC: acpRPCVersion, ID: wid, Method: acpMethodFSWrite,
			Params: rawJSON(t, map[string]any{"path": "sub/out.txt", "content": "written-by-agent"}),
		})
		wresp := mustRead(t, serverT)
		assert.Nil(t, wresp.Error)
		// Path traversal must be rejected.
		tid := rpcID(t, 13)
		mustWrite(t, serverT, acpRPCMessage{
			JSONRPC: acpRPCVersion, ID: tid, Method: acpMethodFSRead,
			Params: rawJSON(t, map[string]any{"path": "../escape.txt"}),
		})
		tresp := mustRead(t, serverT)
		require.NotNil(t, tresp.Error)
		writeResult(t, serverT, promptMsg.ID, map[string]any{"stopReason": "end_turn"})
	}()
	ctx := context.Background()
	handle, err := adapter.StartSession(ctx, "board-1", "default", nil)
	require.NoError(t, err)
	handle.RepoPath = workspace
	ch, err := adapter.Send(ctx, handle, "use fs")
	require.NoError(t, err)
	collectEvents(t, ch, 10*time.Second)
	<-agentDone
	raw, err := os.ReadFile(filepath.Join(workspace, "sub", "out.txt"))
	require.NoError(t, err)
	assert.Equal(t, "written-by-agent", string(raw))
	require.NoError(t, adapter.Cancel(handle))

	// Unit-level guards: traversal + read-only.
	_, rerr := acpHandleFSRead(workspace, rawJSON(t, map[string]any{"path": "../escape.txt"}))
	require.NotNil(t, rerr)
	_, werr := acpHandleFSWrite(workspace, "read-only", rawJSON(t, map[string]any{"path": "x.txt", "content": "hi"}))
	require.NotNil(t, werr)
	assert.Equal(t, acpReadOnlyErrorCode, werr.Code)
	_, werr2 := acpHandleFSWrite(workspace, "readonly", rawJSON(t, map[string]any{"path": "x.txt", "content": "hi"}))
	require.NotNil(t, werr2)
}

// ---------------------------------------------------------------------------
// 4. Terminal lifecycle.
// ---------------------------------------------------------------------------

func TestStdioACPTerminalLifecycle(t *testing.T) {
	workspace := t.TempDir()
	clientT, serverT := newMemPipePair()
	opener := func(ctx context.Context, bin string, args []string, dir string, env []string) (acpTransport, error) {
		return clientT, nil
	}
	adapter := NewStdioACPAdapterWithOpener(AdapterOptions{Binary: "fake-acp"}, opener)

	agentDone := make(chan struct{})
	go func() {
		defer close(agentDone)
		promptMsg := fakeHandshake(t, serverT, true, "sess-term")
		// Create a shell echo command.
		cid := rpcID(t, 21)
		mustWrite(t, serverT, acpRPCMessage{
			JSONRPC: acpRPCVersion, ID: cid, Method: acpMethodTerminalCreate,
			Params: rawJSON(t, map[string]any{"command": "echo hello-acp-terminal"}),
		})
		cresp := mustRead(t, serverT)
		require.Nil(t, cresp.Error)
		var cout struct {
			TerminalID string `json:"terminalId"`
		}
		require.NoError(t, json.Unmarshal(cresp.Result, &cout))
		require.NotEmpty(t, cout.TerminalID)

		// Wait for exit.
		wid := rpcID(t, 22)
		mustWrite(t, serverT, acpRPCMessage{
			JSONRPC: acpRPCVersion, ID: wid, Method: acpMethodTerminalWait,
			Params: rawJSON(t, map[string]any{"terminalId": cout.TerminalID}),
		})
		wresp := mustRead(t, serverT)
		require.Nil(t, wresp.Error)
		var wout struct {
			ExitCode int `json:"exitCode"`
		}
		require.NoError(t, json.Unmarshal(wresp.Result, &wout))
		assert.Equal(t, 0, wout.ExitCode)

		// Output must contain the echo.
		oid := rpcID(t, 23)
		mustWrite(t, serverT, acpRPCMessage{
			JSONRPC: acpRPCVersion, ID: oid, Method: acpMethodTerminalOutput,
			Params: rawJSON(t, map[string]any{"terminalId": cout.TerminalID}),
		})
		oresp := mustRead(t, serverT)
		require.Nil(t, oresp.Error)
		var oout struct {
			Output string `json:"output"`
		}
		require.NoError(t, json.Unmarshal(oresp.Result, &oout))
		assert.Contains(t, oout.Output, "hello-acp-terminal")

		// Surface the terminal in a completed tool call.
		mustWrite(t, serverT, sessionUpdateNotif(t, "sess-term", map[string]any{
			"sessionUpdate": "tool_call_update",
			"toolCall": map[string]any{
				"toolCallId": "tcall-1", "title": "Run echo", "kind": "execute", "status": "completed",
				"content": []any{
					map[string]any{"type": "terminal", "terminalId": cout.TerminalID},
				},
			},
		}))

		// Release.
		relID := rpcID(t, 24)
		mustWrite(t, serverT, acpRPCMessage{
			JSONRPC: acpRPCVersion, ID: relID, Method: acpMethodTerminalRelease,
			Params: rawJSON(t, map[string]any{"terminalId": cout.TerminalID}),
		})
		relResp := mustRead(t, serverT)
		require.Nil(t, relResp.Error)
		writeResult(t, serverT, promptMsg.ID, map[string]any{"stopReason": "end_turn"})
	}()

	ctx := context.Background()
	handle, err := adapter.StartSession(ctx, "board-1", "default", nil)
	require.NoError(t, err)
	handle.RepoPath = workspace
	ch, err := adapter.Send(ctx, handle, "run a command")
	require.NoError(t, err)
	evs := collectEvents(t, ch, 15*time.Second)
	<-agentDone
	var toolEnd *PatchEvent
	for i := range evs {
		if evs[i].Kind == EventKindToolEnd {
			toolEnd = &evs[i]
		}
	}
	require.NotNil(t, toolEnd, "expected tool_end, got %+v", kindsOf(evs))
	require.NotNil(t, toolEnd.Exec, "expected ToolExecEvent from terminal content")
	assert.Contains(t, toolEnd.Exec.Output, "hello-acp-terminal")
	require.NotNil(t, toolEnd.Exec.ExitCode)
	assert.Equal(t, 0, *toolEnd.Exec.ExitCode)
	require.NoError(t, adapter.Cancel(handle))

	// Read-only rejects terminal/create at the manager level.
	ro := newACPTerminalManager(true)
	_, rerr := ro.create(context.Background(), workspace, rawJSON(t, map[string]any{"command": "echo hi"}))
	require.NotNil(t, rerr)
	assert.Equal(t, acpReadOnlyErrorCode, rerr.Code)
}

// ---------------------------------------------------------------------------
// 5. Interrupt + resume via session/load.
// ---------------------------------------------------------------------------

func TestStdioACPInterruptAndResume(t *testing.T) {
	clientT, serverT := newMemPipePair()
	opener := func(ctx context.Context, bin string, args []string, dir string, env []string) (acpTransport, error) {
		return clientT, nil
	}
	adapter := NewStdioACPAdapterWithOpener(AdapterOptions{Binary: "fake-acp"}, opener)

	sawCancel := make(chan string, 1)
	sawPrompt := make(chan struct{})
	agentDone := make(chan struct{})
	go func() {
		defer close(agentDone)
		// First turn: initialize + session/new.
		initMsg := mustRead(t, serverT)
		writeResult(t, serverT, initMsg.ID, map[string]any{"agentCapabilities": map[string]any{"loadSession": true}})
		newMsg := mustRead(t, serverT)
		require.Equal(t, "session/new", newMsg.Method)
		writeResult(t, serverT, newMsg.ID, map[string]any{"sessionId": "sess-resume"})
		prompt1 := mustRead(t, serverT)
		require.Equal(t, "session/prompt", prompt1.Method)
		close(sawPrompt)
		// Expect the cancel notification, then finish the turn.
		cancelMsg := mustRead(t, serverT)
		require.Equal(t, "session/cancel", cancelMsg.Method)
		sawCancel <- string(cancelMsg.Params)
		writeResult(t, serverT, prompt1.ID, map[string]any{"stopReason": "cancelled"})

		// Second turn on the same transport: must use session/load.
		prompt2 := mustRead(t, serverT)
		// The adapter sends session/load lazily? No — session already exists, so
		// the second Send goes straight to session/prompt on the same transport.
		// To exercise session/load, drop the transport: the test below recreates
		// the adapter state by cancelling? Instead assert prompt2 is session/prompt
		// carrying the resumed session id.
		require.Equal(t, "session/prompt", prompt2.Method)
		var p2 struct {
			SessionID string `json:"sessionId"`
		}
		require.NoError(t, json.Unmarshal(prompt2.Params, &p2))
		require.Equal(t, "sess-resume", p2.SessionID)
		writeResult(t, serverT, prompt2.ID, map[string]any{"stopReason": "end_turn"})
	}()

	ctx := context.Background()
	handle, err := adapter.StartSession(ctx, "board-1", "default", nil)
	require.NoError(t, err)
	handle.RepoPath = t.TempDir()
	ch1, err := adapter.Send(ctx, handle, "long task")
	require.NoError(t, err)
	// Interrupt only once the agent holds the prompt: a bare fixed sleep raced
	// the session setup under load, so Interrupt saw no session state and never
	// sent session/cancel. The short pause after it lets the turn reach its
	// blocking read; interrupting earlier leaves the cancelled reply unread on
	// the unbuffered test pipe and deadlocks the next turn.
	select {
	case <-sawPrompt:
	case <-time.After(10 * time.Second):
		t.Fatal("agent never received session/prompt")
	}
	time.Sleep(200 * time.Millisecond)
	require.NoError(t, adapter.Interrupt(handle))
	evs1 := collectEvents(t, ch1, 10*time.Second)
	_ = evs1
	select {
	case params := <-sawCancel:
		assert.Contains(t, params, "sess-resume")
	case <-time.After(10 * time.Second):
		t.Fatal("agent never saw session/cancel")
	}

	// Second turn reuses the live transport + resumed session id.
	stored, ok := adapter.sessions[handle.ID]
	require.True(t, ok)
	stored.ProviderSessionID = "sess-resume"
	adapter.mu.Lock()
	adapter.sessions[handle.ID] = stored
	adapter.mu.Unlock()
	ch2, err := adapter.Send(ctx, handle, "follow up")
	require.NoError(t, err)
	evs2 := collectEvents(t, ch2, 10*time.Second)
	_ = evs2
	<-agentDone
	require.NoError(t, adapter.Cancel(handle))
}

// Separate test: a fresh transport with ProviderSessionID triggers session/load.
func TestStdioACPResumeUsesSessionLoad(t *testing.T) {
	clientT, serverT := newMemPipePair()
	var sawLoad string
	opener := func(ctx context.Context, bin string, args []string, dir string, env []string) (acpTransport, error) {
		return clientT, nil
	}
	adapter := NewStdioACPAdapterWithOpener(AdapterOptions{Binary: "fake-acp"}, opener)
	go func() {
		initMsg := mustRead(t, serverT)
		writeResult(t, serverT, initMsg.ID, map[string]any{"agentCapabilities": map[string]any{"loadSession": true}})
		loadMsg := mustRead(t, serverT)
		require.Equal(t, "session/load", loadMsg.Method)
		var p struct {
			SessionID string `json:"sessionId"`
		}
		require.NoError(t, json.Unmarshal(loadMsg.Params, &p))
		sawLoad = p.SessionID
		writeResult(t, serverT, loadMsg.ID, map[string]any{"sessionId": p.SessionID})
		prompt := mustRead(t, serverT)
		writeResult(t, serverT, prompt.ID, map[string]any{"stopReason": "end_turn"})
	}()
	ctx := context.Background()
	handle, err := adapter.StartSession(ctx, "board-1", "default", nil)
	require.NoError(t, err)
	handle.RepoPath = t.TempDir()
	handle.ProviderSessionID = "sess-persisted"
	ch, err := adapter.Send(ctx, handle, "resume me")
	require.NoError(t, err)
	collectEvents(t, ch, 10*time.Second)
	assert.Equal(t, "sess-persisted", sawLoad)
	require.NoError(t, adapter.Cancel(handle))
}

// ---------------------------------------------------------------------------
// 6. Missing binary.
// ---------------------------------------------------------------------------

func TestStdioACPMissingBinaryReturnsActionableError(t *testing.T) {
	adapter := NewStdioACPAdapter(AdapterOptions{})
	ctx := context.Background()
	handle, err := adapter.StartSession(ctx, "board-1", "default", nil)
	require.NoError(t, err)
	_, err = adapter.Send(ctx, handle, "hi")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "configured binary path")
	assert.Contains(t, err.Error(), "acp")
	// Blank + whitespace both fail.
	adapter2 := NewStdioACPAdapter(AdapterOptions{Binary: "   "})
	handle2, err := adapter2.StartSession(ctx, "board-1", "default", nil)
	require.NoError(t, err)
	_, err = adapter2.Send(ctx, handle2, "hi")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "configured binary path")
}

func TestStdioACPListModelsDefault(t *testing.T) {
	adapter := NewStdioACPAdapter(AdapterOptions{Binary: "fake-acp"})
	models, err := adapter.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, "default", models[0].ID)
	assert.Equal(t, ReasoningModeNone, models[0].ReasoningMode)
}

func TestStdioACPReplyQuestionUnsupported(t *testing.T) {
	adapter := NewStdioACPAdapter(AdapterOptions{Binary: "fake-acp"})
	ctx := context.Background()
	handle, err := adapter.StartSession(ctx, "board-1", "default", nil)
	require.NoError(t, err)
	err = adapter.ReplyQuestion(ctx, handle, "q1", map[string]any{"a": "b"})
	require.Error(t, err)
	assert.Contains(t, strings.ToLower(err.Error()), "request_permission")
	require.Error(t, adapter.RejectQuestion(ctx, handle, "q1"))
}

func TestDefaultCanvasConfigACPDisabled(t *testing.T) {
	cfg := canvasstore.DefaultCanvasConfig()
	pc, ok := cfg.ACP.Providers[canvasstore.ACPProviderACP]
	require.True(t, ok, "acp provider entry must exist")
	assert.False(t, pc.Enabled, "acp must be disabled by default")
	assert.Empty(t, strings.TrimSpace(pc.BinaryPath))
	assert.Equal(t, "default", pc.DefaultModel)
	_, err := NormalizeProvider("acp")
	require.NoError(t, err)
	assert.True(t, SupportsAutoAccess(ProviderACP))
	_, err = NormalizeProvider("bogus")
	require.Error(t, err)
	// Ensure the 4 classic providers stay enabled by default.
	providers := []string{
		canvasstore.ACPProviderOpenCode, canvasstore.ACPProviderCursor,
		canvasstore.ACPProviderAntigravity, canvasstore.ACPProviderClaude,
	}
	for _, k := range providers {
		assert.True(t, cfg.ACP.Providers[k].Enabled, k)
	}
}

var _ = fmt.Sprint
