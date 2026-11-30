package canvasacp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func TestClaudeReasoningLevelsTable(t *testing.T) {
	all := []string{"low", "medium", "high", "xhigh", "max"}
	cases := map[string][]string{
		"default":                  all,
		"":                         all,
		"opus":                     all,
		"sonnet":                   all,
		"haiku":                    all,
		"claude-fable-5-2":         all,
		"claude-mythos-1":          all,
		"claude-opus-5-5":          all,
		"claude-opus-4-8":          all,
		"claude-opus-4-7":          all,
		"claude-sonnet-5-5":        all,
		"claude-haiku-5-5":         all,
		"claude-opus-4-6":          {"low", "medium", "high", "max"},
		"claude-sonnet-4-6":        {"low", "medium", "high", "max"},
		"claude-opus-4-5":          {"low", "medium", "high"},
		"claude-haiku-4-5":         nil,
		"claude-sonnet-4-5":        nil,
		"claude-3-7-sonnet-latest": nil,
		"some-other-model":         all,
	}
	for id, want := range cases {
		assert.Equal(t, want, claudeReasoningLevels(id), id)
	}
}

func TestClaudeDefaultModelsReasoningMetadata(t *testing.T) {
	a := NewClaudeAdapter(&exec.Fake{})
	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, models)
	assert.Equal(t, "default", models[0].ID)
	assert.Equal(t, "claude-haiku-4-5", models[len(models)-1].ID)
	for _, m := range models {
		if m.ID == "claude-haiku-4-5" {
			assert.Equal(t, ReasoningModeNone, m.ReasoningMode)
			assert.Empty(t, m.ReasoningLevels)
			continue
		}
		assert.Equal(t, ReasoningModeEffort, m.ReasoningMode, m.ID)
		assert.NotEmpty(t, m.ReasoningLevels, m.ID)
	}
}
