package canvasapi

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

const nudgeAnswer = `{"questions":["Wo hörst du zu?"],"directions":["Nur ein Wort aufnehmen."]}`

type nudgeStub struct {
	answer string
	err    error
	before func()
	calls  int
	prompt string
}

func (s *nudgeStub) run(_ context.Context, _, _, prompt string) (string, error) {
	s.calls++
	s.prompt = prompt
	if s.before != nil {
		s.before()
	}
	return s.answer, s.err
}

func nudgeIdea(t *testing.T, ctx context.Context, settings ideas.Settings) ideas.Sheet {
	t.Helper()
	_, err := SaveIdeaSettings(ctx, settings)
	require.NoError(t, err)
	sheet, err := SaveIdeaSheet(ctx, SaveIdeaSheetData{Paragraphs: []ideas.Paragraph{
		{Body: "Beim Laufen Ideen einsprechen"}, {Body: "GEHEIM bleibt hier", Private: true},
	}})
	require.NoError(t, err)
	return sheet
}

func TestCreateIdeaNudgesStoresAnswerAndAvoidsRepeats(t *testing.T) {
	ctx := setupIdeasTest(t)
	id := nudgeIdea(t, ctx, enabledIdeasSettings()).Ideas[0].ID
	stub := &nudgeStub{answer: nudgeAnswer}

	out, err := createIdeaNudges(ctx, id, time.Now, stub.run)
	require.NoError(t, err)
	assert.Empty(t, out.Problem)
	assert.Equal(t, []string{"Wo hörst du zu?"}, out.Questions)
	assert.Equal(t, "opencode", out.Provider)
	assert.Equal(t, "fake-default", out.Model)
	assert.NotContains(t, stub.prompt, "GEHEIM")

	stored, err := GetIdeaNudges(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, out, stored)
	status, err := GetIdeaAIStatus(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, status.RunsToday)

	again, err := createIdeaNudges(ctx, id, time.Now, stub.run)
	require.NoError(t, err)
	assert.Contains(t, stub.prompt, "Nur ein Wort aufnehmen.")
	assert.Equal(t, ideaNudgeUnreadable, again.Problem, "only repeated answers are no answer")
	assert.Equal(t, out.Questions, again.Questions, "the earlier ones stay visible")
}

func TestCreateIdeaNudgesNeverSendsWithoutPermission(t *testing.T) {
	cases := map[string]struct {
		settings ideas.Settings
		index    int
		want     string
	}{
		"private":    {enabledIdeasSettings(), 1, ideaNudgePrivate},
		"off":        {ideas.Settings{NoticeSeen: true, DailyLimit: 5}, 0, ideaNudgeOff},
		"no consent": {ideas.Settings{AIEnabled: true, DailyLimit: 5}, 0, ideaNudgeNoConsent},
		"limit":      {ideas.Settings{AIEnabled: true, NoticeSeen: true}, 0, ideaNudgeDailyLimit},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := setupIdeasTest(t)
			id := nudgeIdea(t, ctx, tc.settings).Ideas[tc.index].ID
			stub := &nudgeStub{answer: nudgeAnswer}
			out, err := createIdeaNudges(ctx, id, time.Now, stub.run)
			require.NoError(t, err)
			assert.Equal(t, tc.want, out.Problem)
			assert.Zero(t, stub.calls)
		})
	}
}

func TestCreateIdeaNudgesDropsAnswerForPrivateIdea(t *testing.T) {
	ctx := setupIdeasTest(t)
	id := nudgeIdea(t, ctx, enabledIdeasSettings()).Ideas[0].ID
	stub := &nudgeStub{answer: nudgeAnswer, before: func() {
		require.NoError(t, SetIdeaPrivate(ctx, id, true))
	}}
	out, err := createIdeaNudges(ctx, id, time.Now, stub.run)
	require.NoError(t, err)
	assert.Equal(t, ideaNudgeStale, out.Problem)
	assert.Empty(t, out.Questions)
}

func TestIdeaNudgesDisappearWithTextChangeAndPrivacy(t *testing.T) {
	ctx := setupIdeasTest(t)
	sheet := nudgeIdea(t, ctx, enabledIdeasSettings())
	id := sheet.Ideas[0].ID
	stub := &nudgeStub{answer: nudgeAnswer}
	_, err := createIdeaNudges(ctx, id, time.Now, stub.run)
	require.NoError(t, err)

	require.NoError(t, SetIdeaPrivate(ctx, id, true))
	require.NoError(t, SetIdeaPrivate(ctx, id, false))
	stored, err := GetIdeaNudges(ctx, id)
	require.NoError(t, err)
	assert.Empty(t, stored.Questions, "going private deletes them")

	_, err = createIdeaNudges(ctx, id, time.Now, stub.run)
	require.NoError(t, err)
	sheet, err = GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	_, err = SaveIdeaSheet(ctx, SaveIdeaSheetData{
		SheetID: sheet.ID, BaseRevision: sheet.Revision,
		Paragraphs: []ideas.Paragraph{{Body: "Beim Gehen Ideen einsprechen"}},
	})
	require.NoError(t, err)
	stored, err = GetIdeaNudges(ctx, id)
	require.NoError(t, err)
	assert.Empty(t, stored.Questions, "they belong to the old text")
}

func TestCreateIdeaNudgesHidesProviderText(t *testing.T) {
	ctx := setupIdeasTest(t)
	id := nudgeIdea(t, ctx, enabledIdeasSettings()).Ideas[0].ID
	stub := &nudgeStub{err: errors.New("echo: Beim Laufen")}
	out, err := createIdeaNudges(ctx, id, time.Now, stub.run)
	require.NoError(t, err)
	assert.Equal(t, ideaNudgeFailed, out.Problem)
	last, err := canvasstore.LastIdeaAIError(ctx)
	require.NoError(t, err)
	assert.Equal(t, ideaReasonProviderFailed, last)
}

func TestIdeaEnrichmentRemembersProviderAndModel(t *testing.T) {
	rig := setupIdeasRunner(t, enabledIdeasSettings(), func(_ context.Context, prompt string) (string, error) {
		return ideaAnswerFromPrompt(t, prompt, "bewegung"), nil
	})
	rig.saveParagraphs(ideas.Paragraph{Body: "Beim Laufen Ideen einsprechen"})
	rig.clock.Advance(ideas.LocalTagQuiet)
	waitForIdeas(t, func() bool {
		rig.clock.Advance(ideas.AIQuiet)
		snap, err := ListIdeas(rig.ctx)
		return err == nil && snap.Ideas[0].AIModel != ""
	}, "model stored with the idea")
	snap, err := ListIdeas(rig.ctx)
	require.NoError(t, err)
	assert.Equal(t, "opencode", snap.Ideas[0].AIProvider)
	assert.Equal(t, "fake-default", snap.Ideas[0].AIModel)
}
