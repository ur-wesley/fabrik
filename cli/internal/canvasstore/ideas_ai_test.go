package canvasstore

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

func ideaTestApply(ctx context.Context, e ideas.Enrichment) (bool, error) {
	applied, err := ApplyIdeaEnrichments(ctx, []ideas.Enrichment{e})
	return len(applied) == 1, err
}

func TestIdeaEnrichmentBatchKeepsMutualSuggestion(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Erster Gedanke", "Zweiter Gedanke", "Dritter Gedanke")
	a, b, c := sheet.Ideas[0], sheet.Ideas[1], sheet.Ideas[2]
	batch := []ideas.Enrichment{
		{IdeaID: a.ID, Revision: a.Revision, Links: []ideas.LinkSuggestion{
			{TargetID: b.ID, Relation: ideas.RelationBuildsOn, Reason: "Setzt darauf auf"},
		}},
		{IdeaID: b.ID, Revision: b.Revision},
		{IdeaID: c.ID, Revision: c.Revision + 1, Label: "Veraltet"},
	}
	for range 2 {
		applied, err := ApplyIdeaEnrichments(ctx, batch)
		require.NoError(t, err)
		assert.Equal(t, []string{a.ID, b.ID}, applied)
		snap, err := ListIdeas(ctx)
		require.NoError(t, err)
		require.Len(t, snap.Links, 1)
		assert.Equal(t, "Setzt darauf auf", snap.Links[0].Reason)
		assert.Equal(t, a.UpdatedAt, snap.Ideas[0].UpdatedAt, "AI answers are not user changes")
	}
}

func TestIdeaEnrichmentGuards(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke über Fokus", "Zweiter Gedanke")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision + 10, Label: "Falsch",
	})
	require.NoError(t, err)
	assert.False(t, ok)
	got, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Ideas[0].Label)
	assert.Equal(t, ideas.AIPending, got.Ideas[0].AIStatus)

	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision, Label: "Fokus",
		Concepts: []string{"fokus", "ruhe"}, Question: "Was hilft?",
		Tags: []string{"fokus"},
	})
	require.NoError(t, err)
	require.True(t, ok)
	got, err = GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, "Fokus", got.Ideas[0].Label)
	assert.Equal(t, []string{"fokus", "ruhe"}, got.Ideas[0].Concepts)
	assert.Equal(t, "Was hilft?", got.Ideas[0].Question)
	assert.Equal(t, ideas.AIDone, got.Ideas[0].AIStatus)
	assert.Equal(t, 0, ideaTestAttempts(t, ctx, a.ID))

	changed := ideaTestSave(t, ctx, sheet, "Gedanke über Fokus, umgeschrieben", "Zweiter Gedanke")
	require.Equal(t, 2, changed.Ideas[0].Revision)
	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: 1, Label: "Veraltet",
	})
	require.NoError(t, err)
	assert.False(t, ok, "an answer for an older revision is discarded")
	got, err = GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, "Fokus", got.Ideas[0].Label)
	assert.Equal(t, ideas.AIPending, got.Ideas[0].AIStatus)

	require.NoError(t, SetIdeaPrivate(ctx, b.ID, true))
	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: b.ID, Revision: b.Revision, Label: "Privat",
	})
	require.NoError(t, err)
	assert.False(t, ok, "a private idea takes no AI answer")

	require.NoError(t, DeleteIdea(ctx, a.ID))
	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: 2, Label: "Gelöscht",
	})
	require.NoError(t, err)
	assert.False(t, ok, "a deleted idea takes no AI answer")

	ok, err = ideaTestApply(ctx, ideas.Enrichment{IdeaID: "id-missing", Revision: 1})
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestIdeaEnrichmentTagsReplaced(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke über Fokus", "Zweiter Gedanke")
	id := sheet.Ideas[0].ID
	require.NoError(t, AddIdeaTag(ctx, id, "eigen"))
	require.NoError(t, RemoveIdeaTag(ctx, id, "weg"))

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: id, Revision: 1,
		Tags: []string{"#Fokus", "fokus", "weg", "eins", "zwei", "drei", "vier"},
	})
	require.NoError(t, err)
	require.True(t, ok)
	raw := ideaTestRawTags(t, ctx, id)
	names := map[string]ideas.TagSource{}
	for _, tag := range raw {
		names[tag.Name] = tag.Source
	}
	assert.Len(t, raw, 4, "user tag plus at most MaxTagsPerIdea AI tags")
	assert.Equal(t, ideas.TagUser, names["eigen"])
	assert.Equal(t, ideas.TagAI, names["fokus"])
	assert.Equal(t, ideas.TagAI, names["eins"])
	assert.Equal(t, ideas.TagAI, names["zwei"])
	assert.NotContains(t, names, "weg", "a removed tag is never added again")
	assert.NotContains(t, names, "drei")

	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: id, Revision: 1, Tags: []string{"anders"},
	})
	require.NoError(t, err)
	require.True(t, ok)
	raw = ideaTestRawTags(t, ctx, id)
	require.Len(t, raw, 2)
	names = map[string]ideas.TagSource{}
	for _, tag := range raw {
		names[tag.Name] = tag.Source
	}
	assert.Equal(t, ideas.TagUser, names["eigen"])
	assert.Equal(t, ideas.TagAI, names["anders"])
	assert.NotContains(t, names, "fokus")
}

func TestIdeaEnrichmentLinksReplacedAndKept(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx,
		"Gedanke A über Fokus", "Gedanke B über Ruhe", "Gedanke C über Ablenkung")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	c := sheet.Ideas[2]

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: b.ID, Revision: b.Revision,
		Links: []ideas.LinkSuggestion{{
			TargetID: c.ID, Relation: ideas.RelationSameProblem, Reason: "B und C",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision,
		Links: []ideas.LinkSuggestion{{
			TargetID: b.ID, Relation: ideas.RelationBuildsOn, Reason: "A baut auf B",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)

	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision,
		Links: []ideas.LinkSuggestion{{
			TargetID: c.ID, Relation: ideas.RelationBuildsOn, Reason: "A baut auf C",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	links, err := AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 2, "A's old suggestion is replaced; B's suggestion stays")
	pairs := map[string]ideas.Link{}
	for _, l := range links {
		pairs[l.AID+"|"+l.BID] = l
	}
	abA, abB := orderIdeaPair(a.ID, b.ID)
	bcA, bcB := orderIdeaPair(b.ID, c.ID)
	acA, acB := orderIdeaPair(a.ID, c.ID)
	assert.NotContains(t, pairs, abA+"|"+abB)
	require.Contains(t, pairs, bcA+"|"+bcB)
	require.Contains(t, pairs, acA+"|"+acB)
	assert.Equal(t, "A baut auf C", pairs[acA+"|"+acB].Reason)
	assert.Equal(t, ideas.RelationBuildsOn, pairs[acA+"|"+acB].Relation)
	assert.Equal(t, ideas.LinkSuggested, pairs[acA+"|"+acB].State)
}

func TestIdeaEnrichmentRejectedPairNotResuggested(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Erster Gedanke", "Zweiter Gedanke")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	require.NoError(t, UnlinkIdeas(ctx, a.ID, b.ID))

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision,
		Links: []ideas.LinkSuggestion{{
			TargetID: b.ID, Relation: ideas.RelationSameProblem, Reason: "nochmal",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: b.ID, Revision: b.Revision,
		Links: []ideas.LinkSuggestion{{
			TargetID: a.ID, Relation: ideas.RelationSameProblem, Reason: "nochmal",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	links, err := AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, ideas.LinkRejected, links[0].State)
}

func TestIdeaEnrichmentOwnLinkUntouched(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Erster Gedanke", "Zweiter Gedanke")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	require.NoError(t, LinkIdeas(ctx, a.ID, b.ID))

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision,
		Links: []ideas.LinkSuggestion{{
			TargetID: b.ID, Relation: ideas.RelationSameProblem, Reason: "übernimmt nicht",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	links, err := AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, ideas.LinkOwn, links[0].State)
	assert.Empty(t, links[0].Relation)
	assert.Empty(t, links[0].Reason)
}

func TestIdeaEnrichmentLinkLimits(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx,
		"Gedanke A", "Gedanke B", "Gedanke C", "Gedanke D", "Gedanke E", "Gedanke F", "Gedanke G")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	c := sheet.Ideas[2]
	d := sheet.Ideas[3]
	e := sheet.Ideas[4]
	f := sheet.Ideas[5]
	g := sheet.Ideas[6]

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision,
		Links: []ideas.LinkSuggestion{
			{TargetID: b.ID, Relation: ideas.RelationBuildsOn, Reason: "A-B"},
			{TargetID: c.ID, Relation: ideas.RelationBuildsOn, Reason: "A-C"},
			{TargetID: d.ID, Relation: ideas.RelationBuildsOn, Reason: "A-D"},
		},
	})
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: e.ID, Revision: e.Revision,
		Links: []ideas.LinkSuggestion{
			{TargetID: b.ID, Relation: ideas.RelationSameProblem, Reason: "E-B"},
			{TargetID: f.ID, Relation: ideas.RelationSameProblem, Reason: "E-F"},
		},
	})
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: g.ID, Revision: g.Revision,
		Links: []ideas.LinkSuggestion{
			{TargetID: b.ID, Relation: ideas.RelationContradicts, Reason: "G-B"},
		},
	})
	require.NoError(t, err)
	require.True(t, ok)

	links, err := AILinks(ctx)
	require.NoError(t, err)
	pairs := map[string]bool{}
	for _, l := range links {
		pairs[l.AID+"|"+l.BID] = true
	}
	pair := func(x, y string) string {
		first, second := orderIdeaPair(x, y)
		return first + "|" + second
	}
	assert.Len(t, links, 4)
	assert.True(t, pairs[pair(a.ID, b.ID)])
	assert.True(t, pairs[pair(a.ID, c.ID)])
	assert.True(t, pairs[pair(e.ID, b.ID)])
	assert.True(t, pairs[pair(e.ID, f.ID)])
	assert.False(t, pairs[pair(a.ID, d.ID)], "third open suggestion on A is refused")
	assert.False(t, pairs[pair(g.ID, b.ID)], "third open suggestion on B is refused from the target end")
}

func TestIdeaEnrichmentSkipsPrivateDeletedTargets(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke A", "Gedanke B", "Gedanke C", "Gedanke D")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	c := sheet.Ideas[2]
	d := sheet.Ideas[3]
	require.NoError(t, SetIdeaPrivate(ctx, b.ID, true))
	require.NoError(t, DeleteIdea(ctx, c.ID))

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision,
		Links: []ideas.LinkSuggestion{
			{TargetID: b.ID, Relation: ideas.RelationBuildsOn, Reason: "privat"},
			{TargetID: c.ID, Relation: ideas.RelationBuildsOn, Reason: "gelöscht"},
			{TargetID: a.ID, Relation: ideas.RelationBuildsOn, Reason: "selbst"},
			{TargetID: "id-missing", Relation: ideas.RelationBuildsOn, Reason: "fehlt"},
			{TargetID: d.ID, Relation: ideas.RelationBuildsOn, Reason: "erlaubt"},
		},
	})
	require.NoError(t, err)
	require.True(t, ok)
	links, err := AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 1)
	first, second := orderIdeaPair(a.ID, d.ID)
	assert.Equal(t, first, links[0].AID)
	assert.Equal(t, second, links[0].BID)
}

func TestIdeaLocalTags(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke über Fokus und Ruhe", "Zweiter Gedanke")
	id := sheet.Ideas[0].ID
	require.NoError(t, AddIdeaTag(ctx, id, "eigen"))
	require.NoError(t, RemoveIdeaTag(ctx, id, "weg"))

	require.NoError(t, AddLocalIdeaTags(ctx, id, 99, []string{"falsche Revision"}))
	require.NoError(t, AddLocalIdeaTags(ctx, id, 1,
		[]string{"#Fokus", "eigen", "weg", "eins", "zwei", "drei"}))
	raw := ideaTestRawTags(t, ctx, id)
	names := map[string]ideas.TagSource{}
	for _, tag := range raw {
		names[tag.Name] = tag.Source
	}
	assert.Equal(t, ideas.TagUser, names["eigen"])
	assert.Equal(t, ideas.TagAI, names["fokus"])
	assert.Equal(t, ideas.TagAI, names["eins"])
	assert.Equal(t, ideas.TagAI, names["zwei"])
	assert.NotContains(t, names, "weg")
	assert.NotContains(t, names, "drei")

	require.NoError(t, AddLocalIdeaTags(ctx, id, 1, []string{"fokus", "eins"}))
	require.Len(t, ideaTestRawTags(t, ctx, id), 4, "known local tags do not duplicate")

	require.NoError(t, SetIdeaPrivate(ctx, id, true))
	require.NoError(t, AddLocalIdeaTags(ctx, id, 1, []string{"neu"}))
	assert.NotContains(t, ideaTestRawTags(t, ctx, id), ideas.Tag{Name: "neu", Source: ideas.TagAI})

	require.ErrorIs(t, AddLocalIdeaTags(ctx, "id-missing", 1, []string{"neu"}), ErrIdeaNotFound)
}

func TestIdeaAIFailureAndReset(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke eins", "Gedanke zwei", "Gedanke drei")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	c := sheet.Ideas[2]
	require.NoError(t, SetIdeaPrivate(ctx, b.ID, true))
	require.NoError(t, DeleteIdea(ctx, c.ID))
	now := time.Now().UTC()

	pending, err := PendingIdeas(ctx, now, 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, a.ID, pending[0].ID)

	require.NoError(t, MarkIdeaAIFailure(ctx, []string{a.ID}, now.Add(time.Hour)))
	assert.Equal(t, 1, ideaTestAttempts(t, ctx, a.ID))
	pending, err = PendingIdeas(ctx, now, 10)
	require.NoError(t, err)
	assert.Empty(t, pending, "the next attempt is not due yet")
	pending, err = PendingIdeas(ctx, now.Add(2*time.Hour), 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)

	require.NoError(t, MarkIdeaAIFailure(ctx, []string{a.ID}, time.Time{}))
	assert.Equal(t, 2, ideaTestAttempts(t, ctx, a.ID))
	assert.Equal(t, ideas.AIPending, mustIdeaStatus(t, ctx, a.ID))
	pending, err = PendingIdeas(ctx, now, 10)
	require.NoError(t, err)
	require.Len(t, pending, 1, "an empty next time is due right away")

	require.NoError(t, MarkIdeaAIFailure(ctx, []string{a.ID}, now.Add(time.Hour)))
	assert.Equal(t, ideas.MaxAttempts, ideaTestAttempts(t, ctx, a.ID))
	assert.Equal(t, ideas.AIFailed, mustIdeaStatus(t, ctx, a.ID))
	pending, err = PendingIdeas(ctx, now.Add(48*time.Hour), 10)
	require.NoError(t, err)
	assert.Empty(t, pending, "a failed idea waits for a text change or restart")

	require.NoError(t, ResetFailedIdeas(ctx))
	assert.Equal(t, 0, ideaTestAttempts(t, ctx, a.ID))
	assert.Equal(t, ideas.AIPending, mustIdeaStatus(t, ctx, a.ID))
	pending, err = PendingIdeas(ctx, now, 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)

	require.NoError(t, MarkIdeaAIFailure(ctx, nil, now))
}

func mustIdeaStatus(t *testing.T, ctx context.Context, id string) ideas.AIStatus {
	t.Helper()
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	defer releaseDB(db)
	var status string
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT ai_status FROM ideas WHERE id = ?`, id).Scan(&status))
	return ideas.AIStatus(status)
}

func TestIdeaAIRunsAndSettings(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	settings, err := GetIdeaSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, ideas.Settings{AIEnabled: true, DailyLimit: 100}, settings)
	msg, err := LastIdeaAIError(ctx)
	require.NoError(t, err)
	assert.Empty(t, msg)
	runs, err := CountIdeaAIRuns(ctx, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	assert.Zero(t, runs)

	t1 := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	t2 := t1.Add(time.Hour)
	require.NoError(t, RecordIdeaAIRun(ctx, t1, 4, "roboter nicht erreichbar"))
	runs, err = CountIdeaAIRuns(ctx, t1.Add(-time.Minute))
	require.NoError(t, err)
	assert.Equal(t, 1, runs)
	msg, err = LastIdeaAIError(ctx)
	require.NoError(t, err)
	assert.Equal(t, "roboter nicht erreichbar", msg)

	require.NoError(t, RecordIdeaAIRun(ctx, t2, 2, ""))
	msg, err = LastIdeaAIError(ctx)
	require.NoError(t, err)
	assert.Empty(t, msg, "the newest run succeeded")

	require.NoError(t, RecordIdeaAIRun(ctx, t2.Add(time.Minute), 1, "zeitüberschreitung"))
	msg, err = LastIdeaAIError(ctx)
	require.NoError(t, err)
	assert.Equal(t, "zeitüberschreitung", msg)
	runs, err = CountIdeaAIRuns(ctx, t1.Add(-time.Minute))
	require.NoError(t, err)
	assert.Equal(t, 3, runs)
	runs, err = CountIdeaAIRuns(ctx, t2)
	require.NoError(t, err)
	assert.Equal(t, 2, runs)
	runs, err = CountIdeaAIRuns(ctx, time.Now().Add(time.Hour))
	require.NoError(t, err)
	assert.Zero(t, runs)

	saved, err := SaveIdeaSettings(ctx, ideas.Settings{
		AIEnabled: false, NoticeSeen: true, Provider: "  claude ", Model: " opus ", DailyLimit: 5000,
	})
	require.NoError(t, err)
	assert.Equal(t, 1000, saved.DailyLimit)
	assert.Equal(t, "claude", saved.Provider)
	assert.Equal(t, "opus", saved.Model)
	got, err := GetIdeaSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, saved, got)

	saved, err = SaveIdeaSettings(ctx, ideas.Settings{AIEnabled: true, DailyLimit: -3})
	require.NoError(t, err)
	assert.Zero(t, saved.DailyLimit)
	got, err = GetIdeaSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, saved, got)
}

func TestIdeaAIContextAndPending(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke A über Fokus", "Gedanke B", "Gedanke C")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	c := sheet.Ideas[2]
	now := time.Now()

	pending, err := PendingIdeas(ctx, now, 10)
	require.NoError(t, err)
	assert.Len(t, pending, 3)
	limited, err := PendingIdeas(ctx, now, 1)
	require.NoError(t, err)
	assert.Len(t, limited, 1)

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision, Concepts: []string{"fokus", "ablenkung"},
		Tags: []string{"fokus"},
	})
	require.NoError(t, err)
	require.True(t, ok)
	pending, err = PendingIdeas(ctx, now, 10)
	require.NoError(t, err)
	assert.Len(t, pending, 2, "a done idea is not pending any more")

	require.NoError(t, SetIdeaPrivate(ctx, b.ID, true))
	require.NoError(t, DeleteIdea(ctx, c.ID))
	pending, err = PendingIdeas(ctx, now, 10)
	require.NoError(t, err)
	assert.Empty(t, pending)

	contextIdeas, err := AIContextIdeas(ctx)
	require.NoError(t, err)
	require.Len(t, contextIdeas, 1)
	assert.Equal(t, a.ID, contextIdeas[0].ID)
	assert.Equal(t, []string{"fokus", "ablenkung"}, contextIdeas[0].Concepts)
	require.Len(t, contextIdeas[0].Tags, 1)
	assert.Equal(t, ideas.Tag{Name: "fokus", Source: ideas.TagAI}, contextIdeas[0].Tags[0])

	afterDelete, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	changed, err := SaveIdeaSheet(ctx, ideas.SaveSheetInput{
		SheetID:      sheet.ID,
		BaseRevision: afterDelete.Revision,
		Paragraphs:   ideaTestParagraphs("Gedanke A über Fokus, neu"),
	})
	require.NoError(t, err)
	require.Len(t, changed.Ideas, 1)
	pending, err = PendingIdeas(ctx, now, 10)
	require.NoError(t, err)
	require.Len(t, pending, 1)
	assert.Equal(t, a.ID, pending[0].ID)
	assert.Equal(t, []string{"fokus", "ablenkung"}, pending[0].Concepts)
}
