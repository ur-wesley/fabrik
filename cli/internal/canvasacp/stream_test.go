package canvasacp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseOpenCodeProtocolNDJSON(t *testing.T) {
	stdout := `{"type":"step_start"}
{"type":"text","part":{"type":"text","text":"stream opening — fetching your canvas state."}}
{"type":"tool_use","name":"read"}
{"type":"text","part":{"type":"text","text":"second line."}}
`
	got := parsePatchEvents(stdout)
	require.GreaterOrEqual(t, len(got), 2)
	var texts []string
	for _, ev := range got {
		if ev.Reply != "" {
			texts = append(texts, ev.Reply)
		}
	}
	assert.Contains(t, texts, "stream opening — fetching your canvas state.")
	assert.Contains(t, texts, "second line.")
}

func TestParsePatchEventsNoRawJSONDump(t *testing.T) {
	stdout := `{"type":"step_start"}
{"type":"tool_result"}
`
	got := parsePatchEvents(stdout)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindActivity, got[0].Kind)
}

func TestCanvasBoardDirtyToolCall(t *testing.T) {
	assert.True(t, canvasBoardDirtyToolCall("execute", `tools.fabrik.canvas_patch({"board":"b"})`))
	assert.False(t, canvasBoardDirtyToolCall("execute", `tools.fabrik.canvas_state()`))
	assert.True(t, canvasBoardDirtyToolCall("canvas_patch", ""))
	assert.True(t, canvasBoardDirtyToolCall("tools.fabrik.canvas_think", ""))
}

func TestDecodeToolResultBoardDirty(t *testing.T) {
	stdout := `{"type":"tool_result","name":"canvas_patch"}`
	got := parsePatchEvents(stdout)
	require.Len(t, got, 2)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
	assert.Equal(t, EventKindBoardDirty, got[1].Kind)
	assert.True(t, got[1].BoardDirty)
}

func TestLineDecoderChunks(t *testing.T) {
	var d LineDecoder
	var all []PatchEvent
	all = append(all, d.Push(`{"type":"text","part":{"type":"text","text":"hel`)...)
	all = append(all, d.Push(`lo"}}
`)...)
	all = append(all, d.Flush()...)
	require.Len(t, all, 1)
	assert.Equal(t, "hello", all[0].Reply)
}

func TestDecodeProtocolError(t *testing.T) {
	stdout := `{"type":"error","error":{"message":"model unavailable"}}`
	got := parsePatchEvents(stdout)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindError, got[0].Kind)
	assert.Equal(t, "model unavailable", got[0].Detail)
}

func TestDecodeOpenCodeNestedToolUse(t *testing.T) {
	start := `{"type":"tool_use","part":{"tool":"read","state":{"status":"running","title":"Read file"}}}`
	got := parsePatchEvents(start)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolStart, got[0].Kind)
	assert.Equal(t, "read", got[0].Tool)

	done := `{"type":"tool_use","part":{"tool":"canvas_patch","state":{"status":"completed"}}}`
	got = parsePatchEvents(done)
	require.GreaterOrEqual(t, len(got), 1)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
}

func TestDecodeCursorStreamJSON(t *testing.T) {
	stdout := `{"type":"thinking","text":"planning"}
{"type":"tool_call","subtype":"started","tool_call":{"name":"read"}}
{"type":"assistant","message":{"content":[{"type":"text","text":"Done."}]}}
{"type":"result","is_error":false,"result":""}
`
	got := parsePatchEvents(stdout)
	var kinds []string
	for _, ev := range got {
		kinds = append(kinds, ev.Kind)
		if ev.Reply != "" {
			assert.Contains(t, ev.Reply, "Done.")
		}
	}
	assert.Contains(t, kinds, EventKindThinking)
	assert.Contains(t, kinds, EventKindToolStart)
	assert.Contains(t, kinds, EventKindText)
}

func TestNestedPatchArrayInTextPart(t *testing.T) {
	inner := `[{"op":"create","payload":{"title":"t"},"reply":"made"}]`
	text, err := json.Marshal(inner)
	require.NoError(t, err)
	stdout := `{"type":"text","part":{"type":"text","text":` + string(text) + `}}`
	got := parsePatchEvents(stdout)
	require.Len(t, got, 1)
	assert.Equal(t, PatchOpCreate, got[0].Op)
}

func TestDecodeThinkingSkipsBlankAndPreservesSpacing(t *testing.T) {
	blank := `{"type":"thinking","part":{"type":"text","text":"   "}}
{"type":"thinking","text":"  "}
`
	got := parseStdoutLines(blank)
	assert.Empty(t, got)

	stdout := `{"type":"thinking","part":{"type":"text","text":"hello "}}
{"type":"thinking","part":{"type":"text","text":" world"}}
`
	got = parseStdoutLines(stdout)
	require.Len(t, got, 2)
	assert.Equal(t, EventKindThinking, got[0].Kind)
	assert.Equal(t, "hello ", got[0].Detail)
	assert.Equal(t, " world", got[1].Detail)
}

func TestDecodeOpenCodeToolUseRunningCompletedPairing(t *testing.T) {
	start := `{"type":"tool_use","part":{"callID":"task-1","tool":"read",` +
		`"state":{"status":"running","input":{"path":"src/foo.ts"}}}}`
	got := parsePatchEvents(start)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolStart, got[0].Kind)
	assert.Equal(t, "read", got[0].Tool)
	assert.Equal(t, "task-1", got[0].TaskID)
	assert.Contains(t, got[0].Title, "src/foo.ts")
	assert.Contains(t, got[0].Detail, "src/foo.ts")

	done := `{"type":"tool_use","part":{"callID":"task-1","tool":"read",` +
		`"state":{"status":"completed","input":{"path":"src/foo.ts"},"output":"file contents here",` +
		`"time":{"start":1000,"end":1142}}}}`
	got = parsePatchEvents(done)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
	assert.Equal(t, "read", got[0].Tool)
	assert.Equal(t, "task-1", got[0].TaskID)
	assert.Contains(t, got[0].Title, "src/foo.ts")
	assert.Contains(t, got[0].Detail, "src/foo.ts")
	assert.Contains(t, got[0].Detail, "file contents here")
	assert.Contains(t, got[0].Detail, "142ms")
}

func TestDecodeOpenCodeSubagentTask(t *testing.T) {
	start := `{"type":"tool_use","part":{"callID":"sub-1","tool":"task",` +
		`"state":{"status":"running","input":{"subagent_type":"explore",` +
		`"description":"Explore codebase architecture"}}}}`
	got := parsePatchEvents(start)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolStart, got[0].Kind)
	assert.Equal(t, "task", got[0].Tool)
	assert.Equal(t, "sub-1", got[0].TaskID)
	assert.Equal(t, "explore", got[0].Agent)
	assert.Contains(t, got[0].Title, "Explore codebase architecture")

	done := `{"type":"tool_use","part":{"callID":"sub-1","tool":"task",` +
		`"state":{"status":"completed","input":{"subagent_type":"explore",` +
		`"description":"Explore codebase architecture"},"output":"found 3 modules"}}}`
	got = parsePatchEvents(done)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
	assert.Equal(t, "sub-1", got[0].TaskID)
	assert.Equal(t, "explore", got[0].Agent)
	assert.Contains(t, got[0].Title, "Explore codebase architecture")
	assert.Contains(t, got[0].Detail, "found 3 modules")

	bgDone := `{"type":"tool_use","part":{"callID":"sub-2","tool":"subagent",` +
		`"state":{"status":"completed","input":{"agent":"canvas-writer",` +
		`"description":"snapshot board state"},` +
		`"output":"The subagent is working in the background (sessionID: ses_12345). ` +
		`You will receive a <subagent> message when it goes idle, and again after each later round of work.\n` +
		`DO NOT sleep, poll, proactively check on its progress, or duplicate this subagent's work."}}}`
	got = parsePatchEvents(bgDone)
	require.Len(t, got, 1)
	assert.Equal(t, "canvas-writer", got[0].Agent)
	assert.Contains(t, got[0].Detail, "ses_12345")
	assert.NotContains(t, got[0].Detail, "DO NOT sleep")
}

func TestDecodeReasoningAndAssistantThinking(t *testing.T) {
	got := parsePatchEvents(`{"type":"reasoning","part":{"type":"text","text":"planning deeply"}}`)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindThinking, got[0].Kind)
	assert.Equal(t, "planning deeply", got[0].Detail)

	got = parsePatchEvents(`{"type":"assistant","message":{"content":[` +
		`{"type":"thinking","text":"plan step"},{"type":"text","text":"Done."}]}}`)
	require.Len(t, got, 2)
	var kinds []string
	for _, ev := range got {
		kinds = append(kinds, ev.Kind)
	}
	assert.Contains(t, kinds, EventKindThinking)
	assert.Contains(t, kinds, EventKindText)
	assert.Equal(t, "plan step", got[0].Detail)
	assert.Equal(t, EventKindThinking, got[0].Kind)
	assert.Equal(t, "Done.", got[1].Reply)
}

func TestDecodeStepFinishReasonTokens(t *testing.T) {
	got := parsePatchEvents(`{"type":"step_start","part":{"id":"step-1"}}`)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindActivity, got[0].Kind)
	assert.Equal(t, "start", got[0].Status)
	assert.Equal(t, "step", got[0].Title)
	assert.Equal(t, "step-1", got[0].TaskID)

	got = parsePatchEvents(`{"type":"step_finish","part":{"id":"step-1","reason":"done",` +
		`"tokens":{"input":1200,"output":240,"reasoning":85}}}`)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindActivity, got[0].Kind)
	assert.Equal(t, "finish", got[0].Status)
	assert.Equal(t, "step-1", got[0].TaskID)
	assert.Contains(t, got[0].Title, "Step finished")
	assert.Contains(t, got[0].Title, "done")
	assert.Contains(t, got[0].Detail, "in 1.2k")
	assert.Contains(t, got[0].Detail, "out 240")
	assert.Contains(t, got[0].Detail, "think 85")
	assert.Equal(t, 1200, got[0].TokensIn)
	assert.Equal(t, 325, got[0].TokensOut)

	got = parsePatchEvents(`{"type":"result","result":"Done!",` +
		`"usage":{"input_tokens":400,"cache_read_input_tokens":600,"output_tokens":150}}`)
	require.Len(t, got, 1)
	assert.Equal(t, "Done!", got[0].Reply)
	assert.Equal(t, 1000, got[0].TokensIn)
	assert.Equal(t, 150, got[0].TokensOut)
}

func TestDecodeGenericToolCallResultRich(t *testing.T) {
	start := `{"type":"tool_call","subtype":"started","call_id":"c-1",` +
		`"tool_call":{"name":"read","args":{"path":"src/foo.ts"}}}`
	got := parsePatchEvents(start)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolStart, got[0].Kind)
	assert.Equal(t, "read", got[0].Tool)
	assert.Equal(t, "c-1", got[0].TaskID)
	assert.Contains(t, got[0].Detail, "src/foo.ts")

	done := `{"type":"tool_result","call_id":"c-1","name":"read","output":"ok contents"}`
	got = parsePatchEvents(done)
	require.GreaterOrEqual(t, len(got), 1)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
	assert.Equal(t, "c-1", got[0].TaskID)
	assert.Contains(t, got[0].Detail, "ok contents")
}

// cursorMcpCallLine is a real cursor-agent --output-format stream-json
// tool_call line wrapping an MCP call; result is spliced in when non-empty.
func cursorMcpCallLine(subtype, callID, result string) string {
	out := `{"type":"tool_call","subtype":"` + subtype + `","call_id":"` + callID + `",` +
		`"tool_call":{"mcpToolCall":{"args":{"name":"fabrik-issue_ready",` +
		`"args":{"project_path":"D:/projects/fabrik"},"providerIdentifier":"fabrik",` +
		`"toolName":"issue_ready","serverIdentifier":"fabrik"}`
	if result != "" {
		out += `,"result":` + result
	}
	return out + `}}}`
}

func TestDecodeCursorMcpToolCallStarted(t *testing.T) {
	got := parsePatchEvents(cursorMcpCallLine("started", "mcp-1", ""))
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolStart, got[0].Kind)
	assert.Equal(t, "issue_ready", got[0].Tool)
	assert.Equal(t, "mcp-1", got[0].TaskID)
	assert.Equal(t, "Issue ready", got[0].Title)
}

func TestDecodeCursorMcpToolCallCompletedSuccess(t *testing.T) {
	line := cursorMcpCallLine("completed", "mcp-1",
		`{"success":{"content":[{"text":{"text":"3 issues ready"}}],"isError":false}}`)
	got := parsePatchEvents(line)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
	assert.Equal(t, "done", got[0].Status)
	assert.Equal(t, "issue_ready", got[0].Tool)
	assert.Equal(t, "mcp-1", got[0].TaskID)
	assert.Contains(t, got[0].Detail, "3 issues ready")
}

func TestDecodeCursorMcpToolCallCompletedRejected(t *testing.T) {
	line := cursorMcpCallLine("completed", "mcp-2",
		`{"rejected":{"reason":"User rejected MCP: fabrik-issue_ready","isReadonly":false}}`)
	got := parsePatchEvents(line)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindError, got[0].Kind)
	assert.Equal(t, "error", got[0].Status)
	assert.Equal(t, "issue_ready", got[0].Tool)
	assert.Equal(t, "mcp-2", got[0].TaskID)
	assert.Equal(t, "Issue ready", got[0].Title)
	assert.Contains(t, got[0].Detail, "User rejected MCP: fabrik-issue_ready")
}

func TestDecodeCursorMcpToolCallCompletedIsError(t *testing.T) {
	line := cursorMcpCallLine("completed", "mcp-3",
		`{"success":{"content":[{"text":{"text":"Error: fabrik store locked"}}],"isError":true}}`)
	got := parsePatchEvents(line)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindError, got[0].Kind)
	assert.Equal(t, "error", got[0].Status)
	assert.Equal(t, "issue_ready", got[0].Tool)
	assert.Contains(t, got[0].Detail, "fabrik store locked")

	errLine := cursorMcpCallLine("completed", "mcp-4",
		`{"error":{"message":"MCP server fabrik not connected"}}`)
	got = parsePatchEvents(errLine)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindError, got[0].Kind)
	assert.Contains(t, got[0].Detail, "MCP server fabrik not connected")
}

func TestDecodeCursorGetMcpToolsToolCall(t *testing.T) {
	start := `{"type":"tool_call","subtype":"started","call_id":"gmt-1",` +
		`"tool_call":{"getMcpToolsToolCall":{"args":{"server":"fabrik","toolName":"issue_ready"}}}}`
	got := parsePatchEvents(start)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolStart, got[0].Kind)
	assert.Equal(t, "get_mcp_tools", got[0].Tool)
	assert.Equal(t, "gmt-1", got[0].TaskID)

	done := `{"type":"tool_call","subtype":"completed","call_id":"gmt-1",` +
		`"tool_call":{"getMcpToolsToolCall":{"args":{"server":"fabrik","toolName":"issue_ready"},` +
		`"result":{"success":{"content":"fabrik: issue_ready, issue_create"}}}}}`
	got = parsePatchEvents(done)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
	assert.Equal(t, "get_mcp_tools", got[0].Tool)
	assert.Contains(t, got[0].Detail, "fabrik: issue_ready, issue_create")
}

func TestDecodeCursorNestedFileToolCallsUnaffected(t *testing.T) {
	// Non-MCP wrappers keep their pre-MCP behavior (including failures).
	done := `{"type":"tool_call","subtype":"completed","call_id":"r-1",` +
		`"tool_call":{"readToolCall":{"args":{"path":"src/foo.ts"},` +
		`"result":{"success":{"content":"file body"}}}}}`
	got := parsePatchEvents(done)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
	assert.Equal(t, "read", got[0].Tool)
	assert.Equal(t, "r-1", got[0].TaskID)
	assert.Contains(t, got[0].Detail, "src/foo.ts")
	assert.Contains(t, got[0].Detail, "file body")

	rejected := `{"type":"tool_call","subtype":"completed","call_id":"e-1",` +
		`"tool_call":{"editToolCall":{"args":{"path":"src/foo.ts","newText":"x"},` +
		`"result":{"rejected":{"reason":"Edit rejected by user"}}}}}`
	got = parsePatchEvents(rejected)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindError, got[0].Kind)
	assert.Equal(t, "edit", got[0].Tool)
	assert.Equal(t, "e-1", got[0].TaskID)
	assert.Contains(t, got[0].Detail, "Edit rejected by user")
}

func TestSessionStartTitlePerProvider(t *testing.T) {
	init := `{"type":"system","subtype":"init","session_id":"s-1"}`
	for provider, want := range map[Provider]string{
		ProviderCursor:      "Cursor session",
		ProviderAntigravity: "Antigravity session",
		ProviderClaude:      "Claude Code session",
		ProviderOpenCode:    "Claude Code session",
		"":                  "Claude Code session",
	} {
		var d LineDecoder
		d.Provider = provider
		evs := d.Push(init + "\n")
		require.Len(t, evs, 1)
		assert.Equal(t, EventKindSession, evs[0].Kind)
		assert.Equal(t, StatusInfo, evs[0].Status)
		assert.Equal(t, want, evs[0].Title, "provider %q", provider)
		assert.Equal(t, "s-1", evs[0].ProviderSessionID)
	}
}
