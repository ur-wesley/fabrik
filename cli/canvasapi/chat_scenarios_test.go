// Scripted chat-flow scenario suite (Task 15): the end-to-end regression net
// proving the chat never stops in the six scenarios the user cares about.
//
// Each scenario runs StreamChatWithAttachments end to end against FakeProvider
// scripts and asserts the persisted transcript (activity_json) plus the
// session state after the turn returns. Provider fakes are installed through
// the liveProviderFor seam; child subagent sessions through the
// subagentStartSession seam. A fake provider can never call an MCP tool, so
// the parent's scripted ToolCall step invokes the same code the subagent_run
// MCP handler runs (RunSubagent) while the parent turn is live.
package canvasapi

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
)

// installFakeProviders routes live chat-turn provider resolution through one
// FakeProvider per provider name, falling back to the real resolver
// otherwise. It mirrors installScriptedProviders for the scriptable fake.
func installFakeProviders(t *testing.T, fakes map[string]*canvasacp.FakeProvider) {
	t.Helper()
	prev := liveProviderFor
	liveProviderFor = func(ctx context.Context, provider, model string) (canvasacp.ACPProvider, error) {
		if f, ok := fakes[strings.ToLower(strings.TrimSpace(provider))]; ok {
			return f, nil
		}
		return prev(ctx, provider, model)
	}
	t.Cleanup(func() { liveProviderFor = prev })
}

// scenarioSession starts an opencode chat session and binds its live handle to
// the given scripted fake (freshly minted handle, so Send finds the session).
// It resets every process-wide singleton the scenarios touch.
func scenarioSession(t *testing.T, fake *canvasacp.FakeProvider) ACPSession {
	t.Helper()
	sess := setupQueueTestSession(t)
	t.Cleanup(ResetForTest)
	resetSubagentPoolCursorForTest()
	resetEffectivePoolCacheForTest()
	t.Cleanup(func() {
		resetSubagentPoolCursorForTest()
		resetEffectivePoolCacheForTest()
	})
	handle, err := fake.StartSession(context.Background(), sess.BoardID, sess.Model, nil)
	require.NoError(t, err)
	defaultChatStore.set(sess.ID, chatEntry{provider: fake, handle: handle})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })
	return sess
}

// childFakeRig collects every child FakeProvider the subagentStartSession seam
// mints, so scenarios can assert what the child run saw.
type childFakeRig struct {
	mu     sync.Mutex
	fakes  []*canvasacp.FakeProvider
	script []canvasacp.FakeStep
}

// installChildFakes routes every RunSubagent child session to a fresh
// FakeProvider running script, recording each fake for later assertions.
func installChildFakes(t *testing.T, script []canvasacp.FakeStep) *childFakeRig {
	t.Helper()
	rig := &childFakeRig{script: script}
	prev := subagentStartSession
	subagentStartSession = func(
		ctx context.Context, in subagentSessionStart,
	) (canvasacp.SessionHandle, canvasacp.ACPProvider, error) {
		model := strings.TrimSpace(in.model)
		if model == "" {
			model = "fake-default"
		}
		f := canvasacp.NewFakeProvider(
			canvasacp.Provider(strings.ToLower(strings.TrimSpace(in.provider))),
			canvasacp.ModelInfo{ID: model, Label: model},
		)
		if len(rig.script) > 0 {
			f.SetScript(rig.script...)
		}
		h, err := f.StartSession(ctx, subagentSessionBoard(in.boardID, in.agent), model, nil)
		if err != nil {
			return canvasacp.SessionHandle{}, nil, err
		}
		rig.mu.Lock()
		rig.fakes = append(rig.fakes, f)
		rig.mu.Unlock()
		return h, f, nil
	}
	t.Cleanup(func() { subagentStartSession = prev })
	return rig
}

// hookResult captures one ToolCall hook's RunSubagent outcome for assertions
// after the parent turn returns (hooks run off the test goroutine).
type hookResult struct {
	mu  sync.Mutex
	out SubagentRunOut
	err error
	ran bool
}

func (r *hookResult) set(out SubagentRunOut, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.out, r.err, r.ran = out, err, true
}

func (r *hookResult) get() (SubagentRunOut, error, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out, r.err, r.ran
}

// childRunStep returns a FakeStep.ToolCall hook running the same code the
// subagent_run MCP handler runs: RunSubagent with the parent session's
// SubagentEnvOverride (session id, turn id, parent provider) and OnEvent wired
// to defaultActiveTurns.emitSynthetic like the host route does, while the
// parent turn is live.
func childRunStep(
	t *testing.T,
	sess ACPSession,
	boardID string,
	in SubagentRunInput,
	res *hookResult,
) func(ctx context.Context) {
	t.Helper()
	return func(ctx context.Context) {
		turn := GetActiveChatTurn(sess.ID)
		env := SubagentEnvOverride{}
		if in.Env != nil {
			env = *in.Env
		}
		env.SessionID = sess.ID
		env.TurnID = turn.TurnID
		env.BoardID = boardID
		if strings.TrimSpace(env.ParentProvider) == "" {
			env.ParentProvider = sess.Provider
		}
		in.Env = &env
		in.OnEvent = func(ev canvasacp.PatchEvent) {
			defaultActiveTurns.emitSynthetic(sess.ID, turn.TurnID, ev)
		}
		out, err := RunSubagent(ctx, in)
		res.set(out, err)
	}
}

// assistantActivity returns the persisted assistant message's activity_json
// for one session.
func assistantActivity(t *testing.T, sessionID string) string {
	t.Helper()
	msgs, err := ChatHistory(sessionID, 100)
	require.NoError(t, err)
	for i := range msgs {
		if msgs[i].Role == "assistant" {
			require.NotNil(t, msgs[i].ActivityJSON, "expected a persisted assistant message")
			return *msgs[i].ActivityJSON
		}
	}
	t.Fatal("no persisted assistant message")
	return ""
}

// TestScenarioUseSubagentsRoutesCrossProvider: the parent fake calls
// subagent_run with no target, the cross-provider pool routes the child to
// claude, and the persisted activity shows the pool target.
func TestScenarioUseSubagentsRoutesCrossProvider(t *testing.T) {
	parentFake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	sess := scenarioSession(t, parentFake)
	poolTestConfig(t, []string{"claude:sonnet"})
	board, err := canvasstore.GetBoard(background(), sess.BoardID)
	require.NoError(t, err)
	installFakeProviders(t, map[string]*canvasacp.FakeProvider{"opencode": parentFake})
	installChildFakes(t, nil)

	res := &hookResult{}
	parentFake.SetScript(canvasacp.FakeStep{ToolCall: childRunStep(t, sess, board.ID,
		SubagentRunInput{Agent: "explore", Prompt: "scan the workspace"}, res)},
		canvasacp.FakeStep{Text: "parent done"})

	out, err := StreamChatWithAttachments(sess.ID, "use subagents for this", "", nil)
	require.NoError(t, err)
	assert.Contains(t, out.Replies, "parent done")

	childOut, childErr, ran := res.get()
	require.True(t, ran, "the ToolCall hook must have run the child")
	require.NoError(t, childErr)
	assert.Equal(t, "claude", childOut.Provider)
	assert.Equal(t, "pool", childOut.Routed)

	activity := assistantActivity(t, sess.ID)
	assert.Contains(t, activity, "(pool)", "the persisted activity shows the pool target")
	assert.Contains(t, activity, "routed from opencode to claude:sonnet (pool: cross-provider)",
		"the persisted activity names old target, new target and the pool reason")

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.Equal(t, "opencode", stored.Provider, "the parent session stays on its provider")
	assert.False(t, stored.QueuePaused)
}

// TestScenarioRateLimitFailover: the parent provider emits a lone 429 with no
// output, the turn continues on claude and the persisted activity records the
// switch without duplicating the user message.
func TestScenarioRateLimitFailover(t *testing.T) {
	parentFake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	parentFake.SetScript(canvasacp.FakeStep{Error: "429 rate_limit_error"})
	recoveryFake := canvasacp.NewFakeProvider(canvasacp.ProviderClaude)
	recoveryFake.SetScript(canvasacp.FakeStep{Text: "recovered ok"})
	sess := scenarioSession(t, parentFake)
	saveFailoverConfig(t, []string{"claude"}, true)
	installFakeProviders(t, map[string]*canvasacp.FakeProvider{
		"opencode": parentFake,
		"claude":   recoveryFake,
	})

	out, err := StreamChatWithAttachments(sess.ID, "hello", "", nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"recovered ok"}, out.Replies)
	assert.Equal(t, "claude", out.Session.Provider)

	activity := assistantActivity(t, sess.ID)
	assert.Contains(t, activity, "Switched to claude")
	assert.Contains(t, activity, "opencode:fake-default failed (rate_limited); continuing on claude:fake-default",
		"the failover activity names the old target, the reason and the new target")

	msgs, err := ChatHistory(sess.ID, -1)
	require.NoError(t, err)
	users := 0
	for _, m := range msgs {
		if m.Role == "user" {
			users++
		}
	}
	assert.Equal(t, 1, users, "failover must not re-append the user message")

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.QueuePaused, "a failovered turn must not pause the queue")
}

// TestScenarioChildQuestionAnswered: the child asks a question, the answer is
// supplied through the prompt bridge (POST /v1/subagent/prompt on a live
// hostipc server), and the child completes with the parent's answer.
func TestScenarioChildQuestionAnswered(t *testing.T) {
	parentFake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	sess := scenarioSession(t, parentFake)
	board, err := canvasstore.GetBoard(background(), sess.BoardID)
	require.NoError(t, err)
	installFakeProviders(t, map[string]*canvasacp.FakeProvider{"opencode": parentFake})

	rig := installChildFakes(t, []canvasacp.FakeStep{
		{Question: subagentTestQuestion("q-child")},
		{Text: "child done"},
	})

	h := NewHostDispatchHandler(HostDispatchDeps{})
	srv, err := hostipc.NewServer(os.Getenv("FABRIK_CANVAS_DIR"), &h)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, srv.Close()) })
	token := srv.MintSession(sess.ID, board.ID)
	SetPromptBridge(NewPromptBridge(nil, 5*time.Second))

	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if len(ListForwardedPrompts(board.ID, sess.ID)) > 0 {
				if err := ReplyForwardedQuestionByOrigin(board.ID, sess.ID, "q-child", [][]string{{"B"}}); err != nil {
					t.Errorf("reply to forwarded question: %v", err)
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	res := &hookResult{}
	parentFake.SetScript(canvasacp.FakeStep{ToolCall: childRunStep(t, sess, board.ID,
		SubagentRunInput{
			Agent: "explore", Prompt: "ask before acting",
			Provider: "claude",
			Env:      &SubagentEnvOverride{HostToken: token},
		}, res)},
		canvasacp.FakeStep{Text: "parent done"})

	out, err := StreamChatWithAttachments(sess.ID, "delegate with a question", "", nil)
	require.NoError(t, err)
	assert.Contains(t, out.Replies, "parent done")

	childOut, childErr, ran := res.get()
	require.True(t, ran, "the ToolCall hook must have run the child")
	require.NoError(t, childErr)
	assert.Contains(t, childOut.Output, "child done", "the child completes after its question is answered")

	rig.mu.Lock()
	require.Len(t, rig.fakes, 1, "exactly one child session must have run")
	answers := rig.fakes[0].Answered()
	rig.mu.Unlock()
	require.Contains(t, answers, "q-child", "the child must have received the bridged answer")
	assert.Equal(t, "B", answers["q-child"]["choice"])

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.QueuePaused)
}

// TestScenarioLongSubagentNoIdleKill: the parent stream stays silent while a
// long child run emits paced progress through RunSubagent's real OnEvent
// forwarding (child Activity steps → child-event forwarder → emitSynthetic →
// TouchTurn), so the parent turn survives its idle window instead of dying of
// idle timeout. Each child silence gap stays under the 200ms idle window
// while the total child run exceeds it; breaking the forwarder must fail this
// test with an idle timeout.
func TestScenarioLongSubagentNoIdleKill(t *testing.T) {
	parentFake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	parentFake.SetIdleTimeout(200 * time.Millisecond)
	sess := scenarioSession(t, parentFake)
	board, err := canvasstore.GetBoard(background(), sess.BoardID)
	require.NoError(t, err)
	installFakeProviders(t, map[string]*canvasacp.FakeProvider{"opencode": parentFake})
	installChildFakes(t, []canvasacp.FakeStep{
		{Activity: "child step 1"},
		{Sleep: 60 * time.Millisecond},
		{Activity: "child step 2"},
		{Sleep: 60 * time.Millisecond},
		{Activity: "child step 3"},
		{Sleep: 60 * time.Millisecond},
		{Activity: "child step 4"},
		{Sleep: 60 * time.Millisecond},
		{Text: "child done"},
	})

	res := &hookResult{}
	parentFake.SetScript(canvasacp.FakeStep{ToolCall: childRunStep(t, sess, board.ID,
		SubagentRunInput{Agent: "explore", Prompt: "long scan", Provider: "claude"}, res)},
		canvasacp.FakeStep{Text: "parent done"})

	out, err := StreamChatWithAttachments(sess.ID, "delegate the slow work", "", nil)
	require.NoError(t, err)
	assert.Contains(t, out.Replies, "parent done")

	childOut, childErr, ran := res.get()
	require.True(t, ran, "the ToolCall hook must have run the child")
	require.NoError(t, childErr)
	assert.Contains(t, childOut.Output, "child done", "the child completes after its paced progress")

	activity := assistantActivity(t, sess.ID)
	assert.Contains(t, activity, "child step", "child progress belongs in the persisted activity")
	assert.NotContains(t, activity, "idle timeout", "the parent must not die of idle timeout")

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.QueuePaused)
}

// TestScenarioQueueStillRunnableAfterFailover: a message queued behind a
// failovered turn still runs once the recovered turn ends (the queue is not
// paused).
func TestScenarioQueueStillRunnableAfterFailover(t *testing.T) {
	parentFake := canvasacp.NewFakeProvider(canvasacp.ProviderOpenCode)
	parentFake.SetScript(canvasacp.FakeStep{Error: "429 rate_limit_error"})
	recoveryFake := canvasacp.NewFakeProvider(canvasacp.ProviderClaude)
	recoveryFake.SetScript(canvasacp.FakeStep{Text: "recovered ok"})
	sess := scenarioSession(t, parentFake)
	saveFailoverConfig(t, []string{"claude"}, true)
	installFakeProviders(t, map[string]*canvasacp.FakeProvider{
		"opencode": parentFake,
		"claude":   recoveryFake,
	})
	_, _, err := EnqueueChat(sess.ID, "queued follow-up", "")
	require.NoError(t, err)

	out, err := StreamChatWithAttachments(sess.ID, "hello", "", nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"recovered ok"}, out.Replies)

	stored, err := canvasstore.GetACPSession(background(), sess.ID)
	require.NoError(t, err)
	assert.False(t, stored.QueuePaused, "a recovered failover must not pause the queue")

	next, ok, err := NextQueuedTurn(sess.ID)
	require.NoError(t, err)
	require.True(t, ok, "the queued message must still drain after the failover")
	assert.Equal(t, "queued follow-up", next.Body)

	follow, err := StreamChatWithAttachments(sess.ID, next.Body, "", nil)
	require.NoError(t, err, "the queued message still runs after a recovered failover")
	assert.Equal(t, []string{"recovered ok"}, follow.Replies)
}
