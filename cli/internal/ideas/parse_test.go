package ideas

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func parseInput() PromptInput {
	return PromptInput{
		Batch: []Idea{
			{ID: "i1", Body: "Fokus beim Schreiben halten.", Revision: 4},
			{ID: "i2", Body: "Benachrichtigungen ausschalten.", Revision: 2},
		},
		Context: []Idea{
			{ID: "i3", Body: "Ablenkung durch Meldungen vermeiden."},
			{ID: "i4", Body: "Beim Joggen kommen mir Ideen."},
			{ID: "i5", Body: "Der Rasen muss gemäht werden."},
		},
	}
}

func TestParseAnswerAcceptsBareAndFencedJson(t *testing.T) {
	in := parseInput()
	bare := `{"results":[{"id":"n1","label":"Fokus halten","concepts":["Fokus","Ruhe","Schreiben"],"tags":["#Fokus"," neu ","fokus","eins","zwei"],"links":[{"id":"c1","relation":"same_problem","reason":"Beide handeln von Ablenkung."}],"question":"Was hilft dir konkret?"}]}`
	got, err := ParseAnswer(bare, in)
	require.NoError(t, err)
	require.Len(t, got, 1)
	e := got[0]
	assert.Equal(t, "i1", e.IdeaID)
	assert.Equal(t, 4, e.Revision)
	assert.Equal(t, "Fokus halten", e.Label)
	assert.Equal(t, []string{"Fokus", "Ruhe", "Schreiben"}, e.Concepts)
	assert.Equal(t, []string{"fokus", "neu", "eins"}, e.Tags)
	assert.Equal(t, "Was hilft dir konkret?", e.Question)
	require.Len(t, e.Links, 1)
	assert.Equal(t, "i3", e.Links[0].TargetID)
	assert.Equal(t, RelationSameProblem, e.Links[0].Relation)
	assert.Equal(t, "Beide handeln von Ablenkung.", e.Links[0].Reason)

	fenced := "```json\n" + bare + "\n```"
	again, err := ParseAnswer(fenced, in)
	require.NoError(t, err)
	assert.Equal(t, got, again)
}

func TestParseAnswerErrorsOnMalformedOrNoKnownIdea(t *testing.T) {
	in := parseInput()
	_, err := ParseAnswer(`{"results":[`, in)
	assert.Error(t, err)
	_, err = ParseAnswer(`not json at all`, in)
	assert.Error(t, err)
	_, err = ParseAnswer(`{"results":[]}`, in)
	assert.Error(t, err)
	_, err = ParseAnswer(`{"results":[{"id":"c1","label":"Kontext ist kein Batch"}]}`, in)
	assert.Error(t, err)
	_, err = ParseAnswer(`{"results":[{"id":"n99","label":"Unbekannt"}]}`, in)
	assert.Error(t, err)
	_, err = ParseAnswer(`{"results":[{"id":"n1","links":[]}]}`, in)
	assert.NoError(t, err)
}

func TestParseAnswerDropsInvalidLinksAndDuplicates(t *testing.T) {
	in := parseInput()
	in.Links = []Link{
		{AID: "i1", BID: "i2", State: LinkOwn},
		{AID: "i1", BID: "i3", State: LinkRejected},
	}
	raw := `{"results":[
		{"id":"n1","links":[
			{"id":"n2","relation":"builds_on","reason":"Schon vorhanden."},
			{"id":"c1","relation":"builds_on","reason":"Abgelehnt."},
			{"id":"n1","relation":"builds_on","reason":"Selbstbezug."},
			{"id":"c1","relation":"unknown_relation","reason":"Unbekannt."},
			{"id":"c1","relation":"builds_on","reason":"   "},
			{"id":"c99","relation":"builds_on","reason":"Unbekannter Alias."},
			{"id":"c3","relation":"builds_on","reason":"Sollte bleiben."},
			{"id":"c3","relation":"builds_on","reason":"Doppelt."},
			{"id":"c2","relation":"contradicts","reason":"Zweite Verbindung."},
			{"id":"c4","relation":"same_problem","reason":"Überzahl."}
		]}
	]}`
	got, err := ParseAnswer(raw, in)
	require.NoError(t, err)
	require.Len(t, got, 1)
	links := got[0].Links
	require.Len(t, links, MaxOpenLinksPerIdea)
	assert.Equal(t, "i5", links[0].TargetID)
	assert.Equal(t, "Sollte bleiben.", links[0].Reason)
	assert.Equal(t, "i4", links[1].TargetID)
	assert.Equal(t, RelationContradicts, links[1].Relation)
}

func TestParseAnswerDropsReciprocalPairAndDuplicateResultOnce(t *testing.T) {
	in := parseInput()
	raw := `{"results":[
		{"id":"n1","links":[{"id":"n2","relation":"builds_on","reason":"Erste Richtung."}]},
		{"id":"n2","links":[{"id":"n1","relation":"same_problem","reason":"Zweite Richtung."}]},
		{"id":"n1","label":"Zweites Ergebnis wird verworfen."}
	]}`
	got, err := ParseAnswer(raw, in)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "i1", got[0].IdeaID)
	assert.Empty(t, got[1].Links)
	assert.Equal(t, "i2", got[1].IdeaID)
}

func TestParseAnswerCutsLongFieldsAtWordBoundary(t *testing.T) {
	in := parseInput()
	label := "eins zwei drei vier fuenf sechs sieben"
	reason := strings.Repeat("Wort ", 60)
	question := strings.Repeat("Frage ", 60)
	raw := `{"results":[{"id":"n1","label":"` + label + `","links":[{"id":"c1","relation":"builds_on","reason":"` + reason + `"}],"question":"` + question + `"}]}`
	got, err := ParseAnswer(raw, in)
	require.NoError(t, err)
	require.Len(t, got, 1)
	e := got[0]
	assert.Equal(t, "eins zwei drei vier fuenf", e.Label)
	require.Len(t, e.Links, 1)
	assert.LessOrEqual(t, len([]rune(e.Links[0].Reason)), MaxReasonRunes)
	assert.True(t, strings.HasPrefix(e.Links[0].Reason, "Wort Wort"))
	assert.False(t, strings.HasSuffix(e.Links[0].Reason, " "))
	assert.LessOrEqual(t, len([]rune(e.Question)), MaxQuestionRunes)
	assert.False(t, strings.HasSuffix(e.Question, " "))
}

func TestParseAnswerCapsConceptsAndTags(t *testing.T) {
	in := parseInput()
	raw := `{"results":[{"id":"n1",
		"concepts":["eins","zwei","drei","vier","fuenf","sechs","sieben","acht"],
		"tags":["a","b","c","d","e"]}]}`
	got, err := ParseAnswer(raw, in)
	require.NoError(t, err)
	assert.Len(t, got[0].Concepts, MaxConcepts)
	assert.Len(t, got[0].Tags, MaxTagsPerIdea)
}

func TestParseAnswerIgnoresPrivateBatchAndRejectsAllPrivateAnswer(t *testing.T) {
	in := parseInput()
	in.Batch[0].Private = true
	raw := `{"results":[{"id":"n2","label":"Unbekannter Alias, weil private Ideen keinen Alias bekommen."}]}`
	_, err := ParseAnswer(raw, in)
	assert.Error(t, err)

	raw = `{"results":[{"id":"n1","label":"Öffentlich."},{"id":"n2","label":"Privat."}]}`
	got, err := ParseAnswer(raw, in)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "i2", got[0].IdeaID)
}

func TestParseAnswerOnGermanFixture(t *testing.T) {
	fixture := loadFixture(t)
	batch := []Idea{ideaByID(t, fixture, "i1")}
	contextIdeas := SelectContext(batch, fixture, nil)
	in := PromptInput{Batch: batch, Context: contextIdeas, Tags: []string{"ablenkung"}}
	raw := `{"results":[
		{"id":"n1","label":"Handy bleibt draußen","concepts":["Fokus","Ablenkung","Schreiben"],"tags":["ablenkung"],
		 "links":[{"id":"c1","relation":"same_problem","reason":"Beide Gedanken drehen sich um Ablenkung."}],
		 "question":"Welche Meldung wäre einen Test wert?"},
		{"id":"c3","label":"Rasen","links":[{"id":"c2","relation":"same_problem","reason":"Nur gleiches Wort."}]}
	]}`
	got, err := ParseAnswer(raw, in)
	require.NoError(t, err)
	require.Len(t, got, 1)
	e := got[0]
	assert.Equal(t, "i1", e.IdeaID)
	assert.Equal(t, 1, e.Revision)
	require.Len(t, e.Links, 1)
	assert.Equal(t, "i2", e.Links[0].TargetID)
	assert.Equal(t, RelationSameProblem, e.Links[0].Relation)
	assert.Equal(t, []string{"ablenkung"}, e.Tags)
}

func TestParseAnswerNamesIdeasInsteadOfAliases(t *testing.T) {
	in := PromptInput{
		Batch:   []Idea{{ID: "a", Body: "Handy bleibt beim Schreiben im Flur liegen"}},
		Context: []Idea{{ID: "b", Body: "Etwas gegen Ablenkung bauen", Label: "Gegen Ablenkung"}},
	}
	raw := `{"results":[{"id":"n1","label":"Handy im Flur","question":"Passt n1 zu c9?","links":[
		{"id":"c1","relation":"same_problem","reason":"c1 sucht eine Lösung, n1 ist eine."}]}]}`
	got, err := ParseAnswer(raw, in)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, `Passt "Handy im Flur" zu c9?`, got[0].Question)
	require.Len(t, got[0].Links, 1)
	assert.Equal(t, `"Gegen Ablenkung" sucht eine Lösung, "Handy im Flur" ist eine.`, got[0].Links[0].Reason)
}
