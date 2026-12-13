package canvasacp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func TestCursorName(t *testing.T) {
	a := NewCursorAdapter(nil)
	assert.Equal(t, ProviderCursor, a.Name())
}

func TestCursorListModelsFallback(t *testing.T) {
	// No cursor-agent on PATH: static fallback, no error, CI never crashes.
	a := NewCursorAdapter(&exec.Fake{})
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Equal(t, DefaultCursorModels, models)
	require.NotEmpty(t, models)
	ids := make([]string, 0, len(models))
	for _, m := range models {
		ids = append(ids, m.ID)
	}
	assert.Equal(t, []string{"auto", "composer-2.5", "grok-4.7-high"}, ids)
}

func TestCursorModelContextLimits(t *testing.T) {
	cw, mo := ResolveModelContextLimits(ProviderCursor, "grok-4.7-high")
	assert.Equal(t, 256_000, cw)
	assert.Equal(t, 64_000, mo)

	cw, mo = ResolveModelContextLimits(ProviderCursor, "cursor-grok-4.6-high")
	assert.Equal(t, 256_000, cw)
	assert.Equal(t, 64_000, mo)

	cw, mo = ResolveModelContextLimits(ProviderCursor, "gpt-6-luna-high")
	assert.Equal(t, 400_000, cw)
	assert.Equal(t, 128_000, mo)
}

func TestCursorListModelsParses(t *testing.T) {
	f := &exec.Fake{
		Path: map[string]bool{"cursor-agent": true},
		Outputs: map[string]string{
			"cursor-agent models": `[{"id":"gpt-x","label":"GPT X"},{"model":"claude-y"}]`,
		},
	}
	a := NewCursorAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "gpt-x", models[0].ID)
	assert.Equal(t, "GPT X", models[0].Label)
	assert.Equal(t, "claude-y", models[1].ID)
	assert.Equal(t, "claude-y", models[1].Label)
}

func TestCursorListModelsEnvelope(t *testing.T) {
	f := &exec.Fake{
		Path: map[string]bool{"cursor-agent": true},
		Outputs: map[string]string{
			"cursor-agent models": `{"models": ["m1", "m2"]}`,
		},
	}
	a := NewCursorAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "m1", models[0].ID)
	assert.Equal(t, "m2", models[1].ID)
}

func TestCursorListModelsGarbage(t *testing.T) {
	// Neither the plain parser (multi-word lines are noise) nor the
	// JSON paths accept this, so ListModels must fail — not silently
	// return a junk single-token model.
	f := &exec.Fake{
		Path: map[string]bool{"cursor-agent": true},
		Outputs: map[string]string{
			"cursor-agent models":        `not json at all`,
			"cursor-agent --list-models": `not json at all`,
		},
	}
	a := NewCursorAdapter(f)
	_, err := a.ListModels(context.Background())
	require.Error(t, err)
}

func TestCursorListModelsPlainLines(t *testing.T) {
	// Real cursor-agent shape: one model ID per line, no flags.
	f := &exec.Fake{
		Path: map[string]bool{"cursor-agent": true},
		Outputs: map[string]string{
			"cursor-agent models": "auto\ncomposer-1\n",
		},
	}
	a := NewCursorAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "auto", models[0].ID)
	assert.Equal(t, "composer-1", models[1].ID)
}

func TestCursorListModelsIdLabel(t *testing.T) {
	f := &exec.Fake{
		Path: map[string]bool{"cursor-agent": true},
		Outputs: map[string]string{
			"cursor-agent models": "Available models\n\nauto - Auto (default)\n" +
				"composer-2.5 - Composer 2.5\n\nTip: use --model <id>\n",
		},
	}
	a := NewCursorAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "auto", models[0].ID)
	assert.Equal(t, "Auto (default)", models[0].Label)
	assert.Equal(t, "composer-2.5", models[1].ID)
	assert.Equal(t, "Composer 2.5", models[1].Label)
}

func TestCursorListModelsFallbackFlag(t *testing.T) {
	// First command fails (no `models` subcommand), fallback
	// `cursor-agent --list-models` returns the plain lines.
	f := &exec.Fake{
		Path: map[string]bool{"cursor-agent": true},
		Outputs: map[string]string{
			"cursor-agent --list-models": "auto\n",
		},
		Errors: map[string]error{
			"cursor-agent models": assert.AnError,
		},
	}
	a := NewCursorAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, "auto", models[0].ID)
	assert.True(t, f.Called("cursor-agent models"))
	assert.True(t, f.Called("cursor-agent --list-models"))
}

func TestCursorStartSessionValidation(t *testing.T) {
	a := NewCursorAdapter(&exec.Fake{})
	_, err := a.StartSession(context.Background(), "", "m", nil)
	require.Error(t, err)
	_, err = a.StartSession(context.Background(), "b", "  ", nil)
	require.Error(t, err)
	h, err := a.StartSession(context.Background(), "board-9", "auto", []string{"thought-a"})
	require.NoError(t, err)
	assert.Equal(t, "cursor-sess-1", h.ID)
	assert.Equal(t, ProviderCursor, h.Provider)
	assert.Equal(t, "board-9", h.BoardID)
	assert.Equal(t, []string{"thought-a"}, h.Scope)
}

// scriptedCursorRun builds an adapter whose Send prompt key returns stdout.
func scriptedCursorRun(t *testing.T, session SessionHandle, userMsg, stdout string) (*CursorAdapter, *exec.Fake) {
	t.Helper()
	canvasTestHome(t)
	dir, _, err := MaterializeRuntime(context.Background(), ProviderCursor, session.BoardID, session.RepoPath)
	require.NoError(t, err)
	f := &exec.Fake{Path: map[string]bool{"cursor-agent": true}}
	ws := cursorWorkspace(session, cursorWorkspaceDir(dir))
	args := cursorRunArgs(session, userMsg, dir, ws)
	f.Outputs = map[string]string{fakeCmdKey("cursor-agent", args): stdout}
	return NewCursorAdapter(f), f
}

func TestCursorPromptScopesBoard(t *testing.T) {
	h := SessionHandle{ID: "x", Provider: ProviderCursor, BoardID: "board-7", Model: "m", Scope: []string{"t1"}}
	p := buildCursorPrompt(h, "split this")
	assert.Contains(t, p, "board-7")
	// Raw scope refs stay in the host; only host-built context is sent.
	assert.NotContains(t, p, "scope thought refs")
	assert.Contains(t, p, "split this")
	assert.NotContains(t, p, "canvas-writer")
	assert.NotContains(t, p, "canvas-fabrik")
	assert.NotContains(t, p, "Active primary agent mode")

	// An unscoped chat prompt carries no board id.
	unscoped := SessionHandle{ID: "y", Provider: ProviderCursor, BoardID: "board-7", Model: "m"}
	assert.NotContains(t, buildCursorPrompt(unscoped, "split this"), "board-7")

	ch := h
	ch.Agent = "canvas"
	cp := buildCursorPrompt(ch, "split this")
	assert.Contains(t, cp, "Active primary agent mode: canvas.")
	assert.Contains(t, cp, "canvas-writer")
	assert.Contains(t, cp, "canvas-fabrik")
}

func TestCursorAccessFlagsAndResumeAndRepoWorkspace(t *testing.T) {
	// Non-coding tiers pair --mode with --auto-review: --mode ask/plan alone
	// makes cursor-agent reject every MCP call even with --approve-mcps.
	askMode := []string{"--auto-review", "--mode", "ask"}
	// ToolPolicyNonCode agents (canvas, discuss, architect, dispatch)
	// always ask: only code-capable agents reach --force. general is
	// ToolPolicyCodeEdit now: full -> --force, auto/ask -> --auto-review,
	// read-only -> ask mode.
	assert.Equal(t, []string{"--force", "--sandbox", "disabled"}, cursorAccessFlags("general", "full"))
	assert.Equal(t, []string{"--force", "--sandbox", "disabled"}, cursorAccessFlags("general", ""))
	assert.Equal(t, []string{"--force", "--sandbox", "disabled"}, cursorAccessFlags("", "full"))
	assert.Equal(t, []string{"--auto-review"}, cursorAccessFlags("general", "auto"))
	assert.Equal(t, []string{"--auto-review"}, cursorAccessFlags("general", "ask"))
	assert.Equal(t, askMode, cursorAccessFlags("general", "read-only"))
	assert.Equal(t, askMode, cursorAccessFlags("canvas", "full"))
	assert.Equal(t, askMode, cursorAccessFlags("dispatch", ""))
	assert.Equal(t, askMode, cursorAccessFlags("canvas", "ask"))
	assert.Equal(t, askMode, cursorAccessFlags("canvas", "read-only"))
	assert.Equal(t, askMode, cursorAccessFlags("architect", "full"))
	assert.Equal(t, []string{"--auto-review", "--mode", "plan"}, cursorAccessFlags("plan", "full"))
	assert.Equal(t, []string{"--auto-review", "--mode", "plan"}, cursorAccessFlags("plan", "read-only"))
	assert.Equal(t, askMode, cursorAccessFlags("discuss", "full"))
	assert.Equal(t, askMode, cursorAccessFlags("discuss", "ask"))
	assert.Equal(t, askMode, cursorAccessFlags("discuss", "read-only"))
	assert.Equal(t, askMode, cursorAccessFlags("explore", "full"))
	assert.Equal(t, askMode, cursorAccessFlags("reviewer", "full"))
	assert.Equal(t, askMode, cursorAccessFlags("researcher", "full"))
	assert.Equal(t, askMode, cursorAccessFlags("canvas", "auto"))
	assert.Equal(t, askMode, cursorAccessFlags("discuss", " AUTO "))
	assert.Equal(t, askMode, cursorAccessFlags("architect", "auto"))
	assert.Equal(t, askMode, cursorAccessFlags("explore", "auto"))
	// Verify-only agents approve MCP/shell without the --force escape hatch.
	assert.Equal(t, []string{"--auto-review"}, cursorAccessFlags("queue-verify", "full"))
	assert.Equal(t, []string{"--auto-review"}, cursorAccessFlags("queue-verify", "auto"))
	assert.Equal(t, []string{"--auto-review"}, cursorAccessFlags("tester", "full"))
	assert.Equal(t, []string{"--auto-review"}, cursorAccessFlags("verify", "full"))
	assert.Equal(t, askMode, cursorAccessFlags("queue-verify", "read-only"))
	// Code-capable agents keep the access-mode behavior.
	assert.Equal(t, []string{"--force", "--sandbox", "disabled"}, cursorAccessFlags("build", "full"))
	assert.Equal(t, []string{"--force", "--sandbox", "disabled"}, cursorAccessFlags("builder", ""))
	assert.Equal(t, []string{"--auto-review"}, cursorAccessFlags("build", "ask"))
	assert.Equal(t, []string{"--auto-review"}, cursorAccessFlags("build", "auto"))
	// read-only code-capable agents are pinned to ask mode, not just auto-review.
	assert.Equal(t, askMode, cursorAccessFlags("build", "read-only"))

	canvasTestHome(t)
	ctx := context.Background()
	repo := t.TempDir()
	h := SessionHandle{
		ID:                "cur-1",
		Provider:          ProviderCursor,
		BoardID:           "board-1",
		Model:             "auto",
		Agent:             "build",
		AccessMode:        "full",
		RepoPath:          repo,
		ProviderSessionID: "cursor-chat-99",
	}
	dir, _, err := MaterializeRuntime(ctx, ProviderCursor, h.BoardID, h.RepoPath)
	require.NoError(t, err)
	wantArgs := cursorRunArgsWithOptions(h, AdapterOptions{}, "check repo", dir, repo)
	assert.Contains(t, wantArgs, "--force")
	assert.Contains(t, wantArgs, "--sandbox")
	assert.Contains(t, wantArgs, "disabled")
	assert.Contains(t, wantArgs, "--resume")
	assert.Contains(t, wantArgs, "cursor-chat-99")

	r := &dirCaptureRunner{
		Fake: exec.Fake{
			Path:    map[string]bool{"cursor-agent": true},
			Outputs: map[string]string{fakeCmdKey("cursor-agent", wantArgs): `{"result":"done"}`},
		},
	}
	a := NewCursorAdapter(r)
	a.sessions[h.ID] = SessionHandle{ID: h.ID, Provider: ProviderCursor, BoardID: "board-1", Model: "auto"}

	ch, err := a.Send(ctx, h, "check repo")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		got = append(got, ev)
	}
	require.Len(t, got, 1)
	assert.Equal(t, "done", got[0].Reply)
	require.Len(t, r.dirs, 1)
	assert.Equal(t, repo, r.dirs[0], "Cursor Send must use handle.RepoPath as working directory")
}

func TestCursorRunArgsNeverForceNonCodingAgents(t *testing.T) {
	// queue-verify used to fall through to --force --sandbox disabled, which
	// let a verify-only agent edit files. Non-coding tiers must never see
	// --force, and every MCP-enabled tier must pass --auto-review.
	cases := []struct {
		agent  string
		access string
		want   []string
	}{
		{"queue-verify", "full", []string{"--auto-review"}},
		{"tester", "auto", []string{"--auto-review"}},
		{"canvas", "full", []string{"--auto-review", "--mode", "ask"}},
		{"plan", "full", []string{"--auto-review", "--mode", "plan"}},
		{"build", "full", []string{"--force", "--sandbox", "disabled"}},
		{"general", "full", []string{"--force", "--sandbox", "disabled"}},
		{"general", "read-only", []string{"--auto-review", "--mode", "ask"}},
	}
	for _, tc := range cases {
		h := SessionHandle{BoardID: "b", Model: "auto", Agent: tc.agent, AccessMode: tc.access}
		args := cursorRunArgs(h, "hi", "/plug", "/ws")
		for _, want := range tc.want {
			assert.Contains(t, args, want, "agent %q access %q", tc.agent, tc.access)
		}
		forceWanted := false
		for _, want := range tc.want {
			if want == "--force" {
				forceWanted = true
			}
		}
		if !forceWanted {
			assert.NotContains(t, args, "--force", "agent %q access %q", tc.agent, tc.access)
			assert.NotContains(t, args, "--sandbox", "agent %q access %q", tc.agent, tc.access)
			assert.Contains(t, args, "--auto-review", "agent %q access %q", tc.agent, tc.access)
		}
	}
}

func TestCursorRunArgsWithOptionsEffort(t *testing.T) {
	// Bracketed model gets effort updated.
	h := SessionHandle{BoardID: "b", Model: "composer-1[effort=low]"}
	args := cursorRunArgsWithOptions(h,
		AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"}, "hi", "/plug", "/ws")
	found := ""
	for i, a := range args {
		if a == "--model" && i+1 < len(args) {
			found = args[i+1]
		}
	}
	assert.Equal(t, "composer-1[effort=high]", found)
	// Bracketed without effort gets it inserted.
	h2 := SessionHandle{BoardID: "b", Model: "m[foo=bar]"}
	args = cursorRunArgsWithOptions(h2,
		AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "medium"}, "hi", "/plug", "/ws")
	for i, a := range args {
		if a == "--model" && i+1 < len(args) {
			assert.Contains(t, args[i+1], "effort=medium")
			assert.Contains(t, args[i+1], "foo=bar")
		}
	}
	// Non-bracketed slugs are never mutated.
	for _, m := range []string{"auto", "composer-2.5"} {
		h3 := SessionHandle{BoardID: "b", Model: m}
		args = cursorRunArgsWithOptions(h3,
			AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"}, "hi", "/plug", "/ws")
		for i, a := range args {
			if a == "--model" && i+1 < len(args) {
				assert.Equal(t, m, args[i+1])
			}
		}
	}
	// auto level does not touch brackets.
	h4 := SessionHandle{BoardID: "b", Model: "m[effort=low]"}
	args = cursorRunArgsWithOptions(h4,
		AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "auto"}, "hi", "/plug", "/ws")
	for i, a := range args {
		if a == "--model" && i+1 < len(args) {
			assert.Equal(t, "m[effort=low]", args[i+1])
		}
	}
}

func TestCursorSendDropsThinkingWhenOff(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	handle := SessionHandle{ID: "sess-1", Provider: ProviderCursor, BoardID: "b", Model: "auto", ThinkingLevel: "off"}
	a := NewCursorAdapterWithOptions(&exec.Fake{}, AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"})
	a.sessions[handle.ID] = handle
	dir, _, err := MaterializeRuntime(ctx, ProviderCursor, handle.BoardID, "")
	require.NoError(t, err)
	f := &exec.Fake{Path: map[string]bool{"cursor-agent": true}}
	ws := cursorWorkspace(handle, cursorWorkspaceDir(dir))
	wantArgs := cursorRunArgsWithOptions(handle,
		AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"}, "hi", dir, ws)
	f.Outputs = map[string]string{
		fakeCmdKey("cursor-agent", wantArgs): "{\"kind\":\"thinking\",\"detail\":\"hmm\"}\n{\"reply\":\"done\"}\n",
	}
	a.runner = f
	ch, err := a.Send(ctx, handle, "hi")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		got = append(got, ev)
	}
	for _, ev := range got {
		assert.NotEqual(t, EventKindThinking, ev.Kind)
	}
}

func TestCursorSendParsesSampleJSON(t *testing.T) {
	ctx := context.Background()
	probe := NewCursorAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "board-1", "m1", []string{"thought-a"})
	require.NoError(t, err)

	a, f := scriptedCursorRun(t, handle, "hello board",
		`[{"reply":"working on it"},{"op":"create","payload":{"title":"t"},"reply":"created"}]`)
	// Move the recorded session into the scripted adapter.
	a.sessions[handle.ID] = handle

	ch, err := a.Send(ctx, handle, "hello board")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		require.NoError(t, ev.Validate())
		got = append(got, ev)
	}
	require.Len(t, got, 2)
	assert.Equal(t, "working on it", got[0].Reply)
	assert.Equal(t, PatchOpCreate, got[1].Op)
	assert.JSONEq(t, `{"title":"t"}`, string(got[1].Payload))
	assert.True(t, f.Called("cursor-agent --trust"))
}

func TestCursorSendResultEnvelope(t *testing.T) {
	// cursor-agent -p --output-format json wraps chat text in {"result": ...}.
	ctx := context.Background()
	probe := NewCursorAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "board-1", "m1", nil)
	require.NoError(t, err)

	a, _ := scriptedCursorRun(t, handle, "hi", `{"result":"all done"}`)
	a.sessions[handle.ID] = handle

	ch, err := a.Send(ctx, handle, "hi")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		require.NoError(t, ev.Validate())
		got = append(got, ev)
	}
	require.Len(t, got, 1)
	assert.Equal(t, "all done", got[0].Reply)
}

func TestCursorSendNDJSONLines(t *testing.T) {
	ctx := context.Background()
	probe := NewCursorAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "b", "m", nil)
	require.NoError(t, err)

	stdout := "{\"reply\":\"chunk one\"}\n" +
		"{\"op\":\"link\",\"payload\":{\"from\":\"a\",\"to\":\"b\",\"kind\":\"relates\"}}\n" +
		"{\"text\":\"envelope style\"}"
	a, _ := scriptedCursorRun(t, handle, "hi", stdout)
	a.sessions[handle.ID] = handle

	ch, err := a.Send(ctx, handle, "hi")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		require.NoError(t, ev.Validate())
		got = append(got, ev)
	}
	require.Len(t, got, 3)
	assert.Equal(t, "chunk one", got[0].Reply)
	assert.Equal(t, PatchOpLink, got[1].Op)
	assert.Equal(t, "envelope style", got[2].Reply)
}

func TestCursorSendResultWithProtocolFields(t *testing.T) {
	ctx := context.Background()
	probe := NewCursorAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "board-1", "m1", nil)
	require.NoError(t, err)

	stdout := `{"type":"step_start","result":"ignored"}
{"result":"all done","type":"step_finish"}`
	a, _ := scriptedCursorRun(t, handle, "hi", stdout)
	a.sessions[handle.ID] = handle

	ch, err := a.Send(ctx, handle, "hi")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		got = append(got, ev)
	}
	var replies []string
	for _, ev := range got {
		if strings.TrimSpace(ev.Reply) != "" {
			replies = append(replies, ev.Reply)
		}
	}
	assert.Contains(t, replies, "all done")
}

func TestCursorSendRawTextFallback(t *testing.T) {
	ctx := context.Background()
	probe := NewCursorAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "b", "m", nil)
	require.NoError(t, err)

	a, _ := scriptedCursorRun(t, handle, "hi", "just some plain text")
	a.sessions[handle.ID] = handle

	ch, err := a.Send(ctx, handle, "hi")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		got = append(got, ev)
	}
	require.Len(t, got, 1)
	assert.Equal(t, "just some plain text", got[0].Reply)
}

func TestCursorSendErrors(t *testing.T) {
	ctx := context.Background()
	a := NewCursorAdapter(&exec.Fake{})
	h, err := a.StartSession(ctx, "b", "m", nil)
	require.NoError(t, err)

	_, err = a.Send(ctx, h, "   ")
	require.Error(t, err)
	_, err = a.Send(ctx, SessionHandle{ID: "missing"}, "hi")
	require.Error(t, err)

	dead, stop := context.WithCancel(ctx)
	stop()
	_, err = a.Send(dead, h, "hi")
	require.Error(t, err)
}

func TestCursorCancelKillsInFlight(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	g := &gateRunner{started: make(chan struct{})}
	a := NewCursorAdapter(g)
	handle, err := a.StartSession(ctx, "board-1", "m1", nil)
	require.NoError(t, err)

	ch, err := a.Send(ctx, handle, "long task")
	require.NoError(t, err)
	<-g.started
	require.NoError(t, a.Cancel(handle))
	for range ch {
	}

	_, err = a.Send(ctx, handle, "after cancel")
	require.Error(t, err)
	require.Error(t, a.Cancel(handle))
	require.Error(t, a.Cancel(SessionHandle{ID: "missing"}))
}

func TestCursorSendLabelsSessionStartAsCursor(t *testing.T) {
	// cursor-agent reuses the Claude stream-json wire format; the system/init
	// line must still be labeled "Cursor session", not "Claude Code session".
	ctx := context.Background()
	probe := NewCursorAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "board-1", "composer-2.5", nil)
	require.NoError(t, err)

	a, _ := scriptedCursorRun(t, handle, "hi", strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"cur-1"}`,
		`{"type":"result","subtype":"success","session_id":"cur-1","result":"done"}`,
	}, "\n"))
	a.sessions[handle.ID] = handle

	ch, err := a.Send(ctx, handle, "hi")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		require.NoError(t, ev.Validate())
		got = append(got, ev)
	}
	require.NotEmpty(t, got)
	assert.Equal(t, EventKindSession, got[0].Kind)
	assert.Equal(t, StatusInfo, got[0].Status)
	assert.Equal(t, "Cursor session", got[0].Title)
	assert.Equal(t, "cur-1", got[0].ProviderSessionID)
}

// cursorListCaptureRunner is a custom exec.EnvStreamer that records env,
// binary name and args for ListModels forwarding assertions.
type cursorListCaptureRunner struct {
	capturedEnvs  [][]string
	capturedArgs  [][]string
	capturedNames []string
	exec.Fake
}

func (r *cursorListCaptureRunner) RunStreamEnv(
	ctx context.Context, dir string, env []string, name string,
	onChunk func(string) error, args ...string,
) (string, error) {
	r.capturedEnvs = append(r.capturedEnvs, append([]string(nil), env...))
	r.capturedArgs = append(r.capturedArgs, append([]string(nil), args...))
	r.capturedNames = append(r.capturedNames, name)
	out, err := r.RunIn(ctx, dir, name, args...)
	if err != nil {
		return out, err
	}
	if onChunk != nil && out != "" {
		if cerr := onChunk(out); cerr != nil {
			return out, cerr
		}
	}
	return out, nil
}

func envEntriesContain(env []string, kv string) bool {
	for _, e := range env {
		if e == kv {
			return true
		}
	}
	return false
}

func TestCursorListModelsForwardsEnv(t *testing.T) {
	t.Setenv("CURSOR_AUTH_TOKEN", "")
	t.Setenv("GROK_BUILD_AUTH_TOKEN", "")
	r := &cursorListCaptureRunner{
		Fake: exec.Fake{
			Path:    map[string]bool{"cursor-agent": true},
			Outputs: map[string]string{"cursor-agent models": "auto\n"},
		},
	}
	a := NewCursorAdapterWithOptions(r, AdapterOptions{Env: map[string]string{
		"CURSOR_API_KEY":        "cur-key",
		"GROK_BUILD_API_KEY":    "grok-key",
		"GROK_BUILD_AUTH_TOKEN": "grok-token-123",
	}})
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 1)
	require.Len(t, r.capturedEnvs, 1)
	gotEnv := r.capturedEnvs[0]
	assert.True(t, envEntriesContain(gotEnv, "CURSOR_API_KEY=cur-key"), "got env %v", gotEnv)
	assert.True(t, envEntriesContain(gotEnv, "GROK_BUILD_API_KEY=grok-key"), "got env %v", gotEnv)
	assert.True(t, envEntriesContain(gotEnv, "GROK_BUILD_AUTH_TOKEN=grok-token-123"), "got env %v", gotEnv)
	assert.True(t, envEntriesContain(gotEnv, "CURSOR_AUTH_TOKEN=grok-token-123"),
		"GROK_BUILD_AUTH_TOKEN must bridge to CURSOR_AUTH_TOKEN, got %v", gotEnv)
}

func TestCursorListModelsForwardsGlobalFlagsBeforeModels(t *testing.T) {
	t.Setenv("CURSOR_AUTH_TOKEN", "")
	t.Setenv("GROK_BUILD_AUTH_TOKEN", "")
	r := &cursorListCaptureRunner{
		Fake: exec.Fake{
			Path: map[string]bool{"cursor-agent": true},
		},
	}
	extra := []string{
		"--model", "should-be-stripped",
		"--sandbox", "disabled",
		"--mode", "ask",
		"--api-key", "k1",
		"--auth-token=tok2",
		"-e", "https://ep.example.com",
		"--endpoint=https://ep2.example.com",
		"-H", "X-A: 1",
		"--header=X-B: 2",
		"-k",
		"--insecure",
	}
	// Script the exact filtered key the adapter must produce.
	wantArgs := []string{
		"--api-key", "k1",
		"--auth-token=tok2",
		"-e", "https://ep.example.com",
		"--endpoint=https://ep2.example.com",
		"-H", "X-A: 1",
		"--header=X-B: 2",
		"-k",
		"--insecure",
		"models",
	}
	r.Outputs = map[string]string{fakeCmdKey("cursor-agent", wantArgs): "auto\n"}
	a := NewCursorAdapterWithOptions(r, AdapterOptions{ExtraArgs: extra, Env: map[string]string{"CURSOR_API_KEY": "k"}})
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 1)
	require.Len(t, r.capturedArgs, 1)
	gotArgs := r.capturedArgs[0]
	assert.Equal(t, wantArgs, gotArgs)
	for _, stripped := range []string{"--model", "should-be-stripped", "--sandbox", "disabled", "--mode", "ask"} {
		assert.NotContains(t, gotArgs, stripped)
	}
	modelIdx := -1
	for i, v := range gotArgs {
		if v == "models" {
			modelIdx = i
		}
	}
	require.GreaterOrEqual(t, modelIdx, 0)
	flags := []string{
		"--api-key", "--auth-token=tok2", "-e", "--endpoint=https://ep2.example.com",
		"-H", "--header=X-B: 2", "-k", "--insecure",
	}
	for _, flag := range flags {
		idx := indexOf(gotArgs, flag)
		require.GreaterOrEqual(t, idx, 0, "want flag %q in %v", flag, gotArgs)
		assert.Less(t, idx, modelIdx, "flag %q must precede models", flag)
	}
}

func TestCursorListModelsNoRetryOnAuthError(t *testing.T) {
	for _, msg := range []string{"Authentication required: login first", "API key is invalid for cursor-agent"} {
		f := &exec.Fake{
			Path:    map[string]bool{"cursor-agent": true},
			Outputs: map[string]string{"cursor-agent --list-models": "auto\n"},
			Errors: map[string]error{
				"cursor-agent models": errors.New(msg),
			},
		}
		a := NewCursorAdapter(f)
		_, err := a.ListModels(context.Background())
		require.Error(t, err, "msg %q", msg)
		assert.Contains(t, strings.ToLower(err.Error()), strings.ToLower(msg[:7]))
		assert.False(t, f.Called("cursor-agent --list-models"),
			"must NOT retry --list-models on auth error %q, calls=%v", msg, f.Calls)
	}
}
