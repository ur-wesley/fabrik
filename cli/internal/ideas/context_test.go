package ideas

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadFixture(t *testing.T) []Idea {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "german_ideas.json"))
	require.NoError(t, err)
	var ideas []Idea
	require.NoError(t, json.Unmarshal(data, &ideas))
	return ideas
}

func ideaByID(t *testing.T, all []Idea, id string) Idea {
	t.Helper()
	for _, idea := range all {
		if idea.ID == id {
			return idea
		}
	}
	t.Fatalf("fixture idea %s missing", id)
	return Idea{}
}

func TestEligibleForAI(t *testing.T) {
	assert.False(t, EligibleForAI(Idea{Body: "Nur zwei"}))
	assert.False(t, EligibleForAI(Idea{Body: "   "}))
	assert.False(t, EligibleForAI(Idea{Body: "Drei gute Wörter", Private: true}))
	assert.True(t, EligibleForAI(Idea{Body: "Drei gute Wörter"}))
	assert.True(t, EligibleForAI(Idea{Body: "Über die Brücke gehen"}))
}

func TestSelectContextReturnsAllWhenSmall(t *testing.T) {
	fixture := loadFixture(t)
	batch := []Idea{ideaByID(t, fixture, "i1")}
	got := SelectContext(batch, fixture, nil)
	assert.Len(t, got, 7)
	for _, idea := range got {
		assert.NotEqual(t, "i1", idea.ID)
		assert.False(t, idea.Private)
	}
}

func TestSelectContextNeverReturnsBatchOrPrivate(t *testing.T) {
	fixture := loadFixture(t)
	batch := []Idea{ideaByID(t, fixture, "i1"), ideaByID(t, fixture, "i4")}
	got := SelectContext(batch, fixture, nil)
	ids := map[string]bool{}
	for _, idea := range got {
		assert.NotEqual(t, "i1", idea.ID)
		assert.NotEqual(t, "i4", idea.ID)
		assert.False(t, idea.Private)
		assert.False(t, ids[idea.ID])
		ids[idea.ID] = true
	}
	assert.False(t, ids["i9"])
}

func TestSelectContextCapsAtMaxContextWithThreeBuckets(t *testing.T) {
	batch := Idea{
		ID: "batch", Body: "Fokus und Ablenkung beim Schreiben vermeiden.",
		Concepts: []string{"Fokus", "Ablenkung"}, Revision: 1,
	}
	all := []Idea{batch}
	for n := 0; n < 180; n++ {
		all = append(all, Idea{
			ID:        "filler-" + string(rune('a'+n%26)) + strconv.Itoa(n),
			Body:      "Gartenarbeit Nummer " + strconv.Itoa(n) + " am Nachmittag im Freien.",
			Concepts:  []string{"Garten"},
			UpdatedAt: "2026-01-01T00:00:00Z",
		})
	}
	similar := []Idea{
		{ID: "sim-1", Body: "Ablenkung durch Meldungen vermeiden.", Concepts: []string{"Fokus", "Ablenkung"}},
		{ID: "sim-2", Body: "Fokus beim Schreiben halten.", Concepts: []string{"Fokus"}},
	}
	all = append(all, similar...)
	recent := []Idea{
		{ID: "recent-1", Body: "Frischer Gedanke von heute.", UpdatedAt: "2026-12-22T10:00:00Z"},
		{ID: "recent-2", Body: "Noch ein frischer Gedanke.", UpdatedAt: "2026-12-22T09:00:00Z"},
	}
	all = append(all, recent...)
	linked := []Idea{
		{ID: "linked-1", Body: "Ein oft verbundener alter Gedanke.", UpdatedAt: "2025-01-01T00:00:00Z"},
		{ID: "linked-2", Body: "Ein zweiter oft verbundener Gedanke.", UpdatedAt: "2025-01-01T00:00:00Z"},
	}
	all = append(all, linked...)
	links := []Link{
		{AID: "linked-1", BID: "recent-1", State: LinkOwn},
		{AID: "linked-1", BID: "recent-2", State: LinkOwn},
		{AID: "linked-2", BID: "recent-1", State: LinkSuggested},
		{AID: "linked-2", BID: "recent-2", State: LinkRejected},
	}

	got := SelectContext([]Idea{batch}, all, links)
	require.Len(t, got, MaxContext)
	ids := map[string]bool{}
	for _, idea := range got {
		assert.NotEqual(t, batch.ID, idea.ID)
		assert.False(t, ids[idea.ID], "duplicate context idea %s", idea.ID)
		ids[idea.ID] = true
	}
	assert.True(t, ids["sim-1"])
	assert.True(t, ids["sim-2"])
	assert.True(t, ids["recent-1"])
	assert.True(t, ids["recent-2"])
	assert.True(t, ids["linked-1"])
	assert.True(t, ids["linked-2"])
}

func TestSelectContextIsDeterministic(t *testing.T) {
	fixture := loadFixture(t)
	batch := []Idea{ideaByID(t, fixture, "i1")}
	first := SelectContext(batch, fixture, nil)
	second := SelectContext(batch, fixture, nil)
	assert.Equal(t, first, second)
}

func TestSelectContextRanksSimilarGermanIdeasAboveFillers(t *testing.T) {
	fixture := loadFixture(t)
	all := make([]Idea, 0, len(fixture)+150)
	all = append(all, fixture...)
	for n := 0; n < 150; n++ {
		all = append(all, Idea{
			ID:        "filler-" + strconv.Itoa(n),
			Body:      "Gartenarbeit Nummer " + strconv.Itoa(n) + " mit Rechen und Schaufel.",
			UpdatedAt: "2025-06-01T00:00:00Z",
		})
	}
	batch := []Idea{ideaByID(t, fixture, "i1")}
	got := SelectContext(batch, all, nil)
	require.Len(t, got, MaxContext)
	ids := map[string]bool{}
	for _, idea := range got {
		ids[idea.ID] = true
	}
	assert.True(t, ids["i2"], "similar notification idea should be in context")
	assert.False(t, ids["i9"], "private idea must stay out")
}
