package mcpserver

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/quickreach"
)

// setupHomeTestEnv isolates every store the home API touches in temp dirs.
func setupHomeTestEnv(t *testing.T) string {
	t.Helper()
	t.Setenv("FABRIK_HOME_DIR", t.TempDir())
	qr := filepath.Join(t.TempDir(), "quick-reach.db")
	t.Setenv("FABRIK_QUICK_REACH_DB", qr)
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	t.Setenv("FABRIK_MCP_TOOLS", "fabrik_api,fabrik_exec,fabrik_changes")
	return qr
}

func addHomeTestItem(t *testing.T, dbPath string) string {
	t.Helper()
	ctx := context.Background()
	store, err := quickreach.OpenAt(ctx, dbPath)
	require.NoError(t, err)
	defer closeQuiet(store)
	saved, err := store.UpsertItem(ctx, quickreach.Item{Label: "Test item", Kind: "url", Target: "https://example.com"})
	require.NoError(t, err)
	return saved.ID
}

func TestFabrikAPIDescribesNamespace(t *testing.T) {
	setupHomeTestEnv(t)
	cs := connectTestClient(t, NewServer())

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "fabrik_api",
		Arguments: map[string]any{"namespace": "quickreach"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError, toolResultJSON(t, res))
	text := toolResultJSON(t, res)
	assert.Contains(t, text, "fabrik.quickreach.addItem")
	assert.Contains(t, text, "never retry a staged change")
	assert.NotContains(t, text, "fabrik.issues.")
}

func TestFabrikExecHandlerStages(t *testing.T) {
	qr := setupHomeTestEnv(t)
	id := addHomeTestItem(t, qr)
	cs := connectTestClient(t, NewServer())

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "fabrik_exec",
		Arguments: map[string]any{
			"code": `fabrik.quickreach.removeItem({id: "` + id + `"})`,
		},
	})
	require.NoError(t, err)
	require.False(t, res.IsError, toolResultJSON(t, res))
	out := toolResultJSON(t, res)
	pending, err := homeapi.ListChangeSets("pending")
	require.NoError(t, err)
	require.Len(t, pending, 1)
	csID := pending[0].ID
	require.NotEmpty(t, csID)
	assert.Contains(t, out, "Do not apply them yourself")
	assert.NotContains(t, out, "fabrik home changes apply")
	assert.Contains(t, out, csID)
	assert.NotContains(t, out, "<id>")
	assert.Contains(t, out, `"change_set":{`)
	assert.Contains(t, out, `"status":"pending"`)

	// The destructive op must not have run yet.
	store, err := quickreach.OpenAt(context.Background(), qr)
	require.NoError(t, err)
	defer closeQuiet(store)
	item, err := store.GetItem(context.Background(), id)
	require.NoError(t, err)
	assert.NotNil(t, item)
}

func TestFabrikChangesRejectsApply(t *testing.T) {
	setupHomeTestEnv(t)
	cs := connectTestClient(t, NewServer())

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "fabrik_changes",
		Arguments: map[string]any{"action": "apply", "id": "cs_x"},
	})
	require.NoError(t, err)
	require.True(t, res.IsError, "apply must not be offered over MCP")
	assert.Contains(t, toolResultJSON(t, res), "apply")
}

func TestFabrikChangesListsByStatus(t *testing.T) {
	setupHomeTestEnv(t)
	cs := connectTestClient(t, NewServer())

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "fabrik_changes",
		Arguments: map[string]any{"action": "list", "status": "pending"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError, toolResultJSON(t, res))
}
