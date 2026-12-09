package checkpoint

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSlice1RestorePrunesEmptyParentDirs: added files in new dirs prune empty
// parents while dirs that stay non-empty are kept.
func TestSlice1RestorePrunesEmptyParentDirs(t *testing.T) {
	repo := initRepo(t)
	ctx := context.Background()

	before, err := Snapshot(ctx, repo, beforeRef)
	require.NoError(t, err)

	writeFile(t, repo, "empty1/empty2/gone.txt", "gone\n")
	writeFile(t, repo, "mixed/added.txt", "added\n")
	writeFile(t, repo, "mixed/keep.txt", "keep\n")

	restored, err := RestorePaths(ctx, repo, before, []string{"empty1/empty2/gone.txt", "mixed/added.txt"})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"empty1/empty2/gone.txt", "mixed/added.txt"}, restored)

	_, statErr := os.Stat(filepath.Join(repo, "empty1", "empty2", "gone.txt"))
	assert.True(t, os.IsNotExist(statErr))
	_, empty1Err := os.Stat(filepath.Join(repo, "empty1"))
	assert.True(t, os.IsNotExist(empty1Err), "empty parents of a removed added file must be pruned, got %v", empty1Err)

	assert.Equal(t, "keep\n", readFile(t, repo, "mixed/keep.txt"))
	_, mixedErr := os.Stat(filepath.Join(repo, "mixed"))
	assert.NoError(t, mixedErr, "non-empty directory must stay")
}
