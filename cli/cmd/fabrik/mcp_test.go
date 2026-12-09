package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/mcpdaemon"
	mcpdaemonserver "github.com/ur-wesley/fabrik/cli/internal/mcpdaemon/server"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

func TestMCPCmdExists(t *testing.T) {
	cmd := newRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"mcp", "--help"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), "mcp")
}

func TestMCPSubcommandsAndFlags(t *testing.T) {
	mcpCmd := findSubcommand(t, newRootCmd(), "mcp")
	require.NotNil(t, mcpCmd.Flags().Lookup("connect"), "mcp --connect flag")
	require.NotNil(t, mcpCmd.Flags().Lookup("standalone"), "mcp --standalone flag")

	names := map[string]*cobra.Command{}
	for _, sub := range mcpCmd.Commands() {
		names[sub.Name()] = sub
	}
	for _, want := range []string{"serve", "status", "stop"} {
		require.Contains(t, names, want, "mcp %s subcommand", want)
	}

	serve := names["serve"]
	require.NotNil(t, serve.Flags().Lookup("addr"), "serve --addr flag")
	require.NotNil(t, serve.Flags().Lookup("replace"), "serve --replace flag")
	require.NotNil(t, serve.Flags().Lookup("json"), "serve --json flag")
	require.NotNil(t, names["status"].Flags().Lookup("json"), "status --json flag")

	out, err := run(t, "mcp", "--help")
	require.NoError(t, err)
	for _, want := range []string{"--connect", "--standalone", "serve", "status", "stop"} {
		assert.Contains(t, out, want)
	}
	out, err = run(t, "mcp", "serve", "--help")
	require.NoError(t, err)
	for _, want := range []string{"--addr", "--replace", "--json"} {
		assert.Contains(t, out, want)
	}
}

// resetSharedStores undoes the daemon's process-wide shared-pool switch so the
// tests that follow keep their own isolated per-test memory DBs.
func resetSharedStores() {
	memory.EnableSharedPool(false)
	canvasstore.ResetSharedPoolForTest()
}

// findSubcommand returns the subcommand with name from parent's children.
func findSubcommand(t *testing.T, parent *cobra.Command, name string) *cobra.Command {
	t.Helper()
	for _, sub := range parent.Commands() {
		if sub.Name() == name {
			return sub
		}
	}
	t.Fatalf("subcommand %q not found", name)
	return nil
}

func TestMCPStatusAndStopWithoutDaemon(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_MCP_DAEMON_JSON", "")

	out, err := run(t, "mcp", "status", "--json")
	require.NoError(t, err)
	var status map[string]any
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(out)), &status))
	assert.Equal(t, false, status["running"])

	out, err = run(t, "mcp", "stop")
	require.NoError(t, err)
	assert.Contains(t, out, "no daemon running")
}

func TestMCPStatusAndStopWithRunningDaemon(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_MCP_DAEMON_JSON", "")

	srv, err := mcpdaemonserver.NewServer(mcpdaemonserver.Options{})
	require.NoError(t, err)
	t.Cleanup(func() {
		if cerr := srv.Close(); cerr != nil {
			t.Logf("close daemon: %v", cerr)
		}
		resetSharedStores()
	})

	out, err := run(t, "mcp", "status", "--json")
	require.NoError(t, err)
	status := map[string]any{}
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(out)), &status))
	assert.Equal(t, true, status["running"])
	assert.Equal(t, version.Get(), status["version"])
	assert.Contains(t, status["url"], "/mcp")
	assert.NotZero(t, status["pid"])

	out, err = run(t, "mcp", "status")
	require.NoError(t, err)
	assert.Contains(t, out, "running: true")
	assert.Contains(t, out, "/mcp")
	assert.Contains(t, out, "schema_version:")

	out, err = run(t, "mcp", "stop")
	require.NoError(t, err)
	assert.Contains(t, out, "stopped")

	_, ok := mcpdaemon.ReadInfo("")
	assert.False(t, ok, "the daemon is gone after stop")
}

func TestMCPServePrintsRecordAndStopsOnContext(t *testing.T) {
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_MCP_DAEMON_JSON", "")
	t.Cleanup(resetSharedStores)

	cmd := newRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd.SetContext(ctx)
	cmd.SetArgs([]string{"mcp", "serve", "--json"})
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	require.NoError(t, cmd.Execute())

	var info mcpdaemon.DaemonInfo
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &info))
	assert.Equal(t, os.Getpid(), info.PID)
	assert.NotEmpty(t, info.Token)
	assert.Contains(t, info.URL, "/mcp")
	assert.Equal(t, version.Get(), info.Version)

	_, ok := mcpdaemon.ReadInfo("")
	assert.False(t, ok, "serve removes its discovery record on shutdown")
}

func TestShouldProxyToDaemon(t *testing.T) {
	isolated := t.TempDir()
	current := mcpdaemon.DaemonInfo{Version: version.Get(), SchemaVersion: mcpdaemon.SchemaVersion()}
	old := mcpdaemon.DaemonInfo{Version: "0.0.1", SchemaVersion: 1}

	t.Setenv("FABRIK_MEMORY_DIR", "")
	assert.False(t, shouldProxyToDaemon(current, false), "no daemon: local stdio server")
	assert.True(t, shouldProxyToDaemon(current, true), "compatible daemon: proxy")
	assert.False(t, shouldProxyToDaemon(old, true), "older daemon: local stdio server")

	t.Setenv("FABRIK_MEMORY_DIR", isolated)
	assert.False(t, shouldProxyToDaemon(current, true), "isolated store never proxies")
}
