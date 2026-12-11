package canvasacp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSendTimeoutForQueueBuildIsTwoHours(t *testing.T) {
	if got := sendTimeoutFor("queue-build"); got != queueAgentSendTimeout {
		t.Fatalf("queue-build timeout: got %v want %v", got, queueAgentSendTimeout)
	}
	if got := sendTimeoutFor("queue-verify"); got != queueAgentSendTimeout {
		t.Fatalf("queue-verify timeout: got %v want %v", got, queueAgentSendTimeout)
	}
	if got := sendTimeoutFor("orchestrator"); got != queueAgentSendTimeout {
		t.Fatalf("orchestrator timeout: got %v want %v", got, queueAgentSendTimeout)
	}
	if got := sendTimeoutFor("build"); got != queueAgentSendTimeout {
		t.Fatalf("build timeout: got %v want %v", got, queueAgentSendTimeout)
	}
	if got := sendTimeoutFor("canvas"); got != agentSendTimeout {
		t.Fatalf("canvas timeout: got %v want %v", got, agentSendTimeout)
	}
}

func TestSendTimeoutForExplicitOverrideWins(t *testing.T) {
	if got := sendTimeoutForWithOptions("queue-build", AdapterOptions{TimeoutSeconds: 30}); got != 30*time.Second {
		t.Fatalf("override timeout: got %v want %v", got, 30*time.Second)
	}
	if got := sendTimeoutForWithOptions("canvas", AdapterOptions{TimeoutSeconds: 0}); got != agentSendTimeout {
		t.Fatalf("zero timeout: got %v want per-agent default %v", got, agentSendTimeout)
	}
}

func TestActivityCancelDetailIdleIncludesEffectiveDuration(t *testing.T) {
	parent := context.Background()
	idleFor := 10 * time.Minute
	timed, cancel, _ := withIdleTimeout(parent, 20*time.Millisecond)
	defer cancel()
	<-timed.Done()

	detail := activityCancelDetail(parent, timed, timed.Err(), idleFor)
	if !strings.Contains(detail, "no activity for 10m0s") {
		t.Fatalf("detail %q missing idle duration", detail)
	}
	// The effective duration wins even when the agent differs from the default.
	if strings.Contains(detail, "5m0s") {
		t.Fatalf("detail %q must not print a stale wall-clock default", detail)
	}
}

func TestActivityCancelDetailWallClockIncludesEffectiveDuration(t *testing.T) {
	parent := context.Background()
	timed, cancel := context.WithTimeout(parent, time.Millisecond)
	defer cancel()
	// Wait for the deadline instead of sleeping: a fixed sleep races the timer.
	<-timed.Done()

	detail := activityCancelDetail(parent, timed, timed.Err(), queueAgentSendTimeout)
	if !strings.Contains(detail, "2h0m0s") {
		t.Fatalf("detail %q missing queue timeout duration", detail)
	}
}

func TestActivityCancelDetailUserCancel(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	timed, stop, _ := withIdleTimeout(parent, time.Minute)
	defer stop()
	detail := activityCancelDetail(parent, timed, parent.Err(), agentSendTimeout)
	if detail != "agent run cancelled" {
		t.Fatalf("detail %q want user cancel message", detail)
	}
}

func TestQueueJobCancelDetailPreservedInErrorText(t *testing.T) {
	parent := context.Background()
	idleFor := 10 * time.Minute
	timed, cancel, _ := withIdleTimeout(parent, 20*time.Millisecond)
	defer cancel()
	<-timed.Done()

	detail := activityCancelDetail(
		parent, timed, fmt.Errorf("fabrik: read opencode events: %w", timed.Err()), idleFor,
	)
	if !strings.Contains(detail, "no activity for 10m0s") {
		t.Fatalf("detail %q missing idle timeout", detail)
	}
	if streamErr := fmt.Errorf("%s", detail); !strings.Contains(streamErr.Error(), "10m0s") {
		t.Fatalf("stream error %q missing duration", streamErr.Error())
	}
}

func TestIdleTimeoutFiresWithoutActivity(t *testing.T) {
	timed, cancel, _ := withIdleTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	select {
	case <-timed.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("idle context did not fire")
	}
	if !errors.Is(context.Cause(timed), errAgentIdleTimeout) {
		t.Fatalf("cause = %v, want errAgentIdleTimeout", context.Cause(timed))
	}
}

func TestIdleTimeoutResetKeepsRunAlive(t *testing.T) {
	const window = 50 * time.Millisecond
	timed, cancel, reset := withIdleTimeout(context.Background(), window)
	defer cancel()
	// Simulate steady agent output: reset twice per window for well past
	// the idle window. The turn must survive.
	deadline := time.Now().Add(5 * window)
	for time.Now().Before(deadline) {
		select {
		case <-timed.Done():
			t.Fatalf("idle context fired despite resets: %v", context.Cause(timed))
		default:
		}
		reset()
		time.Sleep(window / 2)
	}
	select {
	case <-timed.Done():
		t.Fatalf("idle context fired despite resets: %v", context.Cause(timed))
	default:
	}
	// Without resets the window expires and the cause is the idle sentinel.
	select {
	case <-timed.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("idle context did not fire after resets stopped")
	}
	if !errors.Is(context.Cause(timed), errAgentIdleTimeout) {
		t.Fatalf("cause = %v, want errAgentIdleTimeout", context.Cause(timed))
	}
	detail := activityCancelDetail(context.Background(), timed, timed.Err(), window)
	if !strings.Contains(detail, "no activity for 50ms") {
		t.Fatalf("detail %q missing idle window", detail)
	}
}

func TestIdleTimeoutCancelStopsTimer(t *testing.T) {
	timed, cancel, _ := withIdleTimeout(context.Background(), 30*time.Millisecond)
	cancel()
	time.Sleep(3 * 30 * time.Millisecond)
	select {
	case <-timed.Done():
	default:
		t.Fatal("cancelled context should be done")
	}
	if errors.Is(context.Cause(timed), errAgentIdleTimeout) {
		t.Fatal("cancel must not report the idle cause")
	}
}

func TestOpenCodeTouchTurnResetsIdleTimer(t *testing.T) {
	a := NewOpenCodeAdapter(nil)
	h, err := a.StartSession(context.Background(), "board-1", "model-1", nil)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	timed, cancel, reset := withIdleTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	a.mu.Lock()
	a.active[h.ID] = &activeTurn{cancel: cancel, resetIdle: reset}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.active, h.ID)
		a.mu.Unlock()
	}()
	// Touch twice per idle window for three windows: the turn must survive.
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		a.TouchTurn(h)
		select {
		case <-timed.Done():
			t.Fatalf("idle timer fired despite TouchTurn: %v", context.Cause(timed))
		default:
		}
		time.Sleep(50 * time.Millisecond)
	}
	select {
	case <-timed.Done():
		t.Fatalf("idle timer fired despite TouchTurn: %v", context.Cause(timed))
	default:
	}
	// Without an active turn TouchTurn is a no-op, never a panic.
	a.TouchTurn(SessionHandle{ID: "no-such-session"})
}

func TestCursorTouchTurnCallsActiveReset(t *testing.T) {
	a := NewCursorAdapter(nil)
	h, err := a.StartSession(context.Background(), "board-1", "model-1", nil)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	touched := make(chan struct{}, 1)
	a.mu.Lock()
	a.active[h.ID] = &activeTurn{resetIdle: func() {
		select {
		case touched <- struct{}{}:
		default:
		}
	}}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.active, h.ID)
		a.mu.Unlock()
	}()
	a.TouchTurn(h)
	select {
	case <-touched:
	case <-time.After(time.Second):
		t.Fatal("TouchTurn did not reset the active turn's idle timer")
	}
	a.TouchTurn(SessionHandle{ID: "no-such-session"})
	select {
	case <-touched:
		t.Fatal("TouchTurn without an active turn must be a no-op")
	default:
	}
}

func TestAntigravityTouchTurnCallsActiveReset(t *testing.T) {
	a := NewAntigravityAdapter(nil)
	h, err := a.StartSession(context.Background(), "board-1", "model-1", nil)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	touched := make(chan struct{}, 1)
	a.mu.Lock()
	a.active[h.ID] = &activeTurn{resetIdle: func() {
		select {
		case touched <- struct{}{}:
		default:
		}
	}}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.active, h.ID)
		a.mu.Unlock()
	}()
	a.TouchTurn(h)
	select {
	case <-touched:
	case <-time.After(time.Second):
		t.Fatal("TouchTurn did not reset the active turn's idle timer")
	}
	a.TouchTurn(SessionHandle{ID: "no-such-session"})
	select {
	case <-touched:
		t.Fatal("TouchTurn without an active turn must be a no-op")
	default:
	}
}

func TestClaudeTouchTurnCallsActiveReset(t *testing.T) {
	a := NewClaudeAdapter(nil)
	h, err := a.StartSession(context.Background(), "board-1", "model-1", nil)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	touched := make(chan struct{}, 1)
	a.mu.Lock()
	a.active[h.ID] = &claudeActiveTurn{resetIdle: func() {
		select {
		case touched <- struct{}{}:
		default:
		}
	}}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.active, h.ID)
		a.mu.Unlock()
	}()
	a.TouchTurn(h)
	select {
	case <-touched:
	case <-time.After(time.Second):
		t.Fatal("TouchTurn did not reset the active turn's idle timer")
	}
	a.TouchTurn(SessionHandle{ID: "no-such-session"})
	select {
	case <-touched:
		t.Fatal("TouchTurn without an active turn must be a no-op")
	default:
	}
}

func TestStdioTouchTurnCallsActiveReset(t *testing.T) {
	a := NewStdioACPAdapter(AdapterOptions{})
	h, err := a.StartSession(context.Background(), "board-1", "model-1", nil)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	touched := make(chan struct{}, 1)
	a.mu.Lock()
	a.active[h.ID] = &stdioActiveTurn{resetIdle: func() {
		select {
		case touched <- struct{}{}:
		default:
		}
	}}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.active, h.ID)
		a.mu.Unlock()
	}()
	a.TouchTurn(h)
	select {
	case <-touched:
	case <-time.After(time.Second):
		t.Fatal("TouchTurn did not reset the active turn's idle timer")
	}
	a.TouchTurn(SessionHandle{ID: "no-such-session"})
	select {
	case <-touched:
		t.Fatal("TouchTurn without an active turn must be a no-op")
	default:
	}
}

func TestExecTouchTurnIsNoOp(t *testing.T) {
	a := NewExecAdapter("test-instance", ProviderInstanceConfig{ID: "test-instance"})
	h, err := a.StartSession(context.Background(), "board-1", "model-1", nil)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	// The exec driver has no idle window: touching is always a safe no-op.
	a.TouchTurn(h)
	a.TouchTurn(SessionHandle{ID: "no-such-session"})
}
