package ideas

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeTag(t *testing.T) {
	assert.Equal(t, "fokus", NormalizeTag("  #Fokus  "))
	assert.Equal(t, "fokus und ablenkung", NormalizeTag("#Fokus   und\tAblenkung"))
	assert.Equal(t, "übermut", NormalizeTag("Übermut"))
	assert.Equal(t, "tag", NormalizeTag("##Tag"))
	assert.Equal(t, "", NormalizeTag("   "))
	assert.Equal(t, "", NormalizeTag("#"))
	assert.Equal(t, "maschine lernen", NormalizeTag("Maschine  Lernen"))
}

func TestVisibleTagsKeepsUserTagsAndShowsAiTagsOnTwoIdeas(t *testing.T) {
	all := map[string][]Tag{
		"i1": {{Name: "fokus", Source: TagUser}},
		"i2": {{Name: "fokus", Source: TagUser}},
		"i3": {{Name: "ruhe", Source: TagAI}, {Name: "einsam", Source: TagAI}, {Name: "allein", Source: TagAI}},
		"i4": {{Name: "ruhe", Source: TagAI}},
		"i5": {{Name: "einsam", Source: TagUser}},
		"i6": nil,
	}

	got := VisibleTags(all)

	assert.Equal(t, []Tag{{Name: "fokus", Source: TagUser}}, got["i1"])
	assert.Equal(t, []Tag{{Name: "fokus", Source: TagUser}}, got["i2"])
	assert.Equal(t, []Tag{
		{Name: "ruhe", Source: TagAI},
		{Name: "einsam", Source: TagAI},
	}, got["i3"])
	assert.Equal(t, []Tag{{Name: "ruhe", Source: TagAI}}, got["i4"])
	assert.Equal(t, []Tag{{Name: "einsam", Source: TagUser}}, got["i5"])
	assert.Empty(t, got["i6"])
	assert.Len(t, got, len(all))
}

func TestVisibleTagsCountsDistinctIdeasNotDuplicateEntries(t *testing.T) {
	all := map[string][]Tag{
		"i1": {{Name: "doppelt", Source: TagAI}, {Name: "doppelt", Source: TagAI}},
		"i2": {{Name: "einfach", Source: TagAI}},
	}
	got := VisibleTags(all)
	assert.Empty(t, got["i1"])
	assert.Empty(t, got["i2"])
}

func TestTokenizeHandlesUmlautsAndStopwords(t *testing.T) {
	assert.Equal(t, []string{"uber", "brucke", "2", "ideen"}, Tokenize("Über die Brücke – 2 Ideen!"))
	assert.Equal(t, []string{"ideen", "tisch"}, Tokenize("Die IDEEN und der Tisch"))
	assert.Equal(t, []string{"idea", "good"}, Tokenize("The idea is good."))
	assert.Equal(t, []string{"strasse", "cafe"}, Tokenize("Straße, Café"))
	assert.Empty(t, Tokenize("und der die the and of"))
}

func TestMatchKnownTagsWholeWordAndPhrase(t *testing.T) {
	body := "Beim Joggen kommen mir die besten Ideen. Fokus und Ablenkung!"
	got := MatchKnownTags(body, []string{"#Fokus", "Ablenkung", "Ideen", "joggen", "unbekannt"})
	assert.Equal(t, []string{"fokus", "ablenkung", "ideen"}, got)

	body = "Die besten Ideen kommen beim Joggen."
	got = MatchKnownTags(body, []string{"besten ideen", "beim joggen", "joggen beim", "idee"})
	assert.Equal(t, []string{"besten ideen", "beim joggen"}, got)
}

func TestMatchKnownTagsDoesNotMatchInsideWords(t *testing.T) {
	got := MatchKnownTags("Der Vorteil liegt im Detail.", []string{"teil", "tag", "vorteil"})
	assert.Equal(t, []string{"vorteil"}, got)
}

func TestMatchKnownTagsDeduplicatesAndCaps(t *testing.T) {
	got := MatchKnownTags("Eins zwei drei vier", []string{"eins", "EINS", "zwei", "drei", "vier"})
	assert.Equal(t, []string{"eins", "zwei", "drei"}, got)
}
