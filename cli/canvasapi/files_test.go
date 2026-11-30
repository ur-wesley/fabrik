package canvasapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListProjectFilesVirtualAndLinked(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)

	// Virtual project (no repo linked) returns empty slice, no error.
	virtProj, err := CreateProject("Virtual", "")
	require.NoError(t, err)
	virtBoard, err := CreateBoard(virtProj.ID, "Board V")
	require.NoError(t, err)
	files, err := ListProjectFiles(virtBoard.ID, "", "", 20)
	require.NoError(t, err)
	assert.Empty(t, files)

	// Linked repo with nested files and ignored dirs.
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "docs"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "src", "features"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "node_modules", "pkg"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0o755))

	require.NoError(t, os.WriteFile(filepath.Join(repo, "README.md"), []byte("# readme"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "docs", "CANVAS.md"), []byte("# canvas"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "docs", "spec.pdf"), []byte("%PDF-1.4"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "docs", "diagram.png"), []byte{0x89, 'P', 'N', 'G'}, 0o644))
	require.NoError(t, os.WriteFile(
		filepath.Join(repo, "src", "features", "chat-composer.tsx"), []byte("export {}"), 0o644,
	))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "node_modules", "pkg", "index.js"), []byte("ignored"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".git", "config"), []byte("ignored"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "app.exe"), []byte("binary"), 0o644))

	linkedProj, err := CreateProject("Linked", repo)
	require.NoError(t, err)
	linkedBoard, err := CreateBoard(linkedProj.ID, "Board L")
	require.NoError(t, err)

	all, err := ListProjectFiles(linkedBoard.ID, "", "", 20)
	require.NoError(t, err)
	var paths []string
	for _, f := range all {
		paths = append(paths, f.Path)
	}
	assert.Contains(t, paths, "README.md")
	assert.Contains(t, paths, "docs/CANVAS.md")
	assert.Contains(t, paths, "docs/spec.pdf")
	assert.Contains(t, paths, "docs/diagram.png")
	assert.Contains(t, paths, "src/features/chat-composer.tsx")
	assert.NotContains(t, paths, "node_modules/pkg/index.js")
	assert.NotContains(t, paths, ".git/config")
	assert.NotContains(t, paths, "app.exe")

	// Query matching basename / path.
	filtered, err := ListProjectFiles(linkedBoard.ID, "", "canvas", 10)
	require.NoError(t, err)
	require.NotEmpty(t, filtered)
	assert.Equal(t, "docs/CANVAS.md", filtered[0].Path)
	assert.Equal(t, "docs", filtered[0].Dir)
	assert.Equal(t, "CANVAS.md", filtered[0].Name)
}
