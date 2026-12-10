package canvasacp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// execSampleUserLine is one `vibe --output streaming` stdout line for the user prompt.
	execSampleUserLine = `{"type":"message","role":"user","content":[{"type":"text","text":"PING"}],"session":"s1"}`
	// execSampleAssistantLine is the matching assistant reply line.
	execSampleAssistantLine = `{"type":"message","role":"assistant","content":[{"type":"text","text":"PONG"}],` +
		`"outcome":{"type":"committed"},"session":"s1"}`
)

func TestParseExecLineAssistantReply(t *testing.T) {
	assert.Empty(t, parseExecLine(execSampleUserLine).Events, "the echoed user message is not a reply")

	got := parseExecLine(execSampleAssistantLine)
	require.Len(t, got.Events, 1)
	assert.Equal(t, EventKindText, got.Events[0].Kind)
	assert.Equal(t, "PONG", got.Events[0].Reply)
}

func TestParseExecLineRealVibeOutput(t *testing.T) {
	// Captured from `vibe --output streaming`: a human-readable preamble line
	// followed by full message entries.
	preamble := "Reading API keys from the system keyring (set them as environment variables to skip this)"
	assert.Empty(t, parseExecLine(preamble).Events)

	assistant := `{"id":"assistant-4d9f0bf3","sessionId":"eae74212","turnId":"turn-17f28bed",` +
		`"inputEntryId":"user-turn-17f28bed53c947057368ffb9025b2c8b-1","createdAt":1796914884408,` +
		`"generationStatus":"completed","relatedEntryId":null,"type":"message","role":"assistant",` +
		`"content":[{"type":"text","text":"PONG"}],"source":"harness","userDisplayContent":null,` +
		`"outcome":{"type":"committed"}}`
	got := parseExecLine(assistant)
	require.Len(t, got.Events, 1)
	assert.Equal(t, "PONG", got.Events[0].Reply)
}

func TestParseExecLineIgnoresGarbage(t *testing.T) {
	for _, line := range []string{"", "   ", "not json", "{", "[]", "null", `{"type":"unknown-entry"}`} {
		assert.Empty(t, parseExecLine(line).Events, "line %q must be ignored", line)
	}
}

func TestParseExecLineAssistantContentParts(t *testing.T) {
	line := `{"type":"message","role":"assistant","content":[` +
		`{"type":"text","text":"first"},{"type":"thinking","text":"hmm"},{"type":"text","text":"second"}]}`
	got := parseExecLine(line)
	require.Len(t, got.Events, 2, "only text parts become reply events")
	assert.Equal(t, "first", got.Events[0].Reply)
	assert.Equal(t, "second", got.Events[1].Reply)
}

func TestParseExecLineStringContent(t *testing.T) {
	got := parseExecLine(`{"type":"message","role":"assistant","content":"plain"}`)
	require.Len(t, got.Events, 1)
	assert.Equal(t, "plain", got.Events[0].Reply)

	assert.Empty(t, parseExecLine(`{"type":"message","role":"assistant","content":"  "}`).Events)
}

func TestParseExecLineToolEvents(t *testing.T) {
	start := `{"type":"tool_call","name":"shell","input":{"command":"ls"},"status":"running"}`
	evs := parseExecLine(start).Events
	require.Len(t, evs, 1)
	assert.Equal(t, EventKindToolStart, evs[0].Kind)
	assert.Equal(t, "shell", evs[0].Title)
	assert.Equal(t, StatusRunning, NormalizeStatus(evs[0].Kind, evs[0].Status))

	end := `{"type":"tool_call","name":"shell","status":"completed"}`
	evs = parseExecLine(end).Events
	require.Len(t, evs, 1)
	assert.Equal(t, EventKindToolEnd, evs[0].Kind)
	assert.Equal(t, "shell", evs[0].Title)
	assert.Equal(t, StatusCompleted, NormalizeStatus(evs[0].Kind, evs[0].Status))

	for _, line := range []string{
		`{"type":"tool_result","tool":"read_file","title":"read go.mod"}`,
		`{"event":"tool_use","tool_name":"fetch"}`,
	} {
		evs = parseExecLine(line).Events
		require.Len(t, evs, 1, "line %q", line)
		assert.Contains(t, []string{EventKindToolStart, EventKindToolEnd}, evs[0].Kind)
	}
}

func TestParseExecLineUsage(t *testing.T) {
	line := `{"type":"result","usage":{"input_tokens":10,"output_tokens":5}}`
	got := parseExecLine(line)
	assert.Empty(t, got.Events)
	assert.Equal(t, execUsage{In: 10, Out: 5}, got.Usage)

	line = `{"type":"result","tokens_in":7,"tokens_out":3}`
	assert.Equal(t, execUsage{In: 7, Out: 3}, parseExecLine(line).Usage)
}

func TestExecUsageMerge(t *testing.T) {
	base := execUsage{In: 10, Out: 5}
	assert.Equal(t, execUsage{In: 10, Out: 5}, base.merge(execUsage{}), "zero totals never lower the watermark")
	assert.Equal(t, execUsage{In: 12, Out: 9}, base.merge(execUsage{In: 12, Out: 9}))
}
