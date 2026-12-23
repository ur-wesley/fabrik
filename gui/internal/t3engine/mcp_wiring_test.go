package t3engine

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type mcpTestEnv struct {
	root string
	repo string
	home string
	path string
}

func newMCPTestEnv(t *testing.T) mcpTestEnv {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	home := filepath.Join(root, "home")
	emptyPath := filepath.Join(root, "empty-path")
	for _, dir := range []string{repo, home, emptyPath} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_BIN", "")
	t.Setenv("PATH", emptyPath)
	return mcpTestEnv{root: root, repo: repo, home: home, path: emptyPath}
}

func writeMCPTestFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readMCPTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func makeMCPTestBinary(t *testing.T, env mcpTestEnv) string {
	t.Helper()
	path := filepath.Join(env.root, "bin", mcpFabrikBinaryName())
	writeMCPTestFile(t, path, "stub")
	return path
}

func findMCPConfig(t *testing.T, status MCPWiringStatus, kind string) MCPConfigStatus {
	t.Helper()
	for _, cfg := range status.Configs {
		if cfg.Kind == kind {
			return cfg
		}
	}
	t.Fatalf("config kind %q missing from status: %+v", kind, status.Configs)
	return MCPConfigStatus{}
}

func TestMCPInspectNoConfigsNoBinary(t *testing.T) {
	env := newMCPTestEnv(t)
	status := InspectFabrikMCPWiring(env.repo)

	if status.RepoPath != env.repo {
		t.Fatalf("repo path = %q, want %q", status.RepoPath, env.repo)
	}
	if status.BinaryFound {
		t.Fatalf("expected binary not found, got %+v", status)
	}
	if status.BinaryCommand != "fabrik" || status.BinarySource != "fallback" {
		t.Fatalf("unexpected fallback binary: %+v", status)
	}
	if status.Wired || status.Ready || status.ProjectWired || status.UserWired {
		t.Fatalf("expected nothing wired: %+v", status)
	}
	if len(status.Configs) != 6 {
		t.Fatalf("len(Configs) = %d, want 6: %+v", len(status.Configs), status.Configs)
	}
	for _, cfg := range status.Configs {
		if cfg.Exists || cfg.Wired || cfg.Error != "" {
			t.Fatalf("expected untouched missing config, got %+v", cfg)
		}
	}
	projectCfg := findMCPConfig(t, status, MCPConfigKindProjectMCPJSON)
	if projectCfg.Path != filepath.Join(env.repo, ".mcp.json") {
		t.Fatalf("project mcp path = %q", projectCfg.Path)
	}
	if projectCfg.Scope != "project" {
		t.Fatalf("project scope = %q", projectCfg.Scope)
	}
	claudeCfg := findMCPConfig(t, status, MCPConfigKindClaudeUser)
	if claudeCfg.Path != filepath.Join(env.home, ".claude.json") || claudeCfg.Scope != "user" {
		t.Fatalf("claude user config = %+v", claudeCfg)
	}
	cursorCfg := findMCPConfig(t, status, MCPConfigKindCursorUser)
	if cursorCfg.Path != filepath.Join(env.home, ".cursor", "mcp.json") {
		t.Fatalf("cursor user config = %+v", cursorCfg)
	}
	openCodeCfg := findMCPConfig(t, status, MCPConfigKindOpenCodeUser)
	if openCodeCfg.Path != filepath.Join(env.home, ".config", "opencode", "opencode.json") {
		t.Fatalf("opencode user config = %+v", openCodeCfg)
	}
}

func TestMCPInspectBinaryResolution(t *testing.T) {
	env := newMCPTestEnv(t)
	envBin := makeMCPTestBinary(t, env)
	t.Setenv("FABRIK_BIN", envBin)
	status := InspectFabrikMCPWiring(env.repo)
	if !status.BinaryFound || status.BinarySource != "env" {
		t.Fatalf("expected FABRIK_BIN resolution, got %+v", status)
	}
	if status.BinaryPath == "" || status.BinaryCommand != status.BinaryPath {
		t.Fatalf("unexpected env binary paths: %+v", status)
	}

	t.Setenv("FABRIK_BIN", "")
	homeBin := filepath.Join(env.home, ".fabrik", "bin", mcpFabrikBinaryName())
	writeMCPTestFile(t, homeBin, "stub")
	status = InspectFabrikMCPWiring(env.repo)
	if !status.BinaryFound || status.BinarySource != "home" {
		t.Fatalf("expected ~/.fabrik/bin resolution, got %+v", status)
	}
	if status.BinaryPath == "" || !strings.HasSuffix(strings.ToLower(status.BinaryPath), strings.ToLower(mcpFabrikBinaryName())) {
		t.Fatalf("unexpected home binary path: %+v", status)
	}

	// A binary on PATH is reported as bare "fabrik" command like mcpconfig does.
	if err := os.Remove(homeBin); err != nil {
		t.Fatalf("remove home bin: %v", err)
	}
	pathBin := filepath.Join(env.path, mcpFabrikBinaryName())
	if err := os.WriteFile(pathBin, []byte("stub"), 0o755); err != nil {
		t.Fatalf("write path bin: %v", err)
	}
	status = InspectFabrikMCPWiring(env.repo)
	if !status.BinaryFound || status.BinarySource != "path" || status.BinaryCommand != "fabrik" {
		t.Fatalf("expected PATH resolution, got %+v", status)
	}
}

func TestMCPInspectProjectConfigWired(t *testing.T) {
	env := newMCPTestEnv(t)
	writeMCPTestFile(t, filepath.Join(env.repo, ".mcp.json"), `{
  "mcpServers": {
    "other": {"command": "npx", "args": ["some-server"]},
    "fabrik": {"command": "C:\\Tools\\fabrik.exe", "args": ["mcp", "--connect"]}
  },
  "unrelated": true
}`)
	status := InspectFabrikMCPWiring(env.repo)
	cfg := findMCPConfig(t, status, MCPConfigKindProjectMCPJSON)
	if !cfg.Exists || !cfg.Wired {
		t.Fatalf("expected project config wired, got %+v", cfg)
	}
	if !status.ProjectWired || !status.Wired || status.UserWired {
		t.Fatalf("unexpected wiring flags: %+v", status)
	}
	if status.Ready {
		t.Fatalf("Ready requires binary found too: %+v", status)
	}

	bin := makeMCPTestBinary(t, env)
	t.Setenv("FABRIK_BIN", bin)
	status = InspectFabrikMCPWiring(env.repo)
	if !status.Ready {
		t.Fatalf("expected Ready with binary + project wiring: %+v", status)
	}

	// A non-fabrik server named "fabrik" is not considered wired.
	writeMCPTestFile(t, filepath.Join(env.repo, ".mcp.json"),
		`{"mcpServers":{"fabrik":{"command":"other-tool","args":["mcp"]}}}`)
	status = InspectFabrikMCPWiring(env.repo)
	if status.Wired {
		t.Fatalf("non-fabrik command must not count as wired: %+v", status)
	}
}

func TestMCPInspectUserConfigsWired(t *testing.T) {
	env := newMCPTestEnv(t)
	writeMCPTestFile(t, filepath.Join(env.home, ".claude.json"),
		`{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp"]}},"otherState":{"x":1}}`)
	writeMCPTestFile(t, filepath.Join(env.home, ".cursor", "mcp.json"),
		`{"mcpServers":{"helper":{"command":"node","args":["x.js"]}}}`)
	writeMCPTestFile(t, filepath.Join(env.home, ".config", "opencode", "opencode.json"),
		`{"mcp":{"fabrik":{"type":"local","command":["/usr/local/bin/fabrik","mcp"],"enabled":true}}}`)

	status := InspectFabrikMCPWiring(env.repo)
	if !findMCPConfig(t, status, MCPConfigKindClaudeUser).Wired {
		t.Fatalf("claude user config should be wired: %+v", status)
	}
	cursorCfg := findMCPConfig(t, status, MCPConfigKindCursorUser)
	if !cursorCfg.Exists || cursorCfg.Wired {
		t.Fatalf("cursor user config should exist but not be wired: %+v", cursorCfg)
	}
	if !findMCPConfig(t, status, MCPConfigKindOpenCodeUser).Wired {
		t.Fatalf("opencode user config should be wired: %+v", status)
	}
	if !status.UserWired || status.ProjectWired || !status.Wired {
		t.Fatalf("unexpected user wiring flags: %+v", status)
	}

	// Disabled opencode entries do not count.
	writeMCPTestFile(t, filepath.Join(env.home, ".config", "opencode", "opencode.json"),
		`{"mcp":{"fabrik":{"type":"local","command":["fabrik","mcp"],"enabled":false}}}`)
	status = InspectFabrikMCPWiring(env.repo)
	if findMCPConfig(t, status, MCPConfigKindOpenCodeUser).Wired {
		t.Fatalf("disabled opencode entry must not count as wired: %+v", status)
	}
}

func TestMCPEnsureProjectConfigPreservesAndIsIdempotent(t *testing.T) {
	env := newMCPTestEnv(t)
	bin := makeMCPTestBinary(t, env)
	t.Setenv("FABRIK_BIN", bin)
	projectPath := filepath.Join(env.repo, ".mcp.json")
	writeMCPTestFile(t, projectPath, `{
  "mcpServers": {
    "existing": {"command": "npx", "args": ["-y", "some-server"], "env": {"A": "1"}}
  },
  "customTopLevel": {"keep": true}
}`)

	status, err := EnsureFabrikMCPConfig(env.repo)
	if err != nil {
		t.Fatalf("EnsureFabrikMCPConfig: %v", err)
	}
	if !status.ProjectWired || !status.Wired || !status.Ready {
		t.Fatalf("expected ensured wiring status: %+v", status)
	}
	cfg := findMCPConfig(t, status, MCPConfigKindProjectMCPJSON)
	if !cfg.Exists || !cfg.Wired {
		t.Fatalf("project config status = %+v", cfg)
	}

	var parsed map[string]any
	if err := json.Unmarshal(readMCPTestFile(t, projectPath), &parsed); err != nil {
		t.Fatalf("parse ensured .mcp.json: %v", err)
	}
	if _, ok := parsed["customTopLevel"]; !ok {
		t.Fatalf("top-level key clobbered: %+v", parsed)
	}
	servers, ok := parsed["mcpServers"].(map[string]any)
	if !ok {
		t.Fatalf("mcpServers missing: %+v", parsed)
	}
	if _, ok := servers["existing"]; !ok {
		t.Fatalf("existing server clobbered: %+v", servers)
	}
	fabrikEntry, ok := servers["fabrik"].(map[string]any)
	if !ok {
		t.Fatalf("fabrik entry missing: %+v", servers)
	}
	if gotCmd, _ := fabrikEntry["command"].(string); gotCmd != status.BinaryCommand {
		t.Fatalf("fabrik command = %q, want %q", gotCmd, status.BinaryCommand)
	}
	args, ok := fabrikEntry["args"].([]any)
	if !ok || len(args) != 1 || args[0] != "mcp" {
		t.Fatalf("fabrik args = %#v, want [mcp]", fabrikEntry["args"])
	}

	// No temp files left behind.
	entries, err := os.ReadDir(env.repo)
	if err != nil {
		t.Fatalf("read repo dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".t3-mcp-") {
			t.Fatalf("temp file left behind: %s", entry.Name())
		}
	}

	firstBytes := readMCPTestFile(t, projectPath)
	status2, err := EnsureFabrikMCPConfig(env.repo)
	if err != nil {
		t.Fatalf("second EnsureFabrikMCPConfig: %v", err)
	}
	if !status2.Wired {
		t.Fatalf("second ensure not wired: %+v", status2)
	}
	secondBytes := readMCPTestFile(t, projectPath)
	if !bytes.Equal(firstBytes, secondBytes) {
		t.Fatalf("EnsureFabrikMCPConfig is not byte-idempotent:\nfirst:\n%s\nsecond:\n%s", firstBytes, secondBytes)
	}
}

func TestMCPEnsureDoesNotClobberExistingEntries(t *testing.T) {
	env := newMCPTestEnv(t)
	projectPath := filepath.Join(env.repo, ".mcp.json")

	customWired := `{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp","--connect"]}}}`
	writeMCPTestFile(t, projectPath, customWired)
	if _, err := EnsureFabrikMCPConfig(env.repo); err != nil {
		t.Fatalf("Ensure on already-wired config: %v", err)
	}
	if got := string(readMCPTestFile(t, projectPath)); got != customWired {
		t.Fatalf("already-wired config was rewritten:\n%s", got)
	}

	conflict := `{"mcpServers":{"fabrik":{"command":"something-else","args":["serve"]},"other":{"command":"x"}}}`
	writeMCPTestFile(t, projectPath, conflict)
	status, err := EnsureFabrikMCPConfig(env.repo)
	if err == nil {
		t.Fatal("expected conflict error for non-fabrik `fabrik` entry")
	}
	if got := string(readMCPTestFile(t, projectPath)); got != conflict {
		t.Fatalf("conflicting config was modified:\n%s", got)
	}
	if status.Wired {
		t.Fatalf("conflicting entry must not report wired: %+v", status)
	}

	nonObject := `{"mcpServers":"oops"}`
	writeMCPTestFile(t, projectPath, nonObject)
	if _, err := EnsureFabrikMCPConfig(env.repo); err == nil {
		t.Fatal("expected error for non-object mcpServers")
	}
	if got := string(readMCPTestFile(t, projectPath)); got != nonObject {
		t.Fatalf("non-object config was modified:\n%s", got)
	}
}

func TestMCPEnsureExistingProjectOpenCodeAndCursorConfigs(t *testing.T) {
	env := newMCPTestEnv(t)
	// Fresh repo without opencode.json or .cursor/mcp.json: Ensure must not
	// create either of them.
	if _, err := EnsureFabrikMCPConfig(env.repo); err != nil {
		t.Fatalf("Ensure fresh repo: %v", err)
	}
	for _, rel := range []string{"opencode.json", filepath.Join(".cursor", "mcp.json")} {
		if _, err := os.Stat(filepath.Join(env.repo, rel)); !os.IsNotExist(err) {
			t.Fatalf("Ensure should not create %s (err=%v)", rel, err)
		}
	}

	openCodePath := filepath.Join(env.repo, "opencode.json")
	writeMCPTestFile(t, openCodePath, `{
  "$schema": "https://opencode.ai/config.json",
  "mcp": {
    "other": {"type": "local", "command": ["node", "server.js"], "enabled": true}
  }
}`)
	cursorPath := filepath.Join(env.repo, ".cursor", "mcp.json")
	writeMCPTestFile(t, cursorPath, `{"mcpServers":{"other":{"command":"x","args":[]}}}`)

	status, err := EnsureFabrikMCPConfig(env.repo)
	if err != nil {
		t.Fatalf("Ensure existing project configs: %v", err)
	}
	if !findMCPConfig(t, status, MCPConfigKindProjectOpenCode).Wired {
		t.Fatalf("project opencode config not wired: %+v", status)
	}
	if !findMCPConfig(t, status, MCPConfigKindProjectCursor).Wired {
		t.Fatalf("project cursor config not wired: %+v", status)
	}

	var openCode map[string]any
	if err := json.Unmarshal(readMCPTestFile(t, openCodePath), &openCode); err != nil {
		t.Fatalf("parse opencode.json: %v", err)
	}
	if _, ok := openCode["$schema"]; !ok {
		t.Fatalf("opencode schema key clobbered: %+v", openCode)
	}
	mcpMap, ok := openCode["mcp"].(map[string]any)
	if !ok {
		t.Fatalf("opencode mcp map missing: %+v", openCode)
	}
	if _, ok := mcpMap["other"]; !ok {
		t.Fatalf("opencode existing server clobbered: %+v", mcpMap)
	}
	entry, ok := mcpMap["fabrik"].(map[string]any)
	if !ok {
		t.Fatalf("opencode fabrik entry missing: %+v", mcpMap)
	}
	if entry["type"] != "local" || entry["enabled"] != true {
		t.Fatalf("unexpected opencode fabrik entry: %+v", entry)
	}
	cmd, ok := entry["command"].([]any)
	if !ok || len(cmd) != 2 || cmd[0] != "fabrik" || cmd[1] != "mcp" {
		t.Fatalf("opencode fabrik command = %#v", entry["command"])
	}

	// Second call must not duplicate or rewrite.
	before := readMCPTestFile(t, openCodePath)
	if _, err := EnsureFabrikMCPConfig(env.repo); err != nil {
		t.Fatalf("second ensure: %v", err)
	}
	if !bytes.Equal(before, readMCPTestFile(t, openCodePath)) {
		t.Fatal("opencode.json changed on second EnsureFabrikMCPConfig")
	}
}

func TestMCPEnsureMalformedConfigLeavesFileUntouched(t *testing.T) {
	env := newMCPTestEnv(t)
	projectPath := filepath.Join(env.repo, ".mcp.json")
	bad := `{"mcpServers": {`
	writeMCPTestFile(t, projectPath, bad)

	status, err := EnsureFabrikMCPConfig(env.repo)
	if err == nil {
		t.Fatal("expected error for malformed project config")
	}
	if got := string(readMCPTestFile(t, projectPath)); got != bad {
		t.Fatalf("malformed config was modified: %q", got)
	}
	cfg := findMCPConfig(t, status, MCPConfigKindProjectMCPJSON)
	if !cfg.Exists || cfg.Wired || cfg.Error == "" {
		t.Fatalf("expected config error status, got %+v", cfg)
	}
	if len(status.Warnings) == 0 {
		t.Fatalf("expected warning for malformed config: %+v", status)
	}

	if _, err := EnsureFabrikMCPConfig("   "); err == nil {
		t.Fatal("expected error for empty repo path")
	}
}

func TestMCPEnsureTargetsEmptyMatchesDefault(t *testing.T) {
	env := newMCPTestEnv(t)
	status, err := EnsureFabrikMCPTargets(env.repo, nil)
	if err != nil {
		t.Fatalf("EnsureFabrikMCPTargets(nil): %v", err)
	}
	if !findMCPConfig(t, status, MCPConfigKindProjectMCPJSON).Wired {
		t.Fatalf("expected .mcp.json wired: %+v", status)
	}
	for _, kind := range []string{
		MCPConfigKindProjectOpenCode,
		MCPConfigKindProjectCursor,
		MCPConfigKindClaudeUser,
		MCPConfigKindCursorUser,
		MCPConfigKindOpenCodeUser,
	} {
		if findMCPConfig(t, status, kind).Exists {
			t.Fatalf("did not expect %s to be created on default ensure", kind)
		}
	}
}

func TestMCPEnsureTargetsOptInUserAndProjectCreationAndPreservation(t *testing.T) {
	env := newMCPTestEnv(t)
	bin := makeMCPTestBinary(t, env)
	t.Setenv("FABRIK_BIN", bin)

	// Pre-populate ~/.claude.json with unrelated keys and an existing MCP server.
	claudePath := filepath.Join(env.home, ".claude.json")
	writeMCPTestFile(t, claudePath, `{
  "numStartups": 12,
  "mcpServers": {
    "other": {"command": "node", "args": ["other.js"]}
  }
}`)

	// Missing user Cursor & OpenCode configs and missing project opencode.json
	// should all be created when explicitly requested.
	targets := []string{
		MCPConfigKindProjectOpenCode,
		MCPConfigKindClaudeUser,
		MCPConfigKindCursorUser,
		MCPConfigKindOpenCodeUser,
		MCPConfigKindClaudeUser, // duplicate kind should be idempotent
	}
	status, err := EnsureFabrikMCPTargets(env.repo, targets)
	if err != nil {
		t.Fatalf("EnsureFabrikMCPTargets: %v", err)
	}
	for _, kind := range []string{
		MCPConfigKindProjectOpenCode,
		MCPConfigKindClaudeUser,
		MCPConfigKindCursorUser,
		MCPConfigKindOpenCodeUser,
	} {
		cfg := findMCPConfig(t, status, kind)
		if !cfg.Exists || !cfg.Wired {
			t.Fatalf("expected %s created and wired, got %+v", kind, cfg)
		}
	}
	if !status.ProjectWired || !status.UserWired || !status.Wired || !status.Ready {
		t.Fatalf("unexpected wiring flags: %+v", status)
	}

	var claudeDoc map[string]any
	if err := json.Unmarshal(readMCPTestFile(t, claudePath), &claudeDoc); err != nil {
		t.Fatalf("parse ~/.claude.json: %v", err)
	}
	if _, ok := claudeDoc["numStartups"]; !ok {
		t.Fatalf("existing ~/.claude.json keys clobbered: %+v", claudeDoc)
	}
	servers := claudeDoc["mcpServers"].(map[string]any)
	if _, ok := servers["other"]; !ok {
		t.Fatalf("existing ~/.claude.json server clobbered: %+v", servers)
	}
	if _, ok := servers["fabrik"]; !ok {
		t.Fatalf("fabrik server missing in ~/.claude.json: %+v", servers)
	}

	// User-only targets work even when repoPath is empty.
	_ = newMCPTestEnv(t)
	stUserOnly, err := EnsureFabrikMCPTargets("", []string{MCPConfigKindCursorUser})
	if err != nil {
		t.Fatalf("EnsureFabrikMCPTargets user-only with empty repo: %v", err)
	}
	if !stUserOnly.UserWired || stUserOnly.ProjectWired {
		t.Fatalf("unexpected user-only status: %+v", stUserOnly)
	}
}

func TestMCPEnsureTargetsRejectsUnknownAndConflicts(t *testing.T) {
	env := newMCPTestEnv(t)
	// Unknown kind must fail before touching any file (even valid ones earlier in slice).
	if _, err := EnsureFabrikMCPTargets(env.repo, []string{MCPConfigKindProjectMCPJSON, "bogus_kind"}); err == nil {
		t.Fatal("expected error for unknown MCP target kind")
	}
	if _, err := os.Stat(filepath.Join(env.repo, ".mcp.json")); !os.IsNotExist(err) {
		t.Fatalf("unknown kind should not have written .mcp.json (err=%v)", err)
	}

	// Empty repo path rejected for project target.
	if _, err := EnsureFabrikMCPTargets("  ", []string{MCPConfigKindProjectMCPJSON}); err == nil {
		t.Fatal("expected error for project target with empty repo path")
	}

	// Conflicting `fabrik` entry in user config is left untouched and returns error.
	cursorPath := filepath.Join(env.home, ".cursor", "mcp.json")
	conflict := `{"mcpServers":{"fabrik":{"command":"other-cli","args":["serve"]}}}`
	writeMCPTestFile(t, cursorPath, conflict)
	if _, err := EnsureFabrikMCPTargets(env.repo, []string{MCPConfigKindCursorUser}); err == nil {
		t.Fatal("expected conflict error for non-fabrik entry in user cursor config")
	}
	if got := string(readMCPTestFile(t, cursorPath)); got != conflict {
		t.Fatalf("conflicting user config was modified: %s", got)
	}
}
