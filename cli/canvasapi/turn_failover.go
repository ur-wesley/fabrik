// Provider failover for chat turns (F3): when a turn fails with a
// failoverable error (rate limit, exhausted quota, auth failure, crashed CLI)
// before producing substantive output, the turn continues on the next
// configured FailoverChain target instead of pausing the message queue.
package canvasapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// nextFailoverTarget returns the first FailoverChain target that may take over
// a failed turn: parsed ("<provider-or-instance>[:<model>]"), enabled with a
// launchable binary, healthy, with a known model when one is named, and
// neither the current target nor already tried this turn. tried holds
// lowercased ids already attempted, both full target strings ("b:model") and
// bare provider ids ("b"): one provider gets one failover attempt per turn.
func nextFailoverTarget(
	ctx context.Context,
	cfg canvasstore.CanvasConfig,
	current string,
	tried map[string]bool,
) (provider, model string, ok bool) {
	chain := cfg.ACP.FailoverChain
	if len(chain) == 0 {
		return "", "", false
	}
	cur := strings.ToLower(strings.TrimSpace(current))
	curProvider := cur
	if i := strings.Index(cur, ":"); i >= 0 {
		curProvider = strings.TrimSpace(cur[:i])
	}
	specs := subagentTargetSpecs(cfg)
	index := subagentSpecIndex(specs)
	reg := subagentTargetRegistry(specs)
	healthy := failoverHealth(ctx)
	for _, raw := range chain {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		lower := strings.ToLower(clean)
		if lower == cur || tried[lower] {
			continue
		}
		spec, parsedModel, explicitModel, serr := parseSubagentTarget(reg, index, clean)
		if serr != nil {
			continue
		}
		specID := strings.ToLower(strings.TrimSpace(spec.ID))
		if specID == "" || specID == cur || specID == curProvider || tried[specID] {
			continue
		}
		if uerr := subagentTargetUsable(ctx, spec); uerr != nil {
			continue
		}
		if !healthy[specID] {
			continue
		}
		model := strings.TrimSpace(parsedModel)
		if explicitModel {
			if verr := validateSubagentModel(ctx, cfg, spec, model); verr != nil {
				continue
			}
		} else {
			model = ""
		}
		return spec.ID, model, true
	}
	return "", "", false
}

// failoverHealth maps lowercased target ids to their SubagentTargets health,
// which never starts a session or probes a provider CLI.
func failoverHealth(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	for _, t := range SubagentTargets(ctx) {
		out[strings.ToLower(strings.TrimSpace(t.ID))] = t.Healthy
	}
	return out
}

// failoverTargetName renders a "provider" or "provider:model" display name for
// switch activity and error messages.
func failoverTargetName(provider, model string) string {
	p := strings.TrimSpace(provider)
	if m := strings.TrimSpace(model); m != "" {
		return p + ":" + m
	}
	return p
}

// failoverEligible reports whether a failed turn may continue on another
// provider: a failoverable error class, no substantive output delivered yet,
// and the auto-failover toggle on.
func failoverEligible(failErr error, events []PatchEvent, autoFailover bool) bool {
	if !autoFailover || !classifyTurnError(failErr).Failoverable() {
		return false
	}
	return !hasNonErrorSubstantiveOutput(events)
}

// failoverSwitchEvent is the activity event persisted on the turn that took
// over: exactly one per switch, titled "Switched to B".
func failoverSwitchEvent(oldTarget string, class TurnErrClass, newTarget string) PatchEvent {
	return PatchEvent{
		Kind:   canvasacp.EventKindActivity,
		Title:  fmt.Sprintf("Switched to %s", newTarget),
		Status: "done",
		Detail: fmt.Sprintf("%s failed (%s); continuing on %s", oldTarget, class, newTarget),
		TS:     time.Now().UnixMilli(),
	}
}

// failoverExhaustedError is the final turn error when every target failed: it
// names every target tried in order so the queue pause explains itself.
func failoverExhaustedError(tried []string, lastErr error) error {
	route := strings.Join(tried, " -> ")
	if strings.TrimSpace(route) == "" {
		route = "no targets"
	}
	if lastErr == nil {
		return fmt.Errorf("fabrik: provider failover exhausted (tried %s)", route)
	}
	return fmt.Errorf("fabrik: provider failover exhausted (tried %s): %w", route, lastErr)
}

// failoverRetryActions builds the follow-up chips for a turn that failed with
// a failoverable error after output was already streamed, so no silent switch
// is possible. "Retry" re-sends the original user message; "Retry on B" is a
// plain prompt chip naming the next chain target. There is no /provider slash
// command, so the backend does not act on "Retry on" semantics beyond the
// chip text: clicking it sends the text as the next message.
func failoverRetryActions(originalMessage, nextTarget string) []canvasacp.SuggestedAction {
	actions := []canvasacp.SuggestedAction{
		{Label: "Retry", Prompt: originalMessage, Kind: "send"},
	}
	if strings.TrimSpace(nextTarget) != "" {
		actions = append(actions, canvasacp.SuggestedAction{
			Label:  fmt.Sprintf("Retry on %s", nextTarget),
			Prompt: fmt.Sprintf("Retry on %s", nextTarget),
			Kind:   "send",
		})
	}
	return actions
}

// switchChatProviderForFailoverFn switches the turn to another provider. It
// is a seam so failover tests can fail one target's switch without a DB.
//
//nolint:gochecknoglobals // test seam: one target's switch fails on demand.
var switchChatProviderForFailoverFn = switchChatProviderForFailover

// switchChatProviderForFailover moves the session to provider/model from inside
// its own active turn. Unlike SetChatProvider it must not claim the turn slot
// via beginHistoryChange: the failing turn already holds it.
func switchChatProviderForFailover(
	ctx context.Context,
	sess ACPSession,
	provider, model string,
) (ACPSession, error) {
	if strings.TrimSpace(model) == "" {
		model = strings.TrimSpace(sess.Model)
	}
	if strings.TrimSpace(model) == "" {
		model = failoverDefaultModel(ctx, provider)
	}
	switched, err := setChatProviderInner(ctx, sess.ID, provider, model)
	if err != nil {
		return ACPSession{}, err
	}
	defaultChatStore.delete(sess.ID)
	return switched, nil
}

// failoverDefaultModel resolves the model a bare chain entry ("provider", no
// ":model") switches to: the session keeps its own model when it has one,
// else the target's configured default. SetACPSessionProvider requires a
// non-empty model, so a bare entry on a modelless session still lands one.
func failoverDefaultModel(ctx context.Context, provider string) string {
	cfg := subagentConfig(ctx)
	if spec, ok := subagentSpecForProvider(cfg, provider); ok {
		if strings.TrimSpace(spec.DefaultModel) != "" {
			return strings.TrimSpace(spec.DefaultModel)
		}
	}
	return "default"
}

// markFailoverTried records display in attempt order and marks target and
// provider as attempted, so neither the chain entry nor the provider is
// picked again this turn.
func markFailoverTried(tried map[string]bool, triedOrder *[]string, display, target, provider string) {
	for _, key := range []string{target, provider} {
		if clean := strings.ToLower(strings.TrimSpace(key)); clean != "" {
			tried[clean] = true
		}
	}
	if triedOrder != nil {
		if clean := strings.TrimSpace(display); clean != "" {
			*triedOrder = append(*triedOrder, clean)
		}
	}
}

// failover switches the turn to the next FailoverChain target when failErr
// allows it, emitting the switch activity event live and recording it for the
// final persisted activity. It reports whether the turn should continue on the
// new provider, plus the joined switch errors when no target took over. A
// failed switch marks that target tried (in attempt order, so the exhausted
// error still names it) and moves to the next chain entry; every path out is
// bounded by the chain length.
func (a *chatTurnAttempts) failover(
	failErr error,
	events []PatchEvent,
	cfg canvasstore.CanvasConfig,
	tried map[string]bool,
	triedOrder *[]string,
	switchActivity *[]PatchEvent,
) (bool, error) {
	if !failoverEligible(failErr, events, cfg.ACP.AutoFailover) {
		return false, nil
	}
	var switchErrs []error
	for {
		oldTarget := failoverTargetName(a.sess.Provider, a.sess.Model)
		oldProvider := a.sess.Provider
		provider, model, ok := nextFailoverTarget(a.ctx, cfg, oldTarget, tried)
		if !ok {
			return false, errors.Join(switchErrs...)
		}
		switched, serr := switchChatProviderForFailoverFn(a.ctx, a.sess, provider, model)
		if serr != nil {
			display := failoverTargetName(provider, model)
			markFailoverTried(tried, triedOrder, display, failoverTargetName(provider, model), provider)
			switchErrs = append(switchErrs, fmt.Errorf("fabrik: switch to %s failed: %w", display, serr))
			continue
		}
		class := classifyTurnError(failErr)
		newTarget := failoverTargetName(switched.Provider, switched.Model)
		switchEv := failoverSwitchEvent(oldTarget, class, newTarget)
		a.recordAndEmit(switchEv)
		*switchActivity = append(*switchActivity, switchEv)
		a.sess = switched
		markFailoverTried(tried, nil, "", oldTarget, oldProvider)
		markFailoverTried(tried, triedOrder, newTarget, newTarget, switched.Provider)
		return true, nil
	}
}

// failoverCause chains a turn failure with the switch errors collected while
// trying the chain: without a switch failure the original error stands alone
// so existing assertions on its text keep passing.
func failoverCause(turnErr, switchErr error) error {
	if switchErr == nil {
		return turnErr
	}
	return errors.Join(turnErr, switchErr)
}

// attachFailoverRetryActions adds "Retry" / "Retry on B" follow-up chips to
// the turn's error event when a failoverable error arrived after output was
// already streamed, so no silent provider switch is possible. It is a no-op
// when failover is disabled or the error is not failoverable.
func (a *chatTurnAttempts) attachFailoverRetryActions(
	events *[]PatchEvent,
	streamErr error,
	cfg canvasstore.CanvasConfig,
	current string,
	tried map[string]bool,
) {
	if events == nil || !cfg.ACP.AutoFailover || !classifyTurnError(streamErr).Failoverable() {
		return
	}
	next := ""
	if provider, model, ok := nextFailoverTarget(a.ctx, cfg, current, tried); ok {
		next = failoverTargetName(provider, model)
	}
	actions := failoverRetryActions(a.message, next)
	for i := len(*events) - 1; i >= 0; i-- {
		ev := (*events)[i]
		if ev.Kind == canvasacp.EventKindError && strings.TrimSpace(ev.Tool) == "" {
			ev.SuggestedActions = append(ev.SuggestedActions, actions...)
			(*events)[i] = ev
			return
		}
	}
}

// mergeFailoverActivity folds switch activity events into the final persisted
// activity feed behind the turn's start event, keeping turn order.
func mergeFailoverActivity(final, switches []PatchEvent) []PatchEvent {
	if len(switches) == 0 {
		return final
	}
	if len(final) == 0 {
		return switches
	}
	out := make([]PatchEvent, 0, len(final)+len(switches))
	out = append(out, final[0])
	out = append(out, switches...)
	out = append(out, final[1:]...)
	return out
}
