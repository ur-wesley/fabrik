package canvasstore

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

func ideaTestParagraphs(bodies ...string) []ideas.Paragraph {
	out := make([]ideas.Paragraph, len(bodies))
	for i, body := range bodies {
		out[i] = ideas.Paragraph{Body: body}
	}
	return out
}

func ideaTestNewSheet(t *testing.T, ctx context.Context, bodies ...string) ideas.Sheet {
	t.Helper()
	sheet, err := SaveIdeaSheet(ctx, ideas.SaveSheetInput{
		Paragraphs: ideaTestParagraphs(bodies...),
	})
	require.NoError(t, err)
	return sheet
}

func ideaTestSave(t *testing.T, ctx context.Context, sheet ideas.Sheet, bodies ...string) ideas.Sheet {
	t.Helper()
	return ideaTestSaveParagraphs(t, ctx, sheet, ideaTestParagraphs(bodies...))
}

func ideaTestSaveParagraphs(
	t *testing.T, ctx context.Context, sheet ideas.Sheet, paragraphs []ideas.Paragraph,
) ideas.Sheet {
	t.Helper()
	out, err := SaveIdeaSheet(ctx, ideas.SaveSheetInput{
		SheetID:      sheet.ID,
		BaseRevision: sheet.Revision,
		Paragraphs:   paragraphs,
	})
	require.NoError(t, err)
	return out
}

func ideaTestFind(t *testing.T, snap ideas.Snapshot, id string) ideas.Idea {
	t.Helper()
	for _, idea := range snap.Ideas {
		if idea.ID == id {
			return idea
		}
	}
	t.Fatalf("idea %s is not in the snapshot", id)
	return ideas.Idea{}
}

func ideaTestAttempts(t *testing.T, ctx context.Context, id string) int {
	t.Helper()
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	defer releaseDB(db)
	var attempts int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT ai_attempts FROM ideas WHERE id = ?`, id).Scan(&attempts))
	return attempts
}

func ideaTestRawTags(t *testing.T, ctx context.Context, id string) []ideas.Tag {
	t.Helper()
	db, err := ensureDB(ctx)
	require.NoError(t, err)
	defer releaseDB(db)
	tags, err := loadRawTagsByIdea(ctx, db, false)
	require.NoError(t, err)
	return tags[id]
}

func TestIdeaSheetCreateAndGet(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()

	_, err := SaveIdeaSheet(ctx, ideas.SaveSheetInput{
		Paragraphs: ideaTestParagraphs("", "   ", "\n\n"),
	})
	require.Error(t, err, "a new sheet without text is refused")
	snap, err := ListIdeas(ctx)
	require.NoError(t, err)
	assert.Empty(t, snap.Ideas)
	assert.Empty(t, snap.Links)

	sheet := ideaTestNewSheet(t, ctx,
		"Erster Gedanke heute",
		"   ",
		"Zweiter Gedanke mit Umlauten: Grüße")
	require.True(t, strings.HasPrefix(sheet.ID, "is-"), "sheet id %q", sheet.ID)
	assert.Equal(t, 1, sheet.Revision)
	require.Len(t, sheet.Ideas, 2)
	first := sheet.Ideas[0]
	second := sheet.Ideas[1]
	assert.True(t, strings.HasPrefix(first.ID, "id-"), "idea id %q", first.ID)
	assert.Equal(t, 0, first.Position)
	assert.Equal(t, 1, second.Position)
	assert.Equal(t, "Erster Gedanke heute", first.Body)
	assert.Equal(t, "Zweiter Gedanke mit Umlauten: Grüße", second.Body)
	assert.Equal(t, 1, first.Revision)
	assert.Equal(t, ideas.AIPending, first.AIStatus)
	assert.False(t, first.Private)
	assert.NotEmpty(t, first.VisitedAt)
	assert.NotEmpty(t, first.CreatedAt)
	assert.Equal(t, []ideas.Tag{}, first.Tags)

	ResetSharedPoolForTest()
	got, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, sheet, got)
}

func TestIdeaSheetRevisionConflict(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Ein Gedanke über Ruhe")

	_, err := SaveIdeaSheet(ctx, ideas.SaveSheetInput{
		SheetID:      sheet.ID,
		BaseRevision: 0,
		Paragraphs:   ideaTestParagraphs("Ein anderer Gedanke"),
	})
	require.ErrorIs(t, err, ErrIdeaSheetConflict)
	got, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, sheet, got, "a conflict stores nothing")

	_, err = SaveIdeaSheet(ctx, ideas.SaveSheetInput{
		BaseRevision: 1,
		Paragraphs:   ideaTestParagraphs("Neues Blatt"),
	})
	require.ErrorIs(t, err, ErrIdeaSheetConflict, "a new sheet starts at revision 0")

	_, err = SaveIdeaSheet(ctx, ideas.SaveSheetInput{
		SheetID:    "is-missing",
		Paragraphs: ideaTestParagraphs("Irgendwas"),
	})
	require.ErrorIs(t, err, ErrIdeaNotFound)
	_, err = GetIdeaSheet(ctx, "is-missing")
	require.ErrorIs(t, err, ErrIdeaNotFound)
}

func TestIdeaSheetBodyChangeResetsAI(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx,
		"Gedanke über Fokus und Ruhe",
		"Zweiter Gedanke über Ablenkung")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]

	require.NoError(t, MarkIdeaAIFailure(ctx, []string{a.ID}, time.Time{}))
	require.Equal(t, 1, ideaTestAttempts(t, ctx, a.ID))
	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision, Label: "Fokus", Question: "Was hilft dir?",
		Concepts: []string{"fokus", "ruhe"}, Tags: []string{"fokus"},
		Links: []ideas.LinkSuggestion{{
			TargetID: b.ID, Relation: ideas.RelationBuildsOn, Reason: "führt weiter",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)

	changed := ideaTestSave(t, ctx, sheet,
		"Gedanke über Fokus und Ruhe, neu",
		"Zweiter Gedanke über Ablenkung")
	a2 := changed.Ideas[0]
	assert.Equal(t, a.ID, a2.ID)
	assert.Equal(t, a.Revision+1, a2.Revision)
	assert.Equal(t, 2, changed.Revision)
	assert.Equal(t, ideas.AIPending, a2.AIStatus)
	assert.Empty(t, a2.Question)
	assert.Empty(t, a2.Label, "the label named the old text")
	assert.Equal(t, []string{"fokus", "ruhe"}, a2.Concepts)
	assert.Equal(t, 0, ideaTestAttempts(t, ctx, a2.ID))

	links, err := AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, ideas.LinkSuggested, links[0].State, "a body change keeps suggestions")
	assert.Equal(t, ideas.RelationBuildsOn, links[0].Relation)
}

func TestIdeaSheetUnchangedBodyKeepsAI(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke über Fokus", "Zweiter Gedanke")
	a := sheet.Ideas[0]
	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision, Label: "Fokus",
		Question: "Was noch?", Concepts: []string{"fokus"},
	})
	require.NoError(t, err)
	require.True(t, ok)

	again := ideaTestSave(t, ctx, sheet, "Gedanke über Fokus", "Zweiter Gedanke")
	require.Len(t, again.Ideas, 2)
	assert.Equal(t, a.ID, again.Ideas[0].ID)
	assert.Equal(t, 2, again.Revision)
	assert.Equal(t, ideas.AIDone, again.Ideas[0].AIStatus)
	assert.Equal(t, "Fokus", again.Ideas[0].Label)
	assert.Equal(t, "Was noch?", again.Ideas[0].Question)
}

func TestIdeaSheetRemovedParagraphSoftDeletedAndRevived(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Bleibt hier stehen", "Wird gelöscht und zurückgeholt")
	keep := sheet.Ideas[0]
	gone := sheet.Ideas[1]
	require.NoError(t, AddIdeaTag(ctx, gone.ID, "fokus"))
	require.NoError(t, LinkIdeas(ctx, keep.ID, gone.ID))

	removed := ideaTestSave(t, ctx, sheet, "Bleibt hier stehen")
	require.Len(t, removed.Ideas, 1)
	snap, err := ListIdeas(ctx)
	require.NoError(t, err)
	require.Len(t, snap.Ideas, 1)
	assert.Empty(t, snap.Links, "links to deleted ideas are hidden")

	revived := ideaTestSave(t, ctx, removed, "Bleibt hier stehen", "Wird gelöscht und zurückgeholt")
	require.Len(t, revived.Ideas, 2)
	assert.Equal(t, gone.ID, revived.Ideas[1].ID, "revive keeps the idea id")
	require.Len(t, revived.Ideas[1].Tags, 1)
	assert.Equal(t, "fokus", revived.Ideas[1].Tags[0].Name)
	links, err := AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, ideas.LinkOwn, links[0].State, "revive keeps the links")
}

func TestIdeaSheetRevivesAfterDeleteIdea(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Erster Gedanke", "Zweiter Gedanke zum Wiederholen")
	gone := sheet.Ideas[1]
	require.NoError(t, AddIdeaTag(ctx, gone.ID, "fokus"))
	require.NoError(t, DeleteIdea(ctx, gone.ID))

	afterDelete, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	require.Len(t, afterDelete.Ideas, 1)
	require.Equal(t, 2, afterDelete.Revision)

	revived := ideaTestSave(t, ctx, afterDelete, "Erster Gedanke", "Zweiter Gedanke zum Wiederholen")
	require.Len(t, revived.Ideas, 2)
	assert.Equal(t, gone.ID, revived.Ideas[1].ID)
	require.Len(t, revived.Ideas[1].Tags, 1)
	assert.Equal(t, "fokus", revived.Ideas[1].Tags[0].Name)
}

func TestIdeaSheetPrivacyClearsAIData(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx,
		"Ein privater Gedanke über Fokus",
		"Zweiter Gedanke für eine eigene Linie",
		"Dritter Gedanke für einen Vorschlag")
	pub := sheet.Ideas[0]
	ownTarget := sheet.Ideas[1]
	suggestTarget := sheet.Ideas[2]
	require.NoError(t, LinkIdeas(ctx, pub.ID, ownTarget.ID))

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: pub.ID, Revision: pub.Revision, Label: "Fokus",
		Question: "Was hilft?", Concepts: []string{"fokus"},
		Tags: []string{"fokus"},
		Links: []ideas.LinkSuggestion{{
			TargetID: suggestTarget.ID, Relation: ideas.RelationSameProblem, Reason: "gleiches Problem",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)

	hidden := ideaTestSaveParagraphs(t, ctx, sheet, []ideas.Paragraph{
		{Body: pub.Body, Private: true},
		{Body: ownTarget.Body},
		{Body: suggestTarget.Body},
	})
	got := hidden.Ideas[0]
	assert.True(t, got.Private)
	assert.Empty(t, got.Label)
	assert.Empty(t, got.Question)
	assert.Empty(t, got.Concepts)
	assert.Empty(t, ideaTestRawTags(t, ctx, pub.ID))

	links, err := AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 1, "own link stays, open suggestion is gone")
	assert.Equal(t, ideas.LinkOwn, links[0].State)
	first, second := orderIdeaPair(pub.ID, ownTarget.ID)
	assert.Equal(t, first, links[0].AID)
	assert.Equal(t, second, links[0].BID)

	shown := ideaTestSaveParagraphs(t, ctx, hidden, []ideas.Paragraph{
		{Body: pub.Body},
		{Body: ownTarget.Body},
		{Body: suggestTarget.Body},
	})
	assert.False(t, shown.Ideas[0].Private)
	assert.Equal(t, ideas.AIPending, shown.Ideas[0].AIStatus)
	assert.Equal(t, 0, ideaTestAttempts(t, ctx, pub.ID))
}

func TestIdeaSheetDropsBlankParagraphs(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "", "Nur ein echter Gedanke", "   ")
	require.Len(t, sheet.Ideas, 1)
	assert.Equal(t, "Nur ein echter Gedanke", sheet.Ideas[0].Body)
}
