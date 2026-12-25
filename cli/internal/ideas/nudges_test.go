package ideas

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildNudgePromptLeavesPrivateIdeasOut(t *testing.T) {
	idea := Idea{ID: "a", Body: "Beim Laufen Ideen einsprechen"}
	all := []Idea{
		idea,
		{ID: "b", Body: "Diktiergerät am Handgelenk"},
		{ID: "c", Body: "GEHEIM", Private: true},
		{ID: "d", Body: "Balkon bepflanzen"},
	}
	links := []Link{{AID: "a", BID: "b", State: LinkOwn}, {AID: "a", BID: "d", State: LinkRejected}}
	connected, others := SelectNudgeBackground(idea, all, links)
	require.Len(t, connected, 1)
	assert.Equal(t, "b", connected[0].ID)
	require.Len(t, others, 1)
	assert.Equal(t, "d", others[0].ID, "a rejected link is no connection")

	prompt := BuildNudgePrompt(NudgeInput{
		Idea: idea, Connected: append(connected, all[2]), Others: others, Shown: []string{"Schon gezeigt?"},
	})
	assert.Contains(t, prompt, idea.Body)
	assert.Contains(t, prompt, "Diktiergerät")
	assert.Contains(t, prompt, "Schon gezeigt?")
	assert.NotContains(t, prompt, "GEHEIM")
}

func TestParseNudgesCleansAndLimits(t *testing.T) {
	raw := "```json\n" + `{"questions":[" Wer  hört zu? ","wer hört zu?","","Alt?","Was dann?","Wo?","Zu viel?"],"directions":["` +
		strings.Repeat("lang ", 100) + `"]}` + "\n```"
	questions, directions, err := ParseNudges(raw, []string{"alt?"})
	require.NoError(t, err)
	assert.Equal(t, []string{"Wer hört zu?", "Was dann?", "Wo?"}, questions)
	require.Len(t, directions, 1)
	assert.LessOrEqual(t, len([]rune(directions[0])), MaxNudgeRunes)

	for _, bad := range []string{"", "kein JSON", `{"questions":["alt?"],"directions":[]}`} {
		_, _, err := ParseNudges(bad, []string{"alt?"})
		assert.Error(t, err, bad)
	}
}
