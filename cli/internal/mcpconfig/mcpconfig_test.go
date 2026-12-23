package mcpconfig

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterCursorMergesAndRemovesEngram(t *testing.T) {
	stubPathHit(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	origHome := userHomeDir
	userHomeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHomeDir = origHome })
	repo := t.TempDir()

	cursorPath := filepath.Join(home, ".cursor", "mcp.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(cursorPath), 0o755))
	cursorPayload := `{"mcpServers":{"engram":{"command":"engram",` +
		`"args":["mcp"]},"beads":{"command":"bd","args":["mcp"]},` +
		`"bd":{"command":"bd","args":["mcp"]}}}`
	require.NoError(t, os.WriteFile(cursorPath, []byte(cursorPayload), 0o644))

	require.NoError(t, Register([]string{"cursor"}, repo))

	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, cursorPath), &root))
	servers := requireServers(t, root, "mcpServers")
	assert.NotContains(t, servers, "engram")
	assert.NotContains(t, servers, "beads")
	assert.NotContains(t, servers, "bd")
	fabrik := requireFabrik(t, servers)
	assert.Equal(t, "fabrik", fabrik["command"])
	assert.Equal(t, []any{"mcp"}, fabrik["args"])

	projectPath := filepath.Join(repo, ".cursor", "mcp.json")
	assert.FileExists(t, projectPath)
}

func TestRegisterOpenCodeUsesLocalCommandArray(t *testing.T) {
	stubPathHit(t)
	repo := t.TempDir()
	ocPath := filepath.Join(repo, "opencode.json")
	ocPayload := `{"mcp":{"engram":{"type":"local",` +
		`"command":["engram","mcp"]}}}`
	require.NoError(t, os.WriteFile(ocPath, []byte(ocPayload), 0o644))

	require.NoError(t, Register([]string{"opencode"}, repo))

	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, ocPath), &root))
	mcp := requireServers(t, root, "mcp")
	assert.NotContains(t, mcp, "engram")
	fabrik := requireFabrik(t, mcp)
	assert.Equal(t, "local", fabrik["type"])
	assert.Equal(t, []any{"fabrik", "mcp"}, fabrik["command"])
	assert.Equal(t, true, fabrik["enabled"])
}

func TestRegisterT3CodeWritesAdditiveDotMCPJSON(t *testing.T) {
	stubPathHit(t)
	repo := t.TempDir()
	dotMCP := filepath.Join(repo, ".mcp.json")
	payload := `{"customKey":"keep","mcpServers":{"other":{"command":"other-mcp","args":["serve"]},"engram":{"command":"engram"}}}`
	require.NoError(t, os.WriteFile(dotMCP, []byte(payload), 0o644))

	require.NoError(t, Register([]string{"t3code"}, repo))

	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, dotMCP), &root))
	assert.Equal(t, "keep", root["customKey"])
	servers := requireServers(t, root, "mcpServers")
	assert.NotContains(t, servers, "engram")
	assert.Contains(t, servers, "other")
	fabrik := requireFabrik(t, servers)
	assert.Equal(t, "fabrik", fabrik["command"])
	assert.Equal(t, []any{"mcp"}, fabrik["args"])
}

func TestRegisterT3CodeSkipsEmptyRepoGracefully(t *testing.T) {
	stubPathHit(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", "")
	origHome := userHomeDir
	userHomeDir = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHomeDir = origHome })

	wd := t.TempDir()
	t.Chdir(wd)

	require.NoError(t, Register([]string{"pi", "t3code"}, ""))
	assert.NoFileExists(t, filepath.Join(wd, ".mcp.json"))
	assert.FileExists(t, PiMCPConfigPath(home))
}

func TestRegisterGeminiPatchesSettingsJson(t *testing.T) {
	stubPathHit(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo := t.TempDir()

	require.NoError(t, Register([]string{"gemini"}, repo))

	settingsPath := filepath.Join(home, ".gemini", "settings.json")
	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, settingsPath), &root))
	servers := requireServers(t, root, "mcpServers")
	fabrik := requireFabrik(t, servers)
	assert.Equal(t, "fabrik", fabrik["command"])
	assert.Equal(t, []any{"mcp"}, fabrik["args"])
}

func TestRegisterPiUsesAgentMCPPath(t *testing.T) {
	stubPathHit(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	require.NoError(t, Register([]string{"pi"}, ""))

	mcpPath := PiMCPConfigPath(home)
	assert.Equal(t, filepath.Join(home, ".pi", "agent", "mcp.json"), mcpPath)
	assert.FileExists(t, mcpPath)
	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, mcpPath), &root))
	servers := requireServers(t, root, "mcpServers")
	fabrik := requireFabrik(t, servers)
	assert.Equal(t, "fabrik", fabrik["command"])
}

func TestRegisterDeepSeekPatchesEveryProfile(t *testing.T) {
	stubPathHit(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", "")

	profiles := filepath.Join(home, ".dsh", "profiles")
	desktop := filepath.Join(profiles, "desktop")
	web := filepath.Join(profiles, "web")
	require.NoError(t, os.MkdirAll(desktop, 0o755))
	require.NoError(t, os.MkdirAll(web, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(desktop, "package.json"), []byte("{}"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(web, "package.json"), []byte("{}"), 0o644))

	emptyPatch := "# Your patch layer for this dsh profile\n# a top-level YAML array\n[]\n"
	desktopPatch := filepath.Join(desktop, "cordis.patch.yml")
	require.NoError(t, os.WriteFile(desktopPatch, []byte(emptyPatch), 0o644))

	webPatch := filepath.Join(web, "cordis.patch.yml")
	existing := "- id: ui-settings\n  name: '@deepseek-ai/dsh-client-ui-settings'\n"
	require.NoError(t, os.WriteFile(webPatch, []byte(existing), 0o644))

	repo := t.TempDir()
	require.NoError(t, Register([]string{"deepseek"}, repo))

	desktopBody := string(mustRead(t, desktopPatch))
	assert.Contains(t, desktopBody, "# >>> fabrik-mcp")
	assert.Contains(t, desktopBody, "- insert:\n    - id: mcp-fabrik")
	assert.Contains(t, desktopBody, "name: '@deepseek-ai/dsh-mcp-client'")
	assert.Contains(t, desktopBody, "serverName: fabrik")
	assert.Contains(t, desktopBody, "command: fabrik")
	assert.Contains(t, desktopBody, "cwd: '"+repo+"'")
	assert.Contains(t, desktopBody, "# Your patch layer", "profile comments must be preserved")
	assert.NotContains(t, desktopBody, "\n[]", "the empty array literal must be replaced")

	webBody := string(mustRead(t, webPatch))
	assert.Contains(t, webBody, "id: ui-settings", "existing entries must be preserved")
	assert.Contains(t, webBody, "- insert:\n    - id: mcp-fabrik")
	assert.Equal(t, 1, strings.Count(webBody, "serverName: fabrik"))

	require.NoError(t, Register([]string{"deepseek"}, repo))
	assert.Equal(t, desktopBody, string(mustRead(t, desktopPatch)), "second register must not duplicate the entry")
	assert.Equal(t, webBody, string(mustRead(t, webPatch)), "second register must not duplicate the entry")

	other := t.TempDir()
	require.NoError(t, Register([]string{"deepseek"}, other))
	reinit := string(mustRead(t, desktopPatch))
	assert.Equal(t, 1, strings.Count(reinit, "id: mcp-fabrik"), "re-init must replace, not duplicate")
	assert.Contains(t, reinit, "cwd: '"+other+"'", "re-init in another repo must move the default cwd")
	assert.NotContains(t, reinit, "cwd: '"+repo+"'")
}

func TestRegisterDeepSeekHonorsDSHHome(t *testing.T) {
	home := t.TempDir()
	dshHome := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", dshHome)

	profile := filepath.Join(dshHome, "profiles", "custom")
	require.NoError(t, os.MkdirAll(profile, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(profile, "package.json"), []byte("{}"), 0o644))

	require.NoError(t, Register([]string{"deepseek"}, t.TempDir()))

	assert.FileExists(t, filepath.Join(profile, "cordis.patch.yml"))
	assert.NoDirExists(t, filepath.Join(home, ".dsh"))
}

func TestRegisterDeepSeekWithoutProfilesIsNoop(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", "")

	require.NoError(t, Register([]string{"deepseek"}, t.TempDir()))
	assert.NoDirExists(t, filepath.Join(home, ".dsh"))
}

func TestDeepSeekMCPBlockIsAnInsertList(t *testing.T) {
	block := deepSeekMCPBlock(`C:\repo\x`)
	assert.True(t, strings.HasPrefix(block, "- insert:\n"))
	assert.Contains(t, block, "    - id: mcp-fabrik")
	assert.Contains(t, block, "name: '@deepseek-ai/dsh-mcp-client'")
	assert.Contains(t, block, "cwd: 'C:\\repo\\x'")
}

func TestPatchDeepSeekProfileCleansLegacyOverride(t *testing.T) {
	dir := t.TempDir()
	patchPath := filepath.Join(dir, "cordis.patch.yml")
	legacy := "# patch\n- insert:\n- id: mcp-fabrik\n" +
		"  name: '@deepseek-ai/dsh-mcp-client'\n  config:\n" +
		"    serverName: fabrik\n- id: after\n  name: b\n"
	require.NoError(t, os.WriteFile(patchPath, []byte(legacy), 0o644))

	require.NoError(t, patchDeepSeekProfile(patchPath, `C:\repo\x`))
	updated := string(mustRead(t, patchPath))
	assert.Contains(t, updated, "# >>> fabrik-mcp")
	assert.Contains(t, updated, "- insert:\n    - id: mcp-fabrik")
	assert.Contains(t, updated, "cwd: 'C:\\repo\\x'")
	assert.Contains(t, updated, "- id: after")
	assert.NotContains(t, updated, "\n- id: mcp-fabrik\n", "the skipped bare override must be removed")
	assert.Equal(t, 1, strings.Count(updated, "id: mcp-fabrik"))
}

// resolverStub configures every lookup commandPath uses. Zero values mean
// "not found" or "unset".
type resolverStub struct {
	env     map[string]string // FABRIK_BIN etc.
	exe     string            // os.Executable result; "" means it fails
	home    string            // os.UserHomeDir result; "" means it fails
	pathHit bool              // exec.LookPath("fabrik") succeeds
}

func requireServers(t *testing.T, root map[string]any, key string) map[string]any {
	t.Helper()
	m, ok := root[key].(map[string]any)
	require.True(t, ok, "expected %q to be an object", key)
	require.NotNil(t, m)
	return m
}

func requireFabrik(t *testing.T, servers map[string]any) map[string]any {
	t.Helper()
	f, ok := servers["fabrik"].(map[string]any)
	require.True(t, ok, "expected fabrik entry to be an object")
	require.NotNil(t, f)
	return f
}

func requireCommand(t *testing.T, entry map[string]any) []any {
	t.Helper()
	cmd, ok := entry["command"].([]any)
	require.True(t, ok, "expected command to be an array")
	return cmd
}

func stubResolver(t *testing.T, s resolverStub) {
	t.Helper()
	origLook, origExe, origEval, origHome, origGetenv := lookPath, executable, evalSymlinks, userHomeDir, getenv
	t.Cleanup(func() {
		lookPath, executable, evalSymlinks, userHomeDir, getenv = origLook, origExe, origEval, origHome, origGetenv
	})
	lookPath = func(file string) (string, error) {
		if s.pathHit && file == "fabrik" {
			return "/usr/bin/fabrik", nil
		}
		return "", exec.ErrNotFound
	}
	executable = func() (string, error) {
		if s.exe == "" {
			return "", errors.New("no executable")
		}
		return s.exe, nil
	}
	// Identity: test paths need not exist on disk.
	evalSymlinks = func(p string) (string, error) { return p, nil }
	userHomeDir = func() (string, error) {
		if s.home == "" {
			return "", errors.New("no home")
		}
		return s.home, nil
	}
	getenv = func(k string) string { return s.env[k] }
}

// stubPathHit pins the PATH-hit branch, so bare "fabrik" is expected.
func stubPathHit(t *testing.T) {
	t.Helper()
	stubResolver(t, resolverStub{pathHit: true})
}

func fabrikBinName() string {
	if runtime.GOOS == "windows" {
		return "fabrik.exe"
	}
	return "fabrik"
}

func touchFile(t *testing.T, path string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("bin"), 0o755))
	return path
}

func TestCommandPathBranches(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	guiBin := touchFile(t, filepath.Join(home, ".fabrik", "bin", fabrikBinName()))
	envBin := touchFile(t, filepath.Join(root, "envdir", "custom-fabrik"))
	exeBin := filepath.Join(root, "install", "bin", fabrikBinName())
	goRun := filepath.Join(root, "go-build123", "b001", "exe", fabrikBinName())
	missing := filepath.Join(root, "missing")

	tests := []struct {
		name string
		want string
		stub resolverStub
	}{
		{
			name: "PATH hit wins over everything",
			stub: resolverStub{pathHit: true, env: map[string]string{"FABRIK_BIN": envBin}, exe: exeBin, home: home},
			want: "fabrik",
		},
		{
			name: "FABRIK_BIN existing file",
			stub: resolverStub{env: map[string]string{"FABRIK_BIN": envBin}, exe: exeBin, home: home},
			want: envBin,
		},
		{
			name: "FABRIK_BIN set but missing falls through to exe",
			stub: resolverStub{env: map[string]string{"FABRIK_BIN": missing}, exe: exeBin, home: home},
			want: exeBin,
		},
		{
			name: "running fabrik binary",
			stub: resolverStub{exe: exeBin, home: home},
			want: exeBin,
		},
		{
			name: "go-build temp binary is skipped",
			stub: resolverStub{exe: goRun, home: home},
			want: guiBin,
		},
		{
			name: "non-fabrik executable name is skipped",
			stub: resolverStub{exe: filepath.Join(root, "install", "bin", "mcpconfig.test"), home: home},
			want: guiBin,
		},
		{
			name: "os.Executable failure falls to GUI bin",
			stub: resolverStub{home: home},
			want: guiBin,
		},
		{
			name: "GUI bin under home",
			stub: resolverStub{exe: goRun, home: home},
			want: guiBin,
		},
		{
			name: "nothing found returns bare fabrik",
			stub: resolverStub{exe: goRun, home: filepath.Join(root, "empty-home")},
			want: "fabrik",
		},
		{
			name: "home lookup failure returns bare fabrik",
			stub: resolverStub{exe: goRun},
			want: "fabrik",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubResolver(t, tt.stub)
			assert.Equal(t, tt.want, commandPath())
		})
	}
}

func TestRegisterUsesAbsolutePathWhenPATHLookupFails(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	bin := touchFile(t, filepath.Join(home, ".fabrik", "bin", fabrikBinName()))
	stubResolver(t, resolverStub{home: home})
	repo := t.TempDir()

	require.NoError(t, Register([]string{"cursor", "opencode", "gemini"}, repo))

	var cursor map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(home, ".cursor", "mcp.json")), &cursor))
	cursorServers := requireServers(t, cursor, "mcpServers")
	cursorFabrik := requireFabrik(t, cursorServers)
	assert.Equal(t, bin, cursorFabrik["command"], "JSON must round-trip the path with its native separators")
	assert.Equal(t, []any{"mcp"}, cursorFabrik["args"])

	var oc map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(repo, "opencode.json")), &oc))
	ocServers := requireServers(t, oc, "mcp")
	ocFabrik := requireFabrik(t, ocServers)
	ocCmd := requireCommand(t, ocFabrik)
	assert.Equal(t, []any{bin, "mcp"}, ocCmd)

	var gem map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, filepath.Join(home, ".gemini", "settings.json")), &gem))
	gemServers := requireServers(t, gem, "mcpServers")
	gemFabrik := requireFabrik(t, gemServers)
	assert.Equal(t, bin, gemFabrik["command"])
}

func TestRegisterUpdatesExistingEntryInsteadOfDuplicating(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo := t.TempDir()
	cursorPath := filepath.Join(home, ".cursor", "mcp.json")

	// First run: PATH miss, absolute path written.
	stubResolver(t, resolverStub{home: home, exe: filepath.Join(home, "x", fabrikBinName())})
	require.NoError(t, Register([]string{"cursor"}, repo))

	// Second run: fabrik now on PATH; the entry is replaced, not added.
	stubResolver(t, resolverStub{pathHit: true, home: home})
	require.NoError(t, Register([]string{"cursor"}, repo))

	var root map[string]any
	require.NoError(t, json.Unmarshal(mustRead(t, cursorPath), &root))
	servers := requireServers(t, root, "mcpServers")
	assert.Len(t, servers, 1)
	fabrikEntry := requireFabrik(t, servers)
	assert.Equal(t, "fabrik", fabrikEntry["command"])
}

func TestDeepSeekBlockQuotesAbsoluteWindowsPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows executable path resolution requires Windows")
	}
	stubResolver(t, resolverStub{exe: `C:\Users\Me O'Brien\.fabrik\bin\fabrik.exe`, home: t.TempDir()})
	block := deepSeekMCPBlock(`C:\repo\x`)
	assert.Contains(t, block, `command: 'C:\Users\Me O''Brien\.fabrik\bin\fabrik.exe'`)
	assert.Contains(t, block, "args: ['mcp']")
}

func TestYAMLScalar(t *testing.T) {
	tests := map[string]string{
		"fabrik":            "fabrik",
		"/usr/bin/fabrik":   "/usr/bin/fabrik",
		`C:\bin\fabrik.exe`: `'C:\bin\fabrik.exe'`,
		"it's":              "'it''s'",
		"":                  "''",
	}
	for in, want := range tests {
		assert.Equal(t, want, yamlScalar(in), "input %q", in)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return b
}
