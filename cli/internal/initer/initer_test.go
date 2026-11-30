package initer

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
	"github.com/ur-wesley/fabrik/cli/internal/deps"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

func testEnv(t *testing.T, repo string, f *exec.Fake) (Deps, *bytes.Buffer) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", "")
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(home, ".fabrik"))
	var out bytes.Buffer
	return Deps{
		Exec:  f,
		Out:   &out,
		Check: func(ctx context.Context) error { return nil },
		InitStores: func(ctx context.Context, abs string, r exec.Runner) (StoreResult, error) {
			return StoreResult{
				IssuesPath: filepath.Join(abs, ".fabrik", "issues.db"),
				GraphPath:  filepath.Join(abs, ".fabrik", "graph.db"),
				Created:    true,
			}, nil
		},
		RegisterMCP: func([]string, string) error { return nil },
	}, &out
}

func testHomeFromEnv(t *testing.T) string {
	t.Helper()
	return filepath.Dir(os.Getenv("FABRIK_MEMORY_DIR"))
}

// expectedThinSkills derives from the embedded templates (single source:
// tmpl.List via thinSkillNames), so new skills are picked up automatically.
func expectedThinSkills() []string { return thinSkillNames() }

func TestInitThinDefault(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, out := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true}, d))

	// thin hub: only config.yaml + docs/specs dirs
	assert.FileExists(t, filepath.Join(repo, ".fabrik", "config.yaml"))
	assert.DirExists(t, filepath.Join(repo, ".fabrik", "docs"))
	assert.DirExists(t, filepath.Join(repo, ".fabrik", "specs"))

	// legacy dump must NOT exist in thin mode
	for _, p := range []string{
		".fabrik/README.md", ".fabrik/CONTEXT.md", ".fabrik/skills.md",
		".fabrik/AGENTS.md", ".fabrik/.gitignore",
		".fabrik/styleguide/STYLEGUIDE.md",
		".fabrik/PROMPT_plan.md", ".fabrik/PROMPT_build.md",
		".fabrik/loop.sh", ".fabrik/loop.ps1", ".fabrik/fabrik.sh", ".fabrik/fabrik.ps1",
	} {
		assert.NoFileExists(t, filepath.Join(repo, filepath.FromSlash(p)), p)
	}
	assert.NoDirExists(t, filepath.Join(repo, ".fabrik", "agents"))
	assert.NoDirExists(t, filepath.Join(repo, ".fabrik", "styleguide"))

	// opencode.json roster (show-shims) kept in thin mode
	assert.FileExists(t, filepath.Join(repo, "opencode.json"))
	assert.NoDirExists(t, filepath.Join(repo, ".opencode", "agents"))

	thinJSON, err := os.ReadFile(filepath.Join(repo, "opencode.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(thinJSON), "{file:")
	var thinRoot map[string]any
	require.NoError(t, json.Unmarshal(thinJSON, &thinRoot))
	_, hasPlugin := thinRoot["plugin"]
	assert.True(t, hasPlugin)
	_, hasPluginsKey := thinRoot["plugins"]
	assert.False(t, hasPluginsKey)

	home := testHomeFromEnv(t)
	assert.FileExists(t, filepath.Join(home, ".cursor", "plugins", "local", "fabrik", "skills", "tdd", "SKILL.md"))
	assert.FileExists(t, filepath.Join(home, ".fabrik", "plugins", "pi", "skills", "tdd", "SKILL.md"))
	assert.NoDirExists(t, filepath.Join(repo, ".cursor", "rules"))
	assert.NoDirExists(t, filepath.Join(repo, ".pi"))
	assert.NoDirExists(t, filepath.Join(repo, ".agents"))
	assert.NoDirExists(t, filepath.Join(repo, ".gemini"))

	// DeepSeek Harness gets DSH-native skill bundles (frontmatter required).
	assert.FileExists(t, filepath.Join(repo, ".dsh", "skills", "tdd", "SKILL.md"))
	dshTdd, err := os.ReadFile(filepath.Join(repo, ".dsh", "skills", "tdd", "SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(dshTdd), "name: tdd")
	assert.Contains(t, string(dshTdd), "fabrik show skill tdd")

	// root AGENTS.md is a short pointer, not the full workflow note
	agentsPath := filepath.Join(repo, "AGENTS.md")
	body, err := os.ReadFile(agentsPath)
	require.NoError(t, err)
	assert.Contains(t, string(body), "Fabrik workflow")
	assert.Contains(t, string(body), "fabrik show workflow")
	assert.LessOrEqual(t, len(strings.Split(strings.TrimSpace(string(body)), "\n")), 8, "pointer AGENTS.md must stay short")

	assert.NoDirExists(t, filepath.Join(repo, ".claude"))
	assert.NoDirExists(t, filepath.Join(repo, ".codex"))
	assert.Contains(t, out.String(), "issues ")
	assert.Contains(t, out.String(), "graph ")
}

func TestInitFullLegacy(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, out := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, Full: true}, d))

	// hub
	for _, p := range []string{
		".fabrik/docs", ".fabrik/specs", ".fabrik/styleguide", ".fabrik/agents",
	} {
		assert.DirExists(t, filepath.Join(repo, filepath.FromSlash(p)), p)
	}
	for _, p := range []string{
		".fabrik/README.md", ".fabrik/CONTEXT.md", ".fabrik/config.yaml", ".fabrik/skills.md",
		".fabrik/.gitignore", ".fabrik/styleguide/STYLEGUIDE.md",
		".fabrik/agents/plan.md", ".fabrik/agents/orchestrator.md", ".fabrik/agents/explore.md", ".fabrik/agents/researcher.md",
		".fabrik/agents/briefer.md", ".fabrik/agents/planner.md", ".fabrik/agents/builder.md",
		".fabrik/agents/tester.md", ".fabrik/agents/reviewer.md", ".fabrik/agents/style-smells.md",
		".fabrik/agents/security.md",
		"AGENTS.md",
	} {
		assert.FileExists(t, filepath.Join(repo, filepath.FromSlash(p)), p)
	}
	// no shell runners in any mode: CLI run/loop/show cover them
	for _, p := range []string{
		".fabrik/loop.sh", ".fabrik/loop.ps1", ".fabrik/fabrik.sh", ".fabrik/fabrik.ps1",
		".fabrik/setup.sh", ".fabrik/setup.ps1",
	} {
		assert.NoFileExists(t, filepath.Join(repo, filepath.FromSlash(p)), p)
	}
	home := filepath.Dir(os.Getenv("FABRIK_MEMORY_DIR"))
	for _, s := range []string{"i-have-adhd", "tdd", "guardrails"} {
		assert.FileExists(t, filepath.Join(home, ".cursor", "plugins", "local", "fabrik", "skills", s, "SKILL.md"))
		assert.FileExists(t, filepath.Join(home, ".fabrik", "plugins", "pi", "skills", s, "SKILL.md"))
		assert.FileExists(t, filepath.Join(home, ".gemini", "config", "plugins", "fabrik", "skills", s, "SKILL.md"))
	}
	// opencode.json replaces built-in build with Fabrik roster
	assert.FileExists(t, filepath.Join(repo, "opencode.json"))
	assert.NoDirExists(t, filepath.Join(repo, ".opencode", "agents"))
	fullJSON, err := os.ReadFile(filepath.Join(repo, "opencode.json"))
	require.NoError(t, err)
	assert.NotContains(t, string(fullJSON), "{file:")
	var fullRoot map[string]any
	require.NoError(t, json.Unmarshal(fullJSON, &fullRoot))
	_, hasPlugin := fullRoot["plugin"]
	assert.True(t, hasPlugin)
	_, hasPluginsKey := fullRoot["plugins"]
	assert.False(t, hasPluginsKey)
	cursorBuilder, err := os.ReadFile(filepath.Join(home, ".cursor", "plugins", "local", "fabrik", "agents", "builder.md"))
	require.NoError(t, err)
	assert.Contains(t, string(cursorBuilder), "name: builder")
	assert.Contains(t, string(cursorBuilder), "# Builder subagent")
	fullDsh, err := os.ReadFile(filepath.Join(repo, ".dsh", "skills", "tdd", "SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(fullDsh), "# TDD Protocol", "full mode must copy the skill body, not the shim")
	// every pinned subagent lands in the hub
	pins, err := deps.Load()
	require.NoError(t, err)
	for _, a := range pins.Subagents {
		assert.FileExists(t, filepath.Join(repo, ".fabrik", "agents", a+".md"), a)
	}
	assert.NoDirExists(t, filepath.Join(repo, ".claude"))
	assert.NoDirExists(t, filepath.Join(repo, ".codex"))
	// AGENTS.md has workflow block
	legacyBody, err := os.ReadFile(filepath.Join(repo, "AGENTS.md"))
	require.NoError(t, err)
	assert.Contains(t, string(legacyBody), "Fabrik workflow")
	assert.Contains(t, out.String(), "issues ")
	assert.Contains(t, out.String(), "graph ")
}

func TestInitSelectiveAppsCursorOnly(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, Apps: []string{"cursor"}}, d))

	home := testHomeFromEnv(t)
	assert.FileExists(t, filepath.Join(home, ".cursor", "plugins", "local", "fabrik", "skills", "tdd", "SKILL.md"))
	assert.NoDirExists(t, filepath.Join(repo, ".cursor"))
	assert.NoDirExists(t, filepath.Join(repo, ".opencode"))
	assert.NoDirExists(t, filepath.Join(repo, ".pi"))
	assert.NoDirExists(t, filepath.Join(repo, ".agents"))
	assert.NoDirExists(t, filepath.Join(repo, ".gemini"))
	assert.NoDirExists(t, filepath.Join(repo, ".dsh"))
	assert.NoFileExists(t, filepath.Join(repo, "opencode.json"))

	cfgBody, err := os.ReadFile(filepath.Join(repo, ".fabrik", "config.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(cfgBody), "  - cursor")
}

func TestInitSelectiveAppsAntigravityOnly(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, Apps: []string{"antigravity"}}, d))

	home := testHomeFromEnv(t)
	assert.FileExists(t, filepath.Join(home, ".gemini", "config", "plugins", "fabrik", "skills", "tdd", "SKILL.md"))
	assert.NoDirExists(t, filepath.Join(repo, ".agents"))
	assert.NoDirExists(t, filepath.Join(repo, ".cursor"))
	assert.NoDirExists(t, filepath.Join(repo, ".opencode"))
	assert.NoDirExists(t, filepath.Join(repo, ".pi"))
	assert.NoDirExists(t, filepath.Join(repo, ".gemini"))
	assert.NoFileExists(t, filepath.Join(repo, "opencode.json"))

}

func TestInitSelectiveAppsGeminiOnly(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, Apps: []string{"gemini"}}, d))

	home := testHomeFromEnv(t)
	assert.FileExists(t, filepath.Join(home, ".gemini", "config", "plugins", "fabrik", "skills", "tdd", "SKILL.md"))
	assert.NoDirExists(t, filepath.Join(repo, ".gemini"))
	assert.NoDirExists(t, filepath.Join(repo, ".cursor"))
	assert.NoDirExists(t, filepath.Join(repo, ".opencode"))
	assert.NoDirExists(t, filepath.Join(repo, ".pi"))
	assert.NoDirExists(t, filepath.Join(repo, ".agents"))
	assert.NoFileExists(t, filepath.Join(repo, "opencode.json"))

}

func TestInitSelectiveAppsDeepSeekOnly(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, Apps: []string{"deepseek"}}, d))

	home := testHomeFromEnv(t)
	for _, s := range []string{"tdd", "diagnose", "i-have-adhd"} {
		path := filepath.Join(repo, ".dsh", "skills", s, "SKILL.md")
		assert.FileExists(t, path, s)
		body, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Contains(t, string(body), "name: "+s)
		assert.Contains(t, string(body), "description: ")
	}
	// Fabrik writes no .dsh/agents files: the roster is installed as DSH
	// agent-preset declarations in profile patches (see the preset test below).
	assert.NoDirExists(t, filepath.Join(repo, ".dsh", "agents"))
	assert.NoDirExists(t, filepath.Join(repo, ".agents"))
	assert.NoDirExists(t, filepath.Join(repo, ".cursor"))
	assert.NoDirExists(t, filepath.Join(repo, ".opencode"))
	assert.NoDirExists(t, filepath.Join(repo, ".pi"))
	assert.NoDirExists(t, filepath.Join(repo, ".gemini"))
	assert.NoFileExists(t, filepath.Join(repo, "opencode.json"))
	assert.NoDirExists(t, filepath.Join(home, ".dsh"))
	assert.FileExists(t, filepath.Join(repo, "AGENTS.md"))
}

func TestInitDeepSeekInstallsAgentPresets(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	dshHome := t.TempDir()
	t.Setenv("DSH_HOME", dshHome)
	profile := filepath.Join(dshHome, "profiles", "desktop")
	require.NoError(t, os.MkdirAll(profile, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(profile, "package.json"), []byte("{}"), 0o644))
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, Apps: []string{"deepseek"}}, d))

	patch, err := os.ReadFile(filepath.Join(profile, "cordis.patch.yml"))
	require.NoError(t, err)
	assert.Contains(t, string(patch), "# >>> fabrik-presets")
	assert.Contains(t, string(patch), "- insert:\n    - id: preset-fabrik-plan")
	assert.Contains(t, string(patch), `name: "Fabrik Plan"`)
	assert.Contains(t, string(patch), "name: '@deepseek-ai/dsh-persona'")
	assert.Contains(t, string(patch), "# Plan agent (primary)")
	assert.NoDirExists(t, filepath.Join(dshHome, ".agent-presets", "fabrik-plan"))
	skill, err := os.ReadFile(filepath.Join(dshHome, "skills", "tdd", "SKILL.md"))
	require.NoError(t, err)
	assert.Contains(t, string(skill), "name: tdd")
}

func TestInitInteractiveSelectApps(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	d.SelectApps = func(defaults []string, yes bool) ([]string, error) {
		return []string{"pi", "antigravity"}, nil
	}
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: false}, d))

	home := testHomeFromEnv(t)
	assert.FileExists(t, filepath.Join(home, ".fabrik", "plugins", "pi", "skills", "tdd", "SKILL.md"))
	assert.FileExists(t, filepath.Join(home, ".gemini", "config", "plugins", "fabrik", "skills", "tdd", "SKILL.md"))
	assert.NoDirExists(t, filepath.Join(repo, ".pi"))
	assert.NoDirExists(t, filepath.Join(repo, ".cursor"))
	assert.NoDirExists(t, filepath.Join(repo, ".opencode"))
	assert.NoDirExists(t, filepath.Join(repo, ".dsh"))
}

func TestInitInvalidAppFails(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	err := Init(context.Background(), Config{RepoPath: repo, Yes: true, Apps: []string{"unsupported_app"}}, d)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown app")
}

func TestInitIdempotent(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true}, d))
	agents, err := os.ReadFile(filepath.Join(repo, "AGENTS.md"))
	require.NoError(t, err)
	d2, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true}, d2))
	again, err := os.ReadFile(filepath.Join(repo, "AGENTS.md"))
	require.NoError(t, err)
	assert.Equal(t, string(agents), string(again), "second init must not duplicate workflow block")
}

func TestInitDryRunTouchesNothing(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, out := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, DryRun: true}, d))
	assert.Contains(t, out.String(), "dry-run")
	entries, err := os.ReadDir(repo)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestInitDryRunListsPluginPublishPaths(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, out := testEnv(t, repo, f)
	home := testHomeFromEnv(t)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, DryRun: true, Apps: []string{"cursor"}}, d))
	text := out.String()
	assert.Contains(t, text, filepath.Join(home, ".cursor", "plugins", "local", "fabrik"))
	assert.NotContains(t, text, filepath.Join(home, ".fabrik", "plugins", "pi"))
}

func TestInitPreservesExistingSideEffectDirs(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".agents"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".agents", "keep.md"), []byte("x"), 0o644))
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true}, d))
	assert.FileExists(t, filepath.Join(repo, ".agents", "keep.md"))
}

func TestInitAppendsPointerToExistingAgents(t *testing.T) {
	repo := t.TempDir()
	agentsPath := filepath.Join(repo, "AGENTS.md")
	require.NoError(t, os.WriteFile(agentsPath, []byte("# my existing notes\n"), 0o644))
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true}, d))
	body, err := os.ReadFile(agentsPath)
	require.NoError(t, err)
	assert.Contains(t, string(body), "# my existing notes", "existing content must be preserved")
	assert.Contains(t, string(body), "fabrik show workflow", "pointer must be appended")
	assert.Equal(t, 1, strings.Count(string(body), "Fabrik workflow"), "second init must not duplicate the pointer")
	d2, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true}, d2))
	again, err := os.ReadFile(agentsPath)
	require.NoError(t, err)
	assert.Equal(t, string(body), string(again))
}

func TestInitPreservesExistingOpencodeJsonAndShims(t *testing.T) {
	repo := t.TempDir()
	customJSON := []byte("{\"custom\": true}\n")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "opencode.json"), customJSON, 0o644))
	customShim := filepath.Join(repo, ".opencode", "skills", "tdd.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(customShim), 0o755))
	require.NoError(t, os.WriteFile(customShim, []byte("my custom shim\n"), 0o644))
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{RepoPath: repo, Yes: true, Apps: []string{"cursor", "pi"}}, d))
	gotJSON, err := os.ReadFile(filepath.Join(repo, "opencode.json"))
	require.NoError(t, err)
	assert.Equal(t, string(customJSON), string(gotJSON), "existing opencode.json must not be overwritten")
	gotShim, err := os.ReadFile(customShim)
	require.NoError(t, err)
	assert.Equal(t, "my custom shim\n", string(gotShim), "existing shim must not be overwritten")
}

func TestInitJSONOutputIsStrictValidJSON(t *testing.T) {
	repo := t.TempDir()
	f := &exec.Fake{}
	d, out := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{
		RepoPath: repo,
		Yes:      true,
		JSON:     true,
		Apps:     []string{"cursor", "opencode"},
	}, d))

	var parsed initJSON
	require.NoError(t, json.Unmarshal(out.Bytes(), &parsed), "stdout must be valid JSON: %s", out.String())
	assert.Equal(t, repo, parsed.Repo)
	assert.Equal(t, []string{"cursor", "opencode"}, parsed.Apps)
	assert.True(t, parsed.Created)
	assert.NotEmpty(t, parsed.Issues)
	assert.NotEmpty(t, parsed.Graph)
	assert.NotEmpty(t, parsed.Warnings, "non-git temp dir should report advisory warning in JSON")

	cfgBody, err := os.ReadFile(filepath.Join(repo, ".fabrik", "config.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(cfgBody), "  - cursor")
	assert.Contains(t, string(cfgBody), "  - opencode")
}

func TestInitRepairsEmptyAppsInExistingConfig(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".fabrik"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.yaml"), []byte("apps:\n\nagent: pi\n"), 0o644))
	f := &exec.Fake{}
	d, _ := testEnv(t, repo, f)
	require.NoError(t, Init(context.Background(), Config{
		RepoPath: repo,
		Yes:      true,
		Apps:     []string{"cursor", "pi"},
	}, d))

	cfgBody, err := os.ReadFile(filepath.Join(repo, ".fabrik", "config.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(cfgBody), "  - cursor")
	assert.Contains(t, string(cfgBody), "  - pi")
}
