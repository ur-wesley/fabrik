package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFlowCLIAuthoringLifecycle(t *testing.T) {
	canvasDir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", canvasDir)

	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))

	catOut, err := run(t, "flow", "catalog", "--repo", repo, "--json")
	require.NoError(t, err)
	var cat map[string]any
	require.NoError(t, json.Unmarshal([]byte(catOut), &cat))
	require.NotEmpty(t, cat["native_tools"])
	require.NotEmpty(t, cat["agents"])

	createOut, err := run(t, "flow", "create", "My Fabrik Gate", "--slug", "my-fabrik-gate", "--repo", repo, "--json")
	require.NoError(t, err)
	var created map[string]any
	require.NoError(t, json.Unmarshal([]byte(createOut), &created))
	require.Equal(t, "my-fabrik-gate", created["slug"])

	yamlPath := filepath.Join(repo, ".fabrik", "flows", "my-fabrik-gate.yaml")
	require.FileExists(t, yamlPath)

	valOut, err := run(t, "flow", "validate", "my-fabrik-gate", "--json")
	require.NoError(t, err)
	var rep map[string]any
	require.NoError(t, json.Unmarshal([]byte(valOut), &rep))
	require.Equal(t, true, rep["valid"])

	syncOut, err := run(t, "flow", "sync", "--repo", repo, "--json")
	require.NoError(t, err)
	var synced []map[string]any
	require.NoError(t, json.Unmarshal([]byte(syncOut), &synced))
	require.Len(t, synced, 1)

	delOut, err := run(t, "flow", "delete", "my-fabrik-gate", "--json")
	require.NoError(t, err)
	require.Contains(t, delOut, `"deleted": true`)
}

func TestFlowCLIValidateRejectsInvalidFile(t *testing.T) {
	dir := t.TempDir()
	badFile := filepath.Join(dir, "bad.yaml")
	badYAML := "slug: bad\ntitle: Bad\nnodes:\n  - id: a\n" +
		"    kind: subagent.subagent.builder\n    title: Bad\nedges: []\n"
	require.NoError(t, os.WriteFile(badFile, []byte(badYAML), 0o644))

	out, err := run(t, "flow", "validate", "--file", badFile, "--json")
	require.Error(t, err)
	require.Contains(t, out, "double_subagent_prefix")
}

func TestFlowCLIEnableDisableAndInputs(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))

	_, err := run(t, "flow", "create", "Armed Test", "--slug", "armed-test", "--repo", repo, "--json")
	require.NoError(t, err)

	enOut, err := run(t, "flow", "enable", "armed-test", "--json")
	require.NoError(t, err)
	var enabled map[string]any
	require.NoError(t, json.Unmarshal([]byte(enOut), &enabled))
	require.Equal(t, true, enabled["enabled"])

	disOut, err := run(t, "flow", "disable", "armed-test", "--json")
	require.NoError(t, err)
	var disabled map[string]any
	require.NoError(t, json.Unmarshal([]byte(disOut), &disabled))
	require.Equal(t, false, disabled["enabled"])

	inputs, err := parseFlowCLIInputs([]string{"profile=fast", "dry=true", "retries=2"})
	require.NoError(t, err)
	require.Equal(t, "fast", inputs["profile"])
	require.Equal(t, true, inputs["dry"])
	require.Equal(t, int64(2), inputs["retries"])
}
