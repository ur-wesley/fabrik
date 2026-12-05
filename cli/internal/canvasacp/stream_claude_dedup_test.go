package canvasacp

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runClaudePipeEvents feeds NDJSON lines through consumeClaudePipe and returns
// every emitted PatchEvent, in order.
func runClaudePipeEvents(t *testing.T, input string) []PatchEvent {
	t.Helper()
	a := NewClaudeAdapter(nil)
	turn := &claudeActiveTurn{pending: make(map[string]claudeControlMeta)}
	outCh := make(chan PatchEvent, 64)
	err := a.consumeClaudePipe(claudeStreamParams{
		ctx: context.Background(), sendCtx: context.Background(), turn: turn,
		handle: SessionHandle{ID: "dedup-test"}, enabled: true, outCh: outCh,
	}, strings.NewReader(input))
	require.NoError(t, err)
	close(outCh)
	var evs []PatchEvent
	for ev := range outCh {
		evs = append(evs, ev)
	}
	return evs
}

func countEventsOfKind(evs []PatchEvent, kind string) int {
	n := 0
	for _, ev := range evs {
		if ev.Kind == kind {
			n++
		}
	}
	return n
}

func TestClaudeStreamedTextNotDuplicatedByAssistantMessage(t *testing.T) {
	input := `{"type":"stream_event",` +
		`"event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Hello world."}}}` + "\n" +
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Hello world."}]}}` + "\n"
	evs := runClaudePipeEvents(t, input)
	assert.Equal(t, 1, countEventsOfKind(evs, EventKindText))
}

func TestClaudeNonStreamingAssistantTextEmittedOnce(t *testing.T) {
	input := `{"type":"assistant","message":{"content":[{"type":"text","text":"Only once."}]}}` + "\n"
	evs := runClaudePipeEvents(t, input)
	assert.Equal(t, 1, countEventsOfKind(evs, EventKindText))
}

func TestClaudeThinkingDeltasNotDuplicatedByAssistantBlock(t *testing.T) {
	input := `{"type":"stream_event",` +
		`"event":{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"Pondering."}}}` + "\n" +
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"Pondering."}]}}` + "\n"
	evs := runClaudePipeEvents(t, input)
	assert.Equal(t, 1, countEventsOfKind(evs, EventKindThinking))
}

func TestDecodeClaudeLineDedupesStreamedText(t *testing.T) {
	var dec LineDecoder
	delta := `{"type":"stream_event",` +
		`"event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Hello world."}}}`
	assistant := `{"type":"assistant","message":{"content":[{"type":"text","text":"Hello world."}]}}`

	evs, _ := dec.decodeClaudeLine(delta, "")
	require.Len(t, evs, 1)
	evs, _ = dec.decodeClaudeLine(assistant, "")
	assert.Empty(t, evs)
}

func TestDecodeClaudeLineUnknownNonJSONFallsThroughToParseLine(t *testing.T) {
	const line = "plain text line from some other tool"
	var ref LineDecoder
	want := ref.parseLine(line)
	require.NotEmpty(t, want, "precondition: parseLine must produce events for a plain line")

	var dec LineDecoder
	evs, ctrl := dec.decodeClaudeLine(line, "")
	assert.Nil(t, ctrl)
	assert.Equal(t, want, evs)
}

func TestCursorPartialStreamPreservesSpacesAndDedupesFinalSummary(t *testing.T) {
	var dec LineDecoder
	dec.Provider = ProviderCursor
	lines := []string{
		`{"type":"system","subtype":"init","session_id":"cur-1"}`,
		`{"type":"assistant","timestamp_ms":1001,"session_id":"cur-1","message":{"content":[{"type":"text","text":"Row"}]}}`,
		`{"type":"assistant","timestamp_ms":1002,"session_id":"cur-1","message":{"content":[{"type":"text","text":" "}]}}`,
		`{"type":"assistant","timestamp_ms":1003,"session_id":"cur-1","message":{"content":[{"type":"text","text":"2"}]}}`,
		`{"type":"assistant","timestamp_ms":1004,"session_id":"cur-1","message":{"content":[{"type":"text","text":"\n"}]}}`,
		`{"type":"assistant","timestamp_ms":1005,"session_id":"cur-1","message":` +
			`{"content":[{"type":"text","text":"Where to look"}]}}`,
		`{"type":"assistant","timestamp_ms":1006,"session_id":"cur-1","message":{"content":[{"type":"text","text":" "}]}}`,
		`{"type":"assistant","timestamp_ms":1007,"session_id":"cur-1","message":` +
			`{"content":[{"type":"text","text":"In Cursor:"}]}}`,
		// Cumulative final assistant message (no timestamp_ms) + result must not duplicate text.
		`{"type":"assistant","session_id":"cur-1","message":` +
			`{"content":[{"type":"text","text":"Row 2\nWhere to look In Cursor:"}]}}`,
		`{"type":"result","subtype":"success","session_id":"cur-1",` +
			`"result":"Row 2\nWhere to look In Cursor:",` +
			`"usage":{"input_tokens":10,"output_tokens":5}}`,
	}
	var text strings.Builder
	for _, line := range lines {
		for _, ev := range dec.Push(line + "\n") {
			if ev.Kind == EventKindText {
				text.WriteString(ev.Reply)
			}
		}
	}
	for _, ev := range dec.Flush() {
		if ev.Kind == EventKindText {
			text.WriteString(ev.Reply)
		}
	}
	assert.Equal(t, "Row 2\nWhere to look In Cursor:", text.String())
}

func TestCursorMultiSegmentToolBoundaryPreservesNextText(t *testing.T) {
	var dec LineDecoder
	dec.Provider = ProviderCursor
	lines := []string{
		`{"type":"assistant","timestamp_ms":1001,"message":{"content":[{"type":"text","text":"Checking "}]}}`,
		`{"type":"assistant","timestamp_ms":1002,"message":{"content":[{"type":"text","text":"now."}]}}`,
		`{"type":"tool_call","subtype":"started","call_id":"c1","tool_call":{"name":"read"}}`,
		`{"type":"tool_result","call_id":"c1","name":"read","output":"ok"}`,
		`{"type":"assistant","timestamp_ms":2001,"message":{"content":[{"type":"text","text":"Done."}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Done."}]}}`,
		`{"type":"result","subtype":"success","result":"Checking now.Done."}`,
	}
	var text strings.Builder
	for _, line := range lines {
		for _, ev := range dec.Push(line + "\n") {
			if ev.Kind == EventKindText {
				text.WriteString(ev.Reply)
			}
		}
	}
	assert.Equal(t, "Checking now.Done.", text.String())
}

func TestParseLineDoesNotFallThroughOnSkippedClaudeResult(t *testing.T) {
	var dec LineDecoder
	dec.Provider = ProviderCursor
	evs1 := dec.Push(`{"type":"assistant","message":{"content":[` +
		`{"type":"text","text":"Check Dokploy Deployment And Logs"}]}}` + "\n")
	require.Len(t, evs1, 1)
	assert.Equal(t, "Check Dokploy Deployment And Logs", evs1[0].Reply)

	// Known Claude/Cursor result line must be skipped cleanly without falling through to decodeStreamProtocolLine.
	evs2 := dec.Push(`{"type":"result","subtype":"success","result":"Check Dokploy Deployment And Logs"}` + "\n")
	assert.Empty(t, evs2)
}
