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
	gitOfflineTest(t, repo, "config", "user.name", "Test User")
	gitOfflineTest(t, repo, "config", "user.email", "test@localhost")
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

// TestOfflineReadOnlyRefusals: the read-only→write boundary the spec keeps
// holds on the offline paths — a write agent is refused while read-only
// agents still run.
func TestOfflineReadOnlyRefusals(t *testing.T) {
	old := runSubagent
	runSubagent = func(_ context.Context, in canvasapi.SubagentRunInput) (canvasapi.SubagentRunOut, error) {
		return canvasapi.SubagentRunOut{
			Agent: in.Agent, Provider: "opencode", Model: "m",
			Status: "done", Output: "did work",
		}, nil
	}
	t.Cleanup(func() { runSubagent = old })

	readOnlySession := func(t *testing.T) {
		t.Helper()
		_, _, _ = setupOfflineRepo(t)
		ctx := context.Background()
		sess, err := canvasstore.GetACPSession(ctx, strings.TrimSpace(sessionConfigOrEnv(ctx).SessionID))
		require.NoError(t, err)
		ro, err := canvasstore.CreateACPSessionWithOptions(ctx, sess.BoardID, "opencode", "test-model", `{}`,
			canvasstore.CreateACPSessionOptions{Agent: "general", AccessMode: "read-only"})
		require.NoError(t, err)
		t.Setenv("FABRIK_SESSION_ID", ro.ID)
	}

	cases := []struct {
		name    string
		run     func(t *testing.T) (any, error)
		wantErr string
	}{
		{
			name: "delegate builder refused",
			run: func(_ *testing.T) (any, error) {
				return ThreadDelegate(context.Background(), threadDelegateIn{Agent: "builder", Prompt: "x"})
			},
			wantErr: "read-only",
		},
		{
			name: "delegate general allowed",
			run: func(_ *testing.T) (any, error) {
				return ThreadDelegate(context.Background(), threadDelegateIn{Agent: "general", Prompt: "x"})
			},
		},
		{
			name: "ship commit refused",
			run: func(_ *testing.T) (any, error) {
				return GitShip(context.Background(), gitShipIn{Action: "commit", Message: "x", StageAll: true})
			},
			wantErr: "read-only",
		},
		{
			name: "ship capabilities allowed",
			run: func(_ *testing.T) (any, error) {
				return GitShip(context.Background(), gitShipIn{Action: "capabilities"})
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			readOnlySession(t)
			out, err := tc.run(t)
			if tc.wantErr == "" {
				require.NoError(t, err)
				m, ok := out.(map[string]any)
				require.True(t, ok, "offline result is an object, got %T", out)
				assert.Equal(t, true, m["ok"])
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// TestOfflineDelegateWithoutSession: without a calling session there is no
// privilege ceiling to check — a write agent fails closed (like the offline
// worktree/ship paths) while read-only agents still run.
func TestOfflineDelegateWithoutSession(t *testing.T) {
	old := runSubagent
	runSubagent = func(_ context.Context, in canvasapi.SubagentRunInput) (canvasapi.SubagentRunOut, error) {
		return canvasapi.SubagentRunOut{
			Agent: in.Agent, Provider: "opencode", Model: "m",
			Status: "done", Output: "did work",
		}, nil
	}
	t.Cleanup(func() { runSubagent = old })

	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_SESSION_ID", "")
	t.Setenv("FABRIK_BOARD_ID", "")

	_, err := ThreadDelegate(context.Background(), threadDelegateIn{Agent: "builder", Prompt: "x"})
	require.Error(t, err, "a write agent without a session must fail closed")
	assert.Contains(t, err.Error(), "session")

	out, err := ThreadDelegate(context.Background(), threadDelegateIn{Agent: "general", Prompt: "x"})
	require.NoError(t, err, "a read-only agent without a session still runs")
	m, ok := out.(map[string]any)
	require.True(t, ok, "offline result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])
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

func TestGitShipPushHostOfflineRunsInProcess(t *testing.T) {
	// Finding 4: the host's push/createPR (handleHostShip, host_dispatch.go)
	// enforce no approval gate beyond the privilege ceiling, so offline
	// push runs ShipPush in-process exactly like the host.
	_, _, repo := setupOfflineRepo(t)
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "origin.git")
	gitOfflineTest(t, repo, "init", "--bare", bare)
	gitOfflineTest(t, repo, "remote", "add", "origin", bare)

	out, err := GitShip(ctx, gitShipIn{Action: "push", SetUpstream: true})
	require.NoError(t, err)
	m, ok := out.(map[string]any)
	require.True(t, ok, "ship result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])

	// Without a remote the push fails in-process like on the host — it never
	// degrades to a fake needs:host_online result.
	_, _, _ = setupOfflineRepo(t)
	_, err = GitShip(ctx, gitShipIn{Action: "push", SetUpstream: true})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "host_online")
}

func TestGitShipPRHostOfflineRunsInProcess(t *testing.T) {
	// Finding 4: offline pr runs ShipCreatePR in-process like the host.
	// Creating a real PR needs gh + a remote, so this fails in-process
	// exactly like on the host — it must never fake a needs:host_online
	// deferral.
	_, _, _ = setupOfflineRepo(t)
	ctx := context.Background()

	out, err := GitShip(ctx, gitShipIn{Action: "pr", Title: "t", Body: "b"})
	if err != nil {
		assert.NotContains(t, err.Error(), "host_online")
		return
	}
	m, ok := out.(map[string]any)
	require.True(t, ok, "ship result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])
	fb, ok := m["fallback"].(OfflineFallback)
	require.True(t, ok, "pr result must carry a fallback object, got %T", m["fallback"])
	assert.Equal(t, "ship.pr", fb.From)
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

func TestQueueStartHostOfflineEnqueues(t *testing.T) {
	// Finding 2: start is an alias of process, so it degrades identically.
	ctx, boardID, _, thought, _ := setupCanvasBoard(t)
	t.Setenv("FABRIK_MCP_AGENT", "1")
	t.Setenv("FABRIK_HOST_TOKEN", "")

	out, err := CanvasQueue(ctx, canvasQueueIn{
		Action: "start", BoardID: boardID, ThoughtID: thought.ID,
	})
	require.NoError(t, err)
	assert.Equal(t, "start", out.Action)
	assert.True(t, out.Queued)
	assert.Equal(t, "host_online", out.StartsWhen)
	require.NotEmpty(t, out.Jobs, "offline start must leave the work queued")
	for _, job := range out.Jobs {
		assert.NotEqual(t, canvasstore.QueueStatusRunning, job.Status,
			"offline fallback must not execute jobs")
	}
}

func TestThreadDelegateIsolationWorktreeOffline(t *testing.T) {
	// Finding 1: isolation:"worktree" must not silently run in the shared
	// repo — the fallback creates the thread worktree in-process and runs
	// RunSubagent with RepoPath set to it.
	_, _, _ = setupOfflineRepo(t)
	ctx := context.Background()
	var got canvasapi.SubagentRunInput
	called := false
	old := runSubagent
	runSubagent = func(ctx context.Context, in canvasapi.SubagentRunInput) (canvasapi.SubagentRunOut, error) {
		called = true
		got = in
		return canvasapi.SubagentRunOut{
			Agent: "general", Provider: "opencode", Model: "m",
			Status: "done", Output: "wt work",
		}, nil
	}
	t.Cleanup(func() { runSubagent = old })

	out, err := ThreadDelegate(ctx, threadDelegateIn{
		Agent: "general", Prompt: "do wt work", Isolation: "worktree", Title: "wt task",
	})
	require.NoError(t, err)
	require.True(t, called, "RunSubagent must run for isolation worktree")
	require.NotEmpty(t, got.RepoPath, "RunSubagent must run inside the created worktree")
	assert.Contains(t, got.RepoPath, "worktrees")
	m, ok := out.(map[string]any)
	require.True(t, ok, "fallback result is an object, got %T", out)
	assert.Equal(t, true, m["ok"])
	wt, ok := m["worktree"].(*canvasapi.ThreadWorktreeInfo)
	require.True(t, ok, "result must report the worktree path/branch, got %T", m["worktree"])
	assert.Equal(t, got.RepoPath, wt.Path)
	assert.NotEmpty(t, wt.Branch)
	assert.Contains(t, m["output"], "Host offline: ")
}

func TestThreadDelegateIsolationWorktreeFailureDefers(t *testing.T) {
	// Finding 1: when the in-process worktree creation fails, the delegate
	// must NOT run in the shared repo — it returns a non-error
	// {ok:false, needs:"worktree"} result instead.
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_HOST_TOKEN", "")
	t.Setenv("FABRIK_SESSION_ID", "")
	t.Setenv("FABRIK_BOARD_ID", "")
	called := false
	old := runSubagent
	runSubagent = func(ctx context.Context, in canvasapi.SubagentRunInput) (canvasapi.SubagentRunOut, error) {
		called = true
		return canvasapi.SubagentRunOut{}, nil
	}
	t.Cleanup(func() { runSubagent = old })

	out, err := ThreadDelegate(context.Background(), threadDelegateIn{
		Agent: "general", Prompt: "x", Isolation: "worktree",
	})
	require.NoError(t, err, "worktree creation failure is a result, not an error")
	require.False(t, called, "must NOT run in the shared repo when worktree creation fails")
	m, ok := out.(map[string]any)
	require.True(t, ok, "fallback result is an object, got %T", out)
	assert.Equal(t, false, m["ok"])
	assert.Equal(t, "worktree", m["needs"])
	assert.NotEmpty(t, m["reason"])
}

// TestHostOfflineFallbackShape requires every degraded host-offline result to
// carry the consistent fallback object (finding 3) AND to begin its text with
// "Host offline: ".
func TestHostOfflineFallbackShape(t *testing.T) {
	old := runSubagent
	runSubagent = func(ctx context.Context, in canvasapi.SubagentRunInput) (canvasapi.SubagentRunOut, error) {
		return canvasapi.SubagentRunOut{
			Agent: "general", Provider: "opencode", Model: "m",
			Status: "done", Output: "did work",
		}, nil
	}
	t.Cleanup(func() { runSubagent = old })

	cases := []struct {
		from string
		run  func(t *testing.T) any
	}{
		{"thread.delegate", func(t *testing.T) any {
			t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
			t.Setenv("FABRIK_HOST_TOKEN", "")
			out, err := ThreadDelegate(context.Background(), threadDelegateIn{Agent: "general", Prompt: "shape"})
			require.NoError(t, err)
			return out
		}},
		{"worktree.create", func(t *testing.T) any {
			_, _, _ = setupOfflineRepo(t)
			out, err := ThreadWorktree(context.Background(), threadWorktreeIn{Action: "create", BranchSlug: "shape"})
			require.NoError(t, err)
			return out
		}},
		{"worktree.status", func(t *testing.T) any {
			_, _, _ = setupOfflineRepo(t)
			ctx := context.Background()
			_, err := ThreadWorktree(ctx, threadWorktreeIn{Action: "create", BranchSlug: "shape"})
			require.NoError(t, err)
			out, err := ThreadWorktree(ctx, threadWorktreeIn{Action: "status"})
			require.NoError(t, err)
			return out
		}},
		{"worktree.remove", func(t *testing.T) any {
			_, _, _ = setupOfflineRepo(t)
			ctx := context.Background()
			_, err := ThreadWorktree(ctx, threadWorktreeIn{Action: "create", BranchSlug: "shape"})
			require.NoError(t, err)
			out, err := ThreadWorktree(ctx, threadWorktreeIn{Action: "remove"})
			require.NoError(t, err)
			return out
		}},
		{"ship.capabilities", func(t *testing.T) any {
			_, _, _ = setupOfflineRepo(t)
			out, err := GitShip(context.Background(), gitShipIn{Action: "capabilities"})
			require.NoError(t, err)
			return out
		}},
		{"ship.commit", func(t *testing.T) any {
			_, _, repo := setupOfflineRepo(t)
			ctx := context.Background()
			require.NoError(t, os.WriteFile(filepath.Join(repo, "shape.txt"), []byte("shape\n"), 0o644))
			out, err := GitShip(ctx, gitShipIn{Action: "commit", Message: "shape", StageAll: true})
			require.NoError(t, err)
			return out
		}},
		{"ship.merge", func(t *testing.T) any {
			_, _, _ = setupOfflineRepo(t)
			ctx := context.Background()
			_, err := ThreadWorktree(ctx, threadWorktreeIn{Action: "create", BranchSlug: "shape"})
			require.NoError(t, err)
			out, err := GitShip(ctx, gitShipIn{Action: "merge"})
			require.NoError(t, err)
			return out
		}},
		{"ship.push", func(t *testing.T) any {
			_, _, repo := setupOfflineRepo(t)
			ctx := context.Background()
			bare := filepath.Join(t.TempDir(), "origin.git")
			gitOfflineTest(t, repo, "init", "--bare", bare)
			gitOfflineTest(t, repo, "remote", "add", "origin", bare)
			out, err := GitShip(ctx, gitShipIn{Action: "push", SetUpstream: true})
			require.NoError(t, err)
			return out
		}},
		{"queue.start", func(t *testing.T) any {
			ctx, boardID, _, thought, _ := setupCanvasBoard(t)
			t.Setenv("FABRIK_MCP_AGENT", "1")
			t.Setenv("FABRIK_HOST_TOKEN", "")
			out, err := CanvasQueue(ctx, canvasQueueIn{Action: "process", BoardID: boardID, ThoughtID: thought.ID})
			require.NoError(t, err)
			return out
		}},
		{"queue.start-alias", func(t *testing.T) any {
			ctx, boardID, _, thought, _ := setupCanvasBoard(t)
			t.Setenv("FABRIK_MCP_AGENT", "1")
			t.Setenv("FABRIK_HOST_TOKEN", "")
			out, err := CanvasQueue(ctx, canvasQueueIn{Action: "start", BoardID: boardID, ThoughtID: thought.ID})
			require.NoError(t, err)
			return out
		}},
	}
	for _, tc := range cases {
		t.Run(tc.from, func(t *testing.T) {
			out := tc.run(t)
			var fb OfflineFallback
			var text string
			switch v := out.(type) {
			case map[string]any:
				f, ok := v["fallback"].(OfflineFallback)
				require.True(t, ok, "degraded %s result must carry a fallback object, got %T", tc.from, v["fallback"])
				fb = f
				if s, ok := v["output"].(string); ok && s != "" {
					text = s
				} else if s, ok := v["notice"].(string); ok {
					text = s
				}
			case CanvasQueueOut:
				require.NotNil(t, v.Fallback, "degraded %s result must carry a fallback object", tc.from)
				fb = *v.Fallback
				text = v.Notice
			default:
				t.Fatalf("degraded %s result is %T, want map or CanvasQueueOut", tc.from, out)
			}
			assert.True(t, strings.HasPrefix(fb.From, strings.Split(tc.from, "-")[0]),
				"fallback.from %q must name the host action for %s", fb.From, tc.from)
			assert.NotEmpty(t, fb.To, "fallback.to must say what ran instead")
			assert.True(t, strings.HasPrefix(fb.Reason, "host offline:"),
				"fallback.reason %q must start with \"host offline:\"", fb.Reason)
			assert.True(t, strings.HasPrefix(text, "Host offline: "),
				"degraded %s text %q must start with \"Host offline: \"", tc.from, text)
		})
	}
}

func TestQueueProcessHostOfflineNeedsBoard(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MCP_AGENT", "1")
	t.Setenv("FABRIK_HOST_TOKEN", "")

	_, err := CanvasQueue(context.Background(), canvasQueueIn{Action: "process"})
	require.Error(t, err)
}
