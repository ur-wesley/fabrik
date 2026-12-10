package scheduler

import (
	"strings"
	"testing"
)

func TestClassifyRunFailureMatrix(t *testing.T) {
	cases := []struct {
		err       string
		code      string
		class     string
		autoRetry bool
		max       int
	}{
		{"runtime offline connection refused", "platform.runtime_offline", "runtime", true, 2},
		{"runtime_recovery interrupted", "platform.runtime_recovery", "runtime", true, 2},
		{"request timeout deadline exceeded", "platform.timeout", "timeout", true, 2},
		{"provider network econnreset socket hang up", "agent_error.provider_network", "provider", true, 3},
		{"401 unauthorized bad key", "agent_error.provider_auth_or_access", "auth", false, 1},
		{"quota exceeded billing limit", "agent_error.provider_quota_limit", "rate_limit", false, 1},
		{"context_overflow too many tokens", "agent_error.context_overflow", "agent", false, 1},
		{"missing_config no model", "agent_error.missing_config", "auth", false, 1},
		{"workflow_step_moved stale", "platform.workflow_step_moved", "runtime", false, 1},
		{"context canceled", "platform.cancelled", "other", false, 1},
		{"something exploded", "agent_error.unknown", "other", false, 1},
	}
	for _, c := range cases {
		code, class, auto, max, _ := ClassifyRunFailure(c.err)
		if code != c.code || class != c.class || auto != c.autoRetry || max != c.max {
			t.Errorf("ClassifyRunFailure(%q) = %q/%q/%v/%d, want %q/%q/%v/%d", c.err, code, class, auto,
				max, c.code, c.class, c.autoRetry, c.max)
		}
	}
	// Backoff for provider_network must be 5000.
	_, _, auto, max, backoff := ClassifyRunFailure("network econnreset")
	if !auto || backoff != 5000 {
		t.Fatalf("provider_network backoff = %d auto=%v max=%d", backoff, auto, max)
	}
	_ = strings.TrimSpace("ok")
}
