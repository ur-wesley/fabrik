package canvasapi

import (
	"context"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// setupSubagentTest points the canvas/home stores at temp dirs and clears the
// subagent env contract so each test starts from a known state.
func setupSubagentTest(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_HOME_DIR", filepath.Join(t.TempDir(), "home"))
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	t.Setenv("FABRIK_PARENT_PROVIDER", "")
	t.Setenv("FABRIK_PARENT_AGENT", "")
	t.Setenv("FABRIK_ACCESS_MODE", "")
	t.Setenv("FABRIK_REPO_PATH", "")
	t.Setenv("FABRIK_ALLOWED_SUBAGENTS", "")
	t.Setenv("FABRIK_SUBAGENT_MODELS", "")
	t.Setenv("FABRIK_FAST_SUBAGENT_MODEL", "")
	t.Setenv("FABRIK_SUBAGENT_DEPTH", "")
	ResetForTest()
	t.Cleanup(ResetForTest)
	// Target health reads the usage and auth caches: clear both so quota or
	// login state from another test never leaks into a subagent test.
	clearUsageCache()
	t.Cleanup(clearUsageCache)
}

// initSubagentGitRepo creates a committed git repo with one dirty tracked file.
func initSubagentGitRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := osexec.CommandContext(context.Background(), "git", args...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "git %v: %s", args, string(out))
	}
	run("init")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("line1\n"), 0o644))
	run("add", "tracked.txt")
	run("commit", "-m", "init")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("line1\nline2\n"), 0o644))
	return repo
}

func TestRunSubagentBuilderRunsOnFakeProvider(t *testing.T) {
	setupSubagentTest(t)
	repo := initSubagentGitRepo(t)

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent:    "builder",
		Prompt:   "implement the feature",
		RepoPath: repo,
	})
	require.NoError(t, err)
	assert.Equal(t, "done", out.Status)
	assert.Equal(t, "builder", out.Agent)
	assert.NotEmpty(t, out.Provider)
	assert.NotEmpty(t, out.Model)
	assert.NotEmpty(t, out.Output)
	assert.Positive(t, out.TokensIn)
	assert.Positive(t, out.TokensOut)
	assert.Contains(t, out.DiffStat, "|")
	assert.Empty(t, out.Error)
	assert.GreaterOrEqual(t, out.DurationMS, int64(0))
}

func TestRunSubagentRejectsUnknownAgent(t *testing.T) {
	setupSubagentTest(t)

	out, err := RunSubagent(context.Background(), SubagentRunInput{Agent: "not-a-subagent", Prompt: "hi"})
	require.Error(t, err)
	assert.Equal(t, "failed", out.Status)
	assert.Contains(t, err.Error(), "unknown subagent")
	assert.Equal(t, SubagentErrorNotFound, out.ErrorCode)
}

func TestRunSubagentAliasNormalizesToCanonical(t *testing.T) {
	setupSubagentTest(t)

	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent: "general", Prompt: "scan", RepoPath: t.TempDir(),
	})
	require.NoError(t, err)
	assert.Equal(t, "done", out.Status)
	assert.Equal(t, "explore", out.Agent)
}

// TestNormalizeSubagentAgent: chat-facing agent names resolve to their
// canonical subagent (case/whitespace-insensitive); unknown names come back
// as a typed NotFound with a "did you mean" suggestion.
func TestNormalizeSubagentAgent(t *testing.T) {
	aliases := map[string]string{
		"general":         "explore",
		"general-purpose": "explore",
		"agent":           "explore",
		"default":         "explore",
		"research":        "researcher",
		"review":          "reviewer",
		"code-review":     "reviewer",
		"test":            "tester",
		"tests":           "tester",
		"build":           "builder",
		"implement":       "builder",
		"coder":           "builder",
		"explorer":        "explore",
		"search":          "explore",
		"plan":            "planner",
		"sec":             "security",
	}
	for alias, want := range aliases {
		got, serr := normalizeSubagentAgent(alias)
		require.Nil(t, serr, "alias %q", alias)
		assert.Equal(t, want, got, "alias %q", alias)

		got, serr = normalizeSubagentAgent("  " + strings.ToUpper(alias) + "  ")
		require.Nil(t, serr, "alias %q (case/space)", alias)
		assert.Equal(t, want, got, "alias %q (case/space)", alias)
	}

	for _, name := range []string{
		"explore", "researcher", "planner", "builder", "tester",
		"reviewer", "style-smells", "security", "briefer",
		"canvas-planner", "visualize",
	} {
		got, serr := normalizeSubagentAgent(name)
		require.Nil(t, serr, "canonical %q", name)
		assert.Equal(t, name, got, "canonical %q", name)
	}

	_, serr := normalizeSubagentAgent("reviwer")
	require.NotNil(t, serr)
	assert.Equal(t, SubagentErrorNotFound, serr.Code)
	require.NotEmpty(t, serr.Suggestions)
	assert.Equal(t, "reviewer", serr.Suggestions[0])
}

// TestSubagentCanonicalAgentsAreCanonical: the suggestion table lists only
// canonical names — every entry round-trips through normalizeSubagentAgent
// unchanged, and no alias appears in it.
func TestSubagentCanonicalAgentsAreCanonical(t *testing.T) {
	for _, name := range subagentCanonicalAgents() {
		got, serr := normalizeSubagentAgent(name)
		require.Nil(t, serr, "canonical %q", name)
		assert.Equal(t, name, got, "canonical %q must survive verbatim", name)
	}
	for alias := range subagentAgentAliases {
		assert.NotContains(t, subagentCanonicalAgents(), alias, "alias %q must not be suggested", alias)
	}
}

func TestRunSubagentDepthGuard(t *testing.T) {
	setupSubagentTest(t)
	t.Setenv("FABRIK_SUBAGENT_DEPTH", "2")

	out, err := RunSubagent(context.Background(), SubagentRunInput{Agent: "explore", Prompt: "hi"})
	require.Error(t, err)
	assert.Equal(t, "failed", out.Status)
	assert.Contains(t, err.Error(), "subagent recursion depth limit reached")
}

func TestRunSubagentAllowlistEnforced(t *testing.T) {
	setupSubagentTest(t)
	t.Setenv("FABRIK_ALLOWED_SUBAGENTS", "explore, tester")

	out, err := RunSubagent(context.Background(), SubagentRunInput{Agent: "builder", Prompt: "hi"})
	require.Error(t, err)
	assert.Equal(t, "failed", out.Status)
	assert.Contains(t, err.Error(), "not allowed")

	// "build" normalizes to the builder subagent, so the allowlist applies.
	canonical, serr := normalizeSubagentAgent("build")
	require.Nil(t, serr)
	assert.Equal(t, "builder", canonical)
}

func TestRunSubagentWritePermissionBoundary(t *testing.T) {
	setupSubagentTest(t)
	t.Setenv("FABRIK_ACCESS_MODE", "read-only")

	for _, agent := range []string{"builder", "build", "tester"} {
		_, err := subagentHandleAccessMode(agent)
		require.Error(t, err, agent)
		assert.Contains(t, err.Error(), "requires write access", agent)
	}

	mode, err := subagentHandleAccessMode("explore")
	require.NoError(t, err)
	assert.Equal(t, canvasstore.AccessModeReadOnly, mode)

	_, err = RunSubagent(context.Background(), SubagentRunInput{Agent: "builder", Prompt: "hi"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires write access")
}

func TestResolveSubagentProviderModel(t *testing.T) {
	setupSubagentTest(t)
	ctx := context.Background()

	// Explicit model spec wins over a sibling provider argument.
	provider, model := resolveSubagentProviderModel(ctx, "builder", "opencode", "cursor:composer-2")
	assert.Equal(t, "cursor", provider)
	assert.Equal(t, "composer-2", model)

	// Env per-subagent model map.
	t.Setenv("FABRIK_SUBAGENT_MODELS", `{"builder":"claude:sonnet"}`)
	provider, model = resolveSubagentProviderModel(ctx, "builder", "", "")
	assert.Equal(t, "claude", provider)
	assert.Equal(t, "sonnet", model)
	t.Setenv("FABRIK_SUBAGENT_MODELS", "")

	// Parent provider is preferred over the config default when nothing else is set.
	t.Setenv("FABRIK_PARENT_PROVIDER", "antigravity")
	provider, _ = resolveSubagentProviderModel(ctx, "explore", "", "")
	assert.Equal(t, "antigravity", provider)
}

func TestResolveSubagentProviderModelUsesConfigOverride(t *testing.T) {
	setupSubagentTest(t)
	ctx := context.Background()

	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Build.SubagentModels = map[string]string{"builder": "cursor:composer-3"}
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)

	provider, model := resolveSubagentProviderModel(ctx, "builder", "", "")
	assert.Equal(t, "cursor", provider)
	assert.Equal(t, "composer-3", model)

	// Explicit provider without model must NOT inherit a foreign provider's configured model.
	provider, model = resolveSubagentProviderModel(ctx, "builder", "opencode", "")
	assert.Equal(t, "opencode", provider)
	assert.NotEqual(t, "composer-3", model)
}

func TestResolveSubagentRepoPathFallbacks(t *testing.T) {
	setupSubagentTest(t)
	ctx := context.Background()

	want, err := homeapi.ScratchDir()
	require.NoError(t, err)
	assert.Equal(t, want, resolveSubagentRepoPath(ctx, SubagentRunInput{}))

	t.Setenv("FABRIK_REPO_PATH", t.TempDir())
	assert.Equal(t, os.Getenv("FABRIK_REPO_PATH"), resolveSubagentRepoPath(ctx, SubagentRunInput{}))
	t.Setenv("FABRIK_REPO_PATH", "")

	repo := t.TempDir()
	proj, err := canvasstore.CreateProject(ctx, "Repo board", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, proj.ID, "Main")
	require.NoError(t, err)
	assert.Equal(t, repo, resolveSubagentRepoPath(ctx, SubagentRunInput{BoardID: board.ID}))
}

func TestWithSubagentRolePrompt(t *testing.T) {
	got := withSubagentRolePrompt("builder", "Implement X")
	assert.Contains(t, got, "# Builder subagent")
	assert.Contains(t, got, "## Delegated Task")
	assert.True(t, strings.HasSuffix(got, "Implement X"))

	assert.Equal(t, "just a task", withSubagentRolePrompt("not-a-subagent", "just a task"))

	canvas := withSubagentRolePrompt("canvas-planner", "Plan Y")
	assert.Contains(t, canvas, "Canvas Planner Subagent")
	assert.True(t, strings.HasSuffix(canvas, "Plan Y"))
}

func TestSubagentRepoLockSerializes(t *testing.T) {
	first := acquireSubagentRepoLock(filepath.Join("repo", "a"))

	acquired := make(chan struct{})
	go func() {
		release := acquireSubagentRepoLock(filepath.Join("repo", ".", "a"))
		close(acquired)
		release()
	}()

	select {
	case <-acquired:
		t.Fatal("second lock acquired while first is held")
	case <-time.After(50 * time.Millisecond):
	}

	first()
	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("second lock did not acquire after release")
	}
}

func TestPrepareQueueExecutionHandleFallsBackToScratchDir(t *testing.T) {
	setupSubagentTest(t)
	ctx := background()

	proj, err := CreateProject("Home chats", "")
	require.NoError(t, err)
	board, err := CreateBoard(proj.ID, "Main")
	require.NoError(t, err)
	job, err := SchedulerEnqueue(board.ID, canvasstore.QueueJobInput{
		Kind:  canvasstore.QueueKindBuild,
		Title: "Home build",
	})
	require.NoError(t, err)
	prev, err := SchedulerPreviewJob(job.ID)
	require.NoError(t, err)

	prov, err := providerFor(ctx, prev.Provider, prev.Model)
	require.NoError(t, err)
	handle, isPar, err := prepareQueueExecutionHandle(ctx, queueHandleInput{
		prov: prov, job: job, prev: prev, provider: prev.Provider, model: prev.Model,
	})
	require.NoError(t, err)
	assert.False(t, isPar)

	want, err := homeapi.ScratchDir()
	require.NoError(t, err)
	assert.Equal(t, want, handle.RepoPath)
}

func TestSubagentEnvOverrideDrivesPolicy(t *testing.T) {
	setupSubagentTest(t)
	ctx := context.Background()

	deep := WithSubagentEnv(ctx, SubagentEnvOverride{SubagentDepth: 2, HasSubagentDepth: true})
	out, err := RunSubagent(deep, SubagentRunInput{Agent: "explore", Prompt: "hi"})
	require.Error(t, err)
	assert.Equal(t, "failed", out.Status)
	assert.Contains(t, err.Error(), "subagent recursion depth limit reached")

	allow := WithSubagentEnv(ctx, SubagentEnvOverride{
		AllowedSubagents: []string{"explore"}, HasAllowedSubagents: true,
	})
	out, err = RunSubagent(allow, SubagentRunInput{Agent: "builder", Prompt: "hi"})
	require.Error(t, err)
	assert.Equal(t, "failed", out.Status)
	assert.Contains(t, err.Error(), "not allowed")

	readOnly := WithSubagentEnv(ctx, SubagentEnvOverride{AccessMode: "read-only"})
	out, err = RunSubagent(readOnly, SubagentRunInput{Agent: "builder", Prompt: "hi"})
	require.Error(t, err)
	assert.Equal(t, "failed", out.Status)
	assert.Contains(t, err.Error(), "requires write access")
}

func TestSubagentEnvOverrideWinsOverEnv(t *testing.T) {
	setupSubagentTest(t)
	ctx := context.Background()
	repo := t.TempDir()

	// The environment blocks recursion and allowlists only "builder"; the
	// explicit session override clears both for this run.
	t.Setenv("FABRIK_SUBAGENT_DEPTH", "2")
	t.Setenv("FABRIK_ALLOWED_SUBAGENTS", "builder")
	session := WithSubagentEnv(ctx, SubagentEnvOverride{
		SubagentDepth: 0, HasSubagentDepth: true, HasAllowedSubagents: false,
	})

	out, err := RunSubagent(session, SubagentRunInput{Agent: "explore", Prompt: "scan", RepoPath: repo})
	require.NoError(t, err)
	assert.Equal(t, "done", out.Status)

	// Without the override the environment still blocks the same run.
	_, err = RunSubagent(ctx, SubagentRunInput{Agent: "explore", Prompt: "scan", RepoPath: repo})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "recursion depth limit reached")
}

func TestSubagentRunInputEnvWinsOverContext(t *testing.T) {
	setupSubagentTest(t)

	ctx := WithSubagentEnv(context.Background(), SubagentEnvOverride{
		SubagentDepth: 0, HasSubagentDepth: true,
	})
	_, err := RunSubagent(ctx, SubagentRunInput{
		Agent:  "explore",
		Prompt: "hi",
		Env:    &SubagentEnvOverride{SubagentDepth: 2, HasSubagentDepth: true},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "subagent recursion depth limit reached")
}

func TestResolveSubagentProviderModelFromEnvOverride(t *testing.T) {
	setupSubagentTest(t)
	ctx := context.Background()

	// The session parent provider wins over the (empty) environment.
	env := SubagentEnvOverride{ParentProvider: "antigravity"}
	provider, _ := resolveSubagentProviderModelFor(ctx, env, true, "explore", "", "")
	assert.Equal(t, "antigravity", provider)

	// Session model maps are used instead of the environment one.
	t.Setenv("FABRIK_SUBAGENT_MODELS", `{"builder":"opencode:big"}`)
	env = SubagentEnvOverride{SubagentModels: map[string]string{"builder": "claude:sonnet"}}
	provider, model := resolveSubagentProviderModelFor(ctx, env, true, "builder", "", "")
	assert.Equal(t, "claude", provider)
	assert.Equal(t, "sonnet", model)

	// The same override carried by ctx behaves identically.
	fromCtx := WithSubagentEnv(ctx, SubagentEnvOverride{ParentProvider: "cursor"})
	provider, _ = resolveSubagentProviderModel(fromCtx, "explore", "", "")
	assert.Equal(t, "cursor", provider)

	// No override and an empty environment keeps the config default.
	t.Setenv("FABRIK_SUBAGENT_MODELS", "")
	provider, _ = resolveSubagentProviderModel(ctx, "explore", "", "")
	assert.NotEmpty(t, provider)
}

// TestRunSubagentForwardsStartupActivity: the runner announces the resolved
// provider/model before the child produces anything, so the parent turn can
// show which model is running.
func TestRunSubagentForwardsStartupActivity(t *testing.T) {
	setupSubagentTest(t)
	// PreferCrossProvider off: with no configured pool the run stays on the
	// parent, so this test keeps asserting the plain (non-pool) start title.
	cfg := canvasstore.DefaultCanvasConfig()
	cfg.Build.PreferCrossProvider = false
	saveSubagentTargetsConfig(t, cfg)

	var mu sync.Mutex
	var got []canvasacp.PatchEvent
	out, err := RunSubagent(context.Background(), SubagentRunInput{
		Agent:    "explore",
		Prompt:   "scan the workspace",
		RepoPath: t.TempDir(),
		OnEvent: func(ev canvasacp.PatchEvent) {
			mu.Lock()
			got = append(got, ev)
			mu.Unlock()
		},
	})
	require.NoError(t, err)
	require.NotEmpty(t, got)

	mu.Lock()
	first := got[0]
	all := append([]canvasacp.PatchEvent(nil), got...)
	mu.Unlock()

	assert.Equal(t, canvasacp.EventKindActivity, first.Kind)
	assert.Equal(t, "explore", first.Agent)
	assert.Equal(t, "running", first.Status)
	assert.Equal(t, out.Provider+" · "+out.Model, first.Title)
	assert.Regexp(t, `^sub:[0-9]+:start$`, first.TaskID)
	assert.Positive(t, first.TS)

	for _, ev := range all {
		assert.Equal(t, "explore", ev.Agent)
		assert.Empty(t, ev.ParentTaskID, "child events attach to the parent step by agent")
		assert.NotEqual(t, canvasacp.EventKindText, ev.Kind, "child text never reaches the parent turn")
	}
}

// TestSubagentChildEventForwarderNormalizes: child progress events keep their
// namespaced task id, carry the child agent, and lose the noise a nested run
// generates for itself.
func TestSubagentChildEventForwarderNormalizes(t *testing.T) {
	var got []canvasacp.PatchEvent
	forward := subagentChildEventForwarder("7", "explore", func(ev canvasacp.PatchEvent) {
		got = append(got, ev)
	})
	require.NotNil(t, forward)

	in := []canvasacp.PatchEvent{
		{Kind: canvasacp.EventKindToolStart, TaskID: "t1", Title: "read file", ParentTaskID: "parent-step"},
		{Kind: canvasacp.EventKindThinking, TaskID: "t1", Detail: "pondering"},
		{Kind: canvasacp.EventKindActivity, TaskID: "t1", Title: "step", Status: "running"},
		{Kind: canvasacp.EventKindError, Title: "boom"},
		{Kind: canvasacp.EventKindText, Reply: "child chatter"},
		{Kind: canvasacp.EventKindPatch, Op: canvasacp.PatchOpCreate},
		{Kind: canvasacp.EventKindSession, Title: "session started"},
		{Kind: canvasacp.EventKindActivity, Title: "step", Status: "finish"},
		{Kind: canvasacp.EventKindActivity, Title: "Starting agent", Status: "running"},
	}
	for _, ev := range in {
		forward(ev)
	}

	require.Len(t, got, 4, "only child progress and errors are forwarded: %+v", got)
	assert.Equal(t, canvasacp.EventKindToolStart, got[0].Kind)
	assert.Equal(t, "sub:7:t1", got[0].TaskID, "child task ids are namespaced per run")
	assert.Empty(t, got[0].ParentTaskID)
	assert.Equal(t, "explore", got[0].Agent)
	assert.Equal(t, canvasacp.EventKindThinking, got[1].Kind)
	assert.Equal(t, canvasacp.EventKindActivity, got[2].Kind)
	assert.Equal(t, canvasacp.EventKindError, got[3].Kind)
	assert.Equal(t, "subagent_run", got[3].Tool, "a bare child error names the subagent_run tool")
	for _, ev := range got {
		assert.Equal(t, "explore", ev.Agent)
	}

	assert.Nil(t, subagentChildEventForwarder("7", "explore", nil), "no callback, no forwarder")
}

// TestStreamSubagentReplyWithEventsForwardsChildStream: the drain loop hands
// every non-control child event to the callback, so RunSubagent can stream a
// nested subagent's steps while it runs.
func TestStreamSubagentReplyWithEventsForwardsChildStream(t *testing.T) {
	ch := make(chan PatchEvent, 4)
	ch <- PatchEvent{Kind: canvasacp.EventKindToolStart, TaskID: "t1", Title: "read"}
	ch <- PatchEvent{Kind: canvasacp.EventKindThinking, TaskID: "t1", Detail: "hmm"}
	ch <- PatchEvent{Kind: canvasacp.EventKindActivity, Status: "finish", TokensIn: 5, TokensOut: 7}
	close(ch)

	var got []PatchEvent
	reply, tokensIn, tokensOut, err := streamSubagentReplyWithEvents(
		context.Background(), nil, canvasacp.SessionHandle{}, ch,
		func(ev PatchEvent) { got = append(got, ev) }, nil,
	)
	require.NoError(t, err)
	assert.Contains(t, reply, "read")
	require.Len(t, got, 3)
	assert.Equal(t, canvasacp.EventKindThinking, got[1].Kind)
	assert.Equal(t, 5, tokensIn, "step tokens are still counted")
	assert.Equal(t, 7, tokensOut)
}
