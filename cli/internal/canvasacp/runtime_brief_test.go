package canvasacp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func briefReadFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err)
	return string(raw)
}

func briefWriteFile(t *testing.T, path, body string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Clean(path)), 0o750))
	require.NoError(t, os.WriteFile(filepath.Clean(path), []byte(body), 0o644))
}

func briefMkdir(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Clean(dir), 0o750))
}

func TestWriteRemoveRuntimeBriefRoundTrip(t *testing.T) {
	path := t.TempDir() + "/brief.md"
	require.NoError(t, WriteRuntimeBrief(path, "hello static"))
	require.NoError(t, WriteRuntimeBrief(path, "hello static v2"))
	raw := briefReadFile(t, path)
	assert.Contains(t, raw, RuntimeBriefBegin)
	assert.Contains(t, raw, "hello static v2")
	require.NoError(t, RemoveRuntimeBrief(path))
	assert.NoFileExists(t, path)
}

func TestRemoveRuntimeBriefPreservesSurrounding(t *testing.T) {
	path := t.TempDir() + "/ws.md"
	briefWriteFile(t, path, "# repo\nsome content\n")
	require.NoError(t, WriteRuntimeBrief(path, "static"))
	raw := briefReadFile(t, path)
	assert.Contains(t, raw, "# repo")
	require.NoError(t, RemoveRuntimeBrief(path))
	after := briefReadFile(t, path)
	assert.Contains(t, after, "# repo")
	assert.NotContains(t, after, RuntimeBriefBegin)
}

func TestMaterializeSkillBundlesCollisionFree(t *testing.T) {
	ws := t.TempDir()
	// Pre-existing repo skill must not be overwritten.
	briefMkdir(t, ws+"/.claude/skills/docs")
	briefWriteFile(t, ws+"/.claude/skills/docs/SKILL.md", "# repo skill\n")
	receipt, err := MaterializeSkillBundles(ws, ProviderClaude, "brief", []SkillBundle{
		{Slug: "docs", Body: "# new"},
	})
	require.NoError(t, err)
	require.Len(t, receipt.Paths, 1)
	assert.Contains(t, receipt.Paths[0], "docs-2")
	assert.Equal(t, "# repo skill\n", briefReadFile(t, ws+"/.claude/skills/docs/SKILL.md"))
	assert.FileExists(t, ws+"/"+receipt.Paths[0]+"/SKILL.md")
	require.NotEmpty(t, receipt.BriefSHA256)
}

func TestMaterializeSkillBundlesProviders(t *testing.T) {
	for _, p := range []Provider{ProviderOpenCode, ProviderCursor, ProviderAntigravity, ProviderACP} {
		ws := t.TempDir()
		receipt, err := MaterializeSkillBundles(ws, p, "b", []SkillBundle{{Slug: "s1", Body: "# s"}})
		require.NoError(t, err)
		assert.Len(t, receipt.Paths, 1)
		assert.FileExists(t, ws+"/"+receipt.Paths[0]+"/SKILL.md")
	}
}
