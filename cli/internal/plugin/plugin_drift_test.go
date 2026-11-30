package plugin

// Drift guard between the embedded mirror (cli/internal/plugin/fabrik)
// and the repo source of truth (plugins/fabrik). go:embed rejects ".."
// patterns, so the mirror is a checked-in copy. Re-copy on change:
//
//	cp -rf plugins/fabrik cli/internal/plugin/fabrik

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/deps"
)

// repoSource locates <repo>/plugins/fabrik relative to this package dir
// (cli/internal/plugin). Test-only: os paths may use "..".
func repoSource(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "..", "..", "plugins", "fabrik"))
	require.NoError(t, err)
	require.DirExists(t, abs, "repo plugin source missing — run from the cli module")
	return abs
}

// normalizeLines canonicalizes CRLF (Windows core.autocrlf checkouts) to LF
// before comparing generated output (always LF) with on-disk files.
func normalizeLines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func TestMirrorMatchesRepoSource(t *testing.T) {
	src := repoSource(t)
	var repoFiles []string
	require.NoError(t, filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		require.NoError(t, err)
		if !d.IsDir() {
			rel, err := filepath.Rel(src, p)
			require.NoError(t, err)
			repoFiles = append(repoFiles, filepath.ToSlash(rel))
		}
		return nil
	}))

	embedded := Files()
	embeddedSet := make(map[string]bool, len(embedded))
	for _, f := range embedded {
		embeddedSet[filepath.ToSlash(f[len("fabrik/"):])] = true
	}
	for _, rel := range repoFiles {
		assert.True(
			t,
			embeddedSet[rel],
			"repo file %s missing from embedded mirror — re-copy: cp -rf plugins/fabrik cli/internal/plugin/fabrik",
			rel,
		)
	}
	assert.Len(t, embedded, len(repoFiles), "embedded mirror has files absent from repo source — re-copy")

	for _, rel := range repoFiles {
		want, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rel)))
		require.NoError(t, err)
		got, err := dist.ReadFile("fabrik/" + rel)
		require.NoError(t, err, "embedded read fabrik/%s", rel)
		assert.Equal(t, normalizeLines(string(want)), normalizeLines(string(got)), "drift in %s — re-copy", rel)
	}
}

func TestPluginAgentsMatchTmplAndNoBeads(t *testing.T) {
	src := repoSource(t)
	pins, err := deps.Load()
	require.NoError(t, err)
	roster, err := agentdef.Roster(pins.Subagents)
	require.NoError(t, err)

	for _, d := range roster {
		p := filepath.Join(src, "agents", d.Name+".md")
		want := d.Antigravity()
		if os.Getenv("UPDATE_GOLDEN") == "1" {
			require.NoError(t, os.WriteFile(p, []byte(want), 0o644))
		}
		got, err := os.ReadFile(p)
		require.NoError(t, err)
		assert.Equal(t, normalizeLines(want), normalizeLines(string(got)), "plugin agent %s drifted from tmpl", d.Name)
		assert.NotContains(t, normalizeLines(string(got)), "Beads", d.Name)
		assert.NotContains(t, normalizeLines(string(got)), "bd ", d.Name)
	}

	// Ensure all plugin files have no stale Beads/Engram/Graphify/graph_explore references.
	staleRefs := []string{"Beads", "beads", "bd ", "Engram", "engram", "Graphify", "graph_explore"}
	require.NoError(t, filepath.WalkDir(src, func(p string, d fs.DirEntry, werr error) error {
		require.NoError(t, werr)
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(src, p)
		require.NoError(t, rerr)
		raw, rerr := os.ReadFile(p)
		require.NoError(t, rerr)
		s := normalizeLines(string(raw))
		for _, tok := range staleRefs {
			assert.NotContains(t, s, tok, "stale ref %q in %s", tok, filepath.ToSlash(rel))
		}
		return nil
	}))
}
