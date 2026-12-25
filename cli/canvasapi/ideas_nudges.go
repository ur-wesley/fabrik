package canvasapi

import (
	"context"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

// IdeaNudges are questions and directions that help to continue one idea.
type IdeaNudges = ideas.Nudges

// Fixed sentences for the user; provider text is never shown.
const (
	ideaNudgePrivate    = "This idea is private, so it is not sent to the AI."
	ideaNudgeOff        = "AI for ideas is turned off in Settings."
	ideaNudgeNoConsent  = "Nothing is sent before you allow it in Settings."
	ideaNudgeDailyLimit = "The daily limit is reached. Try again tomorrow or raise it in Settings."
	ideaNudgeTimedOut   = "The AI took too long. Try again."
	ideaNudgeFailed     = "The AI could not answer. Try again."
	ideaNudgeUnreadable = "The answer was not usable. Try again."
	ideaNudgeStale      = "The idea changed while the AI was answering. Ask again."
)

type ideaPromptFunc func(ctx context.Context, provider, model, prompt string) (string, error)

// GetIdeaNudges returns the stored questions and directions without any AI call.
func GetIdeaNudges(ctx context.Context, id string) (IdeaNudges, error) {
	return canvasstore.GetIdeaNudges(nonNilContext(ctx), id)
}

// CreateIdeaNudges asks the AI for new questions and directions. It follows the
// rules of the background runner: consent, no private ideas, restricted
// provider, daily limit. Problem carries the reason when nothing came back.
func CreateIdeaNudges(ctx context.Context, id string) (IdeaNudges, error) {
	return createIdeaNudges(nonNilContext(ctx), id, time.Now, runIdeaPrompt)
}

func createIdeaNudges(
	ctx context.Context, id string, now func() time.Time, prompt ideaPromptFunc,
) (IdeaNudges, error) {
	previous, err := canvasstore.GetIdeaNudges(ctx, id)
	if err != nil {
		return IdeaNudges{}, err
	}
	withProblem := func(reason string) (IdeaNudges, error) {
		out := previous
		out.Problem = reason
		return out, nil
	}
	status, err := getIdeaAIStatusAt(ctx, now())
	if err != nil {
		return IdeaNudges{}, err
	}
	idea, err := canvasstore.GetIdea(ctx, id)
	if err != nil {
		return IdeaNudges{}, err
	}
	if reason := ideaNudgeBlocked(idea, status); reason != "" {
		return withProblem(reason)
	}
	shown := append(append([]string{}, previous.Questions...), previous.Directions...)
	if idea.Question != "" {
		shown = append(shown, idea.Question)
	}
	text, err := ideaNudgePrompt(ctx, idea, shown)
	if err != nil {
		return IdeaNudges{}, err
	}

	started := now()
	provider, model := status.ResolvedProvider, status.ResolvedModel
	answer, callErr := prompt(ctx, provider, model, text)
	if ctx.Err() != nil {
		return IdeaNudges{}, ctx.Err()
	}
	runError, problem := "", ""
	var questions, directions []string
	if callErr != nil {
		runError = ideaFailureReason(callErr)
		problem = ideaNudgeFailed
		if runError == ideaReasonTimedOut {
			problem = ideaNudgeTimedOut
		}
	} else if questions, directions, err = ideas.ParseNudges(answer, shown); err != nil {
		runError, problem = ideaReasonUnreadable, ideaNudgeUnreadable
	}
	if err := canvasstore.RecordIdeaAIRun(ctx, started, 1, runError); err != nil {
		return IdeaNudges{}, err
	}
	if problem != "" {
		return withProblem(problem)
	}
	out := IdeaNudges{
		IdeaID: id, Revision: idea.Revision, Questions: questions, Directions: directions,
		Provider: provider, Model: model, CreatedAt: now().UTC().Format(time.RFC3339),
	}
	saved, err := canvasstore.SaveIdeaNudges(ctx, out)
	if err != nil {
		return IdeaNudges{}, err
	}
	if !saved {
		return IdeaNudges{
			IdeaID: id, Questions: []string{}, Directions: []string{}, Problem: ideaNudgeStale,
		}, nil
	}
	return out, nil
}

// ideaNudgeBlocked says why this idea must not be sent, or "".
func ideaNudgeBlocked(idea ideas.Idea, status IdeaAIStatus) string {
	switch {
	case idea.Private:
		return ideaNudgePrivate
	case !status.Settings.AIEnabled:
		return ideaNudgeOff
	case !status.Settings.NoticeSeen:
		return ideaNudgeNoConsent
	case status.UnavailableReason == ideaReasonDailyLimit:
		return ideaNudgeDailyLimit
	default:
		return status.UnavailableReason
	}
}

func ideaNudgePrompt(ctx context.Context, idea ideas.Idea, shown []string) (string, error) {
	all, err := canvasstore.AIContextIdeas(ctx)
	if err != nil {
		return "", err
	}
	links, err := canvasstore.AILinks(ctx)
	if err != nil {
		return "", err
	}
	connected, others := ideas.SelectNudgeBackground(idea, all, links)
	return ideas.BuildNudgePrompt(ideas.NudgeInput{
		Idea: idea, Connected: connected, Others: others, Shown: shown,
	}), nil
}
