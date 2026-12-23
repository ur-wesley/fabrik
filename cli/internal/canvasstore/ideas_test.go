package canvasstore

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/ideas"
)

func TestIdeaVisitPositionsPromoted(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke über Routinen")
	id := sheet.Ideas[0].ID

	require.NoError(t, VisitIdea(ctx, id))
	require.NoError(t, SetIdeaPositions(ctx, []ideas.Position{
		{ID: id, X: 12.5, Y: -3, Pinned: true},
		{ID: "id-unknown", X: 1, Y: 1},
	}))
	require.NoError(t, SetIdeaPositions(ctx, nil))

	snap, err := ListIdeas(ctx)
	require.NoError(t, err)
	require.Len(t, snap.Ideas, 1)
	got := snap.Ideas[0]
	require.NotNil(t, got.X)
	require.NotNil(t, got.Y)
	assert.Equal(t, 12.5, *got.X)
	assert.Equal(t, -3.0, *got.Y)
	assert.True(t, got.Pinned)
	assert.NotEmpty(t, got.VisitedAt)

	require.NoError(t, SetIdeaPromoted(ctx, id, "task", " f-12345678 "))
	snap, err = ListIdeas(ctx)
	require.NoError(t, err)
	assert.Equal(t, "task", snap.Ideas[0].PromotedKind)
	assert.Equal(t, "f-12345678", snap.Ideas[0].PromotedRef)

	require.NoError(t, SetIdeaPromoted(ctx, id, "thought", "ct-1"))
	require.Error(t, SetIdeaPromoted(ctx, id, "note", "x"))
	require.ErrorIs(t, SetIdeaPromoted(ctx, "id-missing", "task", "x"), ErrIdeaNotFound)
	require.ErrorIs(t, VisitIdea(ctx, "id-missing"), ErrIdeaNotFound)
	require.Error(t, VisitIdea(ctx, "  "))
}

func TestIdeaPrivateToggleStandalone(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke über Fokus", "Zweiter Gedanke", "Dritter Gedanke")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	c := sheet.Ideas[2]
	require.NoError(t, LinkIdeas(ctx, a.ID, b.ID))
	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision, Label: "Fokus",
		Question: "Was hilft?", Concepts: []string{"fokus"}, Tags: []string{"fokus"},
		Links: []ideas.LinkSuggestion{{
			TargetID: c.ID, Relation: ideas.RelationContradicts, Reason: "widerspricht",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)

	require.NoError(t, SetIdeaPrivate(ctx, a.ID, true))
	snap, err := ListIdeas(ctx)
	require.NoError(t, err)
	got := ideaTestFind(t, snap, a.ID)
	assert.True(t, got.Private)
	assert.Empty(t, got.Label)
	assert.Empty(t, got.Question)
	assert.Empty(t, got.Concepts)
	require.Len(t, snap.Links, 1, "the suggestion is gone, the own link stays")
	assert.Equal(t, ideas.LinkOwn, snap.Links[0].State)
	links, err := AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 1, "own link stays when an idea turns private")
	assert.Equal(t, ideas.LinkOwn, links[0].State)

	require.NoError(t, SetIdeaPrivate(ctx, a.ID, true), "repeating is a no-op")
	require.NoError(t, SetIdeaPrivate(ctx, a.ID, false))
	snap, err = ListIdeas(ctx)
	require.NoError(t, err)
	got = ideaTestFind(t, snap, a.ID)
	assert.Equal(t, ideas.AIPending, got.AIStatus)
	assert.Equal(t, 0, ideaTestAttempts(t, ctx, a.ID))
	assert.False(t, got.Private)

	require.ErrorIs(t, SetIdeaPrivate(ctx, "id-missing", true), ErrIdeaNotFound)
}

func TestIdeaTagsAddRemoveAndNormalize(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke über Fokus")
	id := sheet.Ideas[0].ID

	require.NoError(t, AddIdeaTag(ctx, id, "  #Fokus  "))
	require.NoError(t, AddIdeaTag(ctx, id, "FOKUS"))
	require.NoError(t, AddIdeaTag(ctx, id, "Ruhe"))
	snap, err := ListIdeas(ctx)
	require.NoError(t, err)
	require.Len(t, snap.Ideas[0].Tags, 2)
	assert.Equal(t, "fokus", snap.Ideas[0].Tags[0].Name)
	assert.Equal(t, ideas.TagUser, snap.Ideas[0].Tags[0].Source)
	assert.Equal(t, "ruhe", snap.Ideas[0].Tags[1].Name)

	require.NoError(t, RemoveIdeaTag(ctx, id, "Fokus"))
	snap, err = ListIdeas(ctx)
	require.NoError(t, err)
	require.Len(t, snap.Ideas[0].Tags, 1)
	assert.Equal(t, "ruhe", snap.Ideas[0].Tags[0].Name)

	require.NoError(t, RemoveIdeaTag(ctx, id, "nie-da"))
	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: id, Revision: 1, Tags: []string{"fokus", "nie-da", "neu"},
	})
	require.NoError(t, err)
	require.True(t, ok)
	raw := ideaTestRawTags(t, ctx, id)
	names := map[string]ideas.TagSource{}
	for _, tag := range raw {
		names[tag.Name] = tag.Source
	}
	assert.Equal(t, ideas.TagUser, names["ruhe"])
	assert.Equal(t, ideas.TagAI, names["neu"])
	assert.NotContains(t, names, "fokus", "a removed tag is never added again")
	assert.NotContains(t, names, "nie-da")

	require.Error(t, AddIdeaTag(ctx, id, "   "))
	require.Error(t, RemoveIdeaTag(ctx, id, "  # "))
	require.ErrorIs(t, AddIdeaTag(ctx, "id-missing", "fokus"), ErrIdeaNotFound)
}

func TestIdeaVisibleTags(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Erster Gedanke über Fokus", "Zweiter Gedanke über Ablenkung")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	require.NoError(t, AddIdeaTag(ctx, a.ID, "eigen"))

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision, Tags: []string{"fokus"},
	})
	require.NoError(t, err)
	require.True(t, ok)
	snap, err := ListIdeas(ctx)
	require.NoError(t, err)
	assert.Equal(t, []ideas.Tag{{Name: "eigen", Source: ideas.TagUser}},
		ideaTestFind(t, snap, a.ID).Tags,
		"an AI tag on one idea stays hidden; a user tag shows right away")
	assert.Empty(t, ideaTestFind(t, snap, b.ID).Tags)

	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: b.ID, Revision: b.Revision, Tags: []string{"Fokus"},
	})
	require.NoError(t, err)
	require.True(t, ok)
	snap, err = ListIdeas(ctx)
	require.NoError(t, err)
	tagsA := ideaTestFind(t, snap, a.ID).Tags
	require.Len(t, tagsA, 2)
	assert.Equal(t, ideas.Tag{Name: "fokus", Source: ideas.TagAI}, tagsA[1])
	tagsB := ideaTestFind(t, snap, b.ID).Tags
	require.Len(t, tagsB, 1)
	assert.Equal(t, ideas.Tag{Name: "fokus", Source: ideas.TagAI}, tagsB[0])

	require.NoError(t, RemoveIdeaTag(ctx, a.ID, "fokus"))
	snap, err = ListIdeas(ctx)
	require.NoError(t, err)
	assert.Equal(t, []ideas.Tag{{Name: "eigen", Source: ideas.TagUser}},
		ideaTestFind(t, snap, a.ID).Tags)
	assert.Empty(t, ideaTestFind(t, snap, b.ID).Tags,
		"the last remaining AI occurrence is hidden again")
}

func TestIdeaLinksAcceptRejectAndOrder(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Erster Gedanke", "Zweiter Gedanke", "Dritter Gedanke")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]
	c := sheet.Ideas[2]

	require.NoError(t, LinkIdeas(ctx, b.ID, a.ID), "ids are ordered inside")
	require.NoError(t, LinkIdeas(ctx, a.ID, b.ID), "linking twice stays one link")
	require.Error(t, LinkIdeas(ctx, a.ID, a.ID), "self-link is an error")
	require.Error(t, UnlinkIdeas(ctx, a.ID, a.ID))
	require.ErrorIs(t, LinkIdeas(ctx, a.ID, "id-missing"), ErrIdeaNotFound)

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision,
		Links: []ideas.LinkSuggestion{{
			TargetID: c.ID, Relation: ideas.RelationContradicts, Reason: "widerspricht sich",
		}},
	})
	require.NoError(t, err)
	require.True(t, ok)
	require.NoError(t, LinkIdeas(ctx, a.ID, c.ID), "accepting keeps relation and reason")
	links, err := AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 2)
	require.NoError(t, UnlinkIdeas(ctx, c.ID, a.ID))
	links, err = AILinks(ctx)
	require.NoError(t, err)
	require.Len(t, links, 2)
	byPair := map[string]ideas.Link{}
	for _, l := range links {
		byPair[l.AID+"|"+l.BID] = l
	}
	first, second := orderIdeaPair(a.ID, c.ID)
	accepted := byPair[first+"|"+second]
	assert.Equal(t, ideas.LinkRejected, accepted.State)
	assert.Equal(t, ideas.RelationContradicts, accepted.Relation)
	assert.Equal(t, "widerspricht sich", accepted.Reason)

	snap, err := ListIdeas(ctx)
	require.NoError(t, err)
	require.Len(t, snap.Links, 1, "rejected links are hidden from the map")
	abFirst, abSecond := orderIdeaPair(a.ID, b.ID)
	assert.Equal(t, abFirst, snap.Links[0].AID)
	assert.Equal(t, abSecond, snap.Links[0].BID)

	require.NoError(t, LinkIdeas(ctx, c.ID, a.ID), "the user can link a rejected pair again")
	require.NoError(t, UnlinkIdeas(ctx, b.ID, c.ID), "unlinking an unknown pair records rejected")
	snap, err = ListIdeas(ctx)
	require.NoError(t, err)
	require.Len(t, snap.Links, 2)
	for _, link := range snap.Links {
		assert.Equal(t, ideas.LinkOwn, link.State)
	}

	require.NoError(t, DeleteIdea(ctx, c.ID))
	snap, err = ListIdeas(ctx)
	require.NoError(t, err)
	require.Len(t, snap.Links, 1, "links to deleted ideas are hidden")
	assert.Equal(t, ideas.LinkOwn, snap.Links[0].State)
	links, err = AILinks(ctx)
	require.NoError(t, err)
	assert.Len(t, links, 3, "AILinks still lists every stored pair")
}

func TestIdeaDeleteRestoreDensePositions(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke eins", "Gedanke zwei", "Gedanke drei")
	ids := []string{sheet.Ideas[0].ID, sheet.Ideas[1].ID, sheet.Ideas[2].ID}

	require.NoError(t, DeleteIdea(ctx, ids[1]))
	afterDelete, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, afterDelete.Revision)
	require.Len(t, afterDelete.Ideas, 2)
	assert.Equal(t, []int{0, 1}, []int{afterDelete.Ideas[0].Position, afterDelete.Ideas[1].Position})
	assert.Equal(t, []string{ids[0], ids[2]}, []string{afterDelete.Ideas[0].ID, afterDelete.Ideas[1].ID})

	require.NoError(t, DeleteIdea(ctx, ids[1]), "deleting again is a no-op")
	still, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, 2, still.Revision)

	require.NoError(t, RestoreIdea(ctx, ids[1]))
	afterRestore, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, afterRestore.Revision)
	require.Len(t, afterRestore.Ideas, 3)
	assert.Equal(t, []string{ids[0], ids[1], ids[2]},
		[]string{afterRestore.Ideas[0].ID, afterRestore.Ideas[1].ID, afterRestore.Ideas[2].ID})
	assert.Equal(t, []int{0, 1, 2}, []int{
		afterRestore.Ideas[0].Position,
		afterRestore.Ideas[1].Position,
		afterRestore.Ideas[2].Position,
	})

	require.NoError(t, RestoreIdea(ctx, ids[1]), "restoring a live idea is a no-op")
	unchanged, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, 3, unchanged.Revision)

	require.ErrorIs(t, DeleteIdea(ctx, "id-missing"), ErrIdeaNotFound)
	require.ErrorIs(t, RestoreIdea(ctx, "id-missing"), ErrIdeaNotFound)
}

func TestIdeaPurgeDeleted(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Bleibt stehen", "Wird endgültig entfernt")
	keep := sheet.Ideas[0]
	gone := sheet.Ideas[1]
	require.NoError(t, AddIdeaTag(ctx, gone.ID, "alt"))
	require.NoError(t, LinkIdeas(ctx, keep.ID, gone.ID))
	require.NoError(t, DeleteIdea(ctx, gone.ID))

	n, err := PurgeDeletedIdeas(ctx, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	assert.Zero(t, n)

	n, err = PurgeDeletedIdeas(ctx, time.Now().Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	require.ErrorIs(t, RestoreIdea(ctx, gone.ID), ErrIdeaNotFound)
	links, err := AILinks(ctx)
	require.NoError(t, err)
	assert.Empty(t, links, "purge removes the links of the idea")

	n, err = PurgeDeletedIdeas(ctx, time.Now().Add(time.Hour))
	require.NoError(t, err)
	assert.Zero(t, n)
}

func TestIdeaDismissQuestion(t *testing.T) {
	useTempCanvas(t)
	ctx := context.Background()
	sheet := ideaTestNewSheet(t, ctx, "Gedanke über Fokus", "Zweiter Gedanke")
	a := sheet.Ideas[0]
	b := sheet.Ideas[1]

	ok, err := ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision, Question: "Was hilft dir wirklich?",
	})
	require.NoError(t, err)
	require.True(t, ok)
	got, err := GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	require.Equal(t, "Was hilft dir wirklich?", got.Ideas[0].Question)

	require.NoError(t, DismissIdeaQuestion(ctx, a.ID))
	got, err = GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Ideas[0].Question)

	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision, Question: "Was hilft dir wirklich?",
	})
	require.NoError(t, err)
	require.True(t, ok)
	got, err = GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Empty(t, got.Ideas[0].Question, "a dismissed question never comes back")

	ok, err = ideaTestApply(ctx, ideas.Enrichment{
		IdeaID: a.ID, Revision: a.Revision, Question: "Was wäre der erste Schritt?",
	})
	require.NoError(t, err)
	require.True(t, ok)
	got, err = GetIdeaSheet(ctx, sheet.ID)
	require.NoError(t, err)
	assert.Equal(t, "Was wäre der erste Schritt?", got.Ideas[0].Question)

	require.NoError(t, DismissIdeaQuestion(ctx, b.ID))
	require.ErrorIs(t, DismissIdeaQuestion(ctx, "id-missing"), ErrIdeaNotFound)
}
