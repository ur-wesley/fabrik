package export

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

func writeQuickReachSentinel(t *testing.T, dataDir, body string) string {
	t.Helper()
	path := filepath.Join(dataDir, "quick-reach.db")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	return path
}

func assertNoQuickReach(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() && d.Name() == "quick-reach.db" {
			t.Fatalf("quick-reach.db must never appear in global sync repo: %s", path)
		}
		return nil
	})
	require.NoError(t, err)
}

func TestGlobalSyncRoundTripNeverTouchesQuickReach(t *testing.T) {
	ctx := context.Background()
	bare := filepath.Join(t.TempDir(), "global.git")
	mustGit(t, filepath.Dir(bare), "init", "--bare", bare)
	mustGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")

	data1 := t.TempDir()
	t.Setenv("FABRIK_DATA_DIR", data1)
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	_, err := memory.Save(ctx, memory.SaveOptions{
		Title: "global decision", Body: "sync me", Kind: "decision", Cwd: repo,
	})
	require.NoError(t, err)
	quick1 := writeQuickReachSentinel(t, data1, "machine-1-secret")

	init1, err := GlobalSyncInit(ctx, bare, filepath.Join(data1, "global-sync"))
	require.NoError(t, err)
	assert.True(t, init1.Enabled)

	push1, err := GlobalSyncPush(ctx)
	require.NoError(t, err)
	assert.True(t, push1.Pushed)
	assert.Contains(t, push1.Exported, "memory")
	assert.FileExists(t, filepath.Join(data1, "global-sync", "memory", "observations.jsonl"))
	assertNoQuickReach(t, filepath.Join(data1, "global-sync"))

	data2 := t.TempDir()
	t.Setenv("FABRIK_DATA_DIR", data2)
	t.Setenv("FABRIK_CANVAS_DIR", "")
	quick2 := writeQuickReachSentinel(t, data2, "machine-2-secret")

	init2, err := GlobalSyncInit(ctx, bare, filepath.Join(data2, "global-sync"))
	require.NoError(t, err)
	assert.True(t, init2.Enabled)

	pull2, err := GlobalSyncPull(ctx)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, pull2.Observations, 1)
	assert.Contains(t, pull2.Imported, "memory")

	list, err := memory.List(ctx, memory.ListOptions{Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, list.Observations)
	found := false
	for _, obs := range list.Observations {
		if obs.Title == "global decision" {
			found = true
		}
	}
	assert.True(t, found, "global observation must arrive on the second machine")

	body1, err := os.ReadFile(filepath.Clean(quick1))
	require.NoError(t, err)
	assert.Equal(t, "machine-1-secret", string(body1))
	body2, err := os.ReadFile(filepath.Clean(quick2))
	require.NoError(t, err)
	assert.Equal(t, "machine-2-secret", string(body2))
	assertNoQuickReach(t, filepath.Join(data2, "global-sync"))
}
