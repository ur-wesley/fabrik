package scheduler

import "strings"

// FailureClass is the analytics class for a failure code.
type FailureClass string

const (
	FailureClassAuth     FailureClass = "auth"
	FailureClassRate     FailureClass = "rate_limit"
	FailureClassTimeout  FailureClass = "timeout"
	FailureClassProvider FailureClass = "provider"
	FailureClassRuntime  FailureClass = "runtime"
	FailureClassAgent    FailureClass = "agent"
	FailureClassOther    FailureClass = "other"
)

// FailurePolicy is the retry policy for a failure code.
type FailurePolicy struct {
	Code        string
	Class       FailureClass
	AutoRetry   bool
	MaxAttempts int
	BackoffMs   int
}

// ClassifyRunFailure maps provider/process errors to canonical codes.
// Returns (code, class, autoRetry, maxAttempts, backoffMs).
func ClassifyRunFailure(errText string) (string, string, bool, int, int) {
	p := classifyFailure(strings.ToLower(errText))
	return p.Code, string(p.Class), p.AutoRetry, p.MaxAttempts, p.BackoffMs
}

// substringHas reports whether the lowered error text contains any of the given
// substrings.
type substringHas func(subs ...string) bool

// classifyFailure walks the never-retry rules first, then the retryable ones, so a
// specific non-retryable cause always wins over a generic retryable signal.
func classifyFailure(lower string) FailurePolicy {
	has := substringHas(func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(lower, s) {
				return true
			}
		}
		return false
	})
	if p, ok := neverRetryPolicy(has); ok {
		return p
	}
	if p, ok := retryablePolicy(has); ok {
		return p
	}
	return FailurePolicy{Code: "agent_error.unknown", Class: FailureClassOther, MaxAttempts: 1}
}

// neverRetryPolicy covers causes where a retry cannot help.
func neverRetryPolicy(has substringHas) (FailurePolicy, bool) {
	switch {
	case has("workflow_step_moved"):
		return FailurePolicy{Code: "platform.workflow_step_moved", Class: FailureClassRuntime, MaxAttempts: 1}, true
	case has("cancelled", "canceled", "context canceled"):
		return FailurePolicy{Code: "platform.cancelled", Class: FailureClassOther, MaxAttempts: 1}, true
	case has("missing_config", "missing config", "no api key", "api key"):
		return missingConfigPolicy(has)
	case has("auth", "unauthorized", "401", "forbidden"):
		return FailurePolicy{Code: "agent_error.provider_auth_or_access", Class: FailureClassAuth, MaxAttempts: 1}, true
	case has("quota", "insufficient", "billing"):
		return FailurePolicy{Code: "agent_error.provider_quota_limit", Class: FailureClassRate, MaxAttempts: 1}, true
	case has("context_overflow", "context too long", "too many tokens", "max tokens"):
		return FailurePolicy{Code: "agent_error.context_overflow", Class: FailureClassAgent, MaxAttempts: 1}, true
	}
	return FailurePolicy{}, false
}

// missingConfigPolicy resolves the config-shaped errors, which are auth failures
// unless the text is really about quota or rate.
func missingConfigPolicy(has substringHas) (FailurePolicy, bool) {
	if has("quota", "rate", "limit") {
		return FailurePolicy{}, false
	}
	if has("auth", "unauthorized", "401", "forbidden", "403", "api key", "missing") {
		if has("missing") {
			return FailurePolicy{Code: "agent_error.missing_config", Class: FailureClassAuth, MaxAttempts: 1}, true
		}
		return FailurePolicy{Code: "agent_error.provider_auth_or_access", Class: FailureClassAuth, MaxAttempts: 1}, true
	}
	return FailurePolicy{}, false
}

// retryablePolicy covers transient causes worth another attempt.
func retryablePolicy(has substringHas) (FailurePolicy, bool) {
	switch {
	case has("runtime_recovery", "recovery"):
		return FailurePolicy{Code: "platform.runtime_recovery", Class: FailureClassRuntime, AutoRetry: true,
			MaxAttempts: 2}, true
	case has("offline", "connection refused", "econnrefused", "hostipc"):
		return FailurePolicy{Code: "platform.runtime_offline", Class: FailureClassRuntime, AutoRetry: true,
			MaxAttempts: 2}, true
	case has("timeout", "timed out", "deadline exceeded"):
		return timeoutPolicy(has), true
	case has("capacity", "rate limit", "429", "too many requests"):
		return FailurePolicy{Code: "agent_error.provider_capacity_or_rate_limit", Class: FailureClassRate,
			MaxAttempts: 1}, true
	case has("network", "econnreset", "eai_again", "socket", "econnaborted", "fetch failed"):
		return FailurePolicy{Code: "agent_error.provider_network", Class: FailureClassProvider,
			AutoRetry: true, MaxAttempts: 3, BackoffMs: 5000}, true
	case has("model_not_found", "model not found", "unknown model"):
		return FailurePolicy{Code: "agent_error.model_not_found_or_unavailable", Class: FailureClassProvider,
			MaxAttempts: 1}, true
	case has("invalid_request", "invalid request", "bad request", "400"):
		return FailurePolicy{Code: "agent_error.api_invalid_request", Class: FailureClassProvider, MaxAttempts: 1}, true
	case has("server error", "internal error", "500", "502", "503"):
		return FailurePolicy{Code: "agent_error.provider_server_error", Class: FailureClassProvider, MaxAttempts: 1}, true
	case has("environment_prepare_failed", "prepare failed", "worktree"):
		return FailurePolicy{Code: "platform.environment_prepare_failed", Class: FailureClassRuntime, MaxAttempts: 1}, true
	case has("blocked"):
		return FailurePolicy{Code: "agent_error.agent_blocked", Class: FailureClassAgent, MaxAttempts: 1}, true
	case has("process", "exit", "failed"):
		return FailurePolicy{Code: "agent_error.process_failure", Class: FailureClassAgent, MaxAttempts: 1}, true
	}
	return FailurePolicy{}, false
}

// timeoutPolicy distinguishes an agent-side timeout from a platform one.
func timeoutPolicy(has substringHas) FailurePolicy {
	if has("agent") {
		return FailurePolicy{Code: "agent_error.agent_timeout", Class: FailureClassTimeout, MaxAttempts: 1}
	}
	return FailurePolicy{Code: "platform.timeout", Class: FailureClassTimeout, AutoRetry: true, MaxAttempts: 2}
}
