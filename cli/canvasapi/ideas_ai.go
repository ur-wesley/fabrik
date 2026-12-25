package canvasapi

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

const (
	// ideaAIBoardID is the synthetic board id every ideas AI call runs on.
	// Ideas have no canvas board; Claude and OpenCode accept an unknown id.
	ideaAIBoardID = "ideas"
	// ideaPromptTimeout bounds one background AI call end to end. A full batch
	// can take close to a minute, and nobody is waiting for it.
	ideaPromptTimeout = 2 * time.Minute
)

// Fixed reasons shown in the settings page and stored with an AI run. Provider
// errors can echo the prompt, so raw provider text is never stored or logged.
const (
	ideaReasonProviderUnavailable = "The selected provider is not available."
	ideaReasonRestricted          = "The selected provider does not support restricted read-only requests."
	ideaReasonNoModel             = "No model is available for the selected provider."
	ideaReasonDailyLimit          = "The daily limit is reached; ideas wait until tomorrow."
	ideaReasonTimedOut            = "timed out"
	ideaReasonProviderFailed      = "provider failed"
	ideaReasonUnreadable          = "answer was not readable"
	ideaReasonSaveFailed          = "answer could not be saved"
	ideaReasonUnavailable         = "provider is not available"
)

// Fixed errors returned by the prompt adapter. They carry no provider text.
var (
	errIdeaAITimeout     = errors.New("ideas: AI call timed out")
	errIdeaAIProvider    = errors.New("ideas: AI provider failed")
	errIdeaAIUnavailable = errors.New("ideas: AI provider is unavailable")
)

// GetIdeaAIStatus reports settings and background AI state. The resolved
// provider/model are returned even when AI is off or the first-open notice was
// not confirmed yet. UnavailableReason never names those two states: they are
// the user's choice and already in Settings.
func GetIdeaAIStatus(ctx context.Context) (IdeaAIStatus, error) {
	return getIdeaAIStatusAt(nonNilContext(ctx), time.Now())
}

func getIdeaAIStatusAt(ctx context.Context, now time.Time) (IdeaAIStatus, error) {
	settings, err := canvasstore.GetIdeaSettings(ctx)
	if err != nil {
		return IdeaAIStatus{}, err
	}
	runs, err := canvasstore.CountIdeaAIRuns(ctx, ideaSinceLocalMidnight(now))
	if err != nil {
		return IdeaAIStatus{}, err
	}
	lastErr, err := canvasstore.LastIdeaAIError(ctx)
	if err != nil {
		return IdeaAIStatus{}, err
	}
	provider, model, reason := resolveIdeaAI(ctx, settings)
	if reason == "" && runs >= settings.DailyLimit {
		reason = ideaReasonDailyLimit
	}
	return IdeaAIStatus{
		ResolvedProvider:  provider,
		ResolvedModel:     model,
		UnavailableReason: reason,
		LastError:         lastErr,
		Settings:          settings,
		RunsToday:         runs,
	}, nil
}

// resolveIdeaAI fills provider and model from the settings and defaults and
// reports a fixed reason when the provider cannot run a restricted turn.
func resolveIdeaAI(ctx context.Context, settings ideas.Settings) (provider, model, reason string) {
	provider, model = resolveQueueProviderAndModel(ctx, settings.Provider, settings.Model)
	return provider, model, ideaProviderReason(ctx, provider, model)
}

// ideaProviderReason checks the provider without starting a turn.
func ideaProviderReason(ctx context.Context, provider, model string) string {
	if strings.TrimSpace(provider) == "" {
		return ideaReasonProviderUnavailable
	}
	if strings.TrimSpace(model) == "" {
		return ideaReasonNoModel
	}
	prov, err := providerFor(ctx, provider, model)
	if err != nil {
		return ideaReasonProviderUnavailable
	}
	if !allowsRestrictedChat(prov) {
		return ideaReasonRestricted
	}
	return ""
}

// ideaSinceLocalMidnight is the start of the current day in now's location.
func ideaSinceLocalMidnight(now time.Time) time.Time {
	year, month, day := now.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, now.Location())
}

// ideaNextLocalMidnight is the first moment of the next day in now's location.
func ideaNextLocalMidnight(now time.Time) time.Time {
	year, month, day := now.Date()
	return time.Date(year, month, day+1, 0, 0, 0, 0, now.Location())
}

// runIdeaPrompt runs one restricted, read-only background prompt and returns
// the collected answer text. It follows GenerateTitle: same provider
// resolution, read-only turn policy, Fabrik MCP off, native subagents blocked,
// the session cancelled in every path and a timeout.
func runIdeaPrompt(ctx context.Context, provider, model, prompt string) (string, error) {
	ctx = nonNilContext(ctx)
	ctx, cancel := context.WithTimeout(ctx, ideaPromptTimeout)
	defer cancel()

	resolvedProvider, resolvedModel := resolveQueueProviderAndModel(ctx, provider, model)
	if strings.TrimSpace(resolvedProvider) == "" || strings.TrimSpace(resolvedModel) == "" {
		return "", errIdeaAIUnavailable
	}
	prov, err := providerFor(ctx, resolvedProvider, resolvedModel)
	if err != nil {
		return "", errIdeaAIUnavailable
	}
	if !allowsRestrictedChat(prov) {
		return "", errIdeaAIUnavailable
	}
	return runIdeaPromptOn(ctx, prov, resolvedModel, prompt)
}

// runIdeaPromptOn runs the restricted turn on an already resolved provider.
func runIdeaPromptOn(
	ctx context.Context, prov canvasacp.ACPProvider, model, prompt string,
) (string, error) {
	handle, err := prov.StartSession(ctx, ideaAIBoardID, model, nil)
	if err != nil {
		return "", ideaCallError(ctx, err)
	}
	handle.TurnPolicy = canvasacp.TurnPolicyRead
	handle.AccessMode = canvasstore.AccessModeReadOnly
	handle.MCPOverrides = map[string]bool{"fabrik": false}
	handle.NativeSubagentsBlocked = true
	defer func() {
		//nolint:errcheck // best-effort: the session is discarded either way.
		_ = prov.Cancel(handle)
	}()
	ch, err := prov.Send(ctx, handle, prompt)
	if err != nil {
		return "", ideaCallError(ctx, err)
	}
	var answer strings.Builder
	for ev := range ch {
		// A provider error event is a failure, never part of the answer.
		if ev.Kind == canvasacp.EventKindError {
			return "", ideaCallError(ctx, errIdeaAIProvider)
		}
		if ev.Op != "" || ev.Reply == "" {
			continue
		}
		answer.WriteString(ev.Reply)
	}
	if err := ctx.Err(); err != nil {
		return "", ideaCallError(ctx, err)
	}
	return answer.String(), nil
}

// ideaCallError maps a provider or context error onto a fixed sentinel without
// keeping the raw provider text. A cancelled parent context stays cancelled so
// the runner can tell shutdown apart from a failed call.
func ideaCallError(ctx context.Context, err error) error {
	if errors.Is(err, errIdeaAIUnavailable) {
		return errIdeaAIUnavailable
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errIdeaAITimeout
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errIdeaAIProvider
}
