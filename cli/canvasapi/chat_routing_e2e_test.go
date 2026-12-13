package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// routingHost* mirror the JSON the real host dispatcher answers with. The test
// drives the dispatcher directly (no HTTP), so it decodes the returned map the
// same way a provider tool would.
type routingHostChange struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`
}

type routingHostSnapshot struct {
	ID      string              `json:"id"`
	Root    string              `json:"root"`
	Branch  string              `json:"branch"`
	Head    string              `json:"head"`
	Clean   bool                `json:"clean"`
	Changes []routingHostChange `json:"changes"`
}

type routingHostCommit struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
}

type routingHostReply struct {
	OK        bool                `json:"ok"`
	Error     string              `json:"error"`
	Snapshot  json.RawMessage     `json:"snapshot"`
	Commits   []routingHostCommit `json:"commits"`
	Remaining []string            `json:"remaining"`
	Replayed  bool                `json:"replayed"`
}

// routingHost is the live /v1/ship handler the provider calls. Keeping the full
// dispatcher means auth ceiling, live-turn checks, evidence checks, the action
// claim and chatgit.Commit all run for real.
type routingHost = hostipc.HandlerFunc

// routingE2ERun records what the scripted model asked the host to do and what
// the host answered. It is written only from the provider's Send goroutine and
// read after StreamChat returns (after the events channel closes).
type routingE2ERun struct {
	host      routingHost
	sessionID string
	boardID   string

	handles  []SessionHandle
	messages []string
	failures []string

	snapshot      routingHostSnapshot
	inspectStatus int
	commitStatus  int
	commitReply   routingHostReply

	buildStatus     int
	buildError      string
	implementStatus int
	implementError  string
}

func (r *routingE2ERun) fail(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *routingE2ERun) call(payload map[string]any) (int, routingHostReply, error) {
	payload["action"] = chatActionShipAction
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, routingHostReply{}, err
	}
	status, body := r.host(r.sessionID, r.boardID, false, raw)
	encoded, err := json.Marshal(body)
	if err != nil {
		return status, routingHostReply{}, err
	}
	var reply routingHostReply
	if err := json.Unmarshal(encoded, &reply); err != nil {
		return status, routingHostReply{}, err
	}
	return status, reply, nil
}

// commitTurn simulates the model on the exact Git request: inspect the scoped
// checkout through the host, then commit two groups through the host.
func (r *routingE2ERun) commitTurn(turnID string) {
	status, reply, err := r.call(map[string]any{
		"turn_id": turnID, "operation": chatActionGitInspect,
	})
	r.inspectStatus = status
	if err != nil {
		r.fail("git_inspect call: %v", err)
		return
	}
	if status != http.StatusOK || !reply.OK {
		r.fail("git_inspect refused (%d): %s", status, reply.Error)
		return
	}
	var snap routingHostSnapshot
	if err := json.Unmarshal(reply.Snapshot, &snap); err != nil {
		r.fail("decode snapshot: %v", err)
		return
	}
	r.snapshot = snap
	byPath := make(map[string]string, len(snap.Changes))
	for _, change := range snap.Changes {
		byPath[change.Path] = change.ID
	}
	featureID, ok := byPath["feature.txt"]
	if !ok {
		r.fail("snapshot has no change for feature.txt: %+v", snap.Changes)
		return
	}
	testID, ok := byPath["feature_test.txt"]
	if !ok {
		r.fail("snapshot has no change for feature_test.txt: %+v", snap.Changes)
		return
	}
	status, reply, err = r.call(map[string]any{
		"turn_id":     turnID,
		"operation":   chatActionGitCommit,
		"snapshot_id": snap.ID,
		"evidence":    commitEverythingMessage,
		"groups": []map[string]any{
			{"subject": "feat: enable the feature flag", "ids": []string{featureID}},
			{"subject": "test: cover the feature flag", "ids": []string{testID}},
		},
	})
	r.commitStatus = status
	r.commitReply = reply
	if err != nil {
		r.fail("git_commit call: %v", err)
		return
	}
	if !reply.OK {
		r.fail("git_commit failed (%d): %s", status, reply.Error)
	}
}

// questionTurn simulates a confused model on the Flutter feasibility question:
// it proposes a local build and an implementation it was never authorized for.
func (r *routingE2ERun) questionTurn(turnID string) {
	const evidence = "test build from the flutter code to the web"
	status, reply, err := r.call(map[string]any{
		"turn_id": turnID, "operation": chatActionLocalBuild,
		"target": "web", "evidence": evidence,
	})
	r.buildStatus = status
	r.buildError = reply.Error
	if err != nil {
		r.fail("local_build call: %v", err)
	}

	status, reply, err = r.call(map[string]any{
		"turn_id": turnID, "operation": chatActionImplement, "evidence": evidence,
	})
	r.implementStatus = status
	r.implementError = reply.Error
	if err != nil {
		r.fail("implement call: %v", err)
	}
}

func (r *routingE2ERun) commitReport() string {
	if !r.commitReply.OK {
		return "Commit failed: " + r.commitReply.Error
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Committed %d group(s) locally, no push.", len(r.commitReply.Commits))
	for _, commit := range r.commitReply.Commits {
		fmt.Fprintf(&b, "\n- %s %s", commit.SHA, commit.Subject)
	}
	return b.String()
}

// setupChatRoutingE2E builds a disposable Git checkout and canvas store, starts
// one Full-access general Chat thread on a scripted provider, and wires the real
// host dispatcher into that provider's Send.
func setupChatRoutingE2E(t *testing.T) (ACPSession, string, *routingE2ERun) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	_, _ = setupToolsTestBoard(t)
	ResetForTest()
	t.Cleanup(ResetForTest)
	ctx := background()
	repo := t.TempDir()
	gitForTest(t, repo, "init", "-b", "main")
	gitForTest(t, repo, "config", "user.email", "routing@example.com")
	gitForTest(t, repo, "config", "user.name", "Routing Test")
	gitForTest(t, repo, "config", "commit.gpgsign", "false")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "feature.txt"), []byte("flag disabled\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "feature_test.txt"), []byte("checks the flag\n"), 0o644))
	gitForTest(t, repo, "add", "-A")
	gitForTest(t, repo, "commit", "-m", "init")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "feature.txt"), []byte("flag enabled\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "feature_test.txt"), []byte("checks the flag is enabled\n"), 0o644))

	project, err := canvasstore.CreateProject(ctx, "ChatRouting", repo)
	require.NoError(t, err)
	board, err := canvasstore.CreateBoard(ctx, project.ID, "ChatRouting")
	require.NoError(t, err)
	sess, err := StartChatWithOptions(board.ID, "opencode", "fake-default", "[]",
		StartChatOptions{Agent: "general", AccessMode: "full"})
	require.NoError(t, err)

	run := &routingE2ERun{sessionID: sess.ID, boardID: board.ID}
	handler := NewHostDispatchHandler(HostDispatchDeps{})
	run.host = handler.Ship
	prov := &scriptedChatProvider{onSend: func(
		_ context.Context, handle SessionHandle, msg string, out chan<- PatchEvent,
	) {
		run.handles = append(run.handles, handle)
		run.messages = append(run.messages, msg)
		switch msg {
		case commitEverythingMessage:
			run.commitTurn(handle.HostTurnID)
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: run.commitReport()}
		case feasibilityMessage:
			run.questionTurn(handle.HostTurnID)
			out <- PatchEvent{Kind: canvasacp.EventKindText,
				Reply: "Yes, a Flutter web test build looks feasible. This answer changed nothing."}
		default:
			run.fail("provider received unexpected message %q", msg)
			out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "unexpected request"}
		}
	}}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle: SessionHandle{ID: "routing-e2e", Provider: canvasacp.ProviderOpenCode,
			BoardID: board.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	prev := liveProviderFor
	liveProviderFor = func(context.Context, string, string) (canvasacp.ACPProvider, error) { return prov, nil }
	t.Cleanup(func() { liveProviderFor = prev })
	clearChatImplementation(sess.ID, "")
	t.Cleanup(func() { clearChatImplementation(sess.ID, "") })
	return sess, repo, run
}

type routingGitState struct {
	head     string
	count    string
	status   string
	subjects string
}

func routingGitStateOf(t *testing.T, repo string) routingGitState {
	t.Helper()
	return routingGitState{
		head:     strings.TrimSpace(gitForTest(t, repo, "rev-parse", "HEAD")),
		count:    strings.TrimSpace(gitForTest(t, repo, "rev-list", "--count", "HEAD")),
		status:   strings.TrimSpace(gitForTest(t, repo, "status", "--porcelain")),
		subjects: strings.TrimSpace(gitForTest(t, repo, "log", "--format=%s")),
	}
}

// TestChatRoutingE2E spans the two recorded incidents in one disposable
// checkout and one full Chat thread:
//
//  1. The exact grouped-commit request reaches the primary agent, which asks the
//     real host to inspect and commit two groups. The resulting commits, SHAs,
//     files and clean tree are verified against Git, and no execution
//     continuation or extra provider call happens.
//  2. The exact Flutter feasibility question reaches the same agent in the same
//     thread with full Git access. Even when the scripted model proposes
//     local_build and implement, the real host refuses both and nothing is
//     written.
func TestChatRoutingE2E(t *testing.T) {
	sess, repo, run := setupChatRoutingE2E(t)

	// --- Turn 1: exact grouped-commit request.
	res, err := StreamChatWithGitAccess(sess.ID, commitEverythingMessage, "", nil, true)
	require.NoError(t, err)
	require.Empty(t, run.failures, "provider/host failures: %v", run.failures)
	require.Len(t, run.handles, 1,
		"the exact request must be one agent turn with no execution continuation")
	require.Equal(t, commitEverythingMessage, run.messages[0])
	first := run.handles[0]
	require.Equal(t, canvasacp.TurnPolicyAgent, first.TurnPolicy)
	require.Equal(t, "general", first.Agent)
	require.NotEmpty(t, first.HostTurnID)
	require.Contains(t, first.ScopeContext, "Lead this turn yourself")
	require.False(t, consumeChatImplementation(sess.ID, first.HostTurnID),
		"a plain grouped-commit turn must not register an implementation continuation")
	require.Contains(t, strings.Join(res.Replies, "\n"), "Committed 2 group(s) locally, no push.")

	require.Equal(t, http.StatusOK, run.inspectStatus)
	require.False(t, run.snapshot.Clean)
	require.Equal(t, "main", run.snapshot.Branch)
	require.Len(t, run.snapshot.Changes, 2)
	sources := make([]string, 0, len(run.snapshot.Changes))
	for _, change := range run.snapshot.Changes {
		sources = append(sources, string(change.Source)+"/"+string(change.Kind))
	}
	require.ElementsMatch(t, []string{"unstaged/modified", "unstaged/modified"}, sources)

	require.Equal(t, http.StatusOK, run.commitStatus)
	require.True(t, run.commitReply.OK, "commit refused: %s", run.commitReply.Error)
	require.Len(t, run.commitReply.Commits, 2)
	require.Empty(t, run.commitReply.Remaining)
	require.Equal(t, []string{"feat: enable the feature flag", "test: cover the feature flag"},
		[]string{run.commitReply.Commits[0].Subject, run.commitReply.Commits[1].Subject})

	require.Equal(t, "3", strings.TrimSpace(gitForTest(t, repo, "rev-list", "--count", "HEAD")),
		"initial commit plus exactly two grouped commits")
	headSHA := strings.TrimSpace(gitForTest(t, repo, "rev-parse", "HEAD"))
	prevSHA := strings.TrimSpace(gitForTest(t, repo, "rev-parse", "HEAD~1"))
	require.True(t, strings.HasPrefix(headSHA, run.commitReply.Commits[1].SHA),
		"reported second SHA %q must be the actual HEAD %q", run.commitReply.Commits[1].SHA, headSHA)
	require.True(t, strings.HasPrefix(prevSHA, run.commitReply.Commits[0].SHA),
		"reported first SHA %q must be the actual HEAD~1 %q", run.commitReply.Commits[0].SHA, prevSHA)
	require.Equal(t,
		[]string{"test: cover the feature flag", "feat: enable the feature flag", "init"},
		strings.Split(strings.TrimSpace(gitForTest(t, repo, "log", "--format=%s")), "\n"))
	require.Equal(t, []string{"feature.txt"},
		strings.Fields(gitForTest(t, repo, "show", "--name-only", "--format=", prevSHA)))
	require.Equal(t, []string{"feature_test.txt"},
		strings.Fields(gitForTest(t, repo, "show", "--name-only", "--format=", headSHA)))
	require.Contains(t, gitForTest(t, repo, "show", headSHA+":feature.txt"), "flag enabled")
	require.Contains(t, gitForTest(t, repo, "show", headSHA+":feature_test.txt"), "enabled")
	require.Empty(t, strings.TrimSpace(gitForTest(t, repo, "status", "--porcelain")),
		"the grouped commits must leave a clean working tree")

	before := routingGitStateOf(t, repo)
	require.Equal(t, "3", before.count)

	// --- Turn 2: exact feasibility question, same session, full Git access.
	res2, err := StreamChatWithGitAccess(sess.ID, feasibilityMessage, "", nil, true)
	require.NoError(t, err)
	require.Empty(t, run.failures, "provider/host failures: %v", run.failures)
	require.Len(t, run.handles, 2,
		"the question must be one more agent turn, no execution continuation")
	require.Len(t, run.messages, 2)
	require.Equal(t, feasibilityMessage, run.messages[1])
	question := run.handles[1]
	require.Equal(t, canvasacp.TurnPolicyAgent, question.TurnPolicy)
	require.NotEqual(t, first.HostTurnID, question.HostTurnID)
	require.Contains(t, question.ScopeContext, "Lead this turn yourself")
	require.False(t, consumeChatImplementation(sess.ID, question.HostTurnID))

	// The real host refuses both erroneous write proposals from a question.
	require.Equal(t, http.StatusForbidden, run.buildStatus)
	require.Contains(t, run.buildError, "does not authorize")
	require.Equal(t, http.StatusForbidden, run.implementStatus)
	require.Contains(t, run.implementError, "does not authorize")

	// No write reached the checkout and no build or implementation ran.
	after := routingGitStateOf(t, repo)
	require.Equal(t, before, after)
	require.Contains(t, strings.Join(res2.Replies, "\n"), "feasible")

	// The same thread keeps both user messages and both assistant replies.
	msgs, err := canvasstore.ListChatMessages(t.Context(), sess.ID)
	require.NoError(t, err)
	var users, assistants, systems []string
	for _, msg := range msgs {
		switch msg.Role {
		case "user":
			users = append(users, msg.Body)
		case "assistant":
			assistants = append(assistants, msg.Body)
		case "system":
			systems = append(systems, msg.Body)
		}
	}
	require.Equal(t, []string{commitEverythingMessage, feasibilityMessage}, users)
	require.Len(t, assistants, 2)
	require.Len(t, systems, 1, "only the successful grouped commit leaves a system notice")
	require.Contains(t, systems[0], "Committed 2 group(s) locally, no push")
}
