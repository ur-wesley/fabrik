package canvasapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/chatgit"
)

// beginChatActionReadTurn grants one live read turn: a bounded read policy
// without any agent-turn or Git-write grant.
func beginChatActionReadTurn(t *testing.T, sessionID, turnID, message string) string {
	t.Helper()
	ctx := background()
	msg, err := canvasstore.AppendChatMessage(ctx, sessionID, "user", message, "", "")
	require.NoError(t, err)
	require.NoError(t, canvasstore.BeginChatPolicy(ctx, sessionID, turnID, msg.ID, "read"))
	t.Cleanup(func() { _ = canvasstore.EndChatPolicy(background(), sessionID, turnID) })
	return msg.ID
}

// chatActionTestCheckout inspects the disposable checkout of a chat action repo
// and returns the snapshot, its directory and each path's change id.
func chatActionTestCheckout(t *testing.T, boardID, sessionID string) (chatgit.Snapshot, string, map[string]string) {
	t.Helper()
	repo, _, err := shipRepoDir(background(), boardID, sessionID)
	require.NoError(t, err)
	snap, err := chatgit.Inspect(background(), repo)
	require.NoError(t, err)
	ids := make(map[string]string, len(snap.Changes))
	for _, change := range snap.Changes {
		ids[change.Path] = change.ID
	}
	return snap, repo, ids
}

func TestChatActionCoverageRequiresEveryChangeForEverything(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	snap, repo, ids := chatActionTestCheckout(t, boardID, sessionID)
	require.NotEmpty(t, ids["a.txt"])
	require.NotEmpty(t, ids["b.txt"])

	caller := chatActionTestCaller()
	caller.Dir = repo
	caller.Message = commitEverythingMessage

	onlyA := chatActionRequest{Operation: chatActionGitCommit, Groups: []chatActionGroup{
		{Subject: "feat: change a", IDs: []string{ids["a.txt"]}},
	}}
	err := requireChatActionCoverage(caller, onlyA, snap)
	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, chatActionRefusalStatus(t, err))
	assert.Contains(t, err.Error(), "leave out 1")
	assert.Contains(t, err.Error(), "b.txt")
	assert.Contains(t, err.Error(), ids["b.txt"], "the refusal names the omitted change id")

	// Accounting for every observed change passes.
	every := onlyA
	every.Groups = append(every.Groups, chatActionGroup{Subject: "test: cover b", IDs: []string{ids["b.txt"]}})
	require.NoError(t, requireChatActionCoverage(caller, every, snap))

	// A scoped request keeps its subset: no new gate on routine work.
	scoped := caller
	scoped.Message = "Commit these changes separately."
	require.NoError(t, requireChatActionCoverage(scoped, onlyA, snap))

	// A request that names its own exception keeps the explained subset.
	qualified := caller
	qualified.Message = "commit everything except the generated files"
	require.NoError(t, requireChatActionCoverage(qualified, onlyA, snap))

	// Excluding a remote effect explains no change: the coverage gate stays on.
	pushOnly := caller
	pushOnly.Message = "git commit everything but don't push"
	err = requireChatActionCoverage(pushOnly, onlyA, snap)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "leave out 1")

	// An invented id is refused whatever the request asked for.
	invented := onlyA
	invented.Groups = []chatActionGroup{{Subject: "feat: change a", IDs: []string{"deadbeefcafe"}}}
	err = requireChatActionCoverage(scoped, invented, snap)
	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, chatActionRefusalStatus(t, err))
	assert.Contains(t, err.Error(), "not part of snapshot")
}

func TestChatActionConventionalSubjects(t *testing.T) {
	caller := chatActionTestCaller()
	caller.Message = commitEverythingMessage
	req := chatActionRequest{Operation: chatActionGitCommit, Groups: []chatActionGroup{
		{Subject: "change a", IDs: []string{"a.txt"}},
	}}

	err := requireChatActionSubjects(caller, req)
	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, chatActionRefusalStatus(t, err))
	assert.Contains(t, err.Error(), "conventional commit subject")

	for _, ok := range []string{"feat: change a", "fix(auth): handle expiry", "chore!: drop node 18", "docs: explain grouped commits"} {
		req.Groups[0].Subject = ok
		require.NoError(t, requireChatActionSubjects(caller, req), ok)
	}
	for _, bad := range []string{"Feat: change a", "feat change a", "feature: change a", "feat: ", "feat(scope) change a"} {
		req.Groups[0].Subject = bad
		require.Error(t, requireChatActionSubjects(caller, req), bad)
	}

	// A request that never asked for Conventional Commits keeps a loose subject.
	loose := caller
	loose.Message = "Commit these changes separately."
	req.Groups[0].Subject = "change a"
	require.NoError(t, requireChatActionSubjects(loose, req))
}

func TestChatActionImplementNeverWidens(t *testing.T) {
	caller := chatActionTestCaller()
	for _, tc := range []struct {
		name     string
		message  string
		evidence string
		allowed  bool
	}{
		{name: "git commit everything", message: commitEverythingMessage, evidence: "git commit everything"},
		{name: "build only", message: "run the build locally", evidence: "run the build locally"},
		{name: "inspection", message: "Show me what is staged.", evidence: "Show me what is staged"},
		{name: "source work", message: "add a build button to the settings page",
			evidence: "add a build button to the settings page", allowed: true},
		{name: "implementation", message: "implement the approved plan",
			evidence: "implement the approved plan", allowed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := caller
			c.Message = tc.message
			err := requireChatActionEvidence(c, chatActionRequest{
				Operation: chatActionImplement, Evidence: tc.evidence,
			})
			if tc.allowed {
				require.NoError(t, err)
				return
			}
			require.Error(t, err, "implement must not widen %q", tc.evidence)
			assert.Equal(t, http.StatusForbidden, chatActionRefusalStatus(t, err))
		})
	}
}

func TestChatActionTurnLiveForReadInspection(t *testing.T) {
	_, sessionID := setupChatActionRepo(t, "full")
	msgID := beginChatActionReadTurn(t, sessionID, "turn-read", "Show me what is staged.")

	assert.True(t, chatActionTurnLive(sessionID, "turn-read", chatActionGitInspect, msgID))
	assert.False(t, chatActionTurnLive(sessionID, "turn-read", chatActionGitCommit, msgID),
		"a read turn is never a live write turn")
	assert.False(t, chatActionTurnLive(sessionID, "turn-other", chatActionGitInspect, msgID))

	// A new user message ends the read inspection's authorization.
	_, err := canvasstore.AppendChatMessage(background(), sessionID, "user", "What changed?", "", "")
	require.NoError(t, err)
	assert.False(t, chatActionTurnLive(sessionID, "turn-read", chatActionGitInspect, msgID))

	require.NoError(t, canvasstore.EndChatPolicy(background(), sessionID, "turn-read"))
	assert.False(t, chatActionTurnLive(sessionID, "turn-read", chatActionGitInspect, msgID))
}

func TestChatActionWatcherKeepsReadInspectionLive(t *testing.T) {
	_, sessionID := setupChatActionRepo(t, "full")
	msgID := beginChatActionReadTurn(t, sessionID, "turn-read", "Show me what is staged.")

	ctx, stop := watchChatActionTurn(background(), sessionID, "turn-read", chatActionGitInspect, msgID)
	defer stop()

	// A read inspection outlives a poll tick: it never carries an agent grant,
	// so the watcher must follow the read policy instead of cancelling it.
	select {
	case <-ctx.Done():
		t.Fatal("the watcher cancelled a valid read inspection")
	case <-time.After(2 * chatActionTurnPollInterval):
	}

	require.NoError(t, canvasstore.EndChatPolicy(background(), sessionID, "turn-read"))
	require.Eventually(t, func() bool { return ctx.Err() != nil },
		6*chatActionTurnPollInterval, 25*time.Millisecond,
		"a stopped read turn must cancel the inspection")
}

func TestChatActionWatcherCancelsWriteInReadTurn(t *testing.T) {
	_, sessionID := setupChatActionRepo(t, "full")
	msgID := beginChatActionReadTurn(t, sessionID, "turn-read", "Show me what is staged.")

	ctx, stop := watchChatActionTurn(background(), sessionID, "turn-read", chatActionGitCommit, msgID)
	defer stop()

	require.Eventually(t, func() bool { return ctx.Err() != nil },
		4*chatActionTurnPollInterval, 25*time.Millisecond,
		"a commit watcher must not treat a read turn as live")
}

func TestRecheckChatActionStopsOnAccessDowngrade(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	messageID := beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, true)
	repo, sess, err := shipRepoDir(background(), boardID, sessionID)
	require.NoError(t, err)

	caller := chatActionTestCaller()
	caller.Sess, caller.Board.ID, caller.Dir, caller.MessageID = sess, boardID, repo, messageID
	req := chatActionRequest{TurnID: "turn-1", Operation: chatActionGitCommit}

	refreshed, err := recheckChatAction(caller, req)
	require.NoError(t, err)
	assert.Equal(t, repo, refreshed.Dir)
	assert.Equal(t, canvasstore.AccessModeFull, refreshed.Access)

	// Full -> Ask must not continue on the earlier authorization.
	_, err = canvasstore.SetACPSessionAccessMode(background(), sessionID, "ask")
	require.NoError(t, err)
	_, err = recheckChatAction(caller, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "access mode changed")

	// A stored read-only mode fails closed as well.
	_, err = canvasstore.SetACPSessionAccessMode(background(), sessionID, "read-only")
	require.NoError(t, err)
	_, err = recheckChatAction(caller, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read-only")
}

func TestRecheckChatActionStopsOnChangedCheckout(t *testing.T) {
	boardID, sessionID := setupChatActionRepo(t, "full")
	messageID := beginChatActionTurn(t, sessionID, "turn-1", commitEverythingMessage, true)
	repo, sess, err := shipRepoDir(background(), boardID, sessionID)
	require.NoError(t, err)

	caller := chatActionTestCaller()
	caller.Sess, caller.Board.ID, caller.Dir, caller.MessageID = sess, boardID, repo, messageID
	req := chatActionRequest{TurnID: "turn-1", Operation: chatActionGitCommit}

	// The thread is re-pointed at another checkout: the action stops instead of
	// following it.
	other := t.TempDir()
	_, err = canvasstore.SetACPSessionWorktree(background(), sessionID, other, "other-branch", "main")
	require.NoError(t, err)
	_, err = recheckChatAction(caller, req)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "checkout changed")
}
