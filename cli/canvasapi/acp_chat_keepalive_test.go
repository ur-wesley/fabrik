package canvasapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
)

// keepaliveTestProvider is a local test double with a real
// withIdleTimeout-style idle timer: its stream stays silent for `silent`, and
// the turn fails with an "idle timeout" error when nothing resets the timer
// within `idle`. TouchTurn is the parent-turn keepalive path.
type keepaliveTestProvider struct {
	idle   time.Duration
	silent time.Duration
	mu     sync.Mutex
	reset  func()
}

func (p *keepaliveTestProvider) Name() canvasacp.Provider { return canvasacp.ProviderOpenCode }

func (p *keepaliveTestProvider) ListModels(context.Context) ([]ModelInfo, error) {
	return []ModelInfo{{ID: "fake-default", Label: "fake-default"}}, nil
}

func (p *keepaliveTestProvider) StartSession(
	_ context.Context, boardID, model string, scope []string,
) (SessionHandle, error) {
	return SessionHandle{
		ID: "keepalive-1", Provider: canvasacp.ProviderOpenCode,
		BoardID: boardID, Model: model, Scope: scope,
	}, nil
}

func (p *keepaliveTestProvider) Cancel(SessionHandle) error { return nil }

// TouchTurn resets the in-flight turn's idle timer, like the real adapters'
// resetIdleFunc path. Without an active turn it is a no-op.
func (p *keepaliveTestProvider) TouchTurn(SessionHandle) {
	p.mu.Lock()
	reset := p.reset
	p.mu.Unlock()
	if reset != nil {
		reset()
	}
}

func (p *keepaliveTestProvider) Send(
	ctx context.Context, handle SessionHandle, userMsg string,
) (<-chan PatchEvent, error) {
	out := make(chan PatchEvent)
	idleCtx, cancel := context.WithCancelCause(ctx)
	var tmu sync.Mutex
	stopped := false
	timer := time.AfterFunc(p.idle, func() {
		cancel(fmt.Errorf("fabrik: agent run idle timeout"))
	})
	reset := func() {
		tmu.Lock()
		defer tmu.Unlock()
		if !stopped {
			timer.Reset(p.idle)
		}
	}
	p.mu.Lock()
	p.reset = reset
	p.mu.Unlock()
	go func() {
		defer close(out)
		defer func() {
			tmu.Lock()
			stopped = true
			tmu.Unlock()
			timer.Stop()
			cancel(nil)
		}()
		select {
		case <-time.After(p.silent):
			select {
			case out <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "done"}:
			case <-ctx.Done():
			}
		case <-idleCtx.Done():
			if ctx.Err() != nil {
				return
			}
			select {
			case out <- PatchEvent{
				Kind: "error", Status: "error", Title: "Agent run failed",
				Detail: fmt.Sprintf("fabrik: agent run idle timeout: no activity for %s", p.idle),
			}:
			case <-ctx.Done():
			}
		case <-ctx.Done():
		}
	}()
	return out, nil
}

// TestParentTurnSurvivesLongSubagent: a provider turn whose stream stays silent
// for 600ms (idle window 200ms) survives while child subagent progress lands
// every 100ms via emitSynthetic.
func TestParentTurnSurvivesLongSubagent(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	prov := &keepaliveTestProvider{idle: 200 * time.Millisecond, silent: 600 * time.Millisecond}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "h-keepalive", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	var out ChatSendOut
	sendErr := make(chan error, 1)
	go func() {
		var serr error
		out, serr = StreamChat(sess.ID, "delegate the work", nil)
		sendErr <- serr
	}()

	var turn ActiveChatTurn
	require.Eventually(t, func() bool {
		turn = GetActiveChatTurn(sess.ID)
		return turn.Active
	}, 2*time.Second, 10*time.Millisecond)

	// Child progress lands every 100ms — twice per idle window.
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				defaultActiveTurns.emitSynthetic(sess.ID, turn.TurnID, PatchEvent{
					Kind: canvasacp.EventKindActivity, Title: "child step", Status: "running",
				})
			}
		}
	}()
	err = <-sendErr
	close(stop)
	wg.Wait()

	require.NoError(t, err)
	for _, ev := range out.Events {
		if ev.Kind == canvasacp.EventKindError && strings.Contains(ev.Detail, "idle timeout") {
			t.Fatalf("parent turn died of idle timeout despite child heartbeats: %+v", ev)
		}
	}
}

// TestSubagentHeartbeatKeepsSilentChildParentAlive: with the heartbeat
// interval shortened to ~10ms, a parent provider whose stream stays silent
// for 600ms (idle window 200ms) survives on heartbeat touches alone — the
// silent-child case of Review Focus #1, where no child progress ever lands.
// The heartbeat is emitted live but never persisted.
func TestSubagentHeartbeatKeepsSilentChildParentAlive(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	t.Cleanup(ResetForTest)

	oldInterval := subagentHeartbeatInterval
	subagentHeartbeatInterval = 10 * time.Millisecond
	t.Cleanup(func() { subagentHeartbeatInterval = oldInterval })

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	prov := &keepaliveTestProvider{idle: 200 * time.Millisecond, silent: 600 * time.Millisecond}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "h-heartbeat-silent", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	var mu sync.Mutex
	var live []PatchEvent
	done := make(chan error, 1)
	go func() {
		_, serr := StreamChatWithAttachments(sess.ID, "delegate the slow silent work", "",
			func(ev PatchEvent, _ int, _ string) {
				mu.Lock()
				live = append(live, ev)
				mu.Unlock()
			})
		done <- serr
	}()

	var turn ActiveChatTurn
	require.Eventually(t, func() bool {
		turn = GetActiveChatTurn(sess.ID)
		return turn.Active
	}, 2*time.Second, 10*time.Millisecond)

	// A silent child: nothing but the RunSubagent heartbeat touches the turn.
	stop := startSubagentHeartbeat(func(ev PatchEvent) {
		defaultActiveTurns.emitSynthetic(sess.ID, turn.TurnID, ev)
	}, "explorer")

	require.NoError(t, <-done)
	stop()

	mu.Lock()
	var sawHeartbeatLive bool
	for _, ev := range live {
		if ev.Kind == canvasacp.EventKindError && strings.Contains(ev.Detail, "idle timeout") {
			mu.Unlock()
			t.Fatalf("parent turn died of idle timeout despite heartbeats: %+v", ev)
		}
		if ev.Kind == canvasacp.EventKindSession && strings.EqualFold(ev.Status, "heartbeat") {
			sawHeartbeatLive = true
		}
	}
	mu.Unlock()
	assert.True(t, sawHeartbeatLive, "heartbeat must reach the live turn")

	msgs, err := ChatHistory(sess.ID, 100)
	require.NoError(t, err)
	for _, m := range msgs {
		if m.Role == "assistant" && m.ActivityJSON != nil {
			assert.NotContains(t, *m.ActivityJSON, "heartbeat")
		}
	}
}

// TestSubagentHeartbeatNotPersisted: a session heartbeat reaches the live turn
// (via the host route and via emitSynthetic, the ticker path) but never lands
// in the persisted activity_json, while normal child progress still does.
func TestSubagentHeartbeatNotPersisted(t *testing.T) {
	_, b := setupToolsTestBoard(t)
	ResetForTest()
	t.Cleanup(ResetForTest)

	sess, err := StartChatWithOptions(b.ID, "opencode", "fake-default", "[]", StartChatOptions{})
	require.NoError(t, err)

	release := make(chan PatchEvent, 4)
	sendStarted := make(chan struct{})
	prov := &scriptedChatProvider{
		onSend: func(ctx context.Context, _ SessionHandle, _ string, out chan<- PatchEvent) {
			close(sendStarted)
			for {
				select {
				case <-ctx.Done():
					return
				case ev, ok := <-release:
					if !ok {
						return
					}
					out <- ev
				}
			}
		},
	}
	defaultChatStore.set(sess.ID, chatEntry{
		provider: prov,
		handle:   SessionHandle{ID: "h-heartbeat", Provider: canvasacp.ProviderOpenCode, BoardID: b.ID, Model: "fake-default"},
	})
	t.Cleanup(func() { defaultChatStore.delete(sess.ID) })

	var mu sync.Mutex
	var live []PatchEvent
	done := make(chan error, 1)
	go func() {
		_, serr := StreamChatWithAttachments(sess.ID, "delegate the work", "",
			func(ev PatchEvent, _ int, _ string) {
				mu.Lock()
				live = append(live, ev)
				mu.Unlock()
			})
		done <- serr
	}()
	select {
	case <-sendStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("provider Send never ran")
	}
	var turn ActiveChatTurn
	require.Eventually(t, func() bool {
		turn = GetActiveChatTurn(sess.ID)
		return turn.Active
	}, 2*time.Second, 10*time.Millisecond)

	// The heartbeat is accepted by the host route and delivered to the turn.
	srv, c := startHostDispatchServer(t, nil)
	token := srv.MintSession(sess.ID, b.ID)
	status, decoded := postSubagentEvent(t, c, token, map[string]any{
		"turn_id": turn.TurnID,
		"event":   map[string]any{"kind": "session", "status": "heartbeat", "agent": "explorer"},
	})
	require.Equal(t, http.StatusOK, status, "body: %v", decoded)
	assert.Equal(t, true, decoded["delivered"])

	// The RunSubagent ticker path bypasses the forwarder straight to OnEvent,
	// which lands here; normal child progress lands alongside it.
	require.True(t, defaultActiveTurns.emitSynthetic(sess.ID, turn.TurnID, PatchEvent{
		Kind: canvasacp.EventKindSession, Status: "heartbeat", Agent: "explorer",
	}))
	require.True(t, defaultActiveTurns.emitSynthetic(sess.ID, turn.TurnID, PatchEvent{
		Kind: canvasacp.EventKindActivity, Title: "child step", Status: "running",
	}))

	// The provider's own reply keeps the turn substantive; the child progress
	// above is what the persistence assertion inspects.
	release <- PatchEvent{Kind: canvasacp.EventKindText, Reply: "delegated done"}
	close(release)
	require.NoError(t, <-done)

	mu.Lock()
	var sawHeartbeatLive bool
	for _, ev := range live {
		if ev.Kind == canvasacp.EventKindSession && strings.EqualFold(ev.Status, "heartbeat") {
			sawHeartbeatLive = true
		}
	}
	mu.Unlock()
	assert.True(t, sawHeartbeatLive, "heartbeat must reach the live turn")

	msgs, err := ChatHistory(sess.ID, 100)
	require.NoError(t, err)
	var assistant *ChatMessage
	for i := range msgs {
		if msgs[i].Role == "assistant" {
			assistant = &msgs[i]
		}
	}
	require.NotNil(t, assistant, "expected a persisted assistant message")
	require.NotNil(t, assistant.ActivityJSON)
	assert.NotContains(t, *assistant.ActivityJSON, "heartbeat")
	assert.Contains(t, *assistant.ActivityJSON, "child step")
}
