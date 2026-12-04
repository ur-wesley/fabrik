package flowtrigger

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFileWatcherDebouncesAndIgnores(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "src"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "node_modules", "pkg"), 0o755))

	var mu sync.Mutex
	var batches []FileWatchBatch
	w := NewWatcher(func(b FileWatchBatch) {
		mu.Lock()
		batches = append(batches, b)
		mu.Unlock()
	})
	defer w.Stop()

	ctx := context.Background()
	w.Configure(ctx, []FileWatchSpec{{
		WorkflowID:   "wf-1",
		WorkflowSlug: "watch-test",
		NodeID:       "n_watch",
		RepoPath:     dir,
		Paths:        []string{"src/**/*.go"},
		Ignore:       []string{"**/*_gen.go"},
		DebounceMs:   80,
	}})

	require.NoError(t, os.WriteFile(filepath.Join(dir, "node_modules", "pkg", "x.go"), []byte("package x"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "skip_gen.go"), []byte("package s"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "main.go"), []byte("package main"), 0o644))
	w.PollOnce()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "src", "util.go"), []byte("package main"), 0o644))
	w.PollOnce()

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(batches) == 1
	}, 2*time.Second, 20*time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	require.Equal(t, []string{"src/main.go", "src/util.go"}, batches[0].Files)
}
