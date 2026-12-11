package mcpserver

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// gitOfflineTest runs git in the test repo with a throwaway identity so
// commits work without touching the developer's global git config.
func gitOfflineTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
	)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, string(out))
}

// setupOfflineRepo builds a temp canvas DB (no host.json, so the host is
// offline) with one git-backed project+board+session, and points the MCP
// session env at it.
func setupOfflineRepo(t *testing.T) (boardID, sessionID, repo string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	canvasapi.ResetForTest()
	t.Cleanup(canvasapi.ResetForTest)
	repo = t.TempDir()
	gitOfflineTest(t, repo, "init", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o644))
	gitOfflineTest(t, repo, "add", "-A")
	gitOfflineTest(t, repo, "commit", "-m", "init")
	ctx := context.Background()
	project, err := canvasstore.CreateProject(ctx, "Offline", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(ctx, board.ID, "opencode", "test-model", `{}`)
	require.NoError(t, err)
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_SESSION_ID", sess.ID)
	t.Setenv("FABRIK_BOARD_ID", board.ID)
	t.Setenv("FABRIK_TURN_ID", "turn-1")
	return board.ID, sess.ID, repo
}

func TestIsHostOfflineSentinel(t *testing.T) {
	assert.True(t, isHostOffline(hostOfflineError("FABRIK_HOST_TOKEN is not set")))
	assert.True(t, isHostOffline(hostOfflineError("")))
	assert.Contains(t, hostOfflineError("detail").Error(), "not running")

	// An HTTP error returned by a live host is NOT offline and must not
	// trigger a fallback.
	assert.False(t, isHostOffline(fmt.Errorf("fabrik: host dispatch failed: boom")))
	assert.False(t, isHostOffline(fmt.Errorf("fabrik: host queue dispatch failed: boom")))
	assert.False(t, isHostOffline(nil))
}

func TestThreadDelegateFallsBackWhenHostOffline(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_HOST_TOKEN", "")
	var got canvasapi.SubagentRunInput
	called := false
	old := runSubagent
	runSubagent = func(ctx context.Context, in canvasapi.SubagentRunInput) (canvasapi.SubagentRunOut, error) {
		called = true
		got = in
		return canvasapi.SubagentRunOut{
			Agent: "general", Provider: "opencode", Model: "m",
			Status: "done", Output: "did work",
		}, nil
	}
	t.Cleanup(func() { runSubagent = old })

	out, err := ThreadDelegate(context.Background(), threadDelegateIn{
		Agent: "general", Prompt: "do work", Provider: "opencode", Model: "m",
	})
	require.NoError(t, err)
	require.True(t, called, "RunSubagent seam must be called when the host is offline")
	assert.Equal(t, "general", got.Agent)
	assert.Equal(t, "do work", got.Prompt)
	assert.Equal(t, "opencode", got.Provider)
	assert.Equal(t, "m", got.Model)
	m, ok := out.(map[string]any)
	require.True(t, ok, "fallback result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])
	assert.Contains(t, m["output"], "Host offline: ran synchronously instead of a background thread.")
	assert.Contains(t, m["output"], "did work")
}

func TestWorktreeCreateHostOffline(t *testing.T) {
	_, _, _ = setupOfflineRepo(t)
	ctx := context.Background()

	out, err := ThreadWorktree(ctx, threadWorktreeIn{Action: "create", BranchSlug: "offline"})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok, "worktree result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])

	st, err := ThreadWorktree(ctx, threadWorktreeIn{Action: "status"})
	require.NoError(t, err)
	sm, ok := st.(map[string]any)
	require.True(t, ok, "status result is an object, got %T", st)
	assert.Equal(t, true, sm["ok"])
}

func TestWorktreeCreateHostOfflineReadOnlyRefused(t *testing.T) {
	_, _, _ = setupOfflineRepo(t)
	ctx := context.Background()
	sess, err := canvasstore.GetACPSession(ctx, strings.TrimSpace(sessionConfigOrEnv(ctx).SessionID))
	require.NoError(t, err)
	ro, err := canvasstore.CreateACPSessionWithOptions(ctx, sess.BoardID, "opencode", "test-model", `{}`,
		canvasstore.CreateACPSessionOptions{Agent: "general", AccessMode: "read-only"})
	require.NoError(t, err)
	t.Setenv("FABRIK_SESSION_ID", ro.ID)

	_, err = ThreadWorktree(ctx, threadWorktreeIn{Action: "create", BranchSlug: "nope"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read-only")
}

func TestGitShipCommitHostOffline(t *testing.T) {
	_, _, repo := setupOfflineRepo(t)
	ctx := context.Background()
	require.NoError(t, os.WriteFile(filepath.Join(repo, "ship.txt"), []byte("ship it\n"), 0o644))

	out, err := GitShip(ctx, gitShipIn{Action: "commit", Message: "offline commit", StageAll: true})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok, "ship result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])
}

func TestGitShipPushHostOfflineNeedsHost(t *testing.T) {
	_, _, _ = setupOfflineRepo(t)
	ctx := context.Background()

	for _, action := range []string{"push", "pr"} {
		out, err := GitShip(ctx, gitShipIn{Action: action, Message: "m", Title: "t"})
		require.NoError(t, err, action)
		m, ok := out.(map[string]any)
		require.True(t, ok, "ship result is an object, got %T", out)
		assert.Equal(t, false, m["ok"], action)
		assert.Equal(t, "host_online", m["needs"], action)
		assert.NotEmpty(t, m["reason"], action)
	}
}

func TestQueueProcessHostOfflineEnqueues(t *testing.T) {
	ctx, boardID, _, thought, _ := setupCanvasBoard(t)
	t.Setenv("FABRIK_MCP_AGENT", "1")
	t.Setenv("FABRIK_HOST_TOKEN", "")

	out, err := CanvasQueue(ctx, canvasQueueIn{
		Action: "process", BoardID: boardID, ThoughtID: thought.ID,
	})
	require.NoError(t, err)
	assert.True(t, out.Queued)
	assert.Equal(t, "host_online", out.StartsWhen)
	require.NotEmpty(t, out.Jobs, "process fallback must leave the work queued")
	for _, job := range out.Jobs {
		assert.NotEqual(t, canvasstore.QueueStatusRunning, job.Status,
			"offline fallback must not execute jobs")
	}
}

func TestQueueProcessHostOfflineNeedsBoard(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MCP_AGENT", "1")
	t.Setenv("FABRIK_HOST_TOKEN", "")

	_, err := CanvasQueue(context.Background(), canvasQueueIn{Action: "process"})
	require.Error(t, err)
}
