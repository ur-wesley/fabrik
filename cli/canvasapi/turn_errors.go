package canvasapi

import (
	"errors"
	"regexp"
	"strings"
)

// TurnErrClass names the kind of a chat-turn failure so later tasks (provider
// failover, subagent retry) can switch on it without string matching.
type TurnErrClass string

const (
	TurnErrStale        TurnErrClass = "stale_session"
	TurnErrRateLimited  TurnErrClass = "rate_limited"
	TurnErrQuota        TurnErrClass = "quota_exhausted"
	TurnErrAuth         TurnErrClass = "auth_failed"
	TurnErrProviderDown TurnErrClass = "provider_unavailable"
	TurnErrInFlight     TurnErrClass = "turn_in_flight"
	TurnErrUnknown      TurnErrClass = "unknown"
)

// Failoverable reports whether a failed turn is worth retrying on another
// provider: rate, quota, auth and down errors may clear elsewhere, while a
// stale binding, a busy session or an unknown error must not.
func (c TurnErrClass) Failoverable() bool {
	switch c {
	case TurnErrRateLimited, TurnErrQuota, TurnErrAuth, TurnErrProviderDown:
		return true
	case TurnErrStale, TurnErrInFlight, TurnErrUnknown:
		return false
	default:
		return false
	}
}

// staleSessionPatterns are the provider-native "unknown conversation" errors
// that mean the resume ID expired and a clear-and-replay retry can heal (E12).
// Kept here next to the classifier; isStaleProviderSessionError delegates to
// classifyTurnError so both stay in agreement.
var staleSessionPatterns = [...]string{
	"session not found",
	"no conversation found",
	"invalid session",
	"unknown session",
	"conversation not found",
}

// rateLimitedPatterns match provider rate-limit rejections. The bare "429"
// code is matched with a digit boundary (rateLimitCodeRe), so "4290" never
// counts as a rate limit.
var rateLimitedPatterns = [...]string{
	"too many requests",
	"rate_limit",
	"rate limit",
	"overloaded",
}

// quotaPatterns match exhausted quota or credit rejections.
var quotaPatterns = [...]string{
	"usage limit reached",
	"insufficient_quota",
	"insufficient quota",
	"credit balance is too low",
}

// authPatterns match missing or rejected provider credentials. The bare "401"
// code is matched with a digit boundary (authCodeRe), so "1401" never counts
// as an auth failure; the bare "/login" entry is gone (it matched file paths
// like "src/login/page.tsx") while "please run /login" keeps the real signal.
var authPatterns = [...]string{
	"invalid api key",
	"invalid_api_key",
	"not logged in",
	"please run /login",
	"unauthorized",
}

// rateLimitCodeRe matches a standalone 429: (^|\D) on the left and (\D|$)
// on the right, so "4290" or "1429" never match but "HTTP 429" does.
var rateLimitCodeRe = regexp.MustCompile(`(^|\D)429(\D|$)`)

// authCodeRe matches a standalone 401, same digit-boundary rule as above.
var authCodeRe = regexp.MustCompile(`(^|\D)401(\D|$)`)

// providerDownPatterns match a provider CLI that never ran or died on launch.
var providerDownPatterns = [...]string{
	"executable file not found",
	"connection refused",
	"econnreset",
	"econnrefused",
}

// classifyTurnError maps a turn failure to its TurnErrClass. ErrTurnInFlight
// wins via errors.Is (so wrapped TurnErrors count), then stale patterns win
// over the broader rate/quota/auth/down tables (legacy stale-retry semantics),
// then lowercase substring tables decide. Anything unrecognized is TurnErrUnknown.
func classifyTurnError(err error) TurnErrClass {
	if err == nil {
		return TurnErrUnknown
	}
	if errors.Is(err, ErrTurnInFlight) {
		return TurnErrInFlight
	}
	msg := strings.ToLower(err.Error())
	// Stale first: preserves the legacy isStaleProviderSessionError semantics
	// (true for any stale substring), so a message overlapping a broad rate /
	// auth pattern (e.g. "invalid session (401)") still counts as stale.
	if containsAny(msg, staleSessionPatterns[:]) {
		return TurnErrStale
	}
	if containsAny(msg, rateLimitedPatterns[:]) || rateLimitCodeRe.MatchString(msg) {
		return TurnErrRateLimited
	}
	if containsAny(msg, quotaPatterns[:]) {
		return TurnErrQuota
	}
	if containsAny(msg, authPatterns[:]) || authCodeRe.MatchString(msg) {
		return TurnErrAuth
	}
	if isBareExitStatus(msg) || containsAny(msg, providerDownPatterns[:]) {
		return TurnErrProviderDown
	}
	return TurnErrUnknown
}

// isBareExitStatus reports whether msg is exactly "exit status 1" or ends with
// it after a colon (a Go exec failure, optionally wrapped): other text after
// the status, or any other status code, is not a bare provider-down signal.
func isBareExitStatus(msg string) bool {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return false
	}
	// Only status 1 counts: "exit status 10" merely ends with "status 1".
	const bare = "exit status 1"
	if msg == bare || strings.HasSuffix(msg, ": "+bare) {
		return true
	}
	if !strings.HasSuffix(msg, bare) {
		return false
	}
	rest := strings.TrimSpace(strings.TrimSuffix(msg, bare))
	return rest == "" || strings.HasSuffix(rest, ":")
}

// containsAny reports whether msg contains any of the given patterns.
func containsAny(msg string, patterns []string) bool {
	for _, pattern := range patterns {
		if strings.Contains(msg, pattern) {
			return true
		}
	}
	return false
}
