package canvasacp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustInputMap(t *testing.T, payload string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(payload), &m))
	return m
}

func TestExtractToolWriteArtifactDirect(t *testing.T) {
	// Antigravity write_file with ArtifactMetadata.
	art := extractToolWriteArtifact("write_file", mustInputMap(t,
		`{"Path":"docs/plan.md","ArtifactMetadata":{"Summary":"Plan summary","UserFacing":true,"RequestFeedback":true}}`))
	require.NotNil(t, art)
	assert.Equal(t, "docs/plan.md", art.Path)
	assert.Equal(t, "create", art.Operation)
	assert.Equal(t, "Plan summary", art.Summary)
	assert.True(t, art.UserFacing)
	assert.True(t, art.RequestFeedback)
	assert.Equal(t, "", art.Title)

	// Lowercase artifact_metadata keys.
	art = extractToolWriteArtifact("edit_file", mustInputMap(t,
		`{"Path":"docs/plan.md","artifact_metadata":{"summary":"Edited","user_facing":true,"request_feedback":false}}`))
	require.NotNil(t, art)
	assert.Equal(t, "docs/plan.md", art.Path)
	assert.Equal(t, "update", art.Operation)
	assert.Equal(t, "Edited", art.Summary)
	assert.True(t, art.UserFacing)
	assert.False(t, art.RequestFeedback)

	// Claude Write with file_path.
	art = extractToolWriteArtifact("Write", mustInputMap(t, `{"file_path":"src/app.ts","content":"hi"}`))
	require.NotNil(t, art)
	assert.Equal(t, "src/app.ts", art.Path)
	assert.Equal(t, "create", art.Operation)

	// Claude Edit with file_path.
	art = extractToolWriteArtifact("Edit", mustInputMap(t, `{"file_path":"src/app.ts","old_string":"a","new_string":"b"}`))
	require.NotNil(t, art)
	assert.Equal(t, "update", art.Operation)

	// OpenCode CLI write with filePath.
	art = extractToolWriteArtifact("write", mustInputMap(t, `{"filePath":"notes/out.md"}`))
	require.NotNil(t, art)
	assert.Equal(t, "notes/out.md", art.Path)
	assert.Equal(t, "create", art.Operation)

	// OpenCode CLI edit with filePath.
	art = extractToolWriteArtifact("edit", mustInputMap(t, `{"filePath":"notes/out.md"}`))
	require.NotNil(t, art)
	assert.Equal(t, "update", art.Operation)

	// Cursor / generic with path and TargetFile.
	art = extractToolWriteArtifact("create_file", mustInputMap(t, `{"path":"reports/r.md"}`))
	require.NotNil(t, art)
	assert.Equal(t, "reports/r.md", art.Path)
	assert.Equal(t, "create", art.Operation)

	art = extractToolWriteArtifact("apply_patch", mustInputMap(t, `{"TargetFile":"src/main.go"}`))
	require.NotNil(t, art)
	assert.Equal(t, "src/main.go", art.Path)
	assert.Equal(t, "update", art.Operation)

	// Prefix-stripped MCP tool names.
	art = extractToolWriteArtifact("mcp__fabrik__write_file", mustInputMap(t, `{"Path":"a/b.md"}`))
	require.NotNil(t, art)
	assert.Equal(t, "a/b.md", art.Path)

	// Empty path returns nil.
	assert.Nil(t, extractToolWriteArtifact("write_file", mustInputMap(t, `{"Path":""}`)))
	assert.Nil(t, extractToolWriteArtifact("write", nil))
}

func TestExtractToolWriteArtifactNonWriteNil(t *testing.T) {
	for _, tool := range []string{"read", "bash", "grep", "search", "canvas_patch", "task", ""} {
		assert.Nil(t, extractToolWriteArtifact(tool,
			mustInputMap(t, `{"path":"some/file.md","file_path":"some/file.md"}`)), "tool=%q", tool)
	}
}

func TestArtifactBuildToolTitleAndSummary(t *testing.T) {
	title := buildToolTitle("write", "", "", mustInputMap(t, `{"file_path":"docs/spec.md"}`))
	assert.Contains(t, title, "docs/spec.md")

	title = buildToolTitle("write_file", "", "", mustInputMap(t, `{"Path":"plans/p.md"}`))
	assert.Contains(t, title, "plans/p.md")

	summary := inputSummaryForDetail(mustInputMap(t, `{"file_path":"docs/spec.md"}`))
	assert.Contains(t, summary, "docs/spec.md")

	summary = inputSummaryForDetail(mustInputMap(t, `{"Path":"plans/p.md"}`))
	assert.Contains(t, summary, "plans/p.md")
}

func TestArtifactAntigravityWriteFile(t *testing.T) {
	line := `{"event":"step_update","step_update":{"conversation_id":"c-1",` +
		`"step_index":3,"state":"DONE","step_type":"tool","tool_name":"write_file",` +
		`"tool_info":{"name":"write_file",` +
		`"parameters":{"Path":".fabrik/specs/demo.md",` +
		`"ArtifactMetadata":{"Summary":"Demo plan","UserFacing":true,"RequestFeedback":true}},` +
		`"output":"written"}}}`
	got := parsePatchEvents(line)
	require.Len(t, got, 1)
	require.Equal(t, EventKindToolEnd, got[0].Kind)
	require.NotNil(t, got[0].Artifact)
	assert.Equal(t, ".fabrik/specs/demo.md", got[0].Artifact.Path)
	assert.Equal(t, "create", got[0].Artifact.Operation)
	assert.Equal(t, "Demo plan", got[0].Artifact.Summary)
	assert.True(t, got[0].Artifact.UserFacing)
	assert.True(t, got[0].Artifact.RequestFeedback)
}

func TestArtifactClaudeWriteEdit(t *testing.T) {
	var d LineDecoder
	assistantWrite := `{"type":"assistant","session_id":"s-1","message":{"content":[` +
		`{"type":"tool_use","id":"tu-write","name":"Write","input":{"file_path":"docs/guide.md","content":"# hi"}}]}}`
	out := d.Push(assistantWrite + "\n")
	require.Len(t, out, 1)
	assert.Equal(t, EventKindToolStart, out[0].Kind)

	userResult := `{"type":"user","session_id":"s-1","message":{"content":[` +
		`{"type":"tool_result","tool_use_id":"tu-write","content":"ok"}]}}`
	out = d.Push(userResult + "\n")
	require.Len(t, out, 1)
	require.Equal(t, EventKindToolEnd, out[0].Kind)
	require.NotNil(t, out[0].Artifact)
	assert.Equal(t, "docs/guide.md", out[0].Artifact.Path)
	assert.Equal(t, "create", out[0].Artifact.Operation)

	var d2 LineDecoder
	assistantEdit := `{"type":"assistant","session_id":"s-1","message":{"content":[` +
		`{"type":"tool_use","id":"tu-edit","name":"Edit","input":` +
		`{"file_path":"docs/guide.md","old_string":"a","new_string":"b"}}]}}`
	out = d2.Push(assistantEdit + "\n")
	require.Len(t, out, 1)

	userEditResult := `{"type":"user","session_id":"s-1","message":{"content":[` +
		`{"type":"tool_result","tool_use_id":"tu-edit","content":"edited"}]}}`
	out = d2.Push(userEditResult + "\n")
	require.Len(t, out, 1)
	require.Equal(t, EventKindToolEnd, out[0].Kind)
	require.NotNil(t, out[0].Artifact)
	assert.Equal(t, "docs/guide.md", out[0].Artifact.Path)
	assert.Equal(t, "update", out[0].Artifact.Operation)
}

func TestArtifactOpenCodeCLIToolUse(t *testing.T) {
	done := `{"type":"tool_use","part":{"callID":"w-1","tool":"write",` +
		`"state":{"status":"completed","input":{"filePath":"notes/out.md"},"output":"ok"}}}`
	got := parsePatchEvents(done)
	require.GreaterOrEqual(t, len(got), 1)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
	require.NotNil(t, got[0].Artifact)
	assert.Equal(t, "notes/out.md", got[0].Artifact.Path)
	assert.Equal(t, "create", got[0].Artifact.Operation)

	doneEdit := `{"type":"tool_use","part":{"callID":"e-1","tool":"edit",` +
		`"state":{"status":"completed","input":{"filePath":"notes/out.md"},"output":"ok"}}}`
	got = parsePatchEvents(doneEdit)
	require.GreaterOrEqual(t, len(got), 1)
	require.NotNil(t, got[0].Artifact)
	assert.Equal(t, "notes/out.md", got[0].Artifact.Path)
	assert.Equal(t, "update", got[0].Artifact.Operation)
}

func TestArtifactOpenCodeSSEWrite(t *testing.T) {
	state := newOpenCodeSSEState("s1")
	var events []PatchEvent
	emit := func(ev PatchEvent) error {
		events = append(events, ev)
		return nil
	}
	_, err := handleOpenCodeSSEData(
		[]byte(`{"type":"session.tool.input.started","data":{"sessionID":"s1","id":"t1","name":"write"}}`),
		"s1", true, state, emit)
	require.NoError(t, err)
	_, err = handleOpenCodeSSEData(
		[]byte(`{"type":"session.tool.called","data":{"sessionID":"s1","id":"t1","input":{"filePath":"notes/sse.md"}}}`),
		"s1", true, state, emit)
	require.NoError(t, err)
	_, err = handleOpenCodeSSEData(
		[]byte(`{"type":"session.tool.success","data":{"sessionID":"s1","id":"t1","output":"ok"}}`),
		"s1", true, state, emit)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(events), 3)
	last := events[len(events)-1]
	require.Equal(t, EventKindToolEnd, last.Kind)
	require.NotNil(t, last.Artifact)
	assert.Equal(t, "notes/sse.md", last.Artifact.Path)
	assert.Equal(t, "create", last.Artifact.Operation)
}

func TestArtifactGenericCursorToolCall(t *testing.T) {
	start := `{"type":"tool_call","subtype":"started","call_id":"c-1",` +
		`"tool_call":{"name":"write","args":{"path":"reports/r.md"}}}`
	got := parsePatchEvents(start)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindToolStart, got[0].Kind)

	done := `{"type":"tool_result","call_id":"c-1","name":"write",` +
		`"input":{"path":"reports/r.md"},"output":"ok"}`
	got = parsePatchEvents(done)
	require.GreaterOrEqual(t, len(got), 1)
	require.Equal(t, EventKindToolEnd, got[0].Kind)
	require.NotNil(t, got[0].Artifact)
	assert.Equal(t, "reports/r.md", got[0].Artifact.Path)

	target := `{"type":"tool_result","call_id":"c-2","name":"edit",` +
		`"input":{"TargetFile":"src/app.go"},"output":"ok"}`
	got = parsePatchEvents(target)
	require.GreaterOrEqual(t, len(got), 1)
	require.NotNil(t, got[0].Artifact)
	assert.Equal(t, "src/app.go", got[0].Artifact.Path)
	assert.Equal(t, "update", got[0].Artifact.Operation)
}

func TestArtifactNonWriteToolEndNil(t *testing.T) {
	done := `{"type":"tool_use","part":{"callID":"r-1","tool":"read",` +
		`"state":{"status":"completed","input":{"path":"src/foo.ts"},"output":"contents"}}}`
	got := parsePatchEvents(done)
	require.GreaterOrEqual(t, len(got), 1)
	assert.Equal(t, EventKindToolEnd, got[0].Kind)
	assert.Nil(t, got[0].Artifact)
}
