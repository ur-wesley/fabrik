package canvasacp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const agentSendTimeout = 5 * time.Minute

const queueAgentSendTimeout = 2 * time.Hour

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

func activityCancelDetail(parent, timed context.Context, runErr error, agent string) string {
	if timed != nil && errors.Is(timed.Err(), context.DeadlineExceeded) {
		msg := fmt.Sprintf("agent run timed out after %s", sendTimeoutFor(agent))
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
