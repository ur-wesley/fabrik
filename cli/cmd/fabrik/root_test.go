package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func TestVersionCmd(t *testing.T) {
	out, err := run(t, "version")
	require.NoError(t, err)
	assert.Contains(t, out, "fabrik "+version.Get())
}

func TestVersionFlag(t *testing.T) {
	want := "fabrik " + version.Get()
	out, err := run(t, "--version")
	require.NoError(t, err)
	assert.Contains(t, out, want)
	out, err = run(t, "-v")
	require.NoError(t, err)
	assert.Contains(t, out, want)
}

func TestCheckJSONShape(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	out, err := run(t, "check", "--json")
	require.Error(t, err)
	idx := strings.Index(out, "{")
	require.GreaterOrEqual(t, idx, 0)
	var m map[string]any
	require.NoError(t, json.NewDecoder(strings.NewReader(out[idx:])).Decode(&m))
	for _, k := range []string{
		"graph", "graph_path", "schema_graph", "issues",
		"graph_files", "issues_store", "issues_path", "schema_issues",
	} {
		assert.Contains(t, m, k)
	}
}

func TestInitDryRunViaCLI(t *testing.T) {
	repo := t.TempDir()
	out, err := run(t, "init", repo, "--dry-run", "--yes", "--skip-checks")
	require.NoError(t, err)
	assert.Contains(t, out, "dry-run")
	entries, rerr := os.ReadDir(repo)
	require.NoError(t, rerr)
	assert.Empty(t, entries)
	_ = filepath.Join
}

func TestResetCmdHelp(t *testing.T) {
	out, err := run(t, "reset", "--help")
	require.NoError(t, err)
	assert.Contains(t, out, "Reset and remove Fabrik configuration")
	assert.Contains(t, out, "--beads")
	assert.Contains(t, out, "--dry-run")
}

func TestRootNoArgsHelp(t *testing.T) {
	out, err := run(t)
	require.NoError(t, err)
	assert.Contains(t, out, "Usage:")
	assert.Contains(t, out, "--draft")
}

func TestChatFlagsStayLocalToRootAndChat(t *testing.T) {
	out, err := run(t, "reset", "--help")
	require.NoError(t, err)
	assert.NotContains(t, out, "--draft")
	assert.NotContains(t, out, "--detach")
	assert.NotContains(t, out, "--worktree")

	out, err = run(t, "chat", "--help")
	require.NoError(t, err)
	assert.Contains(t, out, "--draft")
	assert.Contains(t, out, "--detach")
	assert.Contains(t, out, "--worktree")
}

func TestRootExistingSubcommandsUnaffected(t *testing.T) {
	out, err := run(t, "version")
	require.NoError(t, err)
	assert.Contains(t, out, "fabrik "+version.Get())

	out, err = run(t, "reset", "--help")
	require.NoError(t, err)
	assert.Contains(t, out, "--dry-run")

	out, err = run(t, "init", "--help")
	require.NoError(t, err)
	assert.Contains(t, out, "--dry-run")
}

func TestResetDryRunViaCLI(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	st, err := issuestore.Open(context.Background(), repo)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.yaml"), []byte("version: 1\n"), 0o644))

	out, err := run(t, "reset", repo, "--dry-run", "--yes")
	require.NoError(t, err)
	assert.Contains(t, out, "would delete")

	// Verify dry-run didn't delete the directory
	assert.DirExists(t, filepath.Join(repo, ".fabrik"))
}
