package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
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
)

// The user request from the chat-action regression. Tests quote it verbatim so
// the evidence check exercises real user words.
const commitEverythingMessage = "git commit everything grouped logically and by change with a short concise conventional message."

// chatActionRefusalStatus returns the HTTP status of a chat action refusal.
func chatActionRefusalStatus(t *testing.T, err error) int {
	t.Helper()
	var refusal *chatActionRefusal
	require.True(t, errors.As(err, &refusal), "expected a chat action refusal, got %v", err)
	return refusal.Status
}

// chatActionTestCaller is a full-access code agent with an allowed live turn,
// the shape a validated chat action has before the per-operation checks.
func chatActionTestCaller() chatActionCaller {
	return chatActionCaller{
		Sess:     canvasstore.ACPSession{ID: "cas-1", Agent: "general", AccessMode: "full"},
		Board:    canvasstore.Board{ID: "board-1"},
		Dir:      "checkout",
		Mode:     "tools",
		Active:   true,
		GitWrite: true,
		Access:   canvasstore.AccessModeFull,
		Message:  commitEverythingMessage,
	}
}

// setupChatActionRepo builds a disposable git repository with one committed
// file and two modified files, plus a full-access chat session on it.
func setupChatActionRepo(t *testing.T, accessMode string) (boardID, sessionID string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)
	ctx := background()
	repo := t.TempDir()
	gitForTest(t, repo, "init", "-b", "main")
	gitForTest(t, repo, "config", "user.email", "test@example.com")
	gitForTest(t, repo, "config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "init")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a2\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b2\n"), 0o644))
	project, err := canvasstore.CreateProject(ctx, "ChatAction", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "Board")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, board.ID, "opencode", "m", `{}`,
		canvasstore.CreateACPSessionOptions{AccessMode: accessMode, Agent: "general"})
	require.NoError(t, err)
	return board.ID, sess.ID
}

// beginChatActionTurn grants one live agent-led turn for a session: the stored
// policy is 'tools', the user message is the latest one and Git write scope is
// the store's grant.
func beginChatActionTurn(t *testing.T, sessionID, turnID, message string, gitWrite bool) string {
	t.Helper()
	ctx := background()
	msg, err := canvasstore.AppendChatMessage(ctx, sessionID, "user", message, "", "")
	require.NoError(t, err)
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sessionID, turnID, msg.ID, "tools"))
	require.NoError(t, canvasstore.BeginAgentTurn(ctx, sessionID, turnID, msg.ID, gitWrite))
	t.Cleanup(func() { _ = canvasstore.EndChatPolicy(background(), sessionID, turnID) })
	return msg.ID
}

func TestParseChatActionRequest(t *testing.T) {
	t.Parallel()
	req, err := parseChatActionRequest(hostDispatchRequest{TurnID: "turn-1", Operation: "git_inspect"})
	require.NoError(t, err)
	assert.Equal(t, chatActionGitInspect, req.Operation)
	assert.Equal(t, "turn-1", req.TurnID)

	for _, tc := range []struct {
		name string
		in   hostDispatchRequest
		want string
	}{
		{name: "unknown operation", in: hostDispatchRequest{TurnID: "t", Operation: "git_ship"}, want: "invalid chat action operation"},
		{name: "missing turn", in: hostDispatchRequest{Operation: "git_inspect"}, want: "turn_id is required"},
		{name: "commit without snapshot", in: hostDispatchRequest{TurnID: "t", Operation: "git_commit",
			Groups: []chatActionGroup{{Subject: "feat: a", IDs: []string{"a.txt"}}}}, want: "snapshot_id is required"},
		{name: "commit without groups", in: hostDispatchRequest{TurnID: "t", Operation: "git_commit",
			SnapshotID: "s1"}, want: "at least one group"},
		{name: "blank subject", in: hostDispatchRequest{TurnID: "t", Operation: "git_commit",
			SnapshotID: "s1", Groups: []chatActionGroup{{IDs: []string{"a.txt"}}}}, want: "needs a commit subject"},
		{name: "multi-line subject", in: hostDispatchRequest{TurnID: "t", Operation: "git_commit",
			SnapshotID: "s1", Groups: []chatActionGroup{{Subject: "feat: a\nbody", IDs: []string{"a.txt"}}}},
			want: "must be a single line"},
		{name: "blank id", in: hostDispatchRequest{TurnID: "t", Operation: "git_commit",
			SnapshotID: "s1", Groups: []chatActionGroup{{Subject: "feat: a", IDs: []string{" "}}}},
			want: "blank change id"},
		{name: "duplicate assignment", in: hostDispatchRequest{TurnID: "t", Operation: "git_commit",
			SnapshotID: "s1", Groups: []chatActionGroup{
				{Subject: "feat: a", IDs: []string{"a.txt"}},
				{Subject: "test: b", IDs: []string{"a.txt"}},
			}}, want: "more than one group"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseChatActionRequest(tc.in)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}
}

func TestChatActionKeyIsCanonical(t *testing.T) {
	t.Parallel()
	base := chatActionRequest{
		TurnID: "turn-1", Operation: chatActionGitCommit, Evidence: "commit everything",
		SnapshotID: "snap-1", Groups: []chatActionGroup{
			{Subject: "feat: a", IDs: []string{"a.txt"}},
			{Subject: "test: b", IDs: []string{"a_test.go"}},
		},
	}
	key := chatActionKey(base)
	require.NotEmpty(t, key)

	// Whitespace is normalized before the digest, so a retried request with
	// padded fields replays instead of running twice.
	padded := parseNormalized(t, hostDispatchRequest{
		TurnID: " turn-1 ", Operation: "git_commit", Evidence: " commit everything ",
		SnapshotID: "snap-1", Groups: []chatActionGroup{
			{Subject: " feat: a ", IDs: []string{" a.txt "}},
			{Subject: "test: b", IDs: []string{"a_test.go"}},
		},
	})
	assert.Equal(t, key, chatActionKey(padded))

	// Commit order is part of the request: a reordered grouping is a different
	// action, not a replay.
	reordered := base
	reordered.Groups = []chatActionGroup{base.Groups[1], base.Groups[0]}
	assert.NotEqual(t, key, chatActionKey(reordered))

	otherSnap := base
	otherSnap.SnapshotID = "snap-2"
	assert.NotEqual(t, key, chatActionKey(otherSnap))
	otherEvidence := base
	otherEvidence.Evidence = "commit these changes separately"
	assert.NotEqual(t, key, chatActionKey(otherEvidence))
}

// parseNormalized parses a valid request, failing the test otherwise.
func parseNormalized(t *testing.T, in hostDispatchRequest) chatActionRequest {
	t.Helper()
	req, err := parseChatActionRequest(in)
	require.NoError(t, err)
	return req
}

func TestChatActionApprovalShowsConcreteGroups(t *testing.T) {
	t.Parallel()
	req := chatActionRequest{
		TurnID: "turn-1", Operation: chatActionGitCommit, SnapshotID: "snap-1",
		Groups: []chatActionGroup{
			{Subject: "feat: add the composer banner", IDs: []string{"a.tsx"}},
			{Subject: "test: cover the banner", IDs: []string{"a.test.tsx"}},
		},
	}
	command := chatActionApprovalCommand(req)
	assert.Contains(t, command, `git commit -m "feat: add the composer banner"`)
	assert.Contains(t, command, `git commit -m "test: cover the banner"`)

	message := chatActionApprovalMessage(req)
	assert.Contains(t, message, "2 local commit(s)")
	assert.Contains(t, message, "a.tsx")
	assert.Contains(t, message, "a.test.tsx")
	assert.Contains(t, message, "no push")

	build := chatActionRequest{Operation: chatActionLocalBuild, Target: "web"}
	assert.Contains(t, chatActionApprovalCommand(build), "web")

	fetch := chatActionRequest{Operation: chatActionGitFetch}
	assert.Equal(t, "git fetch --prune", chatActionApprovalCommand(fetch))
	assert.Contains(t, chatActionApprovalMessage(fetch), "Fetch remote-tracking refs")
	fetchRemote := fetch
	fetchRemote.Remote = "origin"
	assert.Equal(t, "git fetch --prune origin", chatActionApprovalCommand(fetchRemote))

	pull := chatActionRequest{Operation: chatActionGitPull}
	assert.Equal(t, "git pull --ff-only", chatActionApprovalCommand(pull))
	assert.Contains(t, chatActionApprovalMessage(pull), "Fast-forward current branch from upstream: git pull --ff-only")

	push := chatActionRequest{Operation: chatActionGitPush}
	assert.Equal(t, "git push", chatActionApprovalCommand(push))
	assert.Contains(t, chatActionApprovalMessage(push), "Push current branch to remote (no force-push): git push")
	pushUpstream := push
	pushUpstream.SetUpstream = true
	assert.Equal(t, "git push --set-upstream", chatActionApprovalCommand(pushUpstream))
}

func TestRequireChatActionCeiling(t *testing.T) {
	t.Parallel()
	full := chatActionTestCaller()
	require.NoError(t, requireChatActionCeiling(full, chatActionRequest{Operation: chatActionGitInspect}))
	require.NoError(t, requireChatActionCeiling(full, chatActionRequest{Operation: chatActionGitCommit}))
	require.NoError(t, requireChatActionCeiling(full, chatActionRequest{Operation: chatActionGitFetch}))
	require.NoError(t, requireChatActionCeiling(full, chatActionRequest{Operation: chatActionGitPull}))
	require.NoError(t, requireChatActionCeiling(full, chatActionRequest{Operation: chatActionGitPush}))
	require.NoError(t, requireChatActionCeiling(full, chatActionRequest{Operation: chatActionLocalBuild}))
	require.NoError(t, requireChatActionCeiling(full, chatActionRequest{Operation: chatActionImplement}))

	readOnly := full
	readOnly.Access = canvasstore.AccessModeReadOnly
	err := requireChatActionCeiling(readOnly, chatActionRequest{Operation: chatActionGitCommit})
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, chatActionRefusalStatus(t, err))
	assert.Contains(t, err.Error(), "read-only")
	require.NoError(t, requireChatActionCeiling(readOnly, chatActionRequest{Operation: chatActionGitInspect}))

	noGitWrite := full
	noGitWrite.GitWrite = false
	for _, op := range []string{chatActionGitCommit, chatActionGitFetch, chatActionGitPull, chatActionGitPush} {
		err = requireChatActionCeiling(noGitWrite, chatActionRequest{Operation: op})
		require.Error(t, err, op)
		assert.Equal(t, http.StatusForbidden, chatActionRefusalStatus(t, err), op)
		assert.Contains(t, err.Error(), "Git writes are disabled", op)
	}

	discuss := full
	discuss.Sess.Agent = "discuss"
	for _, op := range []string{chatActionGitCommit, chatActionGitFetch, chatActionGitPull, chatActionGitPush, chatActionImplement, chatActionLocalBuild} {
		err = requireChatActionCeiling(discuss, chatActionRequest{Operation: op})
		assert.Equal(t, http.StatusForbidden, chatActionRefusalStatus(t, err), op)
	}

	// A verify agent may run a build but never writes Git.
	verify := full
	verify.Sess.Agent = "tester"
	require.NoError(t, requireChatActionCeiling(verify, chatActionRequest{Operation: chatActionLocalBuild}))
	err = requireChatActionCeiling(verify, chatActionRequest{Operation: chatActionGitCommit})
	assert.Equal(t, http.StatusForbidden, chatActionRefusalStatus(t, err))
}

func TestRequireChatActionEvidence(t *testing.T) {
	t.Parallel()
	caller := chatActionTestCaller()
	commit := chatActionRequest{Operation: chatActionGitCommit}

	require.NoError(t, requireChatActionEvidence(caller, chatActionRequest{Operation: chatActionGitInspect}))

	err := requireChatActionEvidence(caller, commit)
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, chatActionRefusalStatus(t, err))
	assert.Contains(t, err.Error(), "exact words")

	paraphrased := commit
	paraphrased.Evidence = "commit everything into logical groups"
	err = requireChatActionEvidence(caller, paraphrased)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not an exact quote")

	// The user's own words authorize the requested operation.
	exact := commit
	exact.Evidence = commitEverythingMessage
	require.NoError(t, requireChatActionEvidence(caller, exact))

	// A fragment is enough when the message really asks for it.
	fragmentCaller := caller
	fragmentCaller.Message = "Commit these changes separately."
	fragment := commit
	fragment.Evidence = "Commit these changes"
	require.NoError(t, requireChatActionEvidence(fragmentCaller, fragment))

	// A feasibility question never authorizes a build, even when the quoted
	// fragment is an exact substring of it.
	questionCaller := caller
	questionCaller.Message = "i want to have a test build from the flutter code to the web, would it be possible?"
	err = requireChatActionEvidence(questionCaller, chatActionRequest{
		Operation: chatActionLocalBuild, Target: "web",
		Evidence: "test build from the flutter code to the web",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not authorize")
}

func TestChatActionRepoDirStopsOnMissingWorktree(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "gone")
	dir, err := chatActionRepoDir(background(),
		canvasstore.ACPSession{WorktreePath: missing}, canvasstore.Board{ID: "board-1"})
	require.Error(t, err)
	assert.Empty(t, dir)
	assert.Equal(t, http.StatusConflict, chatActionRefusalStatus(t, err))
	assert.Contains(t, err.Error(), "refusing to fall back")
}

func TestChatActionRepoDirUsesPinnedWorktree(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	dir, err := chatActionRepoDir(background(),
		canvasstore.ACPSession{WorktreePath: wt}, canvasstore.Board{ID: "board-1"})
	require.NoError(t, err)
	assert.Equal(t, wt, dir)
}

func TestChatActionRepoDirNeedsRepository(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	sess, err := canvasstore.GetACPSession(background(), sessionID)
	require.NoError(t, err)
	board, err := canvasstore.GetBoard(background(), boardID)
	require.NoError(t, err)
	dir, err := chatActionRepoDir(background(), sess, board)
	require.Error(t, err)
	assert.Empty(t, dir)
	assert.Equal(t, http.StatusBadRequest, chatActionRefusalStatus(t, err))
	assert.Contains(t, err.Error(), "link a repository")
}

func TestChatImplementationConsumeIsOneShot(t *testing.T) {
	t.Parallel()
	clearChatImplementation("cas-impl", "")
	registerChatImplementation("cas-impl", "turn-1")
	registerChatImplementation("cas-impl", "turn-1")

	assert.False(t, consumeChatImplementation("cas-impl", "turn-2"), "another turn never consumes it")
	assert.True(t, consumeChatImplementation("cas-impl", "turn-1"))
	assert.False(t, consumeChatImplementation("cas-impl", "turn-1"), "a duplicate pass must not resume twice")
	assert.False(t, consumeChatImplementation("cas-nope", "turn-1"))
	assert.False(t, consumeChatImplementation("", "turn-1"))
}

func TestChatImplementationCancellationDropsRequest(t *testing.T) {
	t.Parallel()
	registerChatImplementation("cas-cancel", "turn-9")
	clearChatImplementation("cas-cancel", "turn-9")
	assert.False(t, consumeChatImplementation("cas-cancel", "turn-9"))
}

func TestChatActionSummaryReportsCommits(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Nothing to commit.", chatActionSummary(nil, nil))
}

func TestHostShipChatActionValidation(t *testing.T) {
	boardID, sessionID, _ := setupHostDispatchBoard(t, "", "")
	srv, c := startHostDispatchServer(t, nil)
	admin := srv.MintAdmin()
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, admin, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_inspect",
	})
	require.Equal(t, http.StatusForbidden, status)
	assert.Contains(t, errorField(t, decoded), "session token")

	status, decoded = postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"operation": "git_inspect",
	})
	require.Equal(t, http.StatusBadRequest, status)
	assert.Contains(t, errorField(t, decoded), "turn_id is required")

	status, decoded = postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_ship",
	})
	require.Equal(t, http.StatusBadRequest, status)
	assert.Contains(t, errorField(t, decoded), "invalid chat action operation")

	// Without a managed chat turn there is nothing to authorize, and the request
	// never falls through to the ordinary ship handlers.
	status, decoded = postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_inspect",
	})
	require.Equal(t, http.StatusConflict, status)
	assert.Contains(t, errorField(t, decoded), "managed chat policy")
	assert.NotContains(t, errorField(t, decoded), "invalid ship action")
}

func TestHostShipChatActionRejectsStaleTurn(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-live", commitEverythingMessage, true)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-stale", "operation": "git_inspect",
	})
	require.Equal(t, http.StatusConflict, status)
	assert.Contains(t, errorField(t, decoded), "no longer active")
}

func TestHostShipChatActionInspectReadTurn(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	ctx := background()
	msg, err := canvasstore.AppendChatMessage(ctx, sessionID, "user", "Show me what is staged.", "", "")
	require.NoError(t, err)
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sessionID, "turn-read", msg.ID, "read"))
	t.Cleanup(func() { _ = canvasstore.EndChatPolicy(ctx, sessionID, "turn-read") })

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-read", "operation": "git_inspect",
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	assert.Equal(t, true, decoded["ok"])
	assert.NotNil(t, decoded["snapshot"])

	// The same read turn may never write, even with exact evidence.
	status, decoded = postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-read", "operation": "git_commit", "snapshot_id": "s1",
		"evidence": "Show me what is staged.",
		"groups":   []map[string]any{{"subject": "feat: a", "ids": []string{"a.txt"}}},
	})
	require.Equal(t, http.StatusConflict, status)
	assert.Contains(t, errorField(t, decoded), "agent-led chat turn")
}

func TestHostShipChatActionCommitRequiresEvidence(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, true)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": "s1",
		"evidence": "commit everything into logical groups",
		"groups":   []map[string]any{{"subject": "feat: a", "ids": []string{"a.txt"}}},
	})
	require.Equal(t, http.StatusForbidden, status)
	assert.Contains(t, errorField(t, decoded), "not an exact quote")
}

func TestHostShipChatActionCommitReplaysWithoutDuplicate(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, true)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_inspect",
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	snap, ok := decoded["snapshot"].(map[string]any)
	require.True(t, ok, "expected a snapshot object, got %v", decoded["snapshot"])
	snapshotID, _ := snap["id"].(string)
	require.NotEmpty(t, snapshotID)

	// The agent groups the observed change ids, never invented paths.
	ids := chatActionSnapshotIDs(t, snap)
	require.Contains(t, ids, "a.txt")
	require.Contains(t, ids, "b.txt")

	payload := map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": snapshotID,
		"evidence": commitEverythingMessage,
		"groups": []map[string]any{
			{"subject": "feat: change a", "ids": []string{ids["a.txt"]}},
			{"subject": "feat: change b", "ids": []string{ids["b.txt"]}},
		},
	}
	status, first := postHostAction(t, c, token, "/v1/ship", "chat_action", payload)
	require.Equal(t, http.StatusOK, status, "decoded: %v", first)
	require.Equal(t, true, first["ok"], "commit should succeed: %v", first)
	firstCommits, ok := first["commits"].([]any)
	require.True(t, ok, "expected commits, got %v", first["commits"])
	require.Len(t, firstCommits, 2, "one commit per group: %v", firstCommits)

	// The same request replays the recorded result instead of committing again.
	status, second := postHostAction(t, c, token, "/v1/ship", "chat_action", payload)
	require.Equal(t, http.StatusOK, status, "decoded: %v", second)
	assert.Equal(t, true, second["replayed"])
	assert.Equal(t, first["commits"], second["commits"])

	// The checkout really has exactly two new commits.
	repo, _, err := shipRepoDir(background(), boardID, sessionID)
	require.NoError(t, err)
	logSubjects := gitProbe(background(), repo, "log", "--format=%s", "-n", "3")
	assert.Contains(t, logSubjects, "feat: change a")
	assert.Contains(t, logSubjects, "feat: change b")

	// A different grouping in the same turn is a competing mutation.
	status, conflict := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": snapshotID,
		"evidence": commitEverythingMessage,
		"groups":   []map[string]any{{"subject": "feat: everything", "ids": []string{ids["a.txt"], ids["b.txt"]}}},
	})
	require.Equal(t, http.StatusConflict, status)
	assert.Contains(t, errorField(t, conflict), "different request")
}

// TestHostShipChatActionStaleSnapshotDoesNotBurnSlot checks that a wrong or
// stale snapshot_id is refused before the action is claimed, so the same turn
// can re-inspect and still commit with the real snapshot id.
func TestHostShipChatActionStaleSnapshotDoesNotBurnSlot(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, true)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_inspect",
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	snap, ok := decoded["snapshot"].(map[string]any)
	require.True(t, ok, "expected a snapshot object, got %v", decoded["snapshot"])
	snapshotID, _ := snap["id"].(string)
	require.NotEmpty(t, snapshotID)
	assert.Equal(t, snapshotID, decoded["snapshot_id"], "git_inspect exposes the snapshot id at the top level")
	ids := chatActionSnapshotIDs(t, snap)

	groups := []map[string]any{
		{"subject": "feat: change a", "ids": []string{ids["a.txt"]}},
		{"subject": "feat: change b", "ids": []string{ids["b.txt"]}},
	}
	status, decoded = postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": "stale-snapshot",
		"evidence": commitEverythingMessage, "groups": groups,
	})
	require.Equal(t, http.StatusConflict, status, "decoded: %v", decoded)
	assert.Contains(t, errorField(t, decoded), "checkout changed since it was inspected")

	// The refused attempt did not consume the turn's commit slot: committing
	// with the real snapshot id still succeeds.
	status, decoded = postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": snapshotID,
		"evidence": commitEverythingMessage, "groups": groups,
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	assert.Equal(t, true, decoded["ok"], "commit should succeed after re-inspecting: %v", decoded)
	commits, ok := decoded["commits"].([]any)
	require.True(t, ok, "expected commits, got %v", decoded["commits"])
	assert.Len(t, commits, 2)
}

// TestHostShipChatActionRefusesBadProposalBeforeAnyCommit checks the host gates
// that a wrong grouping cannot pass: an explicit "commit everything" may not
// drop an observed change, and a Conventional Commit request may not land a
// loose subject. Both refusals happen before the action is claimed, so the same
// turn can still commit the corrected proposal.
func TestHostShipChatActionRefusesBadProposalBeforeAnyCommit(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, true)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_inspect",
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	snap, ok := decoded["snapshot"].(map[string]any)
	require.True(t, ok, "expected a snapshot object, got %v", decoded["snapshot"])
	snapshotID, _ := snap["id"].(string)
	require.NotEmpty(t, snapshotID)
	ids := chatActionSnapshotIDs(t, snap)

	// The groups silently leave b.txt out of an "everything" request.
	status, decoded = postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": snapshotID,
		"evidence": commitEverythingMessage,
		"groups":   []map[string]any{{"subject": "feat: change a", "ids": []string{ids["a.txt"]}}},
	})
	require.Equal(t, http.StatusBadRequest, status, "decoded: %v", decoded)
	assert.Contains(t, errorField(t, decoded), "leave out")
	assert.Contains(t, errorField(t, decoded), "b.txt")
	assert.Contains(t, errorField(t, decoded), ids["b.txt"])

	// Every change is covered, but the subject is not conventional.
	status, decoded = postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": snapshotID,
		"evidence": commitEverythingMessage,
		"groups": []map[string]any{
			{"subject": "change a", "ids": []string{ids["a.txt"]}},
			{"subject": "feat: change b", "ids": []string{ids["b.txt"]}},
		},
	})
	require.Equal(t, http.StatusBadRequest, status, "decoded: %v", decoded)
	assert.Contains(t, errorField(t, decoded), "conventional commit subject")

	// Nothing was committed and the corrected proposal still runs.
	repo, _, err := shipRepoDir(background(), boardID, sessionID)
	require.NoError(t, err)
	assert.Equal(t, "1", strings.TrimSpace(gitProbe(background(), repo, "rev-list", "--count", "HEAD")))

	status, decoded = postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": snapshotID,
		"evidence": commitEverythingMessage,
		"groups": []map[string]any{
			{"subject": "feat: change a", "ids": []string{ids["a.txt"]}},
			{"subject": "feat: change b", "ids": []string{ids["b.txt"]}},
		},
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	require.Equal(t, true, decoded["ok"], "corrected commit should succeed: %v", decoded)
	assert.Equal(t, "3", strings.TrimSpace(gitProbe(background(), repo, "rev-list", "--count", "HEAD")))
}

// TestHostShipChatActionLocalBuildGoModule runs one real isolated `go build`
// for a live turn against a disposable module, so the local_build path is
// covered end to end and never touches a real checkout.
func TestHostShipChatActionLocalBuildGoModule(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}
	boardID, sessionID := setupChatActionRepo(t, "full")
	repo, _, err := shipRepoDir(background(), boardID, sessionID)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(repo, "go.mod"),
		[]byte("module tinybuild\n\ngo 1.22\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"), 0o644))

	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-build", "run the build locally", true)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-build", "operation": "local_build", "target": "go build",
		"evidence": "run the build locally",
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	require.Equal(t, true, decoded["ok"], "build should succeed: %v", decoded)
	assert.Equal(t, repo, decoded["dir"])
}

// chatActionSnapshotIDs maps each observed path to its change id.
func chatActionSnapshotIDs(t *testing.T, snap map[string]any) map[string]string {
	t.Helper()
	out := map[string]string{}
	changes, ok := snap["changes"].([]any)
	require.True(t, ok, "expected snapshot changes, got %v", snap["changes"])
	for _, raw := range changes {
		change, ok := raw.(map[string]any)
		require.True(t, ok, "unexpected change entry %v", raw)
		path, _ := change["path"].(string)
		id, _ := change["id"].(string)
		if path != "" && id != "" {
			out[filepath.ToSlash(path)] = id
		}
	}
	return out
}

func TestHostShipChatActionDeniedWithoutGitScope(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, false)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": "s1",
		"evidence": commitEverythingMessage,
		"groups":   []map[string]any{{"subject": "feat: a", "ids": []string{"a.txt"}}},
	})
	require.Equal(t, http.StatusForbidden, status)
	assert.Contains(t, errorField(t, decoded), "Git writes are disabled")
}

func TestHostShipChatActionDeniedInReadOnly(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "read-only")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, true)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": "s1",
		"evidence": commitEverythingMessage,
		"groups":   []map[string]any{{"subject": "feat: a", "ids": []string{"a.txt"}}},
	})
	require.Equal(t, http.StatusForbidden, status)
	assert.Contains(t, errorField(t, decoded), "read-only")
}

func TestHostShipChatActionNewMessageEndsGrant(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, true)

	// A new user message makes the granted turn stale: no further write.
	_, err := canvasstore.AppendChatMessage(background(), sessionID, "user", "What changed?", "", "")
	require.NoError(t, err)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_commit", "snapshot_id": "s1",
		"evidence": commitEverythingMessage,
		"groups":   []map[string]any{{"subject": "feat: a", "ids": []string{"a.txt"}}},
	})
	require.Equal(t, http.StatusConflict, status)
	assert.Contains(t, errorField(t, decoded), "chat request changed")
}

func TestHostShipChatActionAskApprovalRejection(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "ask")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, true)

	prev := GetPromptBridge()
	bridge := NewPromptBridge(nil, 5*time.Second)
	SetPromptBridge(bridge)
	t.Cleanup(func() { SetPromptBridge(prev) })

	status, inspected := postHostAction(t, c, token, "/v1/ship", "chat_action", map[string]any{
		"turn_id": "turn-1", "operation": "git_inspect",
	})
	require.Equal(t, http.StatusOK, status, "decoded: %v", inspected)
	snap, ok := inspected["snapshot"].(map[string]any)
	require.True(t, ok, "expected a snapshot object, got %v", inspected["snapshot"])
	snapshotID, _ := snap["id"].(string)
	require.NotEmpty(t, snapshotID)
	ids := chatActionSnapshotIDs(t, snap)

	type result struct {
		decoded map[string]any
		err     error
		status  int
	}
	done := make(chan result, 1)
	payload, err := json.Marshal(map[string]any{
		"action": "chat_action", "turn_id": "turn-1", "operation": "git_commit", "snapshot_id": snapshotID,
		"evidence": commitEverythingMessage,
		"groups": []map[string]any{
			{"subject": "feat: change a", "ids": []string{ids["a.txt"]}},
			{"subject": "feat: change b", "ids": []string{ids["b.txt"]}},
		},
	})
	require.NoError(t, err)
	go func() {
		body, status, perr := c.WithToken(token).Post(context.Background(), "/v1/ship", payload)
		var decoded map[string]any
		if perr == nil {
			perr = json.Unmarshal(body, &decoded)
		}
		done <- result{status: status, decoded: decoded, err: perr}
	}()

	var pending ForwardedPrompt
	require.Eventually(t, func() bool {
		list := bridge.ListForwardedPrompts(boardID, sessionID)
		if len(list) == 0 {
			return false
		}
		pending = list[0]
		return true
	}, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, "chat_action", pending.SourceKind)
	assert.Equal(t, "permission", pending.Kind)
	require.NotNil(t, pending.Permission)
	assert.Equal(t, "git_commit", pending.Permission.Action)
	assert.Contains(t, pending.Permission.Message, "feat: change a")
	assert.Contains(t, pending.Permission.Message, ids["b.txt"])

	require.NoError(t, ReplyForwardedPermissionByOrigin(boardID, sessionID, pending.RequestID, "reject"))
	res := <-done
	require.NoError(t, res.err)
	require.Equal(t, http.StatusForbidden, res.status, "decoded: %v", res.decoded)
	assert.Contains(t, errorField(t, res.decoded), "did not approve")
}

func TestHostShipChatActionImplementRegistersContinuation(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)
	beginChatActionTurn(t, sessionID, "turn-1", "implement the approved plan", true)
	clearChatImplementation(sessionID, "")
	t.Cleanup(func() { clearChatImplementation(sessionID, "") })

	payload := map[string]any{
		"turn_id": "turn-1", "operation": "implement",
		"evidence": "implement the approved plan",
	}
	status, decoded := postHostAction(t, c, token, "/v1/ship", "chat_action", payload)
	require.Equal(t, http.StatusOK, status, "decoded: %v", decoded)
	assert.Equal(t, true, decoded["resumed"])
	assert.Contains(t, decoded["instruction"], "Stop here")

	// The continuation is consumed exactly once by the stream.
	assert.True(t, consumeChatImplementation(sessionID, "turn-1"))
	assert.False(t, consumeChatImplementation(sessionID, "turn-1"))

	// A replay is answered from the recorded result and never queues a second
	// continuation.
	status, replay := postHostAction(t, c, token, "/v1/ship", "chat_action", payload)
	require.Equal(t, http.StatusOK, status, "decoded: %v", replay)
	assert.Equal(t, true, replay["replayed"])
	assert.False(t, consumeChatImplementation(sessionID, "turn-1"))
}

func TestHostShipOrdinaryActionStillDispatches(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sessionID, boardID)

	status, decoded := postHostAction(t, c, token, "/v1/ship", "capabilities", nil)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, true, decoded["ok"])
	assert.Equal(t, "capabilities", decoded["action"])
}
