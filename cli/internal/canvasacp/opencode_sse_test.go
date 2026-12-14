package canvasacp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openCodeSSEFrame marshals an SSE envelope carrying one data payload.
func openCodeSSEFrame(t *testing.T, eventType string, data any) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"type": eventType, "data": data})
	require.NoError(t, err)
	return raw
}

// driveOpenCodeSSE feeds frames through the decoder and returns emitted events.
func driveOpenCodeSSE(t *testing.T, sessionID string, frames ...[]byte) []PatchEvent {
	t.Helper()
	state := newOpenCodeSSEState(sessionID)
	var events []PatchEvent
	emit := func(ev PatchEvent) error {
		events = append(events, ev)
		return nil
	}
	for i, raw := range frames {
		if _, err := handleOpenCodeSSEData(raw, sessionID, true, state, emit); err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
	}
	return events
}

// lastEventOfKind returns the last emitted event of a kind.
func lastEventOfKind(t *testing.T, events []PatchEvent, kind string) PatchEvent {
	t.Helper()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == kind {
			return events[i]
		}
	}
	t.Fatalf("no %s event in %#v", kind, events)
	return PatchEvent{}
}

// Investigation row 4: the real result text of a chat_render_html call.
const openCodeRenderResult = `{"fabrik_html_render":{"height":1250,"id":"hr_feabda2e3feb",` +
	`"title":"Empor Plugin — Quality Report"},"message":"Shown inline above your reply. ` +
	`Do not restate, describe or link it."}`

const openCodeRenderHTML = `<style>body{background:#111}</style><div class="card">…</div>`

// renderInput is the tool input as Fabrik's MCP server receives it.
func renderInput() map[string]any {
	return map[string]any{
		"title":  "Empor Plugin — Quality Report",
		"html":   openCodeRenderHTML,
		"height": 1250,
	}
}

// textContent builds a v2 content[].text part carrying one string.
func textContent(text string) []any {
	return []any{map[string]any{"type": "text", "text": text}}
}

func TestOpenCodeToolSuccessUsesContent(t *testing.T) {
	events := driveOpenCodeSSE(t, "s1",
		openCodeSSEFrame(t, "session.tool.input.started",
			map[string]any{"sessionID": "s1", "id": "t1", "name": "fabrik_chat_render_html"}),
		openCodeSSEFrame(t, "session.tool.called",
			map[string]any{"sessionID": "s1", "id": "t1", "input": renderInput()}),
		openCodeSSEFrame(t, "session.tool.success", map[string]any{
			"sessionID": "s1", "id": "t1", "assistantMessageID": "m1",
			"content": textContent(openCodeRenderResult), "executed": true,
		}),
	)

	end := lastEventOfKind(t, events, EventKindToolEnd)
	require.Equal(t, "done", end.Status)
	assert.Contains(t, end.Detail, "fabrik_html_render")
	assert.Contains(t, end.Detail, "hr_feabda2e3feb")
	assert.NotContains(t, end.Detail, "<style>", "the html input must never reach the detail")
}

func TestOpenCodeToolSuccessPrefersContentOverOutput(t *testing.T) {
	events := driveOpenCodeSSE(t, "s1",
		openCodeSSEFrame(t, "session.tool.input.started",
			map[string]any{"sessionID": "s1", "id": "t1", "name": "bash"}),
		openCodeSSEFrame(t, "session.tool.success", map[string]any{
			"sessionID": "s1", "id": "t1",
			"content": textContent("from content"), "output": "from output",
		}),
	)

	end := lastEventOfKind(t, events, EventKindToolEnd)
	assert.Contains(t, end.Detail, "from content")
	assert.NotContains(t, end.Detail, "from output")
}

func TestOpenCodeToolSuccessJoinsMultipleTextParts(t *testing.T) {
	events := driveOpenCodeSSE(t, "s1",
		openCodeSSEFrame(t, "session.tool.input.started",
			map[string]any{"sessionID": "s1", "id": "t1", "name": "bash"}),
		openCodeSSEFrame(t, "session.tool.success", map[string]any{
			"sessionID": "s1", "id": "t1",
			"content": []any{
				map[string]any{"type": "text", "text": "line one"},
				map[string]any{"type": "image", "url": "data:image/png;base64,AAAA"},
				map[string]any{"type": "text", "text": "line two"},
			},
		}),
	)

	end := lastEventOfKind(t, events, EventKindToolEnd)
	assert.Contains(t, end.Detail, "line one\nline two")
	assert.NotContains(t, end.Detail, "base64")
}

func TestOpenCodeToolFailedUsesContent(t *testing.T) {
	events := driveOpenCodeSSE(t, "s1",
		openCodeSSEFrame(t, "session.tool.input.started",
			map[string]any{"sessionID": "s1", "id": "t1", "name": "fabrik_chat_render_html"}),
		openCodeSSEFrame(t, "session.tool.called",
			map[string]any{"sessionID": "s1", "id": "t1", "input": renderInput()}),
		openCodeSSEFrame(t, "session.tool.failed", map[string]any{
			"sessionID": "s1", "id": "t1",
			"content": textContent("root_height_rejected: height 2600 exceeds 2000"),
		}),
	)

	end := lastEventOfKind(t, events, EventKindToolEnd)
	require.Equal(t, "failed", end.Status)
	assert.Contains(t, end.Detail, "root_height_rejected")
	assert.NotContains(t, end.Detail, "<style>", "the html input must never reach the detail")
}

func TestOpenCodeToolFailedPrefersErrorMessageOverContent(t *testing.T) {
	for name, errValue := range map[string]any{
		"object": map[string]any{"message": "root_height_rejected", "name": "HeightError"},
		"string": "root_height_rejected",
	} {
		t.Run(name, func(t *testing.T) {
			events := driveOpenCodeSSE(t, "s1",
				openCodeSSEFrame(t, "session.tool.input.started",
					map[string]any{"sessionID": "s1", "id": "t1", "name": "fabrik_chat_render_html"}),
				openCodeSSEFrame(t, "session.tool.failed", map[string]any{
					"sessionID": "s1", "id": "t1",
					"error": errValue, "content": textContent("content fallback"),
				}),
			)

			end := lastEventOfKind(t, events, EventKindToolEnd)
			assert.Contains(t, end.Detail, "root_height_rejected")
			assert.NotContains(t, end.Detail, "content fallback")
		})
	}
}

func TestOpenCodePartUpdatedReadsStateContent(t *testing.T) {
	events := driveOpenCodeSSE(t, "s1",
		openCodeSSEFrame(t, "message.part.updated", map[string]any{
			"sessionID": "s1",
			"part": map[string]any{
				"id":     "t1",
				"tool":   "fabrik_chat_render_html",
				"status": "completed",
				"input":  renderInput(),
				"state": map[string]any{
					"status":  "completed",
					"content": textContent(openCodeRenderResult),
				},
			},
		}),
	)

	ev := lastEventOfKind(t, events, EventKindToolStart)
	assert.Contains(t, ev.Detail, "fabrik_html_render")
	assert.NotContains(t, ev.Detail, "<style>", "the html input must never reach the detail")
}

func TestOpenCodeToolStartRenderHTMLDetailIsTitle(t *testing.T) {
	events := driveOpenCodeSSE(t, "s1",
		openCodeSSEFrame(t, "session.tool.input.started",
			map[string]any{"sessionID": "s1", "id": "t1", "name": "fabrik_chat_render_html"}),
		openCodeSSEFrame(t, "session.tool.called",
			map[string]any{"sessionID": "s1", "id": "t1", "input": renderInput()}),
	)

	ev := lastEventOfKind(t, events, EventKindToolStart)
	require.Equal(t, "Empor Plugin — Quality Report", ev.Detail)
}

func TestOpenCodeContentText(t *testing.T) {
	assert.Equal(t, "", openCodeContentText(nil))
	assert.Equal(t, "", openCodeContentText(json.RawMessage("null")))
	assert.Equal(t, "", openCodeContentText(json.RawMessage(`"not an array"`)))
	assert.Equal(t, "", openCodeContentText(json.RawMessage(`[{"type":"image","url":"x"}]`)))
	assert.Equal(t, "a\nb", openCodeContentText(json.RawMessage(
		`[{"type":"text","text":"a"},{"type":"reasoning","text":"skip"},{"type":"text","text":"b"}]`)))
}
