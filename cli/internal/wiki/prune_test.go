package wiki

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
}

// rewriteManifest loads manifest.json, lets mutate change it, and writes it back.
func rewriteManifest(t *testing.T, outDir string, mutate func(m map[string]any)) {
	t.Helper()
	path := filepath.Join(outDir, "manifest.json")
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m))
	mutate(m)
	out, err := json.MarshalIndent(m, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, out, 0o644))
}

func TestPruneKeepsUserMarkdownInsideCustomOutDir(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	outDir := filepath.Join(repo, "docs")

	_, err := Build(ctx, nil, BuildOpts{RepoPath: repo, OutDir: outDir, Mode: "deterministic"}, nil)
	require.NoError(t, err)

	writeTestFile(t, filepath.Join(outDir, "notes.md"), "my notes")
	writeTestFile(t, filepath.Join(outDir, "guide", "README.md"), "my guide")

	_, err = Build(ctx, nil, BuildOpts{RepoPath: repo, OutDir: outDir, Mode: "deterministic"}, nil)
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(outDir, "notes.md"))
	require.NoError(t, err)
	assert.Equal(t, "my notes", string(raw), "a user file in --out must survive a build")
	raw, err = os.ReadFile(filepath.Join(outDir, "guide", "README.md"))
	require.NoError(t, err)
	assert.Equal(t, "my guide", string(raw), "a user file in a user subdirectory must survive a build")
}

func TestPruneDeletesObsoletePageFromPreviousManifest(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	outDir := filepath.Join(repo, "docs")

	_, err := Build(ctx, nil, BuildOpts{RepoPath: repo, OutDir: outDir, Mode: "deterministic"}, nil)
	require.NoError(t, err)

	// Simulate a page the previous build wrote but the new outline no longer contains.
	writeTestFile(t, filepath.Join(outDir, "retired", "gone.md"), "# gone\n")
	writeTestFile(t, filepath.Join(outDir, "retired", "user.md"), "user file in the same folder")
	rewriteManifest(t, outDir, func(m map[string]any) {
		pages, ok := m["pages"].([]any)
		require.True(t, ok, "manifest must carry a pages array")
		pages = append(pages, map[string]any{"slug": "retired/gone", "title": "Gone", "path": "retired/gone.md"})
		m["pages"] = pages
	})

	_, err = Build(ctx, nil, BuildOpts{RepoPath: repo, OutDir: outDir, Mode: "deterministic"}, nil)
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(outDir, "retired", "gone.md"))
	assert.True(t, os.IsNotExist(err), "page listed by the previous manifest must be pruned")
	raw, err := os.ReadFile(filepath.Join(outDir, "retired", "user.md"))
	require.NoError(t, err, "unlisted files in a directory that held a pruned page must survive")
	assert.Equal(t, "user file in the same folder", string(raw))
}

func TestPruneIgnoresUnsafeManifestPaths(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	outDir := filepath.Join(repo, "docs")

	_, err := Build(ctx, nil, BuildOpts{RepoPath: repo, OutDir: outDir, Mode: "deterministic"}, nil)
	require.NoError(t, err)

	escaped := filepath.Join(repo, "x.md")
	writeTestFile(t, escaped, "outside outDir")
	absolute := filepath.Join(t.TempDir(), "abs.md")
	writeTestFile(t, absolute, "absolute outside")

	rewriteManifest(t, outDir, func(m map[string]any) {
		pages, ok := m["pages"].([]any)
		require.True(t, ok, "manifest must carry a pages array")
		pages = append(pages,
			map[string]any{"slug": "escape", "title": "Escape", "path": "../x.md"},
			map[string]any{"slug": "absolute", "title": "Absolute", "path": absolute},
		)
		m["pages"] = pages
	})

	_, err = Build(ctx, nil, BuildOpts{RepoPath: repo, OutDir: outDir, Mode: "deterministic"}, nil)
	require.NoError(t, err)

	raw, err := os.ReadFile(escaped)
	require.NoError(t, err, "a manifest path ../x.md must be ignored")
	assert.Equal(t, "outside outDir", string(raw))
	raw, err = os.ReadFile(absolute)
	require.NoError(t, err, "an absolute manifest path must be ignored")
	assert.Equal(t, "absolute outside", string(raw))
}

func TestV1ManifestForcesFullRegeneration(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	outDir := ResolveOutDir(repo, "")

	first, err := Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "deterministic"}, nil)
	require.NoError(t, err)
	require.Greater(t, first.PagesTotal, 0)

	rewriteManifest(t, outDir, func(m map[string]any) {
		m["schema_version"] = 1
	})

	res, err := Build(ctx, nil, BuildOpts{RepoPath: repo, Mode: "deterministic"}, nil)
	require.NoError(t, err)
	assert.Equal(t, res.PagesTotal, res.PagesWritten, "a v1 manifest must not feed the cache")
	assert.Zero(t, res.PagesSkipped, "no v1 page record may be reused")

	m, err := LoadManifest(outDir)
	require.NoError(t, err)
	assert.Equal(t, ManifestSchemaVersion, m.SchemaVersion)
}

func TestPagesWrittenExcludesFailedFallbackPages(t *testing.T) {
	repo := setupTestRepo(t)
	ctx := context.Background()
	synth := &fakeSynth{available: true, plan: outlineTestPlan(), failSlugs: map[string]bool{"auth-deep-dive": true}}

	var doneEv BuildProgressEvent
	res, err := Build(ctx, nil, BuildOpts{
		RepoPath: repo,
		Mode:     "ai",
		Progress: func(ev BuildProgressEvent) {
			if ev.Stage == "done" {
				doneEv = ev
			}
		},
	}, synth)
	require.NoError(t, err)
	assert.Equal(t, 1, res.PagesFailed)
	assert.Equal(t, res.PagesTotal-1, res.PagesWritten, "a failed fallback page is not a written page")
	assert.Equal(t, res.PagesWritten, doneEv.PagesWritten, "result and done event must count the same way")
	assert.Equal(t, res.PagesFailed, doneEv.PagesFailed)
}
