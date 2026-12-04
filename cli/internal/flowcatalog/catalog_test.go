package flowcatalog

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiscoverEmbeddedAgents(t *testing.T) {
	cat, err := Discover("")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(cat.Agents), 20)
	require.GreaterOrEqual(t, len(cat.Skills), 9)
	require.GreaterOrEqual(t, len(cat.NativeTools), 15)
	var builder bool
	for _, a := range cat.Agents {
		if a.ID == "subagent.builder" {
			builder = true
			require.Equal(t, "sequential", a.ExecutionLane)
		}
	}
	require.True(t, builder)
}

func TestBuiltinPresetsUniqueSlugsAndDescriptions(t *testing.T) {
	seen := map[string]bool{}
	presets := BuiltinPresets()
	require.GreaterOrEqual(t, len(presets), 6)
	for _, p := range presets {
		require.NotEmpty(t, p.Slug)
		require.NotEmpty(t, p.Title)
		require.NotEmpty(t, p.Description)
		require.NotEmpty(t, p.Category)
		require.False(t, seen[p.Slug])
		seen[p.Slug] = true
		require.NotEmpty(t, p.Nodes)
		for _, n := range p.Nodes {
			require.NotEmpty(t, n.ID)
			require.NotEmpty(t, n.Kind)
			require.NotEmpty(t, n.Title)
			require.NotEmpty(t, n.Description, "node %s in %s missing description", n.ID, p.Slug)
		}
	}
}

func TestDiscoverIncludesPresetsFromBuiltins(t *testing.T) {
	cat, err := Discover("")
	require.NoError(t, err)
	require.Len(t, cat.Presets, len(BuiltinPresets()))
	for _, p := range cat.Presets {
		require.NotEmpty(t, p.Description)
		require.NotEmpty(t, p.Category)
	}
}
