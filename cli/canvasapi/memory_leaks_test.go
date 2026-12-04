package canvasapi

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
)

func TestCanvasFlowTriggerStatusDoesNotLeakGoroutines(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)

	repo := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n"), 0o644))

	proj, err := CreateProject("Watch Leak", repo)
	require.NoError(t, err)

	_, err = CanvasSaveWorkflow(proj.ID, repo, flowcatalog.PresetDefinition{
		Slug:    "watch-leak",
		Title:   "Watch Leak",
		Enabled: true,
		Nodes: []flowcatalog.PresetNode{
			{
				ID:     "t1",
				Kind:   "trigger.file_watch",
				Title:  "Watch Go",
				Config: map[string]any{"paths": []string{"*.go"}},
			},
		},
	}, canvasstore.WorkflowScopeGlobal)
	require.NoError(t, err)

	// Warm up any one-time initialization before sampling baseline goroutines.
	_, err = CanvasFlowTriggerStatus(repo)
	require.NoError(t, err)
	runtime.GC()
	baseline := runtime.NumGoroutine()

	for i := 0; i < 12; i++ {
		_, err = CanvasFlowTriggerStatus(repo)
		require.NoError(t, err)
	}
	runtime.GC()
	time.Sleep(30 * time.Millisecond)
	after := runtime.NumGoroutine()
	assert.LessOrEqual(t, after, baseline+2, "CanvasFlowTriggerStatus must not leak file_watch goroutines")
}

func TestProbeMCPWithCacheSingleflight(t *testing.T) {
	clearMCPProbeCache()
	defer clearMCPProbeCache()

	origProber := mcpHealthProber
	defer func() { mcpHealthProber = origProber }()

	var calls atomic.Int32
	mcpHealthProber = func(_ context.Context, _ connectors.DiscoveredServer) error {
		calls.Add(1)
		time.Sleep(40 * time.Millisecond)
		return nil
	}

	srv := connectors.DiscoveredServer{
		Name:      "singleflight-test",
		Transport: "stdio",
		Command:   []string{"echo", "ok"},
		Enabled:   true,
	}

	var wg sync.WaitGroup
	results := make([]mcpProbeResult, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx] = probeMCPWithCache(context.Background(), srv)
		}(i)
	}
	wg.Wait()

	assert.Equal(t, int32(1), calls.Load(), "concurrent probes for same server must share one singleflight probe")
	for _, res := range results {
		assert.True(t, res.Available)
	}
}
