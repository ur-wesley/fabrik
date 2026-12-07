package canvasacp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// legacyStatusValues lists every raw status string a provider decoder may emit
// today. A status outside this set is an unmapped leftover and fails the contract.
var legacyStatusValues = map[string]bool{
	"": true, "start": true, "running": true, "in_progress": true, "progress": true,
	"finish": true, "done": true, "completed": true, "compacted": true,
	"error": true, "failed": true, "cancelled": true, "canceled": true,
	"pending": true, "updated": true, "info": true,
}

// canonicalStatusValues is the closed set NormalizeStatus may return.
var canonicalStatusValues = map[string]bool{
	StatusPending: true, StatusRunning: true, StatusCompleted: true,
	StatusFailed: true, StatusCancelled: true, StatusInfo: true,
}

// contractTurn is one realistic provider turn (init, tool call, text) decoded into PatchEvents.
type contractTurn struct {
	name        string
	wantSession bool   // the provider emits a session-start marker at the top of the turn
	knownGap    string // non-empty marks a provider that violates the contract today
	events      []PatchEvent
}

func decodeClaudeContractTurn() []PatchEvent {
	var d LineDecoder
	d.Provider = ProviderClaude
	return d.Push(strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"cl-abc-123","model":"claude-sonnet-4-6"}`,
		`{"type":"stream_event","session_id":"cl-abc-123",` +
			`"event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Checking "}}}`,
		`{"type":"assistant","session_id":"cl-abc-123","message":{"content":[` +
			`{"type":"text","text":"Checking board."},` +
			`{"type":"tool_use","id":"tu-1","name":"mcp__fabrik__canvas_patch","input":{"board_id":"board-1"}}]}}`,
		`{"type":"user","session_id":"cl-abc-123","message":{"content":[` +
			`{"type":"tool_result","tool_use_id":"tu-1","content":"ok"}]}}`,
		`{"type":"result","subtype":"success","session_id":"cl-abc-123","is_error":false,` +
			`"result":"Checking board.","usage":{"input_tokens":1000,"output_tokens":45}}`,
	}, "\n") + "\n")
}

func decodeCursorContractTurn() []PatchEvent {
	var d LineDecoder
	d.Provider = ProviderCursor
	return d.Push(strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"cur-1"}`,
		`{"type":"assistant","session_id":"cur-1","message":{"content":[` +
			`{"type":"tool_use","id":"tu-9","name":"Read","input":{"file_path":"a.go"}}]}}`,
		`{"type":"user","session_id":"cur-1","message":{"content":[` +
			`{"type":"tool_result","tool_use_id":"tu-9","content":"package a"}]}}`,
		`{"type":"result","subtype":"success","session_id":"cur-1","result":"done"}`,
	}, "\n") + "\n")
}

func decodeAntigravityContractTurn() []PatchEvent {
	var d LineDecoder
	d.Provider = ProviderAntigravity
	return d.Push(strings.Join([]string{
		`{"event":"init","conversation_id":"conv-abc-123","init":{"model":"gemini-3.8-flash-high"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":1,"state":"ACTIVE","step_type":"agent_response","thinking_delta":"Planning.",` +
			`"text_delta":"Checking "}}`,
		// Step type the decoder does not model, without step_index: must still show progress.
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"state":"ACTIVE","step_type":"planner_response"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"state":"DONE","step_type":"planner_response"}}`,
		// Tool step with an index but no tool name: keeps a row under a generic label.
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":3,"state":"ACTIVE","step_type":"tool"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":3,"state":"DONE","step_type":"tool"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"call_mcp_tool",` +
			`"tool_info":{"name":"call_mcp_tool","parameters":{"ServerName":"fabrik",` +
			`"ToolName":"canvas_patch","Arguments":{"board_id":"board-1"}}}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":2,"state":"DONE","step_type":"tool","tool_name":"call_mcp_tool",` +
			`"duration_seconds":0.25,"tool_info":{"name":"call_mcp_tool",` +
			`"parameters":{"ServerName":"fabrik","ToolName":"canvas_patch",` +
			`"Arguments":{"board_id":"board-1"}},"output":"ok"}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":1,"state":"DONE","step_type":"agent_response","text_delta":"board.",` +
			`"usage":{"input_tokens":1200,"output_tokens":45}}}`,
		`{"event":"result","result":{"conversation_id":"conv-abc-123","status":"SUCCESS",` +
			`"response":"Checking board.","duration_seconds":1.2,` +
			`"usage":{"input_tokens":1200,"output_tokens":45}}}`,
	}, "\n") + "\n")
}

func decodeOpenCodeCLIContractTurn() []PatchEvent {
	return parsePatchEvents(strings.Join([]string{
		`{"type":"step_start","part":{"id":"step-1"}}`,
		`{"type":"tool_use","part":{"callID":"task-1","tool":"read","state":{"status":"running","title":"Read file"}}}`,
		`{"type":"tool_use","part":{"callID":"task-1","tool":"read","state":{"status":"completed"}}}`,
		`{"type":"text","part":{"type":"text","text":"Done reading."}}`,
		`{"type":"step_finish","part":{"id":"step-1","reason":"done","tokens":{"input":1200,"output":240,"reasoning":85}}}`,
	}, "\n"))
}

func decodeACPContractTurn(t *testing.T) []PatchEvent {
	t.Helper()
	updates := []map[string]any{
		{"sessionUpdate": "agent_thought_chunk", "content": map[string]any{"type": "text", "text": "thinking"}},
		{"sessionUpdate": "tool_call", "toolCall": map[string]any{
			"toolCallId": "call-1", "title": "Edit foo.go", "kind": "edit", "status": "in_progress",
		}},
		{"sessionUpdate": "tool_call_update", "toolCall": map[string]any{
			"toolCallId": "call-1", "title": "Edit foo.go", "kind": "edit", "status": "completed",
		}},
		{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "Edited."}},
	}
	var out []PatchEvent
	for _, u := range updates {
		raw, err := json.Marshal(u)
		require.NoError(t, err)
		out = append(out, decodeACPSessionUpdate(raw, func(string) *ToolExecEvent { return nil })...)
	}
	return out
}

func contractTurns(t *testing.T) []contractTurn {
	t.Helper()
	return []contractTurn{
		{name: "claude", wantSession: true, events: decodeClaudeContractTurn()},
		{name: "cursor", wantSession: true, events: decodeCursorContractTurn()},
		{name: "antigravity", wantSession: true, events: decodeAntigravityContractTurn()},
		{name: "opencode_cli", wantSession: false, events: decodeOpenCodeCLIContractTurn()},
		{name: "acp", wantSession: false, events: decodeACPContractTurn(t)},
	}
}

// assertEventContract checks the cross-provider invariants of one decoded turn.
func assertEventContract(t *testing.T, turn contractTurn) {
	t.Helper()
	require.NotEmpty(t, turn.events, "turn produced no events")

	for i, ev := range turn.events {
		raw := strings.ToLower(strings.TrimSpace(ev.Status))
		assert.True(t, legacyStatusValues[raw], "event %d (kind %q): unmapped legacy status %q", i, ev.Kind, ev.Status)

		norm := NormalizeStatus(ev.Kind, ev.Status)
		assert.True(t, canonicalStatusValues[norm], "event %d (kind %q): normalized status %q not canonical", i, ev.Kind, norm)

		if ev.Kind == EventKindSession {
			assert.Equal(t, StatusInfo, norm, "event %d: session markers must normalize to info", i)
		}
		if ev.Kind == EventKindActivity && raw == "start" {
			assert.False(t, strings.HasSuffix(ev.Title, " session"),
				"event %d: session start %q must be EventKindSession, not an activity with status start", i, ev.Title)
		}
	}

	if turn.wantSession {
		require.Equal(t, EventKindSession, turn.events[0].Kind, "first event must be the session start marker")
		assert.Equal(t, StatusInfo, NormalizeStatus(turn.events[0].Kind, turn.events[0].Status))
	}

	for i, ev := range turn.events {
		if ev.Kind != EventKindToolStart || ev.TaskID == "" {
			continue
		}
		assert.True(t, hasClosingEvent(turn.events[i+1:], ev.TaskID, EventKindToolEnd, EventKindError),
			"tool_start %q at event %d has no later tool_end or error", ev.TaskID, i)
	}

	for i, ev := range turn.events {
		if ev.Kind == EventKindSession || ev.Kind == EventKindToolStart || ev.TaskID == "" {
			continue
		}
		if NormalizeStatus(ev.Kind, ev.Status) != StatusRunning {
			continue
		}
		assert.True(t, hasTerminalStatusFor(turn.events[i+1:], ev.TaskID),
			"event %d (kind %q, task %q) is still running with no closing event", i, ev.Kind, ev.TaskID)
	}
}

func hasClosingEvent(events []PatchEvent, taskID string, kinds ...string) bool {
	for _, ev := range events {
		if ev.TaskID != taskID {
			continue
		}
		for _, k := range kinds {
			if ev.Kind == k {
				return true
			}
		}
	}
	return false
}

func hasTerminalStatusFor(events []PatchEvent, taskID string) bool {
	for _, ev := range events {
		if ev.TaskID != taskID {
			continue
		}
		switch NormalizeStatus(ev.Kind, ev.Status) {
		case StatusCompleted, StatusFailed, StatusCancelled:
			return true
		}
	}
	return false
}

func TestEventContractPerProvider(t *testing.T) {
	for _, turn := range contractTurns(t) {
		t.Run(turn.name, func(t *testing.T) {
			if turn.knownGap != "" {
				t.Skip("known gap: " + turn.knownGap)
			}
			assertEventContract(t, turn)
		})
	}
}

func TestNormalizeStatus(t *testing.T) {
	cases := []struct {
		kind, status, want string
	}{
		{EventKindToolStart, "", StatusRunning},
		{EventKindToolEnd, "", StatusCompleted},
		{EventKindActivity, "", StatusInfo},
		{EventKindError, "", StatusFailed},
		{EventKindError, "done", StatusFailed},
		{EventKindActivity, "start", StatusRunning},
		{EventKindActivity, "running", StatusRunning},
		{EventKindActivity, "  RUNNING ", StatusRunning},
		{EventKindTodos, "in_progress", StatusRunning},
		{EventKindToolStart, "progress", StatusRunning},
		{EventKindActivity, "finish", StatusCompleted},
		{EventKindToolEnd, "done", StatusCompleted},
		{EventKindActivity, "completed", StatusCompleted},
		{EventKindCompaction, "compacted", StatusCompleted},
		{EventKindActivity, "failed", StatusFailed},
		{EventKindActivity, "failure", StatusFailed},
		{EventKindToolEnd, "failure", StatusFailed},
		{EventKindActivity, "cancelled", StatusCancelled},
		{EventKindActivity, "canceled", StatusCancelled},
		{EventKindPermission, "pending", StatusPending},
		{EventKindTodos, "pending", StatusPending},
		{EventKindTodos, "updated", StatusInfo},
		{EventKindFocus, "updated", StatusInfo},
		{EventKindActivity, "info", StatusInfo},
		{EventKindSession, "info", StatusInfo},
		{EventKindActivity, "something-unknown", StatusInfo},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, NormalizeStatus(tc.kind, tc.status), "kind=%q status=%q", tc.kind, tc.status)
	}
}

func TestSessionKindIsValidActivityKind(t *testing.T) {
	ev := PatchEvent{Kind: EventKindSession, Status: StatusInfo, Title: "Claude Code session", ProviderSessionID: "s-1"}
	require.NoError(t, ev.Validate())
	assert.Contains(t, patchEventKinds, EventKindSession)
}
