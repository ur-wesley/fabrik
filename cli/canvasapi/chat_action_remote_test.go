package canvasapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// setupChatActionRemoteRepo builds a disposable bare remote plus a board repo
// cloned from it (tracking origin/main with an upstream), and a chat session on
// that repository.
func setupChatActionRemoteRepo(t *testing.T, accessMode string) (boardID, sessionID, repo, remote string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	globalCfg := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(globalCfg, nil, 0o600))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", globalCfg)
	ctx := background()
	remote = filepath.Join(t.TempDir(), "remote.git")
	gitForTest(t, filepath.Dir(remote), "init", "--bare", "-b", "main", remote)

	repo = t.TempDir()
	gitForTest(t, repo, "init", "-b", "main")
	gitForTest(t, repo, "config", "user.email", "test@example.com")
	gitForTest(t, repo, "config", "user.name", "Test")
	gitForTest(t, repo, "config", "core.autocrlf", "false")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "init")
	gitForTest(t, repo, "remote", "add", "origin", remote)
	gitForTest(t, repo, "push", "-u", "origin", "main")

	project, err := canvasstore.CreateProject(ctx, "ChatActionRemote", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "m", `{}`,
		canvasstore.CreateACPSessionOptions{AccessMode: accessMode, Agent: "general"})
	require.NoError(t, err)
	return board.ID, sess.ID, repo, remote
}

// cloneRemoteForTest clones the bare remote into a second working copy that
// can push a remote change.
func cloneRemoteForTest(t *testing.T, remote string) string {
	t.Helper()
	dest := filepath.Join(t.TempDir(), "clone")
	gitForTest(t, filepath.Dir(dest), "clone", remote, dest)
	gitForTest(t, dest, "config", "user.email", "test@example.com")
	gitForTest(t, dest, "config", "user.name", "Test")
	gitForTest(t, dest, "config", "core.autocrlf", "false")
	return dest
}

// commitAndPushRemote writes one file in clone and pushes the commit to main.
func commitAndPushRemote(t *testing.T, clone, file, content, message string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(clone, file), []byte(content), 0o644))
	gitForTest(t, clone, "add", "-A")
	gitForTest(t, clone, "commit", "-m", message)
	gitForTest(t, clone, "push", "origin", "main")
}

// chatSystemMessages returns the stored system notice bodies of a session.
func chatSystemMessages(t *testing.T, sessionID string) []string {
	t.Helper()
	msgs, err := canvasstore.ListChatMessages(background(), sessionID)
	require.NoError(t, err)
	var out []string
	for _, msg := range msgs {
		if msg.Role == "system" {
			out = append(out, msg.Body)
		}
	}
	return out
}

func countSystemNotices(notices []string, needle string) int {
	n := 0
	for _, body := range notices {
		if strings.Contains(body, needle) {
			n++
		}
	}
	return n
}

// TestHostShipChatActionPullFastForwardAndReplay covers a fast-forward pull
// against a real bare remote: it brings the remote commit in, records one
// system notice, and replays idempotently on retry without pulling twice.
func TestHostShipChatActionPullFastForwardAndReplay(t *testing.T) {
	boardID, sessionID, repo, remote := setupChatActionRemoteRepo(t, "full")
	clone := cloneRemoteForTest(t, remote)
	commitAndPushRemote(t, clone, "remote.txt", "remote\n", "feat: remote change")

	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-pull", "Pls git pull", true)
	payload := map[string]any{
		"turn_id": "turn-pull", "operation": "git_pull", "evidence": "git pull",
	}

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", payload)
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	require.Equal(t, true, decoded["ok"], "pull should succeed: %v", decoded)
	result, ok := decoded["result"].(map[string]any)
	require.True(t, ok, "expected a pull result, got %v", decoded["result"])
	assert.Equal(t, "main", result["branch"])
	assert.Equal(t, "origin/main", result["upstream"])
	assert.Equal(t, true, result["updated"])

	content, err := os.ReadFile(filepath.Join(repo, "remote.txt"))
	require.NoError(t, err)
	assert.Equal(t, "remote\n", string(content))
	head := gitProbe(context.Background(), repo, "rev-parse", "HEAD")
	remoteHead := gitProbe(context.Background(), remote, "rev-parse", "refs/heads/main")
	assert.Equal(t, remoteHead, head)

	notices := chatSystemMessages(t, sessionID)
	require.Equal(t, 1, countSystemNotices(notices, "Pulled 1 commit(s) on main"))

	status, second := postHostAction(t, c, token, "/v1/ship", "chat_action", payload)
	require.Equal(t, http.StatusOK, status, "decoded: %v", second)
	assert.Equal(t, true, second["replayed"])
	assert.Equal(t, head, gitProbe(context.Background(), repo, "rev-parse", "HEAD"))
	assert.Equal(t, 1, countSystemNotices(chatSystemMessages(t, sessionID), "Pulled 1 commit(s) on main"),
		"a replay must not record a second pull notice")
}

// TestHostShipChatActionPullDivergedReturnsStructuredFailure checks a diverged
// branch: the host answers 200 with ok:false and kind "diverged", leaving HEAD
// untouched and recording a failure notice.
func TestHostShipChatActionPullDivergedReturnsStructuredFailure(t *testing.T) {
	boardID, sessionID, repo, remote := setupChatActionRemoteRepo(t, "full")
	clone := cloneRemoteForTest(t, remote)
	commitAndPushRemote(t, clone, "remote.txt", "remote\n", "feat: remote change")

	require.NoError(t, os.WriteFile(filepath.Join(repo, "local.txt"), []byte("local\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "feat: local change")
	headBefore := gitProbe(context.Background(), repo, "rev-parse", "HEAD")

	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-diverge", "Pls git pull", true)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-diverge", "operation": "git_pull", "evidence": "git pull",
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	assert.Equal(t, false, decoded["ok"])
	assert.Equal(t, "diverged", decoded["kind"])
	assert.Contains(t, errorField(t, decoded), "cannot fast-forward")
	assert.Equal(t, headBefore, gitProbe(context.Background(), repo, "rev-parse", "HEAD"))
}

// TestHostShipChatActionFetchReportsStatus covers git_fetch: it updates the
// remote-tracking refs, reports ahead/behind and leaves the working tree and
// local branch untouched.
func TestHostShipChatActionFetchReportsStatus(t *testing.T) {
	boardID, sessionID, repo, remote := setupChatActionRemoteRepo(t, "full")
	clone := cloneRemoteForTest(t, remote)
	commitAndPushRemote(t, clone, "remote.txt", "remote\n", "feat: remote change")
	headBefore := gitProbe(context.Background(), repo, "rev-parse", "HEAD")

	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-fetch", "git fetch origin", true)
	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-fetch", "operation": "git_fetch", "evidence": "git fetch", "remote": "origin",
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	require.Equal(t, true, decoded["ok"], "fetch decoded: %v", decoded)
	result, ok := decoded["result"].(map[string]any)
	require.True(t, ok, "expected a fetch result, got %v", decoded["result"])
	assert.Equal(t, "origin", result["remote"])
	assert.EqualValues(t, 1, result["behind"])
	assert.Equal(t, headBefore, gitProbe(context.Background(), repo, "rev-parse", "HEAD"),
		"fetch must not move the local branch")
	_, statErr := os.Stat(filepath.Join(repo, "remote.txt"))
	assert.True(t, os.IsNotExist(statErr), "fetch must not modify the working tree")
	require.Equal(t, 1, countSystemNotices(chatSystemMessages(t, sessionID),
		"Fetched remote-tracking refs for main (origin/main): 0 ahead, 1 behind."))
}

// TestHostShipChatActionPushAndReplay covers an explicit push: the local commit
// reaches the bare remote, a notice is recorded, and a retry replays.
func TestHostShipChatActionPushAndReplay(t *testing.T) {
	boardID, sessionID, repo, remote := setupChatActionRemoteRepo(t, "full")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "feat: local commit")

	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-push", "Please push", true)
	payload := map[string]any{
		"turn_id": "turn-push", "operation": "git_push", "evidence": "push",
	}

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", payload)
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	require.Equal(t, true, decoded["ok"], "push should succeed: %v", decoded)
	head := gitProbe(context.Background(), repo, "rev-parse", "HEAD")
	remoteHead := gitProbe(context.Background(), remote, "rev-parse", "refs/heads/main")
	assert.Equal(t, head, remoteHead, "the commit must reach the bare remote")

	notices := chatSystemMessages(t, sessionID)
	require.Equal(t, 1, countSystemNotices(notices, "Pushed main to origin/main"))

	status, second := postHostAction(t, c, token, "/v1/ship", "chat_action", payload)
	require.Equal(t, http.StatusOK, status, "decoded: %v", second)
	assert.Equal(t, true, second["replayed"])
	assert.Equal(t, 1, countSystemNotices(chatSystemMessages(t, sessionID), "Pushed main to origin/main"))
}

// TestHostShipChatActionPushRefusedWithoutExplicitRequest checks the intent
// gate: a commit-only message never authorizes a push, and the remote stays
// unchanged.
func TestHostShipChatActionPushRefusedWithoutExplicitRequest(t *testing.T) {
	boardID, sessionID, repo, remote := setupChatActionRemoteRepo(t, "full")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "feat: local commit")
	remoteBefore := gitProbe(context.Background(), remote, "rev-parse", "refs/heads/main")

	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	for _, tc := range []struct {
		turnID   string
		message  string
		evidence string
	}{
		{turnID: "turn-commit-only", message: "Commit everything", evidence: "Commit everything"},
		{turnID: "turn-no-push", message: "Commit but don't push", evidence: "push"},
	} {
		beginChatActionTurn(t, sessionID, tc.turnID, tc.message, true)
		status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
			"turn_id": tc.turnID, "operation": "git_push", "evidence": tc.evidence,
		})
		require.Equal(t, http.StatusForbidden, status, "%s decoded: %v", tc.message, decoded)
		assert.Contains(t, errorField(t, decoded), "git_push")
		assert.Equal(t, remoteBefore, gitProbe(context.Background(), remote, "rev-parse", "refs/heads/main"),
			"%s must not push", tc.message)
	}
}

// TestHostShipChatActionCompoundInspectCommitPush covers one compound turn:
// inspect, grouped commit and push all succeed in the same live turn.
func TestHostShipChatActionCompoundInspectCommitPush(t *testing.T) {
	boardID, sessionID, repo, remote := setupChatActionRemoteRepo(t, "full")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a2\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b\n"), 0o644))

	const message = "Git commit every change grouped logically and push"
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-compound", message, true)

	status, inspected := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-compound", "operation": "git_inspect",
	})
	require.Equal(t, http.StatusOK, status, "inspect decoded: %v", inspected)
	snap, ok := inspected["snapshot"].(map[string]any)
	require.True(t, ok, "expected a snapshot, got %v", inspected["snapshot"])
	snapshotID, _ := snap["id"].(string)
	require.NotEmpty(t, snapshotID)
	ids := chatActionSnapshotIDs(t, snap)
	require.Contains(t, ids, "a.txt")
	require.Contains(t, ids, "b.txt")

	status, committed := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-compound", "operation": "git_commit", "snapshot_id": snapshotID,
		"evidence": message,
		"groups": []map[string]any{
			{"subject": "feat: change a", "ids": []string{ids["a.txt"]}},
			{"subject": "feat: add b", "ids": []string{ids["b.txt"]}},
		},
	})
	require.Equal(t, http.StatusOK, status, "commit decoded: %v", committed)
	require.Equal(t, true, committed["ok"], "commit decoded: %v", committed)

	status, pushed := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-compound", "operation": "git_push", "evidence": message,
	})
	require.Equal(t, http.StatusOK, status, "push decoded: %v", pushed)
	require.Equal(t, true, pushed["ok"], "push decoded: %v", pushed)

	head := gitProbe(context.Background(), repo, "rev-parse", "HEAD")
	remoteHead := gitProbe(context.Background(), remote, "rev-parse", "refs/heads/main")
	assert.Equal(t, head, remoteHead, "the compound turn must push the new commits")
	assert.Equal(t, "3", strings.TrimSpace(gitProbe(context.Background(), repo, "rev-list", "--count", "HEAD")))
}

// TestHostShipChatActionRemoteGitDeniedWithoutGitScope checks gitWrite=false
// refuses every remote-Git operation with the missing-grant error.
func TestHostShipChatActionRemoteGitDeniedWithoutGitScope(t *testing.T) {
	boardID, sessionID, _, _ := setupChatActionRemoteRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-nogrant", "git fetch, git pull and git push", false)

	for _, tc := range []struct {
		op       string
		evidence string
	}{
		{op: "git_fetch", evidence: "git fetch"},
		{op: "git_pull", evidence: "git pull"},
		{op: "git_push", evidence: "git push"},
	} {
		status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
			"turn_id": "turn-nogrant", "operation": tc.op, "evidence": tc.evidence,
		})
		require.Equal(t, http.StatusForbidden, status, "%s decoded: %v", tc.op, decoded)
		assert.Contains(t, errorField(t, decoded), "Git writes are disabled")
	}
}

// TestHostShipChatActionRemoteGitDeniedInReadOnly checks a read-only session
// refuses every remote-Git operation.
func TestHostShipChatActionRemoteGitDeniedInReadOnly(t *testing.T) {
	boardID, sessionID, _, _ := setupChatActionRemoteRepo(t, "read-only")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-ro", "git fetch, git pull and git push", true)

	for _, tc := range []struct {
		op       string
		evidence string
	}{
		{op: "git_fetch", evidence: "git fetch"},
		{op: "git_pull", evidence: "git pull"},
		{op: "git_push", evidence: "git push"},
	} {
		status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
			"turn_id": "turn-ro", "operation": tc.op, "evidence": tc.evidence,
		})
		require.Equal(t, http.StatusForbidden, status, "%s decoded: %v", tc.op, decoded)
		assert.Contains(t, errorField(t, decoded), "read-only")
	}
}

// TestHostShipChatActionPullNeverWidensIntoImplement checks the quoted words
// of a pull request cannot become an implement operation.
func TestHostShipChatActionPullNeverWidensIntoImplement(t *testing.T) {
	t.Parallel()
	caller := chatActionTestCaller()
	caller.Message = "Pls git pull"
	err := requireChatActionEvidence(caller, chatActionRequest{
		Operation: chatActionImplement, Evidence: "Pls git pull",
	})
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, chatActionRefusalStatus(t, err))
}

// chatActionAsyncResult is one asynchronous host post result.
type chatActionAsyncResult struct {
	err     error
	decoded map[string]any
	status  int
}

// postChatActionAsync posts one chat_action in the background so an Ask-mode
// approval prompt can be answered while the request waits.
func postChatActionAsync(
	c *hostipc.Client, token string, payload map[string]any,
) <-chan chatActionAsyncResult {
	payload["action"] = "chat_action"
	raw, err := json.Marshal(payload)
	done := make(chan chatActionAsyncResult, 1)
	go func() {
		if err != nil {
			done <- chatActionAsyncResult{err: err}
			return
		}
		body, status, perr := c.WithToken(token).Post(context.Background(), "/v1/ship", raw)
		var decoded map[string]any
		if perr == nil {
			perr = json.Unmarshal(body, &decoded)
		}
		done <- chatActionAsyncResult{status: status, decoded: decoded, err: perr}
	}()
	return done
}

// waitForwardedPermission waits for the next pending permission prompt.
func waitForwardedPermission(t *testing.T, bridge *PromptBridge, boardID, sessionID string) ForwardedPrompt {
	t.Helper()
	var pending ForwardedPrompt
	require.Eventually(t, func() bool {
		list := bridge.ListForwardedPrompts(boardID, sessionID)
		if len(list) == 0 {
			return false
		}
		pending = list[0]
		return true
	}, 5*time.Second, 10*time.Millisecond)
	return pending
}

// TestHostShipChatActionAskApprovalPull covers Ask-mode approval for git_pull:
// the prompt shows the fast-forward command, "once" executes, "reject" refuses.
func TestHostShipChatActionAskApprovalPull(t *testing.T) {
	boardID, sessionID, repo, remote := setupChatActionRemoteRepo(t, "ask")
	clone := cloneRemoteForTest(t, remote)
	commitAndPushRemote(t, clone, "remote.txt", "remote\n", "feat: remote change")

	prev := GetPromptBridge()
	bridge := NewPromptBridge(nil, 5*time.Second)
	SetPromptBridge(bridge)
	t.Cleanup(func() { SetPromptBridge(prev) })

	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	beginChatActionTurn(t, sessionID, "turn-pull-ask", "Pls git pull", true)
	done := postChatActionAsync(c, token, map[string]any{
		"turn_id": "turn-pull-ask", "operation": "git_pull", "evidence": "git pull",
	})
	pending := waitForwardedPermission(t, bridge, boardID, sessionID)
	require.NotNil(t, pending.Permission)
	assert.Equal(t, "git_pull", pending.Permission.Action)
	assert.Equal(t, "git pull --ff-only", pending.Permission.Command)
	assert.Contains(t, pending.Permission.Message, "Fast-forward current branch from upstream: git pull --ff-only")
	require.NoError(t, ReplyForwardedPermissionByOrigin(boardID, sessionID, pending.RequestID, "once"))
	res := <-done
	require.NoError(t, res.err)
	require.Equal(t, http.StatusOK, res.status, "decoded: %v", res.decoded)
	assert.Equal(t, true, res.decoded["ok"])

	// A second pull is rejected by the user: the new remote commit stays out.
	commitAndPushRemote(t, clone, "remote2.txt", "remote2\n", "feat: second remote change")
	headBefore := gitProbe(context.Background(), repo, "rev-parse", "HEAD")
	beginChatActionTurn(t, sessionID, "turn-pull-reject", "Pls git pull", true)
	done = postChatActionAsync(c, token, map[string]any{
		"turn_id": "turn-pull-reject", "operation": "git_pull", "evidence": "git pull",
	})
	pending = waitForwardedPermission(t, bridge, boardID, sessionID)
	assert.Equal(t, "git_pull", pending.Permission.Action)
	require.NoError(t, ReplyForwardedPermissionByOrigin(boardID, sessionID, pending.RequestID, "reject"))
	res = <-done
	require.NoError(t, res.err)
	require.Equal(t, http.StatusForbidden, res.status, "decoded: %v", res.decoded)
	assert.Contains(t, errorField(t, res.decoded), "did not approve")
	assert.Equal(t, headBefore, gitProbe(context.Background(), repo, "rev-parse", "HEAD"))
}

// TestHostShipChatActionAskApprovalPush covers Ask-mode approval for git_push:
// the prompt names the no-force push, "once" executes, "reject" refuses.
func TestHostShipChatActionAskApprovalPush(t *testing.T) {
	boardID, sessionID, repo, remote := setupChatActionRemoteRepo(t, "ask")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "feat: local commit")

	prev := GetPromptBridge()
	bridge := NewPromptBridge(nil, 5*time.Second)
	SetPromptBridge(bridge)
	t.Cleanup(func() { SetPromptBridge(prev) })

	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	beginChatActionTurn(t, sessionID, "turn-push-ask", "Push it", true)
	done := postChatActionAsync(c, token, map[string]any{
		"turn_id": "turn-push-ask", "operation": "git_push", "evidence": "Push it",
	})
	pending := waitForwardedPermission(t, bridge, boardID, sessionID)
	require.NotNil(t, pending.Permission)
	assert.Equal(t, "git_push", pending.Permission.Action)
	assert.Equal(t, "git push", pending.Permission.Command)
	assert.Contains(t, pending.Permission.Message, "Push current branch to remote (no force-push): git push")
	require.NoError(t, ReplyForwardedPermissionByOrigin(boardID, sessionID, pending.RequestID, "once"))
	res := <-done
	require.NoError(t, res.err)
	require.Equal(t, http.StatusOK, res.status, "decoded: %v", res.decoded)
	assert.Equal(t, true, res.decoded["ok"])
	head := gitProbe(context.Background(), repo, "rev-parse", "HEAD")
	assert.Equal(t, head, gitProbe(context.Background(), remote, "rev-parse", "refs/heads/main"))

	// A second local commit is rejected by the user and never reaches the remote.
	require.NoError(t, os.WriteFile(filepath.Join(repo, "c.txt"), []byte("c\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "feat: second local commit")
	localHead := gitProbe(context.Background(), repo, "rev-parse", "HEAD")
	beginChatActionTurn(t, sessionID, "turn-push-reject", "Push it", true)
	done = postChatActionAsync(c, token, map[string]any{
		"turn_id": "turn-push-reject", "operation": "git_push", "evidence": "Push it",
	})
	pending = waitForwardedPermission(t, bridge, boardID, sessionID)
	assert.Equal(t, "git_push", pending.Permission.Action)
	require.NoError(t, ReplyForwardedPermissionByOrigin(boardID, sessionID, pending.RequestID, "reject"))
	res = <-done
	require.NoError(t, res.err)
	require.Equal(t, http.StatusForbidden, res.status, "decoded: %v", res.decoded)
	assert.Contains(t, errorField(t, res.decoded), "did not approve")
	assert.Equal(t, head, gitProbe(context.Background(), remote, "rev-parse", "refs/heads/main"),
		"the rejected push must not reach the remote")
	assert.NotEqual(t, localHead, head)
}
