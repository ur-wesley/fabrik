package graph

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWalkSourceFilesSkipsVenvAndNext(t *testing.T) {
	repo := t.TempDir()
	for _, rel := range []string{
		"main.go",
		".venv/lib/site.py",
		".next/server/app.js",
		".cache/mod.ts",
		".worktrees/wt1/extra.go",
	} {
		abs := filepath.Join(repo, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(abs), 0o755))
		require.NoError(t, os.WriteFile(abs, []byte("package main\n"), 0o644))
	}

	files, err := walkSourceFiles(repo)
	require.NoError(t, err)
	assert.Equal(t, []string{"main.go"}, files)
}

func TestParseFilesConcurrentSkipsOversizedAndHashesWithoutRawData(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(repo, "small.go"), []byte("package main\nfunc ok() {}\n"), 0o644))
	big := "package main\n// " + strings.Repeat("x", maxFileSize+1024) + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(repo, "huge.go"), []byte(big), 0o644))

	extracts, hashes, skipped, _ := parseFilesConcurrent(context.Background(), repo, []string{"small.go", "huge.go"}, 2)
	assert.Equal(t, 1, skipped)
	assert.Contains(t, extracts, "small.go")
	assert.NotEmpty(t, hashes["small.go"])
	assert.NotContains(t, extracts, "huge.go")
	assert.NotContains(t, hashes, "huge.go")
}
