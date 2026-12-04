package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func writeMCPConfig(t *testing.T, repo string) {
	t.Helper()
	body := "[sync]\nissues = true\nmemory = false\ncanvas = false\n" +
		"auto_import = true\nauto_export = true\n"
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.toml"), []byte(body), 0o644))
}

func TestMCPDefaultToolsIncludeSync(t *testing.T) {
	assert.Contains(t, defaultTools, "sync_status")
	assert.Contains(t, defaultTools, "sync_import")
	assert.True(t, knownTools["sync_status"])
	assert.True(t, knownTools["sync_import"])
}

func TestMCPSyncStatusAndImportParity(t *testing.T) {
	ctx := context.Background()
	t.Setenv("FABRIK_DATA_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", "")
	t.Setenv("FABRIK_CANVAS_DIR", "")

	source := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(source, ".fabrik"), 0o755))
	st, err := issuestore.Open(ctx, source)
	require.NoError(t, err)
	iss, err := st.Create(ctx, issuestore.CreateInput{
		Title: "mcp sync issue", Body: "body", Kind: "task", Status: "open",
	})
	require.NoError(t, err)
	_, err = st.ExportIssues(ctx)
	require.NoError(t, err)
	require.NoError(t, st.Close())

	target := t.TempDir()
	writeMCPConfig(t, target)
	require.NoError(t, os.WriteFile(filepath.Join(target, ".fabrik", "issues.db"), nil, 0o600))
	body, err := os.ReadFile(filepath.Join(source, ".fabrik", "export", "issues.jsonl"))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(target, ".fabrik", "export"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(target, ".fabrik", "export", "issues.jsonl"), body, 0o644))

	_, imported, err := handleSyncImport(ctx, nil, syncImportIn{ProjectPath: &target})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, imported.Issues, 1)
	assert.Contains(t, imported.Imported, "issues")

	st2, err := issuestore.Open(ctx, target)
	require.NoError(t, err)
	_, err = st2.Get(ctx, iss.ID)
	require.NoError(t, err)
	require.NoError(t, st2.Close())

	_, again, err := handleSyncImport(ctx, nil, syncImportIn{ProjectPath: &target})
	require.NoError(t, err)
	assert.True(t, again.NoOp)
	assert.Contains(t, again.Skipped, "issues:unchanged")

	_, status, err := handleSyncStatus(ctx, nil, syncStatusIn{ProjectPath: &target})
	require.NoError(t, err)
	assert.Equal(t, target, status.RepoRoot)
	assert.Equal(t, "current_branch", status.Mode)
	assert.Contains(t, status.Enabled, "issues")
	assert.NotContains(t, status.Enabled, "memory")
}
