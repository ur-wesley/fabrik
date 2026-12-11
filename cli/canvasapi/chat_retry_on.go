// "Retry on X" chip interception (final review I1): after a turn fails with
// output already streamed, the backend attaches a "Retry on B" follow-up chip
// whose prompt is the literal text "Retry on B". This file makes that chip
// real: a user message matching ^Retry on (\S+)$ (case-insensitive) that
// resolves to a configured provider instance (or instance:model) switches the
// session via the SetChatProvider path, emits one visible activity event
// naming old target, new target and the "user retry" reason, and re-sends the
// session's previous user message on the new provider instead of the literal
// chip text. An unresolvable token passes through unchanged.
package canvasapi

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
)

// retryOnPattern matches a whole "Retry on <target>" message (the follow-up
// chip prompt for a post-output failure): case-insensitive, whole message,
// target is one non-space token ("b" or "b:model").
var retryOnPattern = regexp.MustCompile(`(?i)^\s*retry\s+on\s+(\S+)\s*$`)

// parseRetryOnTarget returns the captured target of a "Retry on X" message.
func parseRetryOnTarget(message string) (string, bool) {
	m := retryOnPattern.FindStringSubmatch(message)
	if m == nil {
		return "", false
	}
	if token := strings.TrimSpace(m[1]); token != "" {
		return token, true
	}
	return "", false
}

// resolveRetryOnTarget resolves a "Retry on" token to a configured provider
// instance (or instance:model). An unresolvable token is not an error: the
// message is sent through unchanged so nothing is swallowed silently.
func resolveRetryOnTarget(ctx context.Context, token string) (provider, model string, ok bool) {
	name, mod := token, ""
	if i := strings.Index(name, ":"); i >= 0 {
		mod = strings.TrimSpace(name[i+1:])
		name = strings.TrimSpace(name[:i])
	}
	id, _, err := resolveProviderOrInstance(ctx, name)
	if err != nil || strings.TrimSpace(id) == "" {
		return "", "", false
	}
	return id, mod, true
}

// lastUserMessageText returns the session's most recent persisted non-empty
// user message: the turn a "Retry on X" chip re-sends on the new provider.
func lastUserMessageText(sid string) (string, bool) {
	msgs, err := ChatHistory(sid, -1)
	if err != nil {
		return "", false
	}
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			if body := strings.TrimSpace(msgs[i].Body); body != "" {
				return msgs[i].Body, true
			}
		}
	}
	return "", false
}

// applyRetryOnSwitch intercepts a "Retry on <target>" user message before the
// turn begins: it switches the session to the resolved target, rewrites the
// send to the session's previous user message, and returns the visible switch
// activity event to emit. It returns nil (message untouched) when the text is
// not a retry, the token resolves to no configured provider, the session is
// already on the target, no previous user message exists, or the switch
// itself fails.
func applyRetryOnSwitch(ctx context.Context, sid string, sess *ACPSession, message *string) *PatchEvent {
	token, ok := parseRetryOnTarget(*message)
	if !ok {
		return nil
	}
	provider, model, ok := resolveRetryOnTarget(ctx, token)
	if !ok {
		return nil
	}
	if strings.TrimSpace(model) == "" {
		model = strings.TrimSpace(sess.Model)
	}
	if strings.TrimSpace(model) == "" {
		model = failoverDefaultModel(ctx, provider)
	}
	newTarget := failoverTargetName(provider, model)
	oldTarget := failoverTargetName(sess.Provider, sess.Model)
	if strings.EqualFold(oldTarget, newTarget) {
		return nil
	}
	prev, ok := lastUserMessageText(sid)
	if !ok {
		return nil
	}
	switched, serr := SetChatProvider(sid, provider, model)
	if serr != nil {
		return nil
	}
	*sess = switched
	*message = prev
	return &PatchEvent{
		Kind:   canvasacp.EventKindActivity,
		Title:  "Switched to " + failoverTargetName(switched.Provider, switched.Model),
		Status: "done",
		Detail: oldTarget + " -> " + failoverTargetName(switched.Provider, switched.Model) + " (user retry)",
		TS:     time.Now().UnixMilli(),
	}
}
