package canvasacp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTodosClaudeTodoWrite(t *testing.T) {
	var m map[string]json.RawMessage
	raw := `{"todos":[{"content":"a","status":"pending","activeForm":"doing a"},` +
		`{"content":"b","status":"in_progress"},{"content":"c","status":"completed"}]}`
	require.NoError(t, json.Unmarshal([]byte(raw), &m))
	todos, ok := extractTodosFromTool("TodoWrite", m)
	require.True(t, ok)
	require.Len(t, todos, 3)
	assert.Equal(t, "pending", todos[0].Status)
	assert.Equal(t, "in_progress", todos[1].Status)
	assert.Equal(t, "completed", todos[2].Status)
}

func TestTodosCancelledMapping(t *testing.T) {
	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(`{"todos":[{"content":"x","status":"cancelled"}]}`), &m))
	todos, ok := extractTodosFromTool("TodoWrite", m)
	require.True(t, ok)
	assert.Equal(t, "completed", todos[0].Status)
	assert.True(t, todos[0].Cancelled)
}

func TestTodosOpenCodeTodoWrite(t *testing.T) {
	var m map[string]json.RawMessage
	raw := `{"todos":[{"content":"a","status":"pending","priority":"high","id":"1"}]}`
	require.NoError(t, json.Unmarshal([]byte(raw), &m))
	todos, ok := extractTodosFromTool("todowrite", m)
	require.True(t, ok)
	require.Len(t, todos, 1)
	assert.Equal(t, "high", todos[0].Priority)
	assert.Equal(t, "1", todos[0].ID)
}

func TestTodosOpenCodeTodoUpdated(t *testing.T) {
	todos, ok := decodeOpenCodeTodoUpdated(json.RawMessage(`{"todos":[{"content":"a","status":"in_progress"}]}`))
	require.True(t, ok)
	require.Len(t, todos, 1)
	assert.Equal(t, "in_progress", todos[0].Status)

	todos2, ok2 := decodeOpenCodeTodoUpdated(json.RawMessage(`{"properties":{"todos":[{"content":"b","status":"done"}]}}`))
	require.True(t, ok2)
	assert.Equal(t, "completed", todos2[0].Status)
}

func TestTodosCursorUpdateTodos(t *testing.T) {
	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(`{"todos":[{"content":"a","status":"pending"}]}`), &m))
	todos, ok := extractTodosFromTool("updateTodos", m)
	require.True(t, ok)
	assert.Equal(t, "pending", todos[0].Status)
}

func TestTodosAntigravityUpdateSteps(t *testing.T) {
	var m map[string]json.RawMessage
	raw := `{"steps":[{"title":"step1","status":"pending"},` +
		`{"title":"step2","status":"done"}]}`
	require.NoError(t, json.Unmarshal([]byte(raw), &m))
	todos, ok := extractTodosFromTool("update_steps", m)
	require.True(t, ok)
	require.Len(t, todos, 2)
	assert.Equal(t, "step1", todos[0].Content)
	assert.Equal(t, "completed", todos[1].Status)
}

func TestFocusAntigravityUpdateFocus(t *testing.T) {
	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(`{"focus":"working on auth"}`), &m))
	focus, ok := extractFocusFromTool("update_focus", m)
	require.True(t, ok)
	assert.Equal(t, "working on auth", focus)
}

func TestClaudeParentToolUseID(t *testing.T) {
	var dec LineDecoder
	line := `{"type":"assistant","parent_tool_use_id":"parent-1",` +
		`"message":{"content":[{"type":"tool_use","id":"t1","name":"Bash",` +
		`"input":{"command":"ls"}}]}}`
	evs := dec.Push(line + "\n")
	require.Len(t, evs, 1)
	assert.Equal(t, EventKindToolStart, evs[0].Kind)
	assert.Equal(t, "parent-1", evs[0].ParentTaskID)
	assert.Equal(t, "execute", evs[0].ToolKind)
}

func TestClaudeCompactBoundary(t *testing.T) {
	var dec LineDecoder
	evs := dec.Push(`{"type":"system","subtype":"compact_boundary"}` + "\n")
	require.Len(t, evs, 1)
	assert.Equal(t, EventKindCompaction, evs[0].Kind)
}

func TestClaudeTaskProgressFocus(t *testing.T) {
	var dec LineDecoder
	evs := dec.Push(`{"type":"system","subtype":"task_progress","result":"focusing on x"}` + "\n")
	require.Len(t, evs, 1)
	assert.Equal(t, EventKindFocus, evs[0].Kind)
}

func TestClaudePermissionEditCommand(t *testing.T) {
	var dec LineDecoder
	line := `{"type":"control_request","request_id":"r1",` +
		`"request":{"subtype":"can_use_tool","tool_name":"Edit",` +
		`"input":{"file_path":"a.txt","old_string":"x","new_string":"y"}}}`
	evs, ctrl := dec.decodeClaudeLine(line, "sess")
	require.NotNil(t, ctrl)
	require.Len(t, evs, 1)
	require.NotNil(t, evs[0].Permission)
	require.NotNil(t, evs[0].Permission.Edit)
	assert.Equal(t, "a.txt", evs[0].Permission.Edit.Path)

	line2 := `{"type":"control_request","request_id":"r2",` +
		`"request":{"subtype":"can_use_tool","tool_name":"Bash",` +
		`"input":{"command":"ls -la"}}}`
	evs2, _ := dec.decodeClaudeLine(line2, "sess")
	require.Len(t, evs2, 1)
	assert.Equal(t, "ls -la", evs2[0].Permission.Command)
}

func TestClaudeContentBlockStartToolUse(t *testing.T) {
	var dec LineDecoder
	line := `{"type":"stream_event","event":{"type":"content_block_start",` +
		`"content_block":{"type":"tool_use","id":"tu-1","name":"Bash",` +
		`"input":{"command":"echo hi"}}}}`
	evs := dec.Push(line + "\n")
	require.Len(t, evs, 1)
	assert.Equal(t, EventKindToolStart, evs[0].Kind)
	assert.Equal(t, "tu-1", evs[0].TaskID)
	assert.Equal(t, "bash", evs[0].Tool)
	assert.Equal(t, ToolKindExecute, evs[0].ToolKind)
}

func TestOpenCodeChildSessionParentTaskAndTextIsolation(t *testing.T) {
	state := newOpenCodeSSEState("parent-1")
	state.trackChild("child-1")
	state.childParentTask["child-1"] = "tool-9"
	state.childAgent["child-1"] = "Explore"

	var emitted []PatchEvent
	emit := func(ev PatchEvent) error {
		emitted = append(emitted, ev)
		return nil
	}
	// Child text delta must not emit top-level text.
	ctx := sseEventContext{state: state, emit: emit, sessionID: "parent-1", eventSession: "child-1", thinkingEnabled: true}
	require.NoError(t, handleSSEDeltaEvent(json.RawMessage(`{"delta":"hello child"}`), ctx, false))
	assert.Empty(t, emitted)

	// Child tool called tags ParentTaskID.
	state.toolNames["ctool-1"] = "read"
	ctx2 := sseEventContext{
		state: state, emit: emit, sessionID: "parent-1", eventSession: "child-1", thinkingEnabled: true,
	}
	require.NoError(t, handleSSEToolCalled(
		json.RawMessage(`{"id":"ctool-1","input":{"path":"a.txt"}}`), ctx2,
	))
	require.Len(t, emitted, 1)
	assert.Equal(t, "tool-9", emitted[0].ParentTaskID)
}

func TestOpenCodeTodoUpdatedEvent(t *testing.T) {
	state := newOpenCodeSSEState("p")
	var emitted []PatchEvent
	ctx := sseEventContext{state: state, emit: func(ev PatchEvent) error {
		emitted = append(emitted, ev)
		return nil
	}, sessionID: "p", eventSession: "p"}
	require.NoError(t, handleSSETodoUpdated(json.RawMessage(`{"todos":[{"content":"a","status":"pending"}]}`), ctx))
	require.Len(t, emitted, 1)
	assert.Equal(t, EventKindTodos, emitted[0].Kind)
	require.Len(t, emitted[0].Todos, 1)
}

func TestAntigravityMCPUnwrap(t *testing.T) {
	params := json.RawMessage(`{"ServerName":"fabrik","ToolName":"canvas_patch","Arguments":{"board_id":"b1"}}`)
	m := parseInputMap(params)
	tool, unwrapped := resolveMCPToolCall("call_mcp_tool", "call_mcp_tool", m)
	assert.Equal(t, "canvas_patch", tool)
	_, hasBoard := unwrapped["board_id"]
	assert.True(t, hasBoard, "unwrapped args must contain board_id")

	// Completed event extracts artifact from unwrapped args.
	evs := decodeAntigravityToolStep("call_mcp_tool",
		&antigravityToolInfo{Name: "call_mcp_tool", Parameters: params, Output: json.RawMessage(`"ok"`)},
		"DONE", "step-2", 0.25, "", func(ev PatchEvent) PatchEvent { return ev })
	require.NotEmpty(t, evs)
	assert.Equal(t, "canvas_patch", evs[0].Tool)
}

func TestAntigravityResultUsage(t *testing.T) {
	var dec LineDecoder
	res := &antigravityResult{
		ConversationID: "c1",
		Status:         "SUCCESS",
		Response:       "done",
		Usage:          json.RawMessage(`{"input_tokens":10,"output_tokens":5}`),
	}
	evs := dec.decodeAntigravityResult(res, func(ev PatchEvent) PatchEvent { return ev })
	hasFinish := false
	for _, ev := range evs {
		if ev.Kind == EventKindActivity && ev.Status == "finish" {
			hasFinish = true
			assert.Equal(t, 10, ev.TokensIn)
		}
	}
	assert.True(t, hasFinish, "result usage must emit finish event")

	// Not duplicated when step usage already emitted.
	var dec2 LineDecoder
	dec2.sawAntigravityText = true
	dec2.sawAntigravityUsage = true
	res2 := &antigravityResult{
		ConversationID: "c1",
		Status:         "SUCCESS",
		Response:       "done",
		Usage:          json.RawMessage(`{"input_tokens":10,"output_tokens":5}`),
	}
	evs2 := dec2.decodeAntigravityResult(res2, func(ev PatchEvent) PatchEvent { return ev })
	assert.Empty(t, evs2)
}
