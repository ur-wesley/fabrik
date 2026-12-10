package canvasacp

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustStructuredInputMap(t *testing.T, s string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(s), &m))
	return m
}

func TestClassifyToolKind(t *testing.T) {
	cases := map[string]string{
		"Read":          ToolKindRead,
		"read_file":     ToolKindRead,
		"view":          ToolKindRead,
		"Edit":          ToolKindEdit,
		"MultiEdit":     ToolKindEdit,
		"Write":         ToolKindEdit,
		"edit_file":     ToolKindEdit,
		"write_file":    ToolKindEdit,
		"strreplace":    ToolKindEdit,
		"apply_patch":   ToolKindEdit,
		"NotebookEdit":  ToolKindEdit,
		"delete_file":   ToolKindDelete,
		"move":          ToolKindMove,
		"Grep":          ToolKindSearch,
		"glob":          ToolKindSearch,
		"search":        ToolKindSearch,
		"Bash":          ToolKindExecute,
		"shellToolCall": ToolKindExecute,
		"run_command":   ToolKindExecute,
		"WebFetch":      ToolKindFetch,
		"TodoWrite":     ToolKindThink,
		"todowrite":     ToolKindThink,
		"update_steps":  ToolKindThink,
		"update_focus":  ToolKindThink,
		"Task":          ToolKindOther,
		"question":      ToolKindOther,
	}
	for tool, want := range cases {
		assert.Equal(t, want, classifyToolKind(tool), "tool %s", tool)
	}
}

func TestExtractToolEditClaudeEdit(t *testing.T) {
	in := mustStructuredInputMap(t, `{"file_path":"a.txt","old_string":"hello","new_string":"hello world"}`)
	ev := extractToolEdit("Edit", in, "")
	require.NotNil(t, ev)
	assert.Equal(t, "a.txt", ev.Path)
	assert.Equal(t, "update", ev.Operation)
	assert.Equal(t, "hello", ev.OldText)
	assert.Equal(t, "hello world", ev.NewText)
	assert.Contains(t, ev.Diff, "@@")
	assert.Contains(t, ev.Diff, "-hello")
	assert.True(t, ev.Adds > 0 || ev.Dels > 0)
}

func TestExtractToolEditClaudeMultiEdit(t *testing.T) {
	in := mustStructuredInputMap(t,
		`{"file_path":"b.txt","edits":[{"old_string":"a","new_string":"b"},{"old_string":"c","new_string":"d"}]}`)
	ev := extractToolEdit("MultiEdit", in, "")
	require.NotNil(t, ev)
	assert.Equal(t, "b.txt", ev.Path)
	assert.Contains(t, ev.OldText, "a")
	assert.Contains(t, ev.NewText, "b")
	assert.Equal(t, 2, ev.Dels)
	assert.Equal(t, 2, ev.Adds)
}

func TestExtractToolEditClaudeWrite(t *testing.T) {
	in := mustStructuredInputMap(t, `{"file_path":"new.txt","content":"line1\nline2"}`)
	ev := extractToolEdit("Write", in, "")
	require.NotNil(t, ev)
	assert.Equal(t, "create", ev.Operation)
	assert.Equal(t, "line1\nline2", ev.NewText)
	assert.Equal(t, 2, ev.Adds)
	assert.Equal(t, 0, ev.Dels)
}

func TestExtractToolEditAntigravityEditFile(t *testing.T) {
	in := mustStructuredInputMap(t, `{"path":"x.go","Target":"old","Replacement":"new"}`)
	ev := extractToolEdit("edit_file", in, "")
	require.NotNil(t, ev)
	assert.Equal(t, "x.go", ev.Path)
	assert.Equal(t, "old", ev.OldText)
	assert.Equal(t, "new", ev.NewText)
}

func TestExtractToolEditAntigravityReplaceFileContent(t *testing.T) {
	in := mustStructuredInputMap(t, `{"path":"y.go","TargetContent":"aaa","ReplacementContent":"bbb","StartLine":10}`)
	ev := extractToolEdit("replace_file_content", in, "")
	require.NotNil(t, ev)
	assert.Equal(t, 10, ev.StartLine)
	assert.Equal(t, "aaa", ev.OldText)
	assert.Equal(t, "bbb", ev.NewText)
}

func TestExtractToolEditOpenCodeMetaDiff(t *testing.T) {
	in := mustStructuredInputMap(t, `{"path":"z.txt"}`)
	meta := "--- a/z.txt\n+++ b/z.txt\n@@ -1,2 +1,2 @@\n-old\n+new\n ctx"
	ev := extractToolEdit("edit", in, meta)
	require.NotNil(t, ev)
	assert.Equal(t, 1, ev.Adds)
	assert.Equal(t, 1, ev.Dels)
	assert.Contains(t, ev.Diff, "+new")
}

func TestExtractToolEditCursorStrReplace(t *testing.T) {
	in := mustStructuredInputMap(t, `{"path":"c.txt","old_string":"foo","new_string":"bar"}`)
	ev := extractToolEdit("strreplace", in, "")
	require.NotNil(t, ev)
	assert.Equal(t, "c.txt", ev.Path)
}

func TestExtractToolEditTruncation(t *testing.T) {
	big := strings.Repeat("x", 20000)
	in := mustStructuredInputMap(t, `{"file_path":"big.txt","old_string":"`+big+`","new_string":"short"}`)
	ev := extractToolEdit("Edit", in, "")
	require.NotNil(t, ev)
	assert.True(t, ev.Truncated)
	assert.LessOrEqual(t, len([]rune(ev.OldText)), 16384)
	assert.LessOrEqual(t, len([]rune(ev.Diff)), 16384)
}

func TestExtractToolExec(t *testing.T) {
	in := mustStructuredInputMap(t, `{"command":"ls -la","cwd":"/tmp"}`)
	ev := extractToolExec("Bash", in, "out", nil, 120, false)
	require.NotNil(t, ev)
	assert.Equal(t, "ls -la", ev.Command)
	assert.Equal(t, "/tmp", ev.Cwd)
	assert.Equal(t, "out", ev.Output)
	assert.Equal(t, 120, ev.DurationMS)
	assert.False(t, ev.Running)

	// Running state.
	ev2 := extractToolExec("shell", in, "", nil, 0, true)
	require.NotNil(t, ev2)
	assert.True(t, ev2.Running)

	// Non-exec tool returns nil.
	in2 := mustStructuredInputMap(t, `{"path":"a.txt"}`)
	assert.Nil(t, extractToolExec("Read", in2, "", nil, 0, false))

	// Output truncation.
	big := strings.Repeat("y", 20000)
	ev3 := extractToolExec("Bash", in, big, nil, 0, false)
	require.NotNil(t, ev3)
	assert.True(t, ev3.Truncated)
}

func TestExtractToolLocationsVariants(t *testing.T) {
	in := mustStructuredInputMap(t, `{"path":"a.txt","offset":5,"limit":10}`)
	locs := extractToolLocations("Read", in)
	require.Len(t, locs, 1)
	assert.Equal(t, "a.txt", locs[0].Path)
	assert.Equal(t, 5, locs[0].StartLine)
	assert.Equal(t, 14, locs[0].EndLine)

	in2 := mustStructuredInputMap(t, `{"path":"b.txt","start_line":3,"end_line":7}`)
	locs2 := extractToolLocations("Grep", in2)
	require.Len(t, locs2, 1)
	assert.Equal(t, 3, locs2[0].StartLine)
	assert.Equal(t, 7, locs2[0].EndLine)

	in3 := mustStructuredInputMap(t, `{"path":"c.txt","StartLine":20}`)
	locs3 := extractToolLocations("edit", in3)
	require.Len(t, locs3, 1)
	assert.Equal(t, 20, locs3[0].StartLine)
}
