package flowcatalog

import (
	"strings"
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

func TestSkillMetaFromMarkdownFoldedDescription(t *testing.T) {
	body := "---\nname: folded-skill\ndescription: >\n  Folded description\n" +
		"  continues here.\n---\n\n# Heading\n\nBody paragraph.\n"
	title, summary := skillMetaFromMarkdown("fallback-id", body)
	require.Equal(t, "folded-skill", title)
	require.Equal(t, "Folded description continues here.", summary)
}

func TestSkillMetaFromMarkdownCRLFFrontmatter(t *testing.T) {
	body := "---\r\nname: crlf-skill\r\ndescription: Carriage returns are fine.\r\n---\r\n\r\n# Body\r\n"
	title, summary := skillMetaFromMarkdown("fallback-id", body)
	require.Equal(t, "crlf-skill", title)
	require.Equal(t, "Carriage returns are fine.", summary)
}

func TestSkillMetaFromMarkdownFallsBackToBody(t *testing.T) {
	title, summary := skillMetaFromMarkdown("my-skill", "# Heading\n\nFirst paragraph here.\n")
	require.Equal(t, "My Skill", title)
	require.Equal(t, "First paragraph here.", summary)
}

func TestSkillMetaFromMarkdownTruncatesLongDescription(t *testing.T) {
	long := strings.Repeat("x", 400)
	_, summary := skillMetaFromMarkdown("long", "---\ndescription: "+long+"\n---\n")
	require.Len(t, summary, 280)
	require.True(t, strings.HasSuffix(summary, "..."))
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
