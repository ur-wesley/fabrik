package canvasacp

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func TestAntigravityName(t *testing.T) {
	a := NewAntigravityAdapter(nil)
	assert.Equal(t, ProviderAntigravity, a.Name())
}

func TestAntigravityListModelsFallback(t *testing.T) {
	a := NewAntigravityAdapter(&exec.Fake{})
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Equal(t, DefaultAntigravityModels, models)
	require.NotEmpty(t, models)
}

func TestAntigravityListModelsParsesTabSeparated(t *testing.T) {
	f := &exec.Fake{
		Path: map[string]bool{"agy": true},
		Outputs: map[string]string{
			"agy models": "Fetching available models...\n" +
				"gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)\n" +
				"claude-opus-5-5-high\tClaude Opus 5.5 (High)\n",
		},
	}
	a := NewAntigravityAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "gemini-4-hydrogen-high", models[0].ID)
	assert.Equal(t, "Gemini 4 Hydrogen (High)", models[0].Label)
	assert.Equal(t, "claude-opus-5-5-high", models[1].ID)
	assert.Equal(t, "Claude Opus 5.5 (High)", models[1].Label)
}

func TestAntigravityStartSessionValidation(t *testing.T) {
	a := NewAntigravityAdapter(&exec.Fake{})
	_, err := a.StartSession(context.Background(), "", "m", nil)
	require.Error(t, err)
	_, err = a.StartSession(context.Background(), "b", "  ", nil)
	require.Error(t, err)
	h, err := a.StartSession(context.Background(), "board-9", "gemini-4-hydrogen-high", []string{"thought-a"})
	require.NoError(t, err)
	assert.Equal(t, "agy-sess-1", h.ID)
	assert.Equal(t, ProviderAntigravity, h.Provider)
	assert.Equal(t, "board-9", h.BoardID)
	assert.Equal(t, []string{"thought-a"}, h.Scope)
}

// agyDenySettings renders the --settings payload for a deny list so tests can
// compare whole flag slices.
func agyDenySettings(rules ...string) string {
	return `{"permissions":{"deny":["` + strings.Join(rules, `","`) + `"]}}`
}

func agySkipPerms(rules ...string) []string {
	return []string{"--dangerously-skip-permissions", "--settings", agyDenySettings(rules...)}
}

func TestAntigravityAccessEffortAndResumeArgs(t *testing.T) {
	// Non-code chat agents plan instead of editing: no shell, no file writes.
	// Every mode (full, ask, auto, read-only, unset) skips permissions and
	// re-imposes the limits through permissions.deny, because agy's own modes
	// either inject /plan or fall back to request-review, which soft-denies
	// ungranted MCP tools and aborts the turn.
	chat := agySkipPerms("command(*)", "write_file(*)")
	assert.Equal(t, chat, antigravityAccessFlags("canvas", "full"))
	assert.Equal(t, chat, antigravityAccessFlags("dispatch", ""))
	assert.Equal(t, chat, antigravityAccessFlags("canvas", "ask"))
	assert.Equal(t, chat, antigravityAccessFlags("architect", "full"))
	assert.Equal(t, chat, antigravityAccessFlags("discuss", "full"))
	assert.Equal(t, chat, antigravityAccessFlags("discuss", "ask"))
	assert.Equal(t, chat, antigravityAccessFlags("canvas", "auto"))
	assert.Equal(t, chat, antigravityAccessFlags("discuss", " AUTO "))
	assert.Equal(t, chat, antigravityAccessFlags("architect", "auto"))
	assert.Equal(t, chat, antigravityAccessFlags("researcher", "auto"))
	assert.Equal(t, chat, antigravityAccessFlags("plan", "full"))
	// General is full-capability (ToolPolicyCodeEdit): no deny rules in
	// full/auto/ask, and read-only denies shell, writes, and Fabrik mutations.
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("general", "full"))
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("general", "auto"))
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("general", "ask"))
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("", ""))
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("general", ""))
	// Read-only for general is checked below against the build read-only ceiling.

	// Code-capable agents keep shell and file writes.
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("build", "full"))
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("builder", "default"))

	// Verify runs test/lint/build gates but never writes files.
	assert.Equal(t, agySkipPerms("write_file(*)"), antigravityAccessFlags("queue-verify", "full"))
	assert.Equal(t, agySkipPerms("write_file(*)"), antigravityAccessFlags("tester", "full"))
	assert.Equal(t, agySkipPerms("write_file(*)"), antigravityAccessFlags("verify", ""))

	// Read-only denies shell and Fabrik mutations even for code-capable agents.
	readOnly := antigravityAccessFlags("build", "read-only")
	require.Len(t, readOnly, 3)
	assert.Equal(t, "--dangerously-skip-permissions", readOnly[0])
	assert.Equal(t, "--settings", readOnly[1])
	var ro struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	require.NoError(t, json.Unmarshal([]byte(readOnly[2]), &ro))
	assert.Contains(t, ro.Permissions.Deny, "command(*)")
	assert.Contains(t, ro.Permissions.Deny, "write_file(*)")
	for _, tool := range claudeFabrikWriteTools {
		assert.Contains(t, ro.Permissions.Deny, "mcp(fabrik/"+tool+")")
	}
	assert.Len(t, ro.Permissions.Deny, 2+len(claudeFabrikWriteTools))
	assert.True(t, sort.StringsAreSorted(ro.Permissions.Deny), "deny list must be deterministic")
	// Read-only is the same ceiling for a chat agent, however the mode is spelled.
	assert.Equal(t, readOnly, antigravityAccessFlags("canvas", " readonly "))
	// General in read-only matches the same ceiling (shell, writes, Fabrik mutations denied).
	assert.Equal(t, readOnly, antigravityAccessFlags("general", "read-only"))
	assert.Equal(t, readOnly, antigravityAccessFlags("", "read-only"))
}

func TestAntigravityAccessFlagsMCPOverrides(t *testing.T) {
	// A switched-off server is denied wholesale and stays sorted among the rules.
	got := antigravityAccessFlagsWithOverrides("canvas", "full", map[string]bool{
		"memory": false, "fabrik": true, "  ": false, "": false,
	})
	assert.Equal(t, agySkipPerms("command(*)", "mcp(memory/*)", "write_file(*)"), got)
	// Overrides still apply to code-capable agents, which have no agent denies.
	got = antigravityAccessFlagsWithOverrides("build", "full", map[string]bool{"memory": false})
	assert.Equal(t, agySkipPerms("mcp(memory/*)"), got)
	// Deduplicate an override that repeats an agent rule.
	got = antigravityAccessFlagsWithOverrides("tester", "full", map[string]bool{"memory": false, "zeta": false})
	assert.Equal(t, agySkipPerms("mcp(memory/*)", "mcp(zeta/*)", "write_file(*)"), got)
}

func TestAntigravityAccessEffortAndResumeArgsRunArgs(t *testing.T) {
	// Effort omitted when model already encodes effort suffix.
	assert.Equal(t, "", antigravityEffortFlag("gemini-4-hydrogen-high", true, "low"))
	assert.Equal(t, "", antigravityEffortFlag("gemini-4-hydrogen-xhigh", true, "medium"))
	assert.Equal(t, "high", antigravityEffortFlag("claude-opus-4-6", true, "high"))
	assert.Equal(t, "low", antigravityEffortFlag("claude-opus-4-6", true, "minimal"))
	assert.Equal(t, "", antigravityEffortFlag("claude-opus-4-6", false, "high"))

	h := SessionHandle{
		ID:                "agy-1",
		Provider:          ProviderAntigravity,
		BoardID:           "board-1",
		Model:             "claude-opus-4-6",
		Agent:             "canvas",
		AccessMode:        "full",
		ProviderSessionID: "conv-99",
		MCPOverrides:      map[string]bool{"memory": false},
	}
	args := antigravityRunArgsWithOptions(h,
		AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"}, "check repo", "/rt")
	assert.Contains(t, args, "--add-dir")
	assert.Contains(t, args, "/rt")
	assert.Contains(t, args, "--agent")
	assert.Contains(t, args, "canvas")
	assert.Contains(t, args, "--effort")
	assert.Contains(t, args, "high")
	assert.Contains(t, args, "--dangerously-skip-permissions")
	assert.Contains(t, args, "--settings")
	assert.Contains(t, args, agyDenySettings("command(*)", "mcp(memory/*)", "write_file(*)"))
	assert.NotContains(t, args, "--mode")
	assert.Contains(t, args, "--conversation")
	assert.Contains(t, args, "conv-99")
	assert.Contains(t, args, "--output-format")
	assert.Contains(t, args, "stream-json")
	last := args[len(args)-1]
	assert.True(t, strings.HasPrefix(last, "--print="))
	assert.Contains(t, last, "check repo")
}

func TestAntigravitySendStreamsAndTracksSessionID(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	repo := t.TempDir()
	h := SessionHandle{
		ID:         "agy-1",
		Provider:   ProviderAntigravity,
		BoardID:    "board-1",
		Model:      "gemini-4-hydrogen-high",
		Agent:      "canvas",
		AccessMode: "full",
		RepoPath:   repo,
	}
	dir, _, err := MaterializeRuntime(ctx, ProviderAntigravity, h.BoardID, h.RepoPath)
	require.NoError(t, err)
	wantArgs := antigravityRunArgsWithOptions(h, AdapterOptions{}, "check repo", dir)
	streamOut := strings.Join([]string{
		`{"event":"init","conversation_id":"conv-abc-123","init":{"model":"gemini-4-hydrogen-high"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":1,"state":"ACTIVE","step_type":"agent_response","text_delta":"Checking "}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":1,"state":"DONE","step_type":"agent_response","text_delta":"board.",` +
			`"usage":{"input_tokens":1200,"output_tokens":45,"thinking_tokens":10,` +
			`"cache_read_tokens":300,"total_tokens":1245}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"call_mcp_tool",` +
			`"tool_info":{"name":"call_mcp_tool","parameters":{"ServerName":"fabrik",` +
			`"ToolName":"canvas_patch","Arguments":{"board_id":"board-1"}}}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-abc-123",` +
			`"step_index":2,"state":"DONE","step_type":"tool","tool_name":"call_mcp_tool",` +
			`"duration_seconds":0.25,"tool_info":{"name":"call_mcp_tool",` +
			`"parameters":{"ServerName":"fabrik","ToolName":"canvas_patch",` +
			`"Arguments":{"board_id":"board-1"}},"output":"ok"}}}`,
		`{"event":"result","result":{"conversation_id":"conv-abc-123","status":"SUCCESS",` +
			`"response":"Checking board.","duration_seconds":1.2,` +
			`"usage":{"input_tokens":1200,"output_tokens":45}}}`,
	}, "\n")

	r := &dirCaptureRunner{
		Fake: exec.Fake{
			Path:    map[string]bool{"agy": true},
			Outputs: map[string]string{fakeCmdKey("agy", wantArgs): streamOut},
		},
	}
	a := NewAntigravityAdapter(r)
	a.sessions[h.ID] = SessionHandle{
		ID: h.ID, Provider: ProviderAntigravity, BoardID: "board-1", Model: "gemini-4-hydrogen-high",
	}

	ch, err := a.Send(ctx, h, "check repo")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		require.NoError(t, ev.Validate())
		got = append(got, ev)
	}
	require.Len(t, r.dirs, 1)
	assert.Equal(t, repo, r.dirs[0], "Antigravity Send must use handle.RepoPath as working directory")

	var textReplies []string
	var sawDirty, sawFinish, sawToolStart, sawToolEnd bool
	for _, ev := range got {
		assert.Equal(t, "conv-abc-123", ev.ProviderSessionID)
		switch ev.Kind {
		case EventKindText:
			textReplies = append(textReplies, ev.Reply)
		case EventKindBoardDirty:
			sawDirty = ev.BoardDirty
		case EventKindToolStart:
			sawToolStart = ev.Tool == "canvas_patch"
		case EventKindToolEnd:
			sawToolEnd = ev.Tool == "canvas_patch"
		case EventKindActivity:
			if ev.Status == "finish" && ev.Title != antigravityThinkingTitle {
				sawFinish = true
				assert.Equal(t, 1500, ev.TokensIn)
				assert.Equal(t, 45, ev.TokensOut)
			}
		}
	}
	assert.Equal(t, []string{"Checking ", "board."}, textReplies,
		"result.response must not duplicate streamed text_deltas")
	assert.True(t, sawDirty)
	assert.True(t, sawFinish)
	assert.True(t, sawToolStart)
	assert.True(t, sawToolEnd)

	a.mu.Lock()
	stored := a.sessions[h.ID]
	a.mu.Unlock()
	assert.Equal(t, "conv-abc-123", stored.ProviderSessionID)
}

func TestDecodeAntigravityStreamJSONFallbackAndError(t *testing.T) {
	// Result-only response emits text when no agent_response deltas streamed.
	resOnly := `{"event":"result","result":{"conversation_id":"c-1","status":"SUCCESS","response":"Final answer."}}`
	got := parsePatchEvents(resOnly)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindText, got[0].Kind)
	assert.Equal(t, "Final answer.", got[0].Reply)
	assert.Equal(t, "c-1", got[0].ProviderSessionID)

	// Error result emits EventKindError.
	errOnly := `{"event":"result","result":{"conversation_id":"c-2","status":"ERROR","error":"bad model"}}`
	got = parsePatchEvents(errOnly)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindError, got[0].Kind)
	assert.Equal(t, "bad model", got[0].Detail)
}

func TestDecodeAntigravityToolErrorObject(t *testing.T) {
	// agy 1.5.25 sends tool_info.error as an object; a string decode drops the step.
	line := `{"event":"step_update","step_update":{"conversation_id":"c-3","step_index":4,` +
		`"state":"ERROR","step_type":"tool","tool_name":"run_command",` +
		`"tool_info":{"name":"run_command","error":{"type":"TOOL_ERROR","message":"command not allowed"}}}}`
	got := parseStdoutLines(line)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindError, got[0].Kind)
	assert.Equal(t, "step-4", got[0].TaskID)
	assert.Equal(t, "run_command", got[0].Tool)
	assert.Equal(t, "c-3", got[0].ProviderSessionID)
	assert.Contains(t, got[0].Detail, "command not allowed")

	// A plain string error still decodes.
	legacy := `{"event":"step_update","step_update":{"conversation_id":"c-3","step_index":5,` +
		`"state":"ERROR","step_type":"tool","tool_name":"read_file",` +
		`"tool_info":{"name":"read_file","error":"no such file"}}}`
	got = parseStdoutLines(legacy)
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Detail, "no such file")
}

func TestAntigravityDeniedActionsResult(t *testing.T) {
	// A clean status with no answer text and denied actions still explains itself.
	line := `{"event":"result","result":{"conversation_id":"c-4","status":"SUCCESS","response":"",` +
		`"denied_actions":[{"action":"mcp(fabrik/canvas_patch)","display_name":"canvas_patch"},` +
		`{"action":"run_command","display_name":""}]}}`
	got := parseStdoutLines(line)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindError, got[0].Kind)
	assert.Equal(t, "error", got[0].Status)
	assert.Equal(t, "Agent error", got[0].Title)
	assert.Contains(t, got[0].Detail, "canvas_patch")
	assert.Contains(t, got[0].Detail, "run_command")
	assert.Equal(t, "c-4", got[0].ProviderSessionID)

	// With answer text present the denials stay quiet.
	withText := `{"event":"result","result":{"conversation_id":"c-5","status":"SUCCESS",` +
		`"response":"Partial answer.","denied_actions":[{"action":"run_command","display_name":"Run"}]}}`
	got = parseStdoutLines(withText)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindText, got[0].Kind)
}

func TestAntigravityErrorMessageSteps(t *testing.T) {
	// Empty error_message steps are noise agy emits around every turn.
	empty := `{"event":"step_update","step_update":{"conversation_id":"c-6","step_index":7,` +
		`"state":"ERROR","step_type":"error_message"}}`
	assert.Empty(t, parseStdoutLines(empty))

	// A real error_message still reaches the user.
	real := `{"event":"step_update","step_update":{"conversation_id":"c-6","step_index":8,` +
		`"state":"ERROR","step_type":"error_message","error":"quota exceeded"}}`
	got := parseStdoutLines(real)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindActivity, got[0].Kind)
	assert.Equal(t, "error message", got[0].Title)
	assert.Equal(t, "failed", got[0].Status)
	assert.Equal(t, "step-8", got[0].TaskID)
	assert.Contains(t, got[0].Detail, "quota exceeded")
}

func TestAntigravityThinkingRowAndOrphanStart(t *testing.T) {
	var d LineDecoder
	d.Provider = ProviderAntigravity
	evs := d.Push(`{"event":"step_update","step_update":{"conversation_id":"c-7",` +
		`"step_index":1,"state":"ACTIVE","step_type":"thinking","thinking_delta":"Planning."}}` + "\n")
	require.Len(t, evs, 2)
	assert.Equal(t, EventKindActivity, evs[0].Kind)
	assert.Equal(t, "start", evs[0].Status)
	assert.Equal(t, antigravityThinkingTitle, evs[0].Title)
	assert.Equal(t, "step-1"+antigravityThinkingSuffix, evs[0].TaskID)
	assert.True(t, isAntigravityThinkingRow(evs[0]), "stand-in row must be recognizable for hiding")
	assert.False(t, isAntigravityThinkingRow(evs[1]), "thinking detail is not the stand-in row")
	assert.Equal(t, EventKindThinking, evs[1].Kind)
	assert.Equal(t, "Planning.", evs[1].Detail)

	// A terminal step with no step_index and no open entry still gets a start row.
	orphan := d.Push(`{"event":"step_update","step_update":{"conversation_id":"c-7",` +
		`"state":"DONE","step_type":"planner_response"}}` + "\n")
	require.Len(t, orphan, 2)
	assert.Equal(t, EventKindActivity, orphan[0].Kind)
	assert.Equal(t, "start", orphan[0].Status)
	assert.Equal(t, "finish", orphan[1].Status)
	assert.Equal(t, orphan[0].TaskID, orphan[1].TaskID)
	assert.NotEmpty(t, orphan[0].TaskID)

	// The run result closes the thinking row still open above.
	res := d.Push(`{"event":"result","result":{"conversation_id":"c-7","status":"SUCCESS",` +
		`"response":"done"}}` + "\n")
	require.Len(t, res, 2)
	assert.True(t, isAntigravityThinkingRow(res[0]))
	assert.Equal(t, "finish", res[0].Status)
	assert.Equal(t, EventKindText, res[1].Kind)
	assert.Equal(t, "done", res[1].Reply)
}

func TestAntigravitySessionMarker(t *testing.T) {
	got := parseStdoutLines(`{"event":"init","conversation_id":"c-8"}`)
	require.Len(t, got, 1)
	assert.Equal(t, EventKindSession, got[0].Kind)
	assert.Equal(t, StatusInfo, got[0].Status)
	assert.Equal(t, "Antigravity session", got[0].Title)
	assert.Equal(t, "c-8", got[0].ProviderSessionID)
}

func TestAntigravityInterruptAndCancel(t *testing.T) {
	a := NewAntigravityAdapter(&exec.Fake{})
	h, err := a.StartSession(context.Background(), "b1", "gemini-4-hydrogen-high", nil)
	require.NoError(t, err)
	require.NoError(t, a.Interrupt(h))
	require.NoError(t, a.Cancel(h))
	require.Error(t, a.Cancel(h))
	require.Error(t, a.Interrupt(h))
	_, err = a.Send(context.Background(), h, "hi")
	require.Error(t, err)
}
