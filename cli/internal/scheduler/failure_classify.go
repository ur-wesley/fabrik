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
	Code       string
	Class      FailureClass
	AutoRetry  bool
	MaxAttempts int
	BackoffMs  int
}

// ClassifyRunFailure maps provider/process errors to canonical codes.
// Returns (code, class, autoRetry, maxAttempts, backoffMs).
func ClassifyRunFailure(errText string) (string, string, bool, int, int) {
	p := classifyFailure(strings.ToLower(errText))
	return p.Code, string(p.Class), p.AutoRetry, p.MaxAttempts, p.BackoffMs
}

func classifyFailure(lower string) FailurePolicy {
	has := func(subs ...string) bool {
		for _, s := range subs {
			if strings.Contains(lower, s) {
				return true
			}
		}
		return false
	}
	// Never-retry first (specific).
	switch {
	case has("workflow_step_moved"):
		return FailurePolicy{Code: "platform.workflow_step_moved", Class: FailureClassRuntime, MaxAttempts: 1}
	case has("cancelled"), has("canceled"), has("context canceled"):
		return FailurePolicy{Code: "platform.cancelled", Class: FailureClassOther, MaxAttempts: 1}
	case has("missing_config"), has("missing config"), has("no api key"), has("api key"):
		if has("quota") || has("rate") || has("limit") {
			// fall through to rate handling below
			break
		}
		if has("auth") || has("unauthorized") || has("401") || has("forbidden") || has("403") || has("api key") || has("missing") {
			if has("missing") {
				return FailurePolicy{Code: "agent_error.missing_config", Class: FailureClassAuth, MaxAttempts: 1}
			}
			return FailurePolicy{Code: "agent_error.provider_auth_or_access", Class: FailureClassAuth, MaxAttempts: 1}
		}
	case has("auth"), has("unauthorized"), has("401"), has("forbidden"):
		return FailurePolicy{Code: "agent_error.provider_auth_or_access", Class: FailureClassAuth, MaxAttempts: 1}
	case has("quota"), has("insufficient"), has("billing"):
		return FailurePolicy{Code: "agent_error.provider_quota_limit", Class: FailureClassRate, MaxAttempts: 1}
	case has("context_overflow"), has("context too long"), has("too many tokens"), has("max tokens"):
		return FailurePolicy{Code: "agent_error.context_overflow", Class: FailureClassAgent, MaxAttempts: 1}
	}
	switch {
	case has("runtime_recovery"), has("recovery"):
		return FailurePolicy{Code: "platform.runtime_recovery", Class: FailureClassRuntime, AutoRetry: true, MaxAttempts: 2}
	case has("offline"), has("connection refused"), has("econnrefused"), has("hostipc"):
		return FailurePolicy{Code: "platform.runtime_offline", Class: FailureClassRuntime, AutoRetry: true, MaxAttempts: 2}
	case has("timeout"), has("timed out"), has("deadline exceeded"):
		if has("agent") {
			return FailurePolicy{Code: "agent_error.agent_timeout", Class: FailureClassTimeout, MaxAttempts: 1}
		}
		return FailurePolicy{Code: "platform.timeout", Class: FailureClassTimeout, AutoRetry: true, MaxAttempts: 2}
	case has("capacity"), has("rate limit"), has("429"), has("too many requests"):
		return FailurePolicy{Code: "agent_error.provider_capacity_or_rate_limit", Class: FailureClassRate, MaxAttempts: 1}
	case has("network"), has("econnreset"), has("eai_again"), has("socket"), has("econnaborted"), has("fetch failed"):
		return FailurePolicy{Code: "agent_error.provider_network", Class: FailureClassProvider, AutoRetry: true, MaxAttempts: 3, BackoffMs: 5000}
	case has("model_not_found"), has("model not found"), has("unknown model"):
		return FailurePolicy{Code: "agent_error.model_not_found_or_unavailable", Class: FailureClassProvider, MaxAttempts: 1}
	case has("invalid_request"), has("invalid request"), has("bad request"), has("400"):
		return FailurePolicy{Code: "agent_error.api_invalid_request", Class: FailureClassProvider, MaxAttempts: 1}
	case has("server error"), has("internal error"), has("500"), has("502"), has("503"):
		return FailurePolicy{Code: "agent_error.provider_server_error", Class: FailureClassProvider, MaxAttempts: 1}
	case has("environment_prepare_failed"), has("prepare failed"), has("worktree"):
		return FailurePolicy{Code: "platform.environment_prepare_failed", Class: FailureClassRuntime, MaxAttempts: 1}
	case has("blocked"):
		return FailurePolicy{Code: "agent_error.agent_blocked", Class: FailureClassAgent, MaxAttempts: 1}
	case has("process"), has("exit"), has("failed"):
		return FailurePolicy{Code: "agent_error.process_failure", Class: FailureClassAgent, MaxAttempts: 1}
	case lower == "" || has("unknown"):
		return FailurePolicy{Code: "agent_error.unknown", Class: FailureClassOther, MaxAttempts: 1}
	}
	if strings.TrimSpace(lower) == "" {
		return FailurePolicy{Code: "agent_error.unknown", Class: FailureClassOther, MaxAttempts: 1}
	}
	return FailurePolicy{Code: "agent_error.unknown", Class: FailureClassOther, MaxAttempts: 1}
}
