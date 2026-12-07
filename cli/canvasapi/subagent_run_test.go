package canvasapi

import (
	"context"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/homeapi"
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

	// Build (primary) is not a build subagent, so the allowlist does not apply.
	require.True(t, isRecognizedSubagent("build"))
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
