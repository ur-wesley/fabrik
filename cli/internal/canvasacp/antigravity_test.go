package canvasacp

import (
	"context"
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
				"claude-sonnet-4-6\tClaude Sonnet 4.6 (Thinking)\n",
		},
	}
	a := NewAntigravityAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "gemini-4-hydrogen-high", models[0].ID)
	assert.Equal(t, "Gemini 4 Hydrogen (High)", models[0].Label)
	assert.Equal(t, "claude-sonnet-4-6", models[1].ID)
	assert.Equal(t, "Claude Sonnet 4.6 (Thinking)", models[1].Label)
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

func TestAntigravityAccessEffortAndResumeArgs(t *testing.T) {
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("canvas", "full"))
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("dispatch", ""))
	assert.Nil(t, antigravityAccessFlags("canvas", "ask"))
	assert.Equal(t, []string{"--mode", "plan"}, antigravityAccessFlags("canvas", "read-only"))
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("architect", "full"))
	assert.Equal(t, []string{"--dangerously-skip-permissions"}, antigravityAccessFlags("discuss", "full"))
	assert.Nil(t, antigravityAccessFlags("discuss", "ask"))
	assert.Equal(t, []string{"--mode", "plan"}, antigravityAccessFlags("discuss", "read-only"))
	assert.Equal(t, []string{"--mode", "auto"}, antigravityAccessFlags("canvas", "auto"))
	assert.Equal(t, []string{"--mode", "auto"}, antigravityAccessFlags("discuss", " AUTO "))
	assert.Equal(t, []string{"--mode", "auto"}, antigravityAccessFlags("architect", "auto"))
	assert.Equal(t, []string{"--mode", "plan"}, antigravityAccessFlags("researcher", "auto"))

	// Effort omitted when model already encodes effort suffix.
	assert.Equal(t, "", antigravityEffortFlag("gemini-3.8-flash-high", true, "low"))
	assert.Equal(t, "", antigravityEffortFlag("gemini-4-hydrogen-xhigh", true, "medium"))
	assert.Equal(t, "high", antigravityEffortFlag("claude-sonnet-4-6", true, "high"))
	assert.Equal(t, "low", antigravityEffortFlag("claude-sonnet-4-6", true, "minimal"))
	assert.Equal(t, "", antigravityEffortFlag("claude-sonnet-4-6", false, "high"))

	h := SessionHandle{
		ID:                "agy-1",
		Provider:          ProviderAntigravity,
		BoardID:           "board-1",
		Model:             "claude-sonnet-4-6",
		Agent:             "canvas",
		AccessMode:        "full",
		ProviderSessionID: "conv-99",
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
		Model:      "gemini-3.8-flash-high",
		Agent:      "canvas",
		AccessMode: "full",
		RepoPath:   repo,
	}
	dir, _, err := MaterializeRuntime(ctx, ProviderAntigravity, h.BoardID, h.RepoPath)
	require.NoError(t, err)
	wantArgs := antigravityRunArgsWithOptions(h, AdapterOptions{}, "check repo", dir)
	streamOut := strings.Join([]string{
		`{"event":"init","conversation_id":"conv-abc-123","init":{"model":"gemini-3.8-flash-high"}}`,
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
		ID: h.ID, Provider: ProviderAntigravity, BoardID: "board-1", Model: "gemini-3.8-flash-high",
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
			if ev.Status == "finish" {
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
