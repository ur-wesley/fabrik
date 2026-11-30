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
