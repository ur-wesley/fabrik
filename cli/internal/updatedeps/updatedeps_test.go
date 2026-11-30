package updatedeps

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedDeps(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "deps.json")
	// Fabrik-only pins plus a legacy beads/engram block that Refresh must
	// preserve untouched (one-time migrater path owns it).
	raw := `{"beads":{"version":"1.3.0","tag":"v1.3.0","repo":"gastownhall/beads",` +
		`"binary":"bd","assets":{}},"engram":{"version":"2.2.1","tag":"v2.2.1",` +
		`"repo":"Gentleman-Programming/engram",` +
		`"goModule":"github.com/Gentleman-Programming/engram/v2/cmd/engram",` +
		`"binary":"engram","assets":{}},"graphify":{"pypi":"graphifyy",` +
		`"version":"0.9.69","skillRef":"v3","skillUrl":"https://example/x"},` +
		`"pi":{"mcpAdapter":"npm:@piarium/pi-mcp-adapter"},"agents":["cursor"],` +
		`"skills":["tdd"],"subagents":["explore"]}`
	require.NoError(t, os.WriteFile(p, []byte(raw), 0o644))
	return p
}

func TestRefreshRewritesPins(t *testing.T) {
	p := seedDeps(t)
	var out bytes.Buffer
	f := &Fetcher{
		PypiVersion: map[string]string{"graphifyy": "0.9.70"},
	}
	require.NoError(t, Refresh(context.Background(), &out, f, p, true, false))
	raw, err := os.ReadFile(p)
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(raw, &doc))
	graphify, ok := doc["graphify"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "0.9.70", graphify["version"])
	// legacy blocks preserved untouched
	beads, ok := doc["beads"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "v1.3.0", beads["tag"])
	engram, ok := doc["engram"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "v2.2.1", engram["tag"])
	// untouched fields preserved
	pi, ok := doc["pi"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "npm:@piarium/pi-mcp-adapter", pi["mcpAdapter"])
	assert.Contains(t, out.String(), "Updated deps.json")
}

func TestRefreshDryRun(t *testing.T) {
	p := seedDeps(t)
	before, err := os.ReadFile(p)
	require.NoError(t, err)
	var out bytes.Buffer
	f := &Fetcher{
		PypiVersion: map[string]string{"graphifyy": "9.0.0"},
	}
	require.NoError(t, Refresh(context.Background(), &out, f, p, true, true))
	after, err := os.ReadFile(p)
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))
	assert.Contains(t, out.String(), "dry-run")
}
