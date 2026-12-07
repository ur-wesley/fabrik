package canvasacp

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSubagentRunToolRecognition(t *testing.T) {
	for _, name := range []string{
		"subagent_run",
		"mcp__fabrik__subagent_run",
		"fabrik_subagent_run",
		"tools.fabrik.subagent_run",
	} {
		assert.True(t, isSubagentTool(name), name)
		assert.Equal(t, "subagent", detectAgent(name, nil), name)
	}
	assert.False(t, isSubagentTool("canvas_patch"))
}

func TestDetectAgentReadsSubagentProviderModel(t *testing.T) {
	input := mustInputMap(t, `{"provider":"cursor","model":"composer-1"}`)
	assert.Equal(t, "cursor:composer-1", detectAgent("mcp__fabrik__subagent_run", input))

	withAgent := mustInputMap(t, `{"agent":"builder","provider":"cursor","model":"composer-1"}`)
	assert.Equal(t, "builder", detectAgent("subagent_run", withAgent))
}

func TestBuildToolTitleIncludesSubagentProviderModel(t *testing.T) {
	input := mustInputMap(t, `{"provider":"cursor","model":"composer-1"}`)
	title := buildToolTitle("tools.fabrik.subagent_run", "", "", input)
	assert.Contains(t, title, "cursor:composer-1")

	modelOnly := buildToolTitle("subagent_run", "", "", mustInputMap(t, `{"model":"composer-1"}`))
	assert.Contains(t, modelOnly, "composer-1")
}
