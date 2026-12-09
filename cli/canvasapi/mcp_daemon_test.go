package canvasapi_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	daemonserver "github.com/ur-wesley/fabrik/cli/internal/mcpdaemon/server"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

// TestMCPDaemonSurface covers the public daemon status wrapper the GUI uses: it
// reports a running shared daemon without exposing its bearer token, reuses it
// instead of spawning a second one, and reports a stopped daemon as absent.
func TestMCPDaemonSurface(t *testing.T) {
	root := t.TempDir()
	t.Setenv(mcpdaemon.InfoPathEnv, filepath.Join(root, mcpdaemon.InfoFileName))
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(root, "memory"))
	t.Setenv("FABRIK_CANVAS_DIR", filepath.Join(root, "canvas"))

	_, running := canvasapi.ReadMCPDaemon()
	require.False(t, running, "no daemon is running yet")

	srv, err := daemonserver.NewServer(daemonserver.Options{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if cerr := srv.Close(); cerr != nil {
			t.Logf("close daemon: %v", cerr)
		}
		memory.EnableSharedPool(false)
		canvasstore.ResetSharedPoolForTest()
	})

	info, running := canvasapi.ReadMCPDaemon()
	require.True(t, running)
	assert.Equal(t, os.Getpid(), info.PID)
	assert.Equal(t, srv.Info().BaseURL, info.BaseURL)
	assert.Contains(t, info.URL, mcpdaemon.MCPPath)
	assert.Contains(t, info.SSEURL, mcpdaemon.SSEPath)
	assert.Equal(t, version.Get(), info.Version)
	assert.Equal(t, mcpdaemon.SchemaVersion(), info.SchemaVersion)

	// An already-current daemon is returned as is: EnsureMCPDaemon never spawns
	// a second one.
	ensured, err := canvasapi.EnsureMCPDaemon(context.Background(), "")
	require.NoError(t, err)
	assert.Equal(t, info.URL, ensured.URL)
	assert.Equal(t, info.PID, ensured.PID)

	require.NoError(t, srv.Close())
	_, running = canvasapi.ReadMCPDaemon()
	assert.False(t, running, "a stopped daemon is reported as absent")
}
