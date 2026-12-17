package canvasapi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const (
	feasibilityMessage = "i want to have a test build from the flutter code to the web, would it be possible?"
	buildHerePrompt    = "Implement the approved plan above step by step with tests and verify all quality gates."
)

// agentLedFixtures are exact user messages that must reach the selected primary
// agent instead of a separate keyword classifier. The first two are the recorded
// Git and Flutter regressions.
var agentLedFixtures = []struct {
	name, message string
}{
	{"git grouped commits", commitEverythingMessage},
	{"flutter feasibility", feasibilityMessage},
	{"commit separately", "Commit these changes separately."},
	{"polite commit", "Can you commit the changes now?"},
	{"how to commit", "How do I commit these changes?"},
	{"staged", "Show me what is staged."},
	{"german commit", "Committe alle Änderungen logisch gruppiert mit kurzen konventionellen Nachrichten."}, //nolint:misspell // German test fixture
	{"suggest message", "Suggest a commit message for these changes."},
	{"no push", "commit but don't push"},
	{"pasted transcript", "Here is my terminal:\n\n```\n$ git status\n$ git diff\n```\n"},
	// A visual request is an ordinary answer request: it reaches the selected
	// primary agent, which keeps chat_render_html on its turn policy.
	{"chart request", "Show the issue counts per status as a chart."},
	{"diagram request", "Draw a diagram of the auth flow."},
}

func TestOrdinaryChatReachesThePrimaryAgent(t *testing.T) {
	for _, agent := range []string{"general", "agent", "build"} {
		for _, fixture := range agentLedFixtures {
			t.Run(agent+"/"+fixture.name, func(t *testing.T) {
				r := resolveChatRequest(ACPSession{Agent: agent, AccessMode: "full"}, fixture.message)
				require.Equal(t, "agent", r.kind)
				require.Equal(t, "tools", r.policy)
				require.Equal(t, canvasacp.TurnPolicyAgent, r.nativePolicy())
				require.False(t, r.buildStatus())
			})
		}
	}
}

func TestExplicitControlsAndRoleGatesStayDeterministic(t *testing.T) {
	for _, tc := range []struct {
		name, agent, access, message, kind, policy string
	}{
		{"ask", "general", "full", "/ask git commit everything", "answer", "read"},
		{"automatic follow-up", "build", "full", "Automatic follow-up: implement the change now", "answer", "read"},
		{"build here", "general", "full", buildHerePrompt, "implement", "execute"},
		{"verify slash", "general", "full", "/verify", "implement", "execute"},
		{"build slash", "general", "full", "/build go build", "build", "execute"},
		{"accept", "general", "full", "/accept", "answer", "read"},
		{"plan role", "architect", "full", commitEverythingMessage, "plan", "read"},
		{"discuss role", "discuss", "full", commitEverythingMessage, "answer", "read"},
		{"canvas role", "canvas", "full", commitEverythingMessage, "plan", "read"},
		{"unknown role", "mystery", "full", commitEverythingMessage, "plan", "read"},
		{"read-only chat", "general", "read-only", commitEverythingMessage, "answer", "read"},
		{"read-only ask", "general", "read-only", "/ask git commit everything", "answer", "read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := resolveChatRequest(ACPSession{Agent: tc.agent, AccessMode: tc.access}, tc.message)
			require.Equal(t, tc.kind, r.kind)
			require.Equal(t, tc.policy, r.policy, "%+v", r)
		})
	}
}

func TestReadOnlyNeverGainsToolsOrExecution(t *testing.T) {
	for _, agent := range []string{"general", "agent", "architect", "build", "discuss", "verify", "mystery"} {
		for _, message := range []string{
			"Implement the login fix",
			"Create a ticket",
			"Run flutter build web now",
			feasibilityMessage,
			commitEverythingMessage,
			"/build go build",
		} {
			r := resolveChatRequest(ACPSession{Agent: agent, AccessMode: "read-only"}, message)
			require.Equal(t, "read", r.policy, "%s: %s", agent, message)
			require.False(t, r.buildStatus(), "%s: %s", agent, message)
		}
	}
}

func TestBuildAndVerifyBriefsKeepExecutionPolicy(t *testing.T) {
	r := resolveChatRequest(ACPSession{
		Agent: "build", AccessMode: "full", ThreadKind: "build",
	}, "Build Brief — implement the requested work.")
	require.Equal(t, "implement", r.kind)
	require.Equal(t, "execute", r.policy)

	r = resolveChatRequest(ACPSession{
		Agent: "verify", AccessMode: "full", ThreadKind: "verify",
	}, "Verify Brief — confirm the requested work is green.")
	require.Equal(t, "implement", r.kind)
	require.Equal(t, "execute", r.policy)

	// A brief never overrides a read-only ceiling.
	r = resolveChatRequest(ACPSession{
		Agent: "build", AccessMode: "read-only", ThreadKind: "build",
	}, "Build Brief — implement the requested work.")
	require.Equal(t, "read", r.policy)
	require.False(t, r.buildStatus())
}

func TestExplicitBuildCommandsStayHostLocal(t *testing.T) {
	for _, tc := range []struct{ text, target string }{
		{"Run flutter build web now", "flutter web"},
		{"Run go build", "go build"},
		{"Run npm run build", "npm run build"},
		{"Run bun run build", "bun run build"},
	} {
		r := resolveChatRequest(ACPSession{Agent: "general", AccessMode: "full"}, "/build "+tc.text)
		require.Equal(t, "build", r.kind, tc.text)
		require.Equal(t, tc.target, r.target, tc.text)
		require.Equal(t, "execute", r.policy, tc.text)
	}

	// Ordinary wording is no longer classified into a host build. The primary
	// agent decides and routes a concrete build through Fabrik.
	for _, text := range []string{"Run go build", "Run flutter build web now"} {
		r := resolveChatRequest(ACPSession{Agent: "general", AccessMode: "full"}, text)
		require.Equal(t, "agent", r.kind, text)
		require.Equal(t, "tools", r.policy, text)
	}
}

func TestDelegatedChildKeepsDeterministicRouting(t *testing.T) {
	// A delegated child is automation, not an interactive chat. Its parent's
	// task keeps the existing role-and-text routing.
	r := resolveChatRequest(ACPSession{
		Agent: "general", AccessMode: "full", ParentSessionID: "cas-parent",
	}, "Implement the login fix")
	require.Equal(t, "implement", r.kind)
	require.Equal(t, "execute", r.policy)

	r = resolveChatRequest(ACPSession{
		Agent: "general", AccessMode: "full", ParentSessionID: "cas-parent",
	}, feasibilityMessage)
	require.Equal(t, "read", r.policy)

	// An agent handle keeps the selected primary for an interactive Chat.
	r = resolveChatRequest(ACPSession{Agent: "agent:general", AccessMode: "full"}, commitEverythingMessage)
	require.Equal(t, "agent", r.kind)
	require.Equal(t, "tools", r.policy)
}

func TestFeasibilityTurnDoesNotDispatchOrInheritBuild(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]",
		StartChatOptions{Agent: "general", AccessMode: "full"})
	require.NoError(t, err)
	var seen []SessionHandle
	var statuses []int
	host := NewHostDispatchHandler(HostDispatchDeps{})
	prov := &scriptedChatProvider{onSend: func(ctx context.Context, h SessionHandle, msg string, out chan<- PatchEvent) {
		seen = append(seen, h)
		if h.TurnPolicy == canvasacp.TurnPolicyAgent {
			dispatches := []func(string, string, bool, []byte) (int, any){
				host.Delegate, host.Worktree, host.QueueDispatch,
			}
			for _, dispatch := range dispatches {
				status, _ := dispatch(sess.ID, b.ID, false, []byte(`{"turn_id":"`+h.HostTurnID+`","action":"start"}`))
				statuses = append(statuses, status)
			}
		}
		out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "ok"}
	}}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "intent", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	messages := []string{feasibilityMessage, buildHerePrompt, "/ask run a web build now", "Create an issue for this"}
	for _, m := range messages {
		_, err = StreamChat(sess.ID, m, nil)
		require.NoError(t, err)
	}
	require.Len(t, seen, 4)
	require.Equal(t, canvasacp.TurnPolicyAgent, seen[0].TurnPolicy)
	require.Contains(t, seen[0].ScopeContext, "Lead this turn yourself")
	require.Equal(t, "", seen[1].TurnPolicy)
	require.Equal(t, canvasacp.TurnPolicyRead, seen[2].TurnPolicy)
	require.Equal(t, canvasacp.TurnPolicyAgent, seen[3].TurnPolicy)
	// Every dispatch attempt is denied: a 'tools' agent turn never gains host
	// dispatch, and an answer turn has no tools at all.
	require.Equal(t, []int{401, 401, 401, 401, 401, 401}, statuses)
	for _, h := range seen {
		_, _, err = canvasstore.ChatPolicy(t.Context(), sess.ID, h.HostTurnID)
		require.ErrorContains(t, err, "no longer active")
	}
	stored, err := GetACPSession(sess.ID)
	require.NoError(t, err)
	require.Equal(t, "general", stored.Agent)
	require.Equal(t, "full", stored.AccessMode)
	msgs, err := canvasstore.ListChatMessages(t.Context(), sess.ID)
	require.NoError(t, err)
	require.Equal(t, feasibilityMessage, msgs[0].Body)
}

func TestBuildOnlyStopsBeforeFlutterSetup(t *testing.T) {
	root, b := setupToolsTestBoard(t)
	ResetForTest()
	require.NoError(t, os.WriteFile(filepath.Join(root, "pubspec.yaml"), []byte("name: sample\n"), 0600))
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]",
		StartChatOptions{Agent: "general", AccessMode: "full"})
	require.NoError(t, err)
	res, err := StreamChat(sess.ID, "/build flutter web", nil)
	require.NoError(t, err)
	require.Contains(t, strings.Join(res.Replies, " "), "web/")
	require.Contains(t, strings.Join(res.Replies, " "), "Prepare web support and retry")
	require.NoDirExists(t, filepath.Join(root, "web"))
	require.True(t, res.Session.ReplayPending)
}

func TestChatRunsGoBuildOnlyOnExplicitRequest(t *testing.T) {
	root, b := setupToolsTestBoard(t)
	ResetForTest()
	t.Setenv("GOWORK", "off")
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"),
		[]byte("module example.org/testapp\n\ngo 1.24\n"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main(){}\n"), 0600))
	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]",
		StartChatOptions{Agent: "general", AccessMode: "full"})
	require.NoError(t, err)
	res, err := StreamChat(sess.ID, "/build go build", nil)
	require.NoError(t, err)
	require.Contains(t, strings.Join(res.Replies, " "), "go build ./... succeeded")
	require.NoFileExists(t, filepath.Join(root, "testapp.exe"))
	require.NoFileExists(t, filepath.Join(root, "testapp"))
	require.True(t, res.Session.ReplayPending)
}
