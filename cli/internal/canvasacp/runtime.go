package canvasacp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

const canvasRuntimeDirName = "canvas-runtime"

// FabrikMCPAgentEnv marks a `fabrik mcp` subprocess spawned by a canvas agent
// runtime. The MCP server refuses canvas_queue process when it is set, so agent
// builds run only through the desktop app's scheduler.
const FabrikMCPAgentEnv = "FABRIK_MCP_AGENT"

// CanvasPrimaryAgents lists the dedicated non-code primary agents available in Canvas Chat.
var CanvasPrimaryAgents = []string{
	"canvas",
	"discuss",
	"architect",
	"dispatch",
}

// CanvasSubagents lists the specialized non-code subagents available in Canvas Chat.
var CanvasSubagents = []string{
	"canvas-planner",
	"canvas-tasks",
	"canvas-fabrik",
	"canvas-writer",
	"canvas-context",
	"canvas-queue",
	"visualize",
}

// RuntimeProfile isolates a per-build subagent allowlist, fast model tier, and per-subagent models.
type RuntimeProfile struct {
	Agent               string
	AllowedSubagents    []string
	HasAllowedSubagents bool
	FastModel           string
	SubagentModels      map[string]string
}

func runtimeProfileFromHandle(h SessionHandle) RuntimeProfile {
	var models map[string]string
	if len(h.SubagentModels) > 0 {
		models = make(map[string]string, len(h.SubagentModels))
		for k, v := range h.SubagentModels {
			cleanKey := strings.ToLower(strings.TrimSpace(k))
			cleanVal := strings.TrimSpace(v)
			if cleanKey != "" && cleanVal != "" && agentdef.IsBuildSubagent(cleanKey) {
				models[cleanKey] = cleanVal
			}
		}
	}
	return RuntimeProfile{
		Agent:               strings.TrimSpace(h.Agent),
		AllowedSubagents:    append([]string(nil), h.AllowedSubagents...),
		HasAllowedSubagents: h.HasAllowedSubagents,
		FastModel:           strings.TrimSpace(h.FastModel),
		SubagentModels:      models,
	}
}

func normalizeProfileSubagents(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, raw := range in {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s != "" && agentdef.IsBuildSubagent(s) && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func profileKey(p RuntimeProfile) string {
	fm := strings.TrimSpace(p.FastModel)
	if !p.HasAllowedSubagents && fm == "" && len(p.SubagentModels) == 0 {
		return ""
	}
	subs := append([]string(nil), normalizeProfileSubagents(p.AllowedSubagents)...)
	sort.Strings(subs)
	modelPairs := make([]string, 0, len(p.SubagentModels))
	for k, v := range p.SubagentModels {
		ck := strings.ToLower(strings.TrimSpace(k))
		cv := strings.TrimSpace(v)
		if ck != "" && cv != "" {
			modelPairs = append(modelPairs, ck+"="+cv)
		}
	}
	sort.Strings(modelPairs)
	sum := sha256.Sum256([]byte(strings.Join(subs, ",") + "\x00" + fm + "\x00" + strings.Join(modelPairs, ",")))
	return hex.EncodeToString(sum[:6])
}

func resolveAllowedBuildSubagents(profile RuntimeProfile) []string {
	if profile.HasAllowedSubagents {
		return normalizeProfileSubagents(profile.AllowedSubagents)
	}
	return append([]string(nil), agentdef.DefaultBuildSubagents...)
}

func filterScoutSubagents(subagents []string) []string {
	var out []string
	for _, s := range subagents {
		if s == "explore" || s == "researcher" {
			out = append(out, s)
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}

// MaterializeRuntime writes isolated canvas agent configs under
// ~/.fabrik/canvas-runtime (FABRIK_CANVAS_DIR honored). Returns the config
// root for the provider and a cleanup func (noop for the persistent layout).
func MaterializeRuntime(ctx context.Context, provider Provider, boardID, repoPath string) (dir string, cleanup func(), err error) {
	return MaterializeRuntimeWithProfile(ctx, provider, boardID, repoPath, RuntimeProfile{})
}

// MaterializeRuntimeWithProfile writes isolated canvas + build orchestration configs
// under ~/.fabrik/canvas-runtime (or a profile subdirectory when a custom
// subagent allowlist or fast model is active).
func MaterializeRuntimeWithProfile(ctx context.Context, provider Provider, boardID, repoPath string, profile RuntimeProfile) (dir string, cleanup func(), err error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return "", nil, fmt.Errorf("fabrik: board id is required")
	}
	base, err := store.CanvasDir()
	if err != nil {
		return "", nil, err
	}
	root := filepath.Join(base, canvasRuntimeDirName)
	key := profileKey(profile)
	switch provider {
	case ProviderOpenCode:
		dir = filepath.Join(root, "opencode")
		if key != "" {
			dir = filepath.Join(root, "opencode-profiles", key)
		}
		if err := writeOpenCodeCanvasRuntime(dir, boardID, repoPath, profile); err != nil {
			return "", nil, err
		}
	case ProviderCursor:
		dir = filepath.Join(root, "cursor-plugin")
		if key != "" {
			dir = filepath.Join(root, "cursor-profiles", key)
		}
		if err := os.MkdirAll(filepath.Join(root, "cursor-workspace"), 0o755); err != nil {
			return "", nil, err
		}
		if err := writeCursorCanvasRuntime(dir, repoPath, profile); err != nil {
			return "", nil, err
		}
	case ProviderAntigravity:
		dir = filepath.Join(root, "antigravity")
		if key != "" {
			dir = filepath.Join(root, "antigravity-profiles", key)
		}
		if err := os.MkdirAll(filepath.Join(root, "antigravity-workspace"), 0o755); err != nil {
			return "", nil, err
		}
		if err := writeAntigravityCanvasRuntime(dir, repoPath, profile); err != nil {
			return "", nil, err
		}
	case ProviderClaude:
		dir = filepath.Join(root, "claude")
		if key != "" {
			dir = filepath.Join(root, "claude-profiles", key)
		}
		if err := os.MkdirAll(filepath.Join(root, "claude-workspace"), 0o755); err != nil {
			return "", nil, err
		}
		if err := writeClaudeCanvasRuntime(dir, repoPath, profile); err != nil {
			return "", nil, err
		}
	default:
		return "", nil, fmt.Errorf("fabrik: canvas runtime unsupported provider %q", provider)
	}
	return dir, func() {}, nil
}

func fabrikBinBaseName() string {
	if runtime.GOOS == "windows" {
		return "fabrik.exe"
	}
	return "fabrik"
}

func customFabrikCLIConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(home, ".fabrik", "gui-cli.json"))
	if err != nil {
		return ""
	}
	var cfg struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.Path)
}

func managedFabrikCLIBinPath(base string) string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".fabrik", "bin", base)
}

func orderedFabrikMCPCandidates(repoPath string) []string {
	base := fabrikBinBaseName()
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	if bin := os.Getenv("FABRIK_BIN"); bin != "" {
		add(bin)
	}
	if custom := customFabrikCLIConfigPath(); custom != "" {
		add(custom)
	}
	repoPath = strings.TrimSpace(repoPath)
	if repoPath != "" {
		add(filepath.Join(repoPath, "cli", base))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		add(filepath.Join(exeDir, base))
		add(filepath.Join(exeDir, "..", "cli", base))
	}
	if wd, err := os.Getwd(); err == nil {
		for i := 0; i < 5; i++ {
			add(filepath.Join(wd, "cli", base))
			add(filepath.Join(wd, "..", "cli", base))
			parent := filepath.Dir(wd)
			if parent == wd {
				break
			}
			wd = parent
		}
	}
	if managed := managedFabrikCLIBinPath(base); managed != "" {
		add(managed)
	}
	if p, err := (exec.OSRunner{}).LookPath("fabrik"); err == nil {
		add(p)
	}
	return out
}

// resolveFabrikMCPBin picks the fabrik CLI used to spawn the Fabrik MCP server.
func resolveFabrikMCPBin(repoPath string) string {
	for _, p := range orderedFabrikMCPCandidates(repoPath) {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "fabrik"
}

func fabrikMCPEntry(repoPath string) map[string]any {
	bin := resolveFabrikMCPBin(repoPath)
	mcpEnv := map[string]string{"FABRIK_MCP_TOOLS": "all", FabrikMCPAgentEnv: "1"}
	if canvasDir, err := store.CanvasDir(); err == nil && strings.TrimSpace(canvasDir) != "" {
		mcpEnv["FABRIK_CANVAS_DIR"] = canvasDir
	}
	return map[string]any{
		"type":        "local",
		"command":     []string{bin, "mcp"},
		"enabled":     true,
		"environment": mcpEnv,
	}
}

func writeFileIfChanged(path string, data []byte, perm os.FileMode) error {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	return os.WriteFile(path, data, perm)
}

func runtimeEnv(provider Provider, dir string) []string {
	env := []string{"FABRIK_MCP_TOOLS=all", FabrikMCPAgentEnv + "=1"}
	if canvasDir, err := store.CanvasDir(); err == nil {
		env = append(env, "FABRIK_CANVAS_DIR="+canvasDir)
	} else if canvasDir := strings.TrimSpace(os.Getenv("FABRIK_CANVAS_DIR")); canvasDir != "" {
		env = append(env, "FABRIK_CANVAS_DIR="+canvasDir)
	}
	if provider == ProviderOpenCode {
		cfg := filepath.Join(dir, "opencode.json")
		env = append(env, "OPENCODE_CONFIG="+cfg)
		if override, err := openCodeConfigOverrideContent(dir); err == nil && len(override) > 0 {
			env = append(env, "OPENCODE_CONFIG_CONTENT="+string(override))
		}
	}
	return env
}

func writeCursorCanvasRuntime(dir, repoPath string, profile RuntimeProfile) error {
	agentsDir := filepath.Join(dir, "agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		return err
	}
	pluginDir := filepath.Join(dir, ".cursor-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		return err
	}
	if err := writeFileIfChanged(filepath.Join(pluginDir, "plugin.json"), []byte(cursorCanvasPluginJSON()), 0o644); err != nil {
		return err
	}
	if err := writeFileIfChanged(filepath.Join(dir, "mcp.json"), []byte(cursorCanvasMCPJSON(repoPath)), 0o644); err != nil {
		return err
	}
	for _, spec := range openCodeCanvasAgentSpecs("default", profile) {
		body, err := tmpl.Read(spec.template)
		if err != nil {
			return err
		}
		readonly := spec.name != "queue-build" && spec.name != "queue-verify"
		content := cursorCanvasAgentFile(spec.name, spec.desc, body, readonly)
		if err := writeFileIfChanged(filepath.Join(agentsDir, spec.name+".md"), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return writeCursorBuildAgents(agentsDir, profile)
}

func writeCursorBuildAgents(agentsDir string, profile RuntimeProfile) error {
	for _, primary := range []string{agentdef.BuildOrchestratorOrchestrator, agentdef.BuildOrchestratorBuild} {
		d, err := agentdef.Load(primary)
		if err != nil {
			return err
		}
		if err := writeFileIfChanged(filepath.Join(agentsDir, primary+".md"), []byte(d.Cursor()), 0o644); err != nil {
			return err
		}
	}
	enabled := map[string]bool{}
	for _, name := range resolveAllowedBuildSubagents(profile) {
		enabled[name] = true
	}
	for _, name := range agentdef.BuildSubagents {
		target := filepath.Join(agentsDir, name+".md")
		if !enabled[name] {
			_ = os.Remove(target)
			continue
		}
		d, err := agentdef.Load(name)
		if err != nil {
			return err
		}
		rendered := d.CursorWithModel(profile.SubagentModels[name], profile.FastModel)
		if err := writeFileIfChanged(target, []byte(rendered), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func cursorCanvasPluginJSON() string {
	return `{
  "name": "fabrik-canvas",
  "displayName": "Fabrik Canvas",
  "version": "0.0.1",
  "description": "Isolated thinking-canvas agents and Fabrik MCP."
}
`
}

func cursorCanvasMCPJSON(repoPath string) string {
	bin := resolveFabrikMCPBin(repoPath)
	doc := map[string]any{
		"mcpServers": map[string]any{
			"fabrik": map[string]any{
				"command": bin,
				"args":    []string{"mcp"},
				"env": map[string]string{
					"FABRIK_MCP_TOOLS": "all",
					FabrikMCPAgentEnv:  "1",
				},
			},
		},
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return `{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp"],"env":{"FABRIK_MCP_TOOLS":"all","FABRIK_MCP_AGENT":"1"}}}}`
	}
	return string(raw) + "\n"
}

func cursorCanvasAgentFile(name, desc, body string, readonly bool) string {
	if strings.TrimSpace(desc) == "" {
		desc = "Fabrik canvas agent " + name
	}
	ro := ""
	if readonly {
		ro = "readonly: true\n"
	}
	return fmt.Sprintf("---\nname: %s\ndescription: %s\nmodel: inherit\n%s---\n\n%s", name, desc, ro, body)
}
