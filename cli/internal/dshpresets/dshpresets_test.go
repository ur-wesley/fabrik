package dshpresets

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
)

func writeProfile(t *testing.T, home, name, patch string) string {
	t.Helper()
	dir := filepath.Join(home, "profiles", name)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0o644))
	patchPath := filepath.Join(dir, "cordis.patch.yml")
	require.NoError(t, os.WriteFile(patchPath, []byte(patch), 0o644))
	return patchPath
}

func TestInstallWritesRoster(t *testing.T) {
	dsh := t.TempDir()
	t.Setenv("DSH_HOME", dsh)
	desktopPatch := writeProfile(t, dsh, "desktop", "# profile\n- id: ui-settings\n  name: x\n")

	var out bytes.Buffer
	require.NoError(t, Install(false, &out))

	patch := readFile(t, desktopPatch)
	assert.Contains(t, patch, "# >>> fabrik-presets")
	assert.Contains(t, patch, "- insert:\n    - id: preset-fabrik-plan")
	assert.Contains(t, patch, "name: '@deepseek-ai/dsh-agent-preset'")
	assert.Contains(t, patch, `id: fabrik-plan`)
	assert.Contains(t, patch, `name: "Fabrik Plan"`)
	assert.Contains(t, patch, `order: 10`)
	assert.Contains(t, patch, "# Plan agent (primary)")
	assert.Contains(t, patch, "You are the Fabrik Plan agent.")
	assert.Contains(t, patch, "name: '@deepseek-ai/dsh-workflow-ptc'")
	assert.NotContains(t, patch, "@deepseek-ai/dsh-workflow-worker-thread")
	assert.Equal(t, 1, strings.Count(patch, "# >>> fabrik-presets"))
	assert.Equal(t, 1, strings.Count(patch, "    - id: preset-fabrik-plan\n"))
	assert.Equal(t, 1, strings.Count(patch, "    - id: preset-fabrik-build\n"))

	skill := readFile(t, filepath.Join(dsh, "skills", "tdd", "SKILL.md"))
	assert.Contains(t, skill, "name: tdd")
	assert.Contains(t, skill, "description: ")

	assert.Contains(t, out.String(), "dsh presets 13 agents")
	assert.Contains(t, out.String(), "1 profiles")
}

func TestInstallKeepsUserEntriesAndIsIdempotent(t *testing.T) {
	dsh := t.TempDir()
	t.Setenv("DSH_HOME", dsh)
	desktopPatch := writeProfile(t, dsh, "desktop", "- id: ui-settings\n  name: x\n")
	webPatch := writeProfile(t, dsh, "web", "[]\n")

	var out bytes.Buffer
	require.NoError(t, Install(false, &out))
	firstDesktop := readFile(t, desktopPatch)
	firstWeb := readFile(t, webPatch)

	require.NoError(t, Install(false, &out))
	assert.Equal(t, firstDesktop, readFile(t, desktopPatch))
	assert.Equal(t, firstWeb, readFile(t, webPatch))
	assert.Equal(t, 1, strings.Count(firstDesktop, "# >>> fabrik-presets"))
	assert.Contains(t, firstDesktop, "- id: ui-settings", "user entries must be preserved")
	assert.NotContains(t, firstWeb, "\n[]")
	assert.NotContains(t, firstWeb, "fabrik-worker-thread")
}

func TestInstallRemovesLegacyPresetDirectories(t *testing.T) {
	dsh := t.TempDir()
	t.Setenv("DSH_HOME", dsh)
	writeProfile(t, dsh, "desktop", "")
	legacy := filepath.Join(dsh, ".agent-presets", "fabrik-plan")
	require.NoError(t, os.MkdirAll(legacy, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(legacy, "preset.yml"), []byte("name: Mine\n"), 0o644))

	var out bytes.Buffer
	require.NoError(t, Install(false, &out))
	assert.NoDirExists(t, legacy)
	assert.Contains(t, out.String(), "removed 1 legacy")
}

func TestInstallSkipsWithoutDSHHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", "")
	var out bytes.Buffer
	require.NoError(t, Install(false, &out))
	assert.NoDirExists(t, filepath.Join(home, ".dsh"))
}

func TestInstallDryRunWritesNothing(t *testing.T) {
	dsh := t.TempDir()
	t.Setenv("DSH_HOME", dsh)
	desktopPatch := writeProfile(t, dsh, "desktop", "- id: ui-settings\n  name: x\n")

	var out bytes.Buffer
	require.NoError(t, Install(true, &out))
	assert.Contains(t, out.String(), "dry-run: write")
	assert.Equal(t, "- id: ui-settings\n  name: x\n", readFile(t, desktopPatch))
	assert.NoDirExists(t, filepath.Join(dsh, "skills"))
}

func TestPresetDescriptionsCoverRoster(t *testing.T) {
	agents, err := presetAgents()
	require.NoError(t, err)
	for _, a := range agents {
		d, err := agentdef.Load(a)
		require.NoError(t, err, a)
		assert.NotEmpty(t, d.Description, a)
	}
}

func TestPresetRowTracksStandardComposition(t *testing.T) {
	row, err := presetRow("plan", 10)
	require.NoError(t, err)
	for _, plugin := range []string{
		"'@deepseek-ai/dsh-persona'",
		"'@deepseek-ai/dsh-agent-instructions'",
		"'@deepseek-ai/dsh-time-context'",
		"'@deepseek-ai/dsh-tool-bash'",
		"'@deepseek-ai/dsh-tool-pwsh'",
		"'@deepseek-ai/dsh-tool-fs'",
		"'@deepseek-ai/dsh-tool-fs-search'",
		"'@deepseek-ai/dsh-tool-jobs'",
		"'@deepseek-ai/dsh-tool-schedule'",
		"'@deepseek-ai/dsh-skill-filesystem'",
		"'@deepseek-ai/dsh-tool-skill'",
		"'@deepseek-ai/dsh-command-goal'",
		"'@deepseek-ai/dsh-tool-goal'",
		"'@deepseek-ai/dsh-plan-mode'",
		"'@deepseek-ai/dsh-compaction-basic'",
		"'@deepseek-ai/dsh-tool-subagent'",
		"'@deepseek-ai/dsh-workflow-ptc'",
		"'@deepseek-ai/dsh-tool-workflow'",
		"'@deepseek-ai/dsh-tool-ask-user'",
		"'@deepseek-ai/dsh-tool-todo'",
		"'@deepseek-ai/dsh-tool-web'",
		"'@deepseek-ai/dsh-tool-present'",
	} {
		assert.Contains(t, row, "name: "+plugin, plugin)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}
