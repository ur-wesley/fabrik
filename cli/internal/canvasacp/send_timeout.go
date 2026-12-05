package canvasacp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// agentSendTimeout is the default per-turn idle window: a turn is cancelled
// only after this long without any agent activity (streamed events, tool
// updates, permission/question replies), not after this long wall-clock.
const agentSendTimeout = 10 * time.Minute

const queueAgentSendTimeout = 2 * time.Hour

// errAgentIdleTimeout is the context cause when an agent turn is cancelled
// for producing no activity within its idle window.
var errAgentIdleTimeout = errors.New("fabrik: agent run idle timeout")

func sendTimeoutFor(agent string) time.Duration {
	return sendTimeoutForWithOptions(agent, AdapterOptions{})
}

func sendTimeoutForWithOptions(agent string, opts AdapterOptions) time.Duration {
	if opts.TimeoutSeconds > 0 {
		return time.Duration(opts.TimeoutSeconds) * time.Second
	}
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "queue-build", "queue-verify", "orchestrator", "build":
		return queueAgentSendTimeout
	default:
		return agentSendTimeout
	}
}

// withIdleTimeout returns a child context cancelled with errAgentIdleTimeout
// after d elapses without a reset call. Every streamed agent event, tool
// update, or permission/question reply must call reset to keep the turn
// alive. cancel stops the timer and releases resources; call it when the
// turn ends for any reason.
func withIdleTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc, func()) {
	if d <= 0 {
		d = agentSendTimeout
	}
	ctx, cancelCause := context.WithCancelCause(parent)
	var mu sync.Mutex
	stopped := false
	timer := time.AfterFunc(d, func() {
		cancelCause(errAgentIdleTimeout)
	})
	reset := func() {
		mu.Lock()
		defer mu.Unlock()
		if stopped {
			return
		}
		timer.Reset(d)
	}
	cancel := func() {
		mu.Lock()
		defer mu.Unlock()
		if stopped {
			return
		}
		stopped = true
		timer.Stop()
		cancelCause(nil)
	}
	return ctx, cancel, reset
}

// resetIdleFunc calls reset when non-nil, guarding adapters whose turn has
// no idle timer.
func resetIdleFunc(reset func()) {
	if reset != nil {
		reset()
	}
}

func activityCancelDetail(parent, timed context.Context, runErr error, idleFor time.Duration) string {
	if idleFor <= 0 {
		idleFor = agentSendTimeout
	}
	if timed != nil && errors.Is(context.Cause(timed), errAgentIdleTimeout) {
		msg := fmt.Sprintf("agent run timed out: no activity for %s", idleFor)
		if runErr != nil && !errors.Is(runErr, errAgentIdleTimeout) &&
			!errors.Is(runErr, context.Canceled) && !errors.Is(runErr, context.DeadlineExceeded) {
			if detail := strings.TrimSpace(runErr.Error()); detail != "" {
				return msg + ": " + detail
			}
		}
		return msg
	}
	if timed != nil && errors.Is(timed.Err(), context.DeadlineExceeded) {
		msg := fmt.Sprintf("agent run timed out after %s", idleFor)
		if runErr != nil {
			if detail := strings.TrimSpace(runErr.Error()); detail != "" && !errors.Is(runErr, context.DeadlineExceeded) {
				return msg + ": " + detail
			}
		}
		return msg
	}
	if parent != nil && parent.Err() != nil {
		return "agent run cancelled"
	}
	if runErr != nil {
		if detail := strings.TrimSpace(runErr.Error()); detail != "" {
			return detail
		}
	}
	return "agent run cancelled or timed out"
}
