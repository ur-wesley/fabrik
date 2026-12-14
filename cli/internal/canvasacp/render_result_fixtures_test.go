// Provider result fixtures for the display tool.
//
// Rendering no longer depends on tool output: the backend builds every frame
// from the stored render row (see canvasapi/acp_chat_html_renders.go). These
// fixtures protect the tool step itself, so the agent and the user still SEE the
// result text of a chat_render_html call on each provider's wire format:
//
//   - Claude and Cursor share the Claude stream-json decoder, so one stream
//     fixture covers both (the MCP result arrives as a tool_result content
//     array, never as a bare string).
//   - Antigravity reports the result on its own step stream, as tool_info.output
//     of a DONE step.
//   - The generic ACP stdio backend reports the same text as a tool_call_update
//     content block.
//   - OpenCode v2 (content[] instead of output) is pinned in
//     opencode_sse_test.go, and the exec driver's finished tool entry in
//     exec_output_test.go.
package canvasacp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// renderFixtureResult is the JSON body the chat_render_html tool returns, in the
// exact shape the investigation recorded from a live OpenCode part.
const renderFixtureResult = `{"fabrik_html_render":{"height":320,"id":"hr_0123456789ab",` +
	`"title":"Issue counts"},"message":"Shown inline above your reply."}`

// toolEndDetail decodes raw stream lines and returns the detail of the last
// tool_end event, or "" when the stream carried none.
func toolEndDetail(t *testing.T, events []PatchEvent) string {
	t.Helper()
	detail := ""
	seen := false
	for _, ev := range events {
		if ev.Kind == EventKindToolEnd {
			detail, seen = ev.Detail, true
		}
	}
	require.True(t, seen, "expected a tool_end event, got %+v", events)
	return detail
}

// TestClaudeToolResultContentArrayReachesDetail pins Claude Code's MCP result
// shape: `content` is an array of text blocks, not a string. The step must show
// the render reference, and never the page the agent sent in the input.
func TestClaudeToolResultContentArrayReachesDetail(t *testing.T) {
	lines := []string{
		`{"type":"assistant","session_id":"cl-render","message":{"content":[` +
			`{"type":"tool_use","id":"tu-render","name":"mcp__fabrik__chat_render_html","input":{` +
			`"title":"Issue counts","height":320,"html":"<style>body{color:red}</style><p>chart</p>"}}]}}`,
		`{"type":"user","session_id":"cl-render","message":{"content":[` +
			`{"type":"tool_result","tool_use_id":"tu-render","content":[` +
			`{"type":"text","text":` + jsonQuote(t, renderFixtureResult) + `}]}]}}`,
	}

	// cursor-agent streams the same wire shape, so the decoder is shared.
	for _, provider := range []Provider{ProviderClaude, ProviderCursor} {
		dec := &LineDecoder{Provider: provider}
		var events []PatchEvent
		for _, line := range lines {
			events = append(events, dec.decodeClaudeStreamLine([]byte(line))...)
		}
		detail := toolEndDetail(t, events)
		assert.Contains(t, detail, "fabrik_html_render", provider)
		assert.Contains(t, detail, "hr_0123456789ab", provider)
		assert.Contains(t, detail, "Issue counts", provider,
			"%s keeps the render title in the step", provider)
		assert.NotContains(t, detail, "<style>", provider,
			"%s never dumps the page html into the step", provider)
	}
}

// TestAntigravityStepOutputReachesDetail pins agy's native step stream: an MCP
// call arrives as a DONE tool step whose tool_info.output carries the result.
func TestAntigravityStepOutputReachesDetail(t *testing.T) {
	line := `{"event":"step_update","conversation_id":"agy-conv-1","step_update":{` +
		`"step_index":3,"step_type":"tool","tool_name":"call_mcp_tool","state":"DONE",` +
		`"duration_seconds":1.5,"tool_info":{"name":"call_mcp_tool","parameters":{` +
		`"server_name":"fabrik","tool_name":"chat_render_html","arguments":{` +
		`"title":"Issue counts","height":320,"html":"<style>body{color:red}</style>"}},` +
		`"output":` + jsonQuote(t, renderFixtureResult) + `}}}`
	dec := &LineDecoder{Provider: ProviderAntigravity}
	events := dec.decodeAntigravityStreamLine([]byte(line))
	detail := toolEndDetail(t, events)
	assert.Contains(t, detail, "fabrik_html_render")
	assert.Contains(t, detail, "hr_0123456789ab")
	assert.Contains(t, detail, "Issue counts", "the unwrapped MCP call keeps its title")
	assert.NotContains(t, detail, "<style>", "the agy step never dumps the page html")
}

// TestAntigravityDeniedMCPCallSurfacesError keeps a soft-denied display call
// visible: agy refuses the MCP tool through the --settings deny list, and the
// step must show why.
func TestAntigravityDeniedMCPCallSurfacesError(t *testing.T) {
	line := `{"event":"step_update","conversation_id":"agy-conv-1","step_update":{` +
		`"step_index":4,"step_type":"tool","tool_name":"call_mcp_tool","state":"ERROR",` +
		`"tool_info":{"name":"call_mcp_tool","parameters":{"tool_name":"chat_render_html"},` +
		`"error":{"type":"TOOL_ERROR","message":"permission denied by settings"}}}}`
	dec := &LineDecoder{Provider: ProviderAntigravity}
	events := dec.decodeAntigravityStreamLine([]byte(line))
	require.NotEmpty(t, events)
	assert.Equal(t, EventKindError, events[0].Kind)
	assert.Contains(t, events[0].Detail, "permission denied")
}

// TestClaudeToolResultStringStillReachesDetail keeps the older string-shaped
// tool_result working: not every Fabrik MCP call answers with a content array.
func TestClaudeToolResultStringStillReachesDetail(t *testing.T) {
	lines := []string{
		`{"type":"assistant","session_id":"cl-render","message":{"content":[` +
			`{"type":"tool_use","id":"tu-search","name":"mcp__fabrik__fabrik_search","input":{"query":"issues"}}]}}`,
		`{"type":"user","session_id":"cl-render","message":{"content":[` +
			`{"type":"tool_result","tool_use_id":"tu-search","content":"found 3 operations"}]}}`,
	}
	dec := &LineDecoder{Provider: ProviderClaude}
	var events []PatchEvent
	for _, line := range lines {
		events = append(events, dec.decodeClaudeStreamLine([]byte(line))...)
	}
	assert.Contains(t, toolEndDetail(t, events), "found 3 operations")
}

// TestACPToolCallUpdateContentReachesDetail pins the ACP stdio result shape: a
// completed tool_call_update carries the tool output as a content block, and it
// must land in the tool_end detail.
func TestACPToolCallUpdateContentReachesDetail(t *testing.T) {
	update := json.RawMessage(`{"sessionUpdate":"tool_call_update","toolCall":{` +
		`"toolCallId":"call-render","title":"chat_render_html","kind":"other","status":"completed",` +
		`"rawInput":{"title":"Issue counts","html":"<p>chart</p>"},` +
		`"content":[{"type":"content","content":{"type":"text","text":` + jsonQuote(t, renderFixtureResult) + `}}]}}`)

	events := decodeACPSessionUpdate(update, nil)
	detail := toolEndDetail(t, events)
	assert.Contains(t, detail, "fabrik_html_render")
	assert.Contains(t, detail, "hr_0123456789ab")
	assert.NotContains(t, detail, "<p>chart</p>", "the ACP step never dumps the page html")
}

// TestACPToolCallUpdateFailedKeepsErrorText keeps a rejected render readable on
// ACP: the error event carries the tool's own message, and no frame follows it.
func TestACPToolCallUpdateFailedKeepsErrorText(t *testing.T) {
	update := json.RawMessage(`{"sessionUpdate":"tool_call_update","toolCall":{` +
		`"toolCallId":"call-render","title":"chat_render_html","kind":"other","status":"failed",` +
		`"content":[{"type":"content","content":{"type":"text","text":` +
		jsonQuote(t, "root_height_rejected: html or body must not set height:100vh") + `}}]}}`)

	events := decodeACPSessionUpdate(update, nil)
	require.Len(t, events, 1)
	assert.Equal(t, EventKindError, events[0].Kind)
	assert.Contains(t, events[0].Detail, "root_height_rejected")
}

// jsonQuote renders s as a JSON string literal for a hand-written wire fixture.
func jsonQuote(t *testing.T, s string) string {
	t.Helper()
	raw, err := json.Marshal(s)
	require.NoError(t, err)
	return string(raw)
}
