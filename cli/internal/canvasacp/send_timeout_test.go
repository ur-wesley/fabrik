package canvasacp

import (
	"context"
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

func TestActivityCancelDetailDeadlineIncludesDuration(t *testing.T) {
	parent := context.Background()
	timed, cancel := context.WithTimeout(parent, time.Millisecond)
	defer cancel()
	time.Sleep(2 * time.Millisecond)

	detail := activityCancelDetail(parent, timed, timed.Err(), "queue-build")
	if !strings.Contains(detail, "timed out after 2h0m0s") {
		t.Fatalf("detail %q missing queue timeout duration", detail)
	}
}

func TestActivityCancelDetailUserCancel(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	detail := activityCancelDetail(parent, parent, parent.Err(), "queue-build")
	if detail != "agent run cancelled" {
		t.Fatalf("detail %q want user cancel message", detail)
	}
}

func TestQueueJobCancelDetailPreservedInErrorText(t *testing.T) {
	parent := context.Background()
	timed, cancel := context.WithTimeout(parent, time.Millisecond)
	defer cancel()
	time.Sleep(2 * time.Millisecond)

	detail := activityCancelDetail(
		parent, timed, fmt.Errorf("fabrik: read opencode events: %w", timed.Err()), "queue-build",
	)
	if !strings.Contains(detail, "timed out after 2h0m0s") {
		t.Fatalf("detail %q missing timeout", detail)
	}
	if streamErr := fmt.Errorf("%s", detail); !strings.Contains(streamErr.Error(), "2h0m0s") {
		t.Fatalf("stream error %q missing duration", streamErr)
	}
}
