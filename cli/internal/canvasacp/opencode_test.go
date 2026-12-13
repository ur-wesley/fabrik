package canvasacp

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func TestOpenCodeName(t *testing.T) {
	a := NewOpenCodeAdapter(nil)
	assert.Equal(t, ProviderOpenCode, a.Name())
}

func TestOpenCodeListModelsFallback(t *testing.T) {
	// No opencode on PATH: static fallback, no error, CI never crashes.
	a := NewOpenCodeAdapter(&exec.Fake{})
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Equal(t, DefaultOpenCodeModels, models)
	require.NotEmpty(t, models)
}

func TestOpenCodeListModelsParses(t *testing.T) {
	f := &exec.Fake{
		Path: map[string]bool{"opencode": true},
		Outputs: map[string]string{
			"opencode models": `[{"id":"gpt-x","label":"GPT X"},{"model":"claude-y"}]`,
		},
	}
	a := NewOpenCodeAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "gpt-x", models[0].ID)
	assert.Equal(t, "GPT X", models[0].Label)
	assert.Equal(t, "claude-y", models[1].ID)
	assert.Equal(t, "claude-y", models[1].Label)
}

func TestOpenCodeListModelsEnvelope(t *testing.T) {
	f := &exec.Fake{
		Path: map[string]bool{"opencode": true},
		Outputs: map[string]string{
			"opencode models": `{"models": ["m1", "m2"]}`,
		},
	}
	a := NewOpenCodeAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "m1", models[0].ID)
	assert.Equal(t, "m2", models[1].ID)
}

func TestOpenCodeListModelsGarbage(t *testing.T) {
	f := &exec.Fake{
		Path: map[string]bool{"opencode": true},
		Outputs: map[string]string{
			"opencode models": `not json at all`,
		},
	}
	a := NewOpenCodeAdapter(f)
	_, err := a.ListModels(context.Background())
	require.Error(t, err)
}

func TestOpenCodeListModelsPlainLines(t *testing.T) {
	// Real opencode v2.3.0 shape: one provider/model per line, no flags.
	f := &exec.Fake{
		Path: map[string]bool{"opencode": true},
		Outputs: map[string]string{
			"opencode models": "anthropic/claude-sonnet-4\nopenai/gpt-5-mini\n",
		},
	}
	a := NewOpenCodeAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "anthropic/claude-sonnet-4", models[0].ID)
	assert.Equal(t, "anthropic/claude-sonnet-4", models[0].Label)
	assert.Equal(t, "openai/gpt-5-mini", models[1].ID)
}

func TestOpenCodeListModelsPlainLinesSkipsNoise(t *testing.T) {
	f := &exec.Fake{
		Path: map[string]bool{"opencode": true},
		Outputs: map[string]string{
			"opencode models": "\n  anthropic/claude-sonnet-4  \n\nAVAILABLE MODELS\nopenai/gpt-5-mini\n",
		},
	}
	a := NewOpenCodeAdapter(f)
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "anthropic/claude-sonnet-4", models[0].ID)
	assert.Equal(t, "openai/gpt-5-mini", models[1].ID)
}

func TestOpenCodeListModelsDoesNotRetryIdenticalCommand(t *testing.T) {
	calls := 0
	a := NewOpenCodeAdapter(&flagErrorRunner{
		first:  "opencode: Unrecognized flag --format",
		second: "anthropic/claude-sonnet-4\n",
		calls:  &calls,
	})
	_, err := a.ListModels(context.Background())
	require.Error(t, err)
	assert.Equal(t, 1, calls, "must not retry identical models command")
}

// flagErrorRunner fails the first Run with an Unrecognized-flag error
// and answers the plain retry with stdout. It keeps the package
// offline-safe: no real PATH lookup is bypassed (LookPath stays fake).
type flagErrorRunner struct {
	calls  *int
	first  string
	second string
	exec.Fake
}

func (r *flagErrorRunner) LookPath(name string) (string, error) {
	return "/fake/bin/" + name, nil
}

func (r *flagErrorRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	_ = ctx
	*r.calls++
	if *r.calls == 1 {
		return r.first, &exec.Error{Name: name, Msg: r.first}
	}
	return r.second, nil
}

func (r *flagErrorRunner) RunIn(ctx context.Context, dir, name string, args ...string) (string, error) {
	_ = dir
	return r.Run(ctx, name, args...)
}

func (r *flagErrorRunner) RunInteractive(ctx context.Context, dir, name string, args ...string) (string, error) {
	return r.RunIn(ctx, dir, name, args...)
}

func TestOpenCodeStartSessionValidation(t *testing.T) {
	a := NewOpenCodeAdapter(&exec.Fake{})
	_, err := a.StartSession(context.Background(), "", "m", nil)
	require.Error(t, err)
	_, err = a.StartSession(context.Background(), "b", "  ", nil)
	require.Error(t, err)
	h, err := a.StartSession(context.Background(), "board-9", "anthropic/claude-sonnet-4", []string{"thought-a"})
	require.NoError(t, err)
	assert.Equal(t, "opencode-sess-1", h.ID)
	assert.Equal(t, ProviderOpenCode, h.Provider)
	assert.Equal(t, "board-9", h.BoardID)
	assert.Equal(t, []string{"thought-a"}, h.Scope)
}

func TestOpenCodeRunArgsStandalone(t *testing.T) {
	h := SessionHandle{BoardID: "b1", Model: "m1"}
	args := openCodeRunArgs(h, "ping")
	assert.Equal(t, "run", args[0])
	assert.Equal(t, "--standalone", args[1])
}

func boolPtr(v bool) *bool { return &v }

func TestOpenCodeResolveThinking(t *testing.T) {
	enabled, level := ResolveThinking("", AdapterOptions{})
	assert.True(t, enabled)
	assert.Equal(t, "auto", level)
	enabled, level = ResolveThinking("high", AdapterOptions{ThinkingEnabled: boolPtr(false), ThinkingLevel: "low"})
	assert.True(t, enabled)
	assert.Equal(t, "high", level)
	enabled, level = ResolveThinking("off", AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"})
	assert.False(t, enabled)
	assert.Equal(t, "off", level)
	enabled, level = ResolveThinking("", AdapterOptions{ThinkingEnabled: boolPtr(false), ThinkingLevel: "high"})
	assert.False(t, enabled)
	assert.Equal(t, "off", level)
	enabled, level = ResolveThinking("", AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "medium"})
	assert.True(t, enabled)
	assert.Equal(t, "medium", level)
	enabled, level = ResolveThinking("", AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "off"})
	assert.False(t, enabled)
	assert.Equal(t, "off", level)
}

func TestOpenCodeRunArgsWithOptionsThinking(t *testing.T) {
	h := SessionHandle{BoardID: "b1", Model: "anthropic/claude-sonnet-4"}
	// Enabled with level appends #level.
	args := openCodeRunArgsWithOptions(h, AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"}, "ping")
	assert.Contains(t, args, "--thinking")
	found := false
	for i, a := range args {
		if a == "--model" && i+1 < len(args) {
			assert.Equal(t, "anthropic/claude-sonnet-4#high", args[i+1])
			found = true
		}
	}
	assert.True(t, found)
	// auto does not append.
	args = openCodeRunArgsWithOptions(h, AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "auto"}, "ping")
	for i, a := range args {
		if a == "--model" && i+1 < len(args) {
			assert.Equal(t, "anthropic/claude-sonnet-4", args[i+1])
		}
	}
	// Disabled omits --thinking.
	args = openCodeRunArgsWithOptions(h, AdapterOptions{ThinkingEnabled: boolPtr(false), ThinkingLevel: "high"}, "ping")
	assert.NotContains(t, args, "--thinking")
	// Session off disables even when opts enabled.
	hOff := SessionHandle{BoardID: "b1", Model: "m1", ThinkingLevel: "off"}
	args = openCodeRunArgsWithOptions(hOff, AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"}, "ping")
	assert.NotContains(t, args, "--thinking")
	// Existing # in model is never doubled.
	hHash := SessionHandle{BoardID: "b1", Model: "m1#low"}
	args = openCodeRunArgsWithOptions(hHash, AdapterOptions{ThinkingEnabled: boolPtr(true), ThinkingLevel: "high"}, "ping")
	for i, a := range args {
		if a == "--model" && i+1 < len(args) {
			assert.Equal(t, "m1#low", args[i+1])
		}
	}
}

func TestOpenCodeSendDropsThinkingWhenDisabled(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	handle := SessionHandle{ID: "sess-1", Provider: ProviderOpenCode, BoardID: "b", Model: "m1"}
	a := NewOpenCodeAdapterWithOptions(&exec.Fake{}, AdapterOptions{ThinkingEnabled: boolPtr(false)})
	a.sessions[handle.ID] = handle
	// Fake streaming runner: emit thinking + text via parseACPStreamLive?
	// Use direct Send with Fake runner that returns JSON lines.
	f := &exec.Fake{Path: map[string]bool{"opencode": true}}
	// Build expected args for disabled (no --thinking) to script output.
	wantArgs := openCodeRunArgsWithOptions(handle, AdapterOptions{ThinkingEnabled: boolPtr(false)}, "hi")
	f.Outputs = map[string]string{
		fakeCmdKey("opencode", wantArgs): "{\"kind\":\"thinking\",\"detail\":\"hmm\"}\n{\"reply\":\"done\"}\n",
	}
	a.runner = f
	// Need runtime dir for Send.
	ch, err := a.Send(ctx, handle, "hi")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		got = append(got, ev)
	}
	for _, ev := range got {
		assert.NotEqual(t, EventKindThinking, ev.Kind)
	}
	found := false
	for _, ev := range got {
		if ev.Reply == "done" {
			found = true
		}
	}
	assert.True(t, found, "want reply to survive thinking suppression, got %+v", got)
}

func fakeCmdKey(name string, args []string) string {
	k := name
	for _, a := range args {
		k += " " + a
	}
	return k
}

func canvasTestHome(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
}

// scriptedRun builds an adapter whose Send prompt key returns stdout.
func scriptedRun(t *testing.T, session SessionHandle, userMsg, stdout string) (*OpenCodeAdapter, *exec.Fake) {
	t.Helper()
	canvasTestHome(t)
	f := &exec.Fake{Path: map[string]bool{"opencode": true}}
	args := openCodeRunArgs(session, userMsg)
	f.Outputs = map[string]string{fakeCmdKey("opencode", args): stdout}
	return NewOpenCodeAdapter(f), f
}

func TestOpenCodePromptScopesBoard(t *testing.T) {
	h := SessionHandle{ID: "x", Provider: ProviderOpenCode, BoardID: "board-7", Model: "m", Scope: []string{"t1"}}
	p := buildOpenCodePrompt(h, "split this")
	// A scoped thread keeps the board id, but the raw scope refs stay in the host.
	assert.Contains(t, p, "board-7")
	assert.NotContains(t, p, "Scope thought refs")
	assert.Contains(t, p, "split this")
	assert.NotContains(t, p, "canvas-writer")
	assert.NotContains(t, p, "canvas-fabrik")

	ch := h
	ch.Agent = "canvas"
	cp := buildOpenCodePrompt(ch, "split this")
	assert.Contains(t, cp, "canvas-writer")
	assert.Contains(t, cp, "canvas-fabrik")

	sh := h
	sh.ScopeContext = "- ct-1 [idea] \"Offline queue\": sync notes"
	sp := buildOpenCodePrompt(sh, "refine this")
	assert.Contains(t, sp, "Thread context (reference only):")
	assert.Contains(t, sp, "Offline queue")

	// An unscoped thread carries no board id at all.
	uh := SessionHandle{ID: "u", Provider: ProviderOpenCode, BoardID: "board-7", Model: "m"}
	up := buildOpenCodePrompt(uh, "split this")
	assert.NotContains(t, up, "board-7")

	oh := h
	oh.Agent = "orchestrator"
	oh.AllowedSubagents = []string{"explore", "builder"}
	oh.HasAllowedSubagents = true
	oh.FastModel = "google/gemini-2.5-flash"
	oh.SubagentModels = map[string]string{"builder": "anthropic/claude-sonnet-4-5"}
	oh.MaxRetries = 2
	op := buildOpenCodePrompt(oh, "implement task")
	assert.Contains(t, op, "Active Build Orchestration")
	assert.Contains(t, op, "Enabled Subagents: explore, builder")
	assert.Contains(t, op, "Subagent Models: explore=google/gemini-2.5-flash, builder=anthropic/claude-sonnet-4-5")
	assert.Contains(t, op, "Disabled Subagents (forbidden):")
	assert.Contains(t, op, "Max Builder Retries: 2")
}

func TestResolveOpenCodeAgent(t *testing.T) {
	assert.Equal(t, "general", resolveOpenCodeAgent("", ""))
	assert.Equal(t, "general", resolveOpenCodeAgent("general", "full"))
	assert.Equal(t, "canvas", resolveOpenCodeAgent("canvas", "full"))
	assert.Equal(t, "general", resolveOpenCodeAgent("agent", "ask"))
	assert.Equal(t, "discuss", resolveOpenCodeAgent("discuss", "full"))
	assert.Equal(t, "discuss", resolveOpenCodeAgent("explore", "full"))
	assert.Equal(t, "architect", resolveOpenCodeAgent("architect", "full"))
	assert.Equal(t, "architect", resolveOpenCodeAgent("plan", "full"))
	assert.Equal(t, "dispatch", resolveOpenCodeAgent("dispatch", "full"))
	assert.Equal(t, "orchestrator", resolveOpenCodeAgent("orchestrator", "full"))
	assert.Equal(t, "build", resolveOpenCodeAgent("build", "full"))
	assert.Equal(t, "queue-build", resolveOpenCodeAgent("queue-build", "full"))
	assert.Equal(t, "queue-build", resolveOpenCodeAgent("builder", "full"))
	assert.Equal(t, "queue-verify", resolveOpenCodeAgent("verify", "full"))
	assert.Equal(t, "queue-verify", resolveOpenCodeAgent("tester", "full"))
	assert.Equal(t, "discuss", resolveOpenCodeAgent("planner", "full"))
	assert.Equal(t, "discuss", resolveOpenCodeAgent("briefer", "full"))
	assert.Equal(t, "discuss", resolveOpenCodeAgent("style-smells", "full"))
	assert.Equal(t, "discuss", resolveOpenCodeAgent("security", "full"))
	// Access mode never rewrites the role: read-only keeps the chosen job and
	// the provider flags enforce the limit.
	assert.Equal(t, "build", resolveOpenCodeAgent("build", "read-only"))
	assert.Equal(t, "queue-build", resolveOpenCodeAgent("queue-build", "read-only"))
	assert.Equal(t, "orchestrator", resolveOpenCodeAgent("orchestrator", "read-only"))
	assert.Equal(t, "general", resolveOpenCodeAgent("general", "read-only"))
	assert.Equal(t, "canvas", resolveOpenCodeAgent("canvas", "read-only"))
	assert.Equal(t, "discuss", resolveOpenCodeAgent("discuss", "read-only"))
}

type dirCaptureRunner struct {
	dirs []string
	exec.Fake
}

func (r *dirCaptureRunner) RunStreamEnv(
	ctx context.Context, dir string, env []string, name string, onChunk func(string) error, args ...string,
) (string, error) {
	r.dirs = append(r.dirs, dir)
	return r.Fake.RunStreamEnv(ctx, dir, env, name, onChunk, args...)
}

func TestOpenCodeWorkDirUsesRepoPathForAllAgents(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	repo := t.TempDir()
	for _, ag := range []string{"", "agent", "plan", "explore", "build", "canvas"} {
		r := &dirCaptureRunner{
			Fake: exec.Fake{Path: map[string]bool{"opencode": true}},
		}
		h := SessionHandle{
			ID:       "sess-" + ag,
			Provider: ProviderOpenCode,
			BoardID:  "b1",
			Model:    "m1",
			Agent:    ag,
			RepoPath: repo,
		}
		args := openCodeRunArgsWithOptions(h, AdapterOptions{}, "hi")
		r.Outputs = map[string]string{fakeCmdKey("opencode", args): `{"reply":"ok"}`}
		a := NewOpenCodeAdapter(r)
		a.sessions[h.ID] = h
		ch, err := a.Send(ctx, h, "hi")
		require.NoError(t, err)
		for range ch {
		}
		require.Len(t, r.dirs, 1, ag)
		assert.Equal(t, repo, r.dirs[0], "agent %q must execute in RepoPath", ag)
	}
}

func TestOpenCodeSendParsesSampleJSON(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	probe := NewOpenCodeAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "board-1", "m1", []string{"thought-a"})
	require.NoError(t, err)

	a, f := scriptedRun(t, handle, "hello board",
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
	assert.True(t, f.Called("opencode run"))
	if len(f.Calls) == 0 {
		t.Fatalf("no exec calls; want key %q", fakeCmdKey("opencode", openCodeRunArgs(handle, "hello board")))
	}
}

func TestOpenCodeSendNDJSONLines(t *testing.T) {
	ctx := context.Background()
	probe := NewOpenCodeAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "b", "m", nil)
	require.NoError(t, err)

	stdout := "{\"reply\":\"chunk one\"}\n" +
		"{\"op\":\"link\",\"payload\":{\"from\":\"a\",\"to\":\"b\",\"kind\":\"relates\"}}\n" +
		"{\"text\":\"envelope style\"}"
	a, _ := scriptedRun(t, handle, "hi", stdout)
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

func TestOpenCodeSendProtocolStreamText(t *testing.T) {
	ctx := context.Background()
	probe := NewOpenCodeAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "b", "m", nil)
	require.NoError(t, err)

	stdout := "{\"type\":\"step_start\"}\n" +
		"{\"type\":\"text\",\"part\":{\"type\":\"text\",\"text\":\"stream opening\"}}\n" +
		"{\"type\":\"tool_use\"}\n"
	a, _ := scriptedRun(t, handle, "hi", stdout)
	a.sessions[handle.ID] = handle

	ch, err := a.Send(ctx, handle, "hi")
	require.NoError(t, err)
	var got []PatchEvent
	for ev := range ch {
		got = append(got, ev)
	}
	require.GreaterOrEqual(t, len(got), 1)
	var found bool
	for _, ev := range got {
		if ev.Reply == "stream opening" {
			found = true
			break
		}
	}
	assert.True(t, found)
	assert.NotContains(t, got[0].Reply, "step_start")
}

func TestOpenCodeSendRawTextFallback(t *testing.T) {
	ctx := context.Background()
	probe := NewOpenCodeAdapter(&exec.Fake{})
	handle, err := probe.StartSession(ctx, "b", "m", nil)
	require.NoError(t, err)

	a, _ := scriptedRun(t, handle, "hi", "just some plain text")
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

func TestOpenCodeSendErrors(t *testing.T) {
	ctx := context.Background()
	a := NewOpenCodeAdapter(&exec.Fake{})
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

// gateRunner blocks in Run until the context is cancelled, proving
// Cancel aborts the in-flight opencode process (context cancel func).
type gateRunner struct {
	started chan struct{}
	once    sync.Once
}

func (g *gateRunner) LookPath(name string) (string, error) { return "/fake/bin/" + name, nil }
func (g *gateRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	g.once.Do(func() { close(g.started) })
	<-ctx.Done()
	return "", ctx.Err()
}
func (g *gateRunner) RunIn(ctx context.Context, dir, name string, args ...string) (string, error) {
	return g.Run(ctx, name, args...)
}
func (g *gateRunner) RunInteractive(ctx context.Context, dir, name string, args ...string) (string, error) {
	return g.Run(ctx, name, args...)
}
func (g *gateRunner) RunStream(
	ctx context.Context, dir, name string, onChunk func(string) error, args ...string,
) (string, error) {
	return g.Run(ctx, name, args...)
}

func (g *gateRunner) RunStreamEnv(
	ctx context.Context, dir string, env []string, name string, onChunk func(string) error, args ...string,
) (string, error) {
	_ = dir
	_ = env
	_ = onChunk
	return g.Run(ctx, name, args...)
}

func TestOpenCodeCancelKillsInFlight(t *testing.T) {
	canvasTestHome(t)
	ctx := context.Background()
	g := &gateRunner{started: make(chan struct{})}
	a := NewOpenCodeAdapter(g)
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

func TestBuildResumePromptIncludesScopeContext(t *testing.T) {
	h := SessionHandle{
		ID: "x", Provider: ProviderOpenCode, BoardID: "board-7",
		ScopeContext: "  - ct-2 [build] \"Done\": ok  \n",
	}
	p := buildResumePrompt(h, "next step")
	assert.Contains(t, p, "Thread context (current, reference only):\n- ct-2 [build] \"Done\": ok")
	// Plain chat follow-ups carry no delegation boilerplate.
	assert.NotContains(t, p, "## Delegation rules")
	assert.True(t, strings.HasSuffix(p, "next step"))

	h.ScopeContext = "   "
	bare := buildResumePrompt(h, "next step")
	assert.NotContains(t, bare, "Thread context")
	assert.Equal(t, "next step", bare)
}

func TestGeneralAgentDirectFirstPrompt(t *testing.T) {
	// The general turn directive is a neutral Chat partner, not a handoff router
	// and not a board or build prompt.
	for _, agent := range []string{"", "general", "agent"} {
		d := agentTurnDirective(agent)
		assert.Contains(t, d, "Chat partner", agent)
		assert.NotContains(t, d, "handoff", agent)
	}
	for _, agent := range []string{"general", ""} {
		p := buildOpenCodePrompt(SessionHandle{BoardID: "b", Model: "m", Agent: agent}, "hi")
		assert.Contains(t, p, "Follow your Chat agent instructions", agent)
		assert.Contains(t, p, "Change Canvas only on an explicit board request", agent)
		assert.NotContains(t, p, "create/update Canvas board cards", agent)
		assert.NotContains(t, p, "Never edit code directly.", agent)
		assert.NotContains(t, p, "emit a fenced", agent)
	}
}

func TestGeneralAgentOpenCodePermissions(t *testing.T) {
	specs := openCodePrimaryAgentSpecs("board-g", ProviderOpenCode, RuntimeProfile{})
	var general *openCodeAgentSpec
	for i := range specs {
		if specs[i].name == "general" {
			general = &specs[i]
		}
	}
	require.NotNil(t, general, "general spec must exist")
	// Chat is the code-capable primary role: the permission shape below is the
	// invariant, not the description wording.
	assert.NotEmpty(t, general.desc)
	assert.Equal(t, "allow", general.perm["edit"])
	assert.Equal(t, "allow", general.perm["bash"])
	task, ok := general.perm["task"].(map[string]any)
	require.True(t, ok, "general task permission must be an object")
	assert.Equal(t, "deny", task["*"])
	for _, sub := range []string{
		"canvas-planner", "canvas-tasks", "canvas-fabrik", "canvas-writer",
		"canvas-context", "canvas-queue", "visualize",
	} {
		assert.Equal(t, "allow", task[sub], sub)
	}
	// Default profile exposes native build subagents to general.
	assert.Equal(t, "allow", task["explore"], "explore")
	assert.Equal(t, "allow", task["builder"], "builder")

	// An explicit allowlist restricts build delegates but keeps canvas subagents.
	restricted := openCodePrimaryAgentSpecs("board-g", ProviderOpenCode, RuntimeProfile{
		HasAllowedSubagents: true,
		AllowedSubagents:    []string{"explore"},
	})
	var rgeneral *openCodeAgentSpec
	for i := range restricted {
		if restricted[i].name == "general" {
			rgeneral = &restricted[i]
		}
	}
	require.NotNil(t, rgeneral)
	rtask, ok := rgeneral.perm["task"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "allow", rtask["explore"])
	assert.Equal(t, "allow", rtask["canvas-planner"])
	assert.NotEqual(t, "allow", rtask["builder"], "builder is outside the explicit allowlist")
}
