package canvasacp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func TestClaudeNameAndModels(t *testing.T) {
	a := NewClaudeAdapter(&exec.Fake{})
	assert.Equal(t, ProviderClaude, a.Name())
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Equal(t, DefaultClaudeModels, models)
	require.NotEmpty(t, models)
}

func TestClaudeStartSessionValidation(t *testing.T) {
	a := NewClaudeAdapter(&exec.Fake{})
	_, err := a.StartSession(context.Background(), "", "sonnet", nil)
	require.Error(t, err)
	_, err = a.StartSession(context.Background(), "b", "  ", nil)
	require.Error(t, err)
	h, err := a.StartSession(context.Background(), "board-9", "sonnet", []string{"thought-a"})
	require.NoError(t, err)
	assert.Equal(t, "claude-sess-1", h.ID)
	assert.Equal(t, ProviderClaude, h.Provider)
	assert.Equal(t, "board-9", h.BoardID)
	assert.Equal(t, []string{"thought-a"}, h.Scope)
}

func TestClaudeAccessEffortAndArgs(t *testing.T) {
	assert.Equal(t, []string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions"}, claudeAccessFlags("canvas", "full", true))
	assert.Equal(t, []string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions"}, claudeAccessFlags("dispatch", "", false))
	assert.Equal(t, []string{"--permission-mode", "default", "--permission-prompt-tool", "stdio"}, claudeAccessFlags("canvas", "ask", true))
	assert.Equal(t, []string{"--permission-mode", "default"}, claudeAccessFlags("canvas", "ask", false))
	assert.Equal(t, append([]string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions"}, claudeDisallowFlag(claudeCodeTools, claudeFabrikWriteToolNames())...), claudeAccessFlags("canvas", "read-only", true))
	assert.Equal(t, []string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions", "--disallowedTools", "Edit,Write,NotebookEdit,Bash"}, claudeAccessFlags("architect", "full", true))
	assert.Equal(t, []string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions"}, claudeAccessFlags("discuss", "full", true))
	assert.Equal(t, []string{"--permission-mode", "default", "--permission-prompt-tool", "stdio"}, claudeAccessFlags("discuss", "ask", true))
	assert.Equal(t, append([]string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions"}, claudeDisallowFlag(claudeCodeTools, claudeFabrikWriteToolNames())...), claudeAccessFlags("discuss", "read-only", true))
	assert.Equal(t, []string{"--permission-mode", "auto"}, claudeAccessFlags("canvas", "auto", true))
	assert.Equal(t, []string{"--permission-mode", "auto"}, claudeAccessFlags("canvas", " AUTO ", false))
	assert.Equal(t, []string{"--permission-mode", "auto"}, claudeAccessFlags("discuss", "auto", true))
	assert.Equal(t, []string{"--permission-mode", "auto", "--disallowedTools", "Edit,Write,NotebookEdit,Bash"}, claudeAccessFlags("architect", "auto", true))
	assert.Equal(t, []string{"--permission-mode", "plan"}, claudeAccessFlags("plan", "auto", false))

	// claude-opus-4-6 supports low|medium|high|max.
	assert.Equal(t, "low", claudeEffortFlag("claude-opus-4-6", true, "minimal"))
	assert.Equal(t, "low", claudeEffortFlag("claude-opus-4-6", true, "low"))
	assert.Equal(t, "medium", claudeEffortFlag("claude-opus-4-6", true, "medium"))
	assert.Equal(t, "high", claudeEffortFlag("claude-opus-4-6", true, "high"))
	assert.Equal(t, "high", claudeEffortFlag("claude-opus-4-6", true, "xhigh"))
	assert.Equal(t, "max", claudeEffortFlag("claude-opus-4-6", true, "max"))
	assert.Equal(t, "", claudeEffortFlag("claude-opus-4-6", true, "auto"))
	assert.Equal(t, "", claudeEffortFlag("claude-opus-4-6", false, "high"))
	// Aliases and 5.x models support all five levels.
	assert.Equal(t, "xhigh", claudeEffortFlag("sonnet", true, "xhigh"))
	assert.Equal(t, "max", claudeEffortFlag("claude-opus-5-5", true, "max"))
	// claude-opus-4-5 tops out at high.
	assert.Equal(t, "high", claudeEffortFlag("claude-opus-4-5", true, "xhigh"))
	assert.Equal(t, "high", claudeEffortFlag("claude-opus-4-5", true, "max"))
	// Models without effort support get no flag at all.
	assert.Equal(t, "", claudeEffortFlag("claude-haiku-4-5", true, "high"))
	assert.Equal(t, "", claudeEffortFlag("claude-sonnet-4-5", true, "minimal"))

	h := SessionHandle{
		ID:                "claude-1",
		Provider:          ProviderClaude,
		BoardID:           "board-1",
		Model:             "claude-sonnet-4-6",
		Agent:             "canvas",
		AccessMode:        "ask",
		ProviderSessionID: "cl-sid-99",
	}
	args := claudeRunArgsWithOptions(h, AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"}, "check repo", "/rt", true)
	assert.Contains(t, args, "--plugin-dir")
	assert.Contains(t, args, "/rt")
	assert.Contains(t, args, "--mcp-config")
	assert.Contains(t, args, "--agent")
	assert.Contains(t, args, "canvas")
	assert.Contains(t, args, "--model")
	assert.Contains(t, args, "claude-sonnet-4-6")
	assert.Contains(t, args, "--effort")
	assert.Contains(t, args, "high")
	assert.Contains(t, args, "--permission-prompt-tool")
	assert.Contains(t, args, "--resume")
	assert.Contains(t, args, "cl-sid-99")
	assert.Contains(t, args, "--input-format")
	assert.Contains(t, args, "stream-json")

	// "default" model alias omits --model so Claude CLI chooses default.
	hDefault := h
	hDefault.Model = "default"
	defArgs := claudeRunArgsWithOptions(hDefault, AdapterOptions{}, "hi", "/rt", false)
	assert.NotContains(t, defArgs, "--model")
	assert.Contains(t, defArgs, "-p")
}

func TestClaudeSendStreamsAndTracksSessionID(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	repo := t.TempDir()
	h := SessionHandle{
		ID:         "claude-1",
		Provider:   ProviderClaude,
		BoardID:    "board-1",
		Model:      "sonnet",
		Agent:      "canvas",
		AccessMode: "full",
		RepoPath:   repo,
	}
	dir, _, err := MaterializeRuntime(ctx, ProviderClaude, h.BoardID, h.RepoPath)
	require.NoError(t, err)
	wantArgs := claudeRunArgsWithOptions(h, AdapterOptions{}, "check repo", dir, false)
	streamOut := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"cl-abc-123","model":"claude-sonnet-4-6"}`,
		`{"type":"stream_event","session_id":"cl-abc-123","event":{"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"Thinking step."}}}`,
		`{"type":"stream_event","session_id":"cl-abc-123","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Checking "}}}`,
		`{"type":"stream_event","session_id":"cl-abc-123","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"board."}}}`,
		`{"type":"assistant","session_id":"cl-abc-123","message":{"content":[{"type":"text","text":"Checking board."},{"type":"tool_use","id":"tu-1","name":"mcp__fabrik__canvas_patch","input":{"board_id":"board-1"}}]}}`,
		`{"type":"user","session_id":"cl-abc-123","message":{"content":[{"type":"tool_result","tool_use_id":"tu-1","content":"ok"}]}}`,
		`{"type":"result","subtype":"success","session_id":"cl-abc-123","is_error":false,"result":"Checking board.","usage":{"input_tokens":1000,"output_tokens":45,"cache_read_input_tokens":300,"cache_creation_input_tokens":100}}`,
	}, "\n")

	r := &dirCaptureRunner{
		Fake: exec.Fake{
			Path:    map[string]bool{"claude": true},
			Outputs: map[string]string{fakeCmdKey("claude", wantArgs): streamOut},
		},
	}
	a := NewClaudeAdapter(r)
	a.sessions[h.ID] = SessionHandle{ID: h.ID, Provider: ProviderClaude, BoardID: "board-1", Model: "sonnet"}

	ch, err := a.Send(ctx, h, "check repo")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		require.NoError(t, ev.Validate())
		got = append(got, ev)
	}
	require.Len(t, r.dirs, 1)
	assert.Equal(t, repo, r.dirs[0], "Claude Send must use handle.RepoPath as working directory")

	var textReplies []string
	var sawThink, sawDirty, sawFinish, sawToolStart, sawToolEnd bool
	for _, ev := range got {
		assert.Equal(t, "cl-abc-123", ev.ProviderSessionID)
		switch ev.Kind {
		case EventKindThinking:
			sawThink = ev.Detail == "Thinking step."
		case EventKindText:
			textReplies = append(textReplies, ev.Reply)
		case EventKindBoardDirty:
			sawDirty = ev.BoardDirty
		case EventKindToolStart:
			sawToolStart = ev.Tool == "mcp__fabrik__canvas_patch"
		case EventKindToolEnd:
			sawToolEnd = ev.Tool == "mcp__fabrik__canvas_patch"
		case EventKindActivity:
			if ev.Status == "finish" {
				sawFinish = true
				assert.Equal(t, 1400, ev.TokensIn)
				assert.Equal(t, 45, ev.TokensOut)
			}
		}
	}
	assert.True(t, sawThink)
	assert.Equal(t, []string{"Checking ", "board."}, textReplies, "consolidated assistant/result text must not duplicate streamed text_deltas")
	assert.True(t, sawDirty)
	assert.True(t, sawFinish)
	assert.True(t, sawToolStart)
	assert.True(t, sawToolEnd)

	a.mu.Lock()
	stored := a.sessions[h.ID]
	a.mu.Unlock()
	assert.Equal(t, "cl-abc-123", stored.ProviderSessionID)
}

func TestClaudeInteractiveControlPipe(t *testing.T) {
	a := NewClaudeAdapter(&exec.Fake{})
	h, err := a.StartSession(context.Background(), "b1", "sonnet", nil)
	require.NoError(t, err)

	prOut, pwOut := io.Pipe()
	var stdinBuf bytes.Buffer
	turnCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	turn := &claudeActiveTurn{
		cancel:  cancel,
		stdin:   nopWriteCloser{&stdinBuf},
		pending: make(map[string]claudeControlMeta),
	}
	a.mu.Lock()
	a.active[h.ID] = turn
	a.mu.Unlock()

	outCh := make(chan PatchEvent, 16)
	doneCh := make(chan error, 1)
	go func() {
		doneCh <- a.consumeClaudePipe(claudeStreamParams{
			ctx: context.Background(), sendCtx: turnCtx, turn: turn, handle: h, enabled: true, outCh: outCh,
		}, prOut)
	}()

	_, err = io.WriteString(pwOut, `{"type":"control_request","request_id":"req-perm-1","session_id":"cl-1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"go test ./..."},"permission_suggestions":[{"type":"addRules"}]}}`+"\n")
	require.NoError(t, err)
	evPerm := <-outCh
	require.Equal(t, EventKindPermission, evPerm.Kind)
	require.NotNil(t, evPerm.Permission)
	assert.Equal(t, "req-perm-1", evPerm.Permission.ID)
	assert.Equal(t, "Bash", evPerm.Permission.Action)

	require.NoError(t, a.ReplyPermission(context.Background(), h, "req-perm-1", "always", ""))

	_, err = io.WriteString(pwOut, `{"type":"control_request","request_id":"req-q-1","session_id":"cl-1","request":{"subtype":"can_use_tool","tool_name":"AskUserQuestion","input":{"questions":[{"header":"Transport","question":"Which transport?","multiSelect":false,"options":[{"label":"Direct CLI","description":"Use claude directly"}]}]}}}`+"\n")
	require.NoError(t, err)
	evQ := <-outCh
	require.Equal(t, EventKindQuestion, evQ.Kind)
	require.NotNil(t, evQ.Question)
	assert.Equal(t, "req-q-1", evQ.Question.ID)
	require.Len(t, evQ.Question.Fields, 1)
	assert.Equal(t, "Transport", evQ.Question.Fields[0].Key)

	require.NoError(t, a.ReplyQuestion(context.Background(), h, "req-q-1", map[string]any{"Transport": "Direct CLI"}))
	require.NoError(t, pwOut.Close())
	require.NoError(t, <-doneCh)

	lines := strings.Split(strings.TrimSpace(stdinBuf.String()), "\n")
	require.Len(t, lines, 2)
	var permResp, qResp map[string]any
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &permResp))
	require.NoError(t, json.Unmarshal([]byte(lines[1]), &qResp))
	assert.Equal(t, "control_response", permResp["type"])
	assert.Equal(t, "control_response", qResp["type"])
	assert.Contains(t, lines[0], `"updatedPermissions"`)
	assert.Contains(t, lines[1], `"Which transport?":"Direct CLI"`)
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func TestClaudeInterruptAndCancel(t *testing.T) {
	a := NewClaudeAdapter(&exec.Fake{})
	h, err := a.StartSession(context.Background(), "b1", "sonnet", nil)
	require.NoError(t, err)
	require.NoError(t, a.Interrupt(h))
	require.NoError(t, a.Cancel(h))
	require.Error(t, a.Cancel(h))
	require.Error(t, a.Interrupt(h))
	_, err = a.Send(context.Background(), h, "hi")
	require.Error(t, err)
}

// Chat agents must never land in Claude's plan mode: it blocks every MCP tool, so
// canvas_state / canvas_patch fail with "Cannot call ... while in plan mode".
func TestClaudeChatAgentsNeverUsePlanMode(t *testing.T) {
	for _, agent := range []string{"canvas", "discuss", "architect", "dispatch"} {
		for _, mode := range []string{"full", "auto", "ask", "read-only"} {
			flags := claudeAccessFlags(agent, mode, true)
			assert.NotContains(t, strings.Join(flags, " "), "--permission-mode plan", "%s/%s", agent, mode)
		}
	}
	readOnly := strings.Join(claudeAccessFlags("canvas", "read-only", true), " ")
	assert.Contains(t, readOnly, "mcp__fabrik__canvas_patch")
	assert.NotContains(t, readOnly, "mcp__fabrik__canvas_state")
}

// Queue verify runs test/lint/build gates, so it must not run in plan mode (plan blocks Bash).
func TestClaudeQueueVerifyCanRunCommands(t *testing.T) {
	want := []string{"--permission-mode", "bypassPermissions", "--dangerously-skip-permissions", "--disallowedTools", "Edit,Write,NotebookEdit"}
	for _, mode := range []string{"full", "auto", "ask", "read-only", ""} {
		assert.Equal(t, want, claudeAccessFlags("queue-verify", mode, false), "mode=%q", mode)
	}
}

// Resumed turns re-send the scoped canvas context, since the board changes between turns.
func TestClaudeResumedPromptCarriesScopeContext(t *testing.T) {
	h := SessionHandle{
		ID:                "claude-1",
		Provider:          ProviderClaude,
		BoardID:           "board-1",
		Agent:             "canvas",
		ProviderSessionID: "cl-sid-99",
		ScopeContext:      "- pl-7 [plan] \"Ship build results\": done",
	}
	p := buildClaudePrompt(h, "what changed?")
	assert.Contains(t, p, "Ship build results")
	assert.Contains(t, p, "what changed?")

	// Without a scope context a resumed turn is still just the user message.
	h.ScopeContext = ""
	assert.Equal(t, "what changed?", buildClaudePrompt(h, "what changed?"))
}
