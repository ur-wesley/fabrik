package canvasapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

func TestIdeaFailureReasonIsFixed(t *testing.T) {
	assert.Equal(t, ideaReasonTimedOut, ideaFailureReason(errIdeaAITimeout))
	assert.Equal(t, ideaReasonTimedOut, ideaFailureReason(context.DeadlineExceeded))
	assert.Equal(t, ideaReasonUnavailable, ideaFailureReason(errIdeaAIUnavailable))
	raw := errors.New("prompt said: secret idea text")
	reason := ideaFailureReason(raw)
	assert.Equal(t, ideaReasonProviderFailed, reason)
	assert.NotContains(t, reason, "secret")
}

func TestIdeaNextLocalMidnightIsNextDayStart(t *testing.T) {
	now := time.Date(2026, 3, 15, 23, 30, 0, 0, time.Local)
	midnight := ideaNextLocalMidnight(now)
	assert.Equal(t, 16, midnight.Day())
	assert.Equal(t, 0, midnight.Hour())
	assert.Equal(t, now.Location(), midnight.Location())
	since := ideaSinceLocalMidnight(now)
	assert.Equal(t, 15, since.Day())
	assert.Equal(t, 0, since.Hour())
	assert.Equal(t, now.Location(), since.Location())
}

func TestIdeaPromptInputDropsBatchSuggestedLinksOnly(t *testing.T) {
	batch := []ideas.Idea{{ID: "a", Body: "eins zwei drei vier", Revision: 1}}
	all := []ideas.Idea{
		batch[0],
		{ID: "b", Body: "fünf sechs sieben acht", Revision: 1},
		{ID: "c", Body: "neun zehn elf zwölf", Revision: 1},
	}
	rawLinks := func() []ideas.Link {
		return []ideas.Link{
			{AID: "a", BID: "b", State: ideas.LinkSuggested, Relation: ideas.RelationSameProblem, Reason: "alt"},
			{AID: "a", BID: "c", State: ideas.LinkOwn},
			{AID: "b", BID: "c", State: ideas.LinkSuggested, Relation: ideas.RelationBuildsOn, Reason: "kontext"},
		}
	}
	input := ideaPromptInput(batch, all, rawLinks())
	byPair := map[string]ideas.LinkState{}
	for _, link := range input.Links {
		byPair[link.AID+">"+link.BID] = link.State
	}
	assert.NotContains(t, byPair, "a>b", "a suggested link touching the batch must be left out")
	assert.Equal(t, ideas.LinkOwn, byPair["a>c"])
	assert.Equal(t, ideas.LinkSuggested, byPair["b>c"])

	answer := `{"results":[{"id":"n1","label":"Fokus","concepts":["a","b","c"],"tags":[],"links":[{"id":"c1","relation":"builds_on","reason":"weil"}],"question":""}]}`
	parsed, err := ideas.ParseAnswer(answer, input)
	require.NoError(t, err)
	require.Len(t, parsed, 1)
	require.Len(t, parsed[0].Links, 1)
	assert.Equal(t, "b", parsed[0].Links[0].TargetID)

	rawParsed, err := ideas.ParseAnswer(answer, ideas.PromptInput{
		Batch: batch, Context: []ideas.Idea{all[1]}, Links: rawLinks(),
	})
	require.NoError(t, err)
	require.Len(t, rawParsed, 1)
	assert.Empty(t, rawParsed[0].Links, "with the raw links the suggestion would be dropped")
}

func TestIdeaKnownTagsMostUsedFirst(t *testing.T) {
	tagged := func(id string, names ...string) ideas.Idea {
		idea := ideas.Idea{ID: id}
		for _, name := range names {
			idea.Tags = append(idea.Tags, ideas.Tag{Name: name, Source: ideas.TagAI})
		}
		return idea
	}
	got := ideaKnownTags([]ideas.Idea{
		tagged("a", "alltag", "zeit"), tagged("b", "alltag", "zeit"), tagged("c", "zeit", "einmal"),
	})
	assert.Equal(t, []string{"zeit", "alltag"}, got)
}

func TestIdeaSplitBatchAndLimit(t *testing.T) {
	pending := []ideas.Idea{
		{ID: "short", Body: "zwei Wörter"},
		{ID: "ok", Body: "dieser Gedanke hat genug Wörter"},
	}
	eligible, ineligible := ideaSplitBatch(pending)
	require.Len(t, eligible, 1)
	assert.Equal(t, "ok", eligible[0].ID)
	require.Len(t, ineligible, 1)
	assert.Equal(t, "short", ineligible[0].ID)
	assert.Equal(t, ideas.MaxBatch, len(ideaBatchLimit(make([]ideas.Idea, ideas.MaxBatch+3))))
}

func TestGetIdeaAIStatusResolvesProviderAndReasons(t *testing.T) {
	ctx := setupIdeasTest(t)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local)

	status, err := getIdeaAIStatusAt(ctx, now)
	require.NoError(t, err)
	assert.Equal(t, "opencode", status.ResolvedProvider)
	assert.Equal(t, "fake-default", status.ResolvedModel)
	assert.Empty(t, status.UnavailableReason, "the notice must be able to offer the provider")
	assert.True(t, status.Settings.AIEnabled)
	assert.Equal(t, 0, status.RunsToday)

	_, err = SaveIdeaSettings(ctx, IdeaSettings{AIEnabled: false, NoticeSeen: true, DailyLimit: 10})
	require.NoError(t, err)
	status, err = getIdeaAIStatusAt(ctx, now)
	require.NoError(t, err)
	assert.Equal(t, "opencode", status.ResolvedProvider)
	assert.Equal(t, "fake-default", status.ResolvedModel)
	assert.Empty(t, status.UnavailableReason)

	_, err = SaveIdeaSettings(ctx, IdeaSettings{AIEnabled: true, NoticeSeen: true, DailyLimit: 1})
	require.NoError(t, err)
	require.NoError(t, canvasstore.RecordIdeaAIRun(ctx, now, 2, ideaReasonProviderFailed))
	status, err = getIdeaAIStatusAt(ctx, now)
	require.NoError(t, err)
	assert.Equal(t, 1, status.RunsToday)
	assert.Equal(t, ideaReasonProviderFailed, status.LastError)
	assert.Equal(t, ideaReasonDailyLimit, status.UnavailableReason)

	status, err = getIdeaAIStatusAt(ctx, now.Add(24*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, 0, status.RunsToday)
	assert.Equal(t, "", status.UnavailableReason)
	assert.Equal(t, ideaReasonProviderFailed, status.LastError)
}

func TestGetIdeaAIStatusProviderUnavailable(t *testing.T) {
	ctx := setupIdeasTest(t)
	cfg := canvasstore.DefaultCanvasConfig()
	pc := cfg.ACP.Providers["opencode"]
	pc.Enabled = false
	cfg.ACP.Providers["opencode"] = pc
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	_, err = SaveIdeaSettings(ctx, IdeaSettings{
		AIEnabled: true, NoticeSeen: true, DailyLimit: 10, Provider: "opencode", Model: "fake-default",
	})
	require.NoError(t, err)
	status, err := getIdeaAIStatusAt(ctx, time.Date(2026, 12, 23, 10, 0, 0, 0, time.Local))
	require.NoError(t, err)
	assert.Equal(t, "opencode", status.ResolvedProvider)
	assert.Equal(t, "fake-default", status.ResolvedModel)
	assert.Equal(t, ideaReasonProviderUnavailable, status.UnavailableReason)
}

func TestRunIdeaPromptUnavailableWhenProviderDisabled(t *testing.T) {
	ctx := setupIdeasTest(t)
	cfg := canvasstore.DefaultCanvasConfig()
	pc := cfg.ACP.Providers["opencode"]
	pc.Enabled = false
	cfg.ACP.Providers["opencode"] = pc
	_, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg})
	require.NoError(t, err)
	_, err = runIdeaPrompt(ctx, "opencode", "fake-default", "SECRET PROMPT TEXT")
	require.ErrorIs(t, err, errIdeaAIUnavailable)
	assert.NotContains(t, err.Error(), "SECRET")
}

// stubIdeasProvider is a scripted ACPProvider for the restricted prompt tests.
type stubIdeasProvider struct {
	handle    canvasacp.SessionHandle
	boardID   string
	model     string
	prompt    string
	events    []canvasacp.PatchEvent
	sendErr   error
	cancelled bool
	block     bool
}

func (p *stubIdeasProvider) Name() canvasacp.Provider { return canvasacp.ProviderOpenCode }

func (p *stubIdeasProvider) ListModels(context.Context) ([]canvasacp.ModelInfo, error) {
	return nil, nil
}

func (p *stubIdeasProvider) StartSession(
	_ context.Context, boardID, model string, scope []string,
) (canvasacp.SessionHandle, error) {
	p.boardID, p.model = boardID, model
	return canvasacp.SessionHandle{ID: "stub-session", BoardID: boardID, Model: model, Scope: scope}, nil
}

func (p *stubIdeasProvider) Send(
	ctx context.Context, handle canvasacp.SessionHandle, userMsg string,
) (<-chan canvasacp.PatchEvent, error) {
	p.handle, p.prompt = handle, userMsg
	if p.sendErr != nil {
		return nil, p.sendErr
	}
	ch := make(chan canvasacp.PatchEvent, len(p.events)+1)
	for _, ev := range p.events {
		ch <- ev
	}
	if p.block {
		go func() {
			<-ctx.Done()
			close(ch)
		}()
		return ch, nil
	}
	close(ch)
	return ch, nil
}

func (p *stubIdeasProvider) Cancel(canvasacp.SessionHandle) error {
	p.cancelled = true
	return nil
}

func TestRunIdeaPromptOnRestrictedReadOnly(t *testing.T) {
	prov := &stubIdeasProvider{events: []canvasacp.PatchEvent{
		{Kind: canvasacp.EventKindText, Reply: `{"results":[`},
		{Op: canvasacp.PatchOpCreate, Reply: "ignored"},
		{Kind: canvasacp.EventKindText, Reply: `{"id":"n1"}]}`},
	}}
	got, err := runIdeaPromptOn(context.Background(), prov, "fake-default", "PROMPT")
	require.NoError(t, err)
	assert.Equal(t, `{"results":[{"id":"n1"}]}`, got)
	assert.Equal(t, "ideas", prov.boardID)
	assert.Equal(t, "fake-default", prov.model)
	assert.Equal(t, canvasacp.TurnPolicyRead, prov.handle.TurnPolicy)
	assert.Equal(t, canvasstore.AccessModeReadOnly, prov.handle.AccessMode)
	assert.False(t, prov.handle.MCPOverrides["fabrik"])
	assert.True(t, prov.handle.NativeSubagentsBlocked)
	assert.True(t, prov.cancelled)
}

func TestRunIdeaPromptOnProviderErrorEventIsFailure(t *testing.T) {
	prov := &stubIdeasProvider{events: []canvasacp.PatchEvent{
		{Kind: canvasacp.EventKindText, Reply: "partial answer"},
		{Kind: canvasacp.EventKindError, Detail: "secret prompt echo"},
	}}
	_, err := runIdeaPromptOn(context.Background(), prov, "m", "PROMPT")
	require.ErrorIs(t, err, errIdeaAIProvider)
	assert.NotContains(t, err.Error(), "secret prompt echo")
	assert.True(t, prov.cancelled)
}

func TestRunIdeaPromptOnSendErrorHidesProviderText(t *testing.T) {
	prov := &stubIdeasProvider{sendErr: errors.New("echo SECRET PROMPT")}
	_, err := runIdeaPromptOn(context.Background(), prov, "m", "PROMPT")
	require.ErrorIs(t, err, errIdeaAIProvider)
	assert.NotContains(t, err.Error(), "SECRET")
	assert.True(t, prov.cancelled)
}

func TestRunIdeaPromptOnTimeoutIsFixedReason(t *testing.T) {
	prov := &stubIdeasProvider{block: true}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err := runIdeaPromptOn(ctx, prov, "m", "PROMPT")
	require.ErrorIs(t, err, errIdeaAITimeout)
	assert.True(t, prov.cancelled)
}
