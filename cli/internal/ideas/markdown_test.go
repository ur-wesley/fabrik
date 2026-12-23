package ideas

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRenderMarkdownParagraphsTagsAndConnections(t *testing.T) {
	fixture := loadFixture(t)
	i1 := ideaByID(t, fixture, "i1")
	i2 := ideaByID(t, fixture, "i2")
	sheet := Sheet{ID: "s1", Ideas: []Idea{i1, i2}, Revision: 3}
	titles := map[string]string{"i1": "Handy bleibt draußen", "i2": "Benachrichtigungen aus", "i3": "Ideen beim Joggen"}
	links := []Link{
		{AID: "i1", BID: "i2", State: LinkSuggested, Relation: RelationSameProblem, Reason: "Beide handeln von Ablenkung."},
		{AID: "i1", BID: "i3", State: LinkOwn, Reason: "Eigene Linie."},
		{AID: "i2", BID: "i3", State: LinkRejected, Relation: RelationBuildsOn, Reason: "Verworfen."},
	}
	got := RenderMarkdown(sheet, titles, links)

	assert.Contains(t, got, "# Ideas")
	assert.Contains(t, got, "## Handy bleibt draußen")
	assert.Contains(t, got, i1.Body)
	assert.Contains(t, got, "Tags: ablenkung")
	assert.Contains(t, got, "- same problem: Benachrichtigungen aus — Beide handeln von Ablenkung.")
	assert.Contains(t, got, "- connected: Ideen beim Joggen — Eigene Linie.")
	assert.Contains(t, got, "## Benachrichtigungen aus")
	assert.Contains(t, got, "- same problem: Handy bleibt draußen — Beide handeln von Ablenkung.")
	assert.NotContains(t, got, "Verworfen.")
	assert.NotContains(t, got, "- builds on:")
}

func TestRenderMarkdownRelationWordsAndFallbackTitle(t *testing.T) {
	sheet := Sheet{ID: "s2", Ideas: []Idea{
		{ID: "a", Body: "Ein Gedanke über die alte Brücke und den Fluss."},
		{ID: "b", Body: "Zweiter Gedanke."},
	}}
	links := []Link{
		{AID: "a", BID: "b", State: LinkSuggested, Relation: RelationBuildsOn, Reason: "Baut darauf auf."},
		{AID: "a", BID: "b", State: LinkSuggested, Relation: RelationContradicts, Reason: "Widerspricht."},
	}
	got := RenderMarkdown(sheet, nil, links)
	assert.Contains(t, got, "- builds on: Zweiter Gedanke.")
	assert.Contains(t, got, "- contradicts: Zweiter Gedanke.")
	assert.Contains(t, got, "## Ein Gedanke über die alte Brücke\n")
}

func TestRenderMarkdownEmptySheet(t *testing.T) {
	assert.Empty(t, RenderMarkdown(Sheet{}, nil, nil))
}

func TestRenderMarkdownOwnLinkWithoutReason(t *testing.T) {
	sheet := Sheet{ID: "s3", Ideas: []Idea{{ID: "a", Body: "Erster."}, {ID: "b", Body: "Zweiter."}}}
	titles := map[string]string{"a": "A", "b": "B"}
	got := RenderMarkdown(sheet, titles, []Link{{AID: "a", BID: "b", State: LinkOwn}})
	assert.Contains(t, got, "- connected: B")
}
