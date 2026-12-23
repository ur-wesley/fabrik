package t3engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// MCP config kinds reported by InspectFabrikMCPWiring.
const (
	MCPConfigKindProjectMCPJSON  = "project_mcp_json"
	MCPConfigKindProjectOpenCode = "project_opencode_json"
	MCPConfigKindProjectCursor   = "project_cursor_mcp_json"
	MCPConfigKindClaudeUser      = "claude_user"
	MCPConfigKindCursorUser      = "cursor_user"
	MCPConfigKindOpenCodeUser    = "opencode_user"
)

// MCPConfigStatus describes one inspected MCP config file.
type MCPConfigStatus struct {
	Kind   string `json:"kind"`
	Scope  string `json:"scope"` // "project" | "user"
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Wired  bool   `json:"wired"`
	Error  string `json:"error,omitempty"`
}

// MCPWiringStatus is the result of inspecting or ensuring Fabrik's MCP wiring
// for one repository.
type MCPWiringStatus struct {
	RepoPath      string            `json:"repo_path"`
	BinaryFound   bool              `json:"binary_found"`
	BinaryPath    string            `json:"binary_path,omitempty"`
	BinaryCommand string            `json:"binary_command,omitempty"`
	BinarySource  string            `json:"binary_source,omitempty"`
	ProjectWired  bool              `json:"project_wired"`
	UserWired     bool              `json:"user_wired"`
	Wired         bool              `json:"wired"`
	Ready         bool              `json:"ready"`
	Configs       []MCPConfigStatus `json:"configs"`
	Warnings      []string          `json:"warnings,omitempty"`
}

// T3MCPReport combines local file MCP wiring status with live T3 engine MCP
// discovery and startup failure state.
type T3MCPReport struct {
	MCPWiringStatus
	EngineReachable    bool                `json:"engine_reachable"`
	FabrikDetectedByT3 bool                `json:"fabrik_detected_by_t3"`
	AgentServers       []AgentMcpServer    `json:"agent_servers"`
	GatewayEnabled     bool                `json:"gateway_enabled"`
	GatewayServers     []McpGatewayServer  `json:"gateway_servers"`
	StartupFailures    []McpStartupFailure `json:"startup_failures"`
}

type mcpConfigTarget struct {
	Kind   string
	Scope  string
	Path   string
	Format string // "mcpServers" | "opencode"
}

type mcpBinaryResolution struct {
	Found   bool
	Path    string
	Command string
	Source  string
}

func mcpHomeDir() string {
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return strings.TrimSpace(home)
	}
	if home := strings.TrimSpace(os.Getenv("HOME")); home != "" {
		return home
	}
	if home := strings.TrimSpace(os.Getenv("USERPROFILE")); home != "" {
		return home
	}
	return ""
}

func mcpFabrikBinaryName() string {
	if runtime.GOOS == "windows" {
		return "fabrik.exe"
	}
	return "fabrik"
}

func mcpIsFabrikBinaryName(name string) bool {
	base := strings.ToLower(strings.TrimSpace(name))
	return base == "fabrik" || base == "fabrik.exe" || base == "fabrik.cmd"
}

func mcpIsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func mcpAbs(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// mcpResolveFabrikBinary mirrors Fabrik's mcpconfig commandPath order: PATH,
// FABRIK_BIN, ~/.fabrik/bin, the running fabrik executable, then bare "fabrik".
func mcpResolveFabrikBinary() mcpBinaryResolution {
	if resolved, err := exec.LookPath("fabrik"); err == nil && strings.TrimSpace(resolved) != "" {
		return mcpBinaryResolution{
			Found:   true,
			Path:    resolved,
			Command: "fabrik",
			Source:  "path",
		}
	}
	if bin := strings.TrimSpace(os.Getenv("FABRIK_BIN")); bin != "" && mcpIsFile(bin) {
		abs := mcpAbs(bin)
		return mcpBinaryResolution{Found: true, Path: abs, Command: abs, Source: "env"}
	}
	if home := mcpHomeDir(); home != "" {
		bin := filepath.Join(home, ".fabrik", "bin", mcpFabrikBinaryName())
		if mcpIsFile(bin) {
			abs := mcpAbs(bin)
			return mcpBinaryResolution{Found: true, Path: abs, Command: abs, Source: "home"}
		}
	}
	if exe, err := os.Executable(); err == nil {
		if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
			exe = resolved
		}
		if mcpIsFabrikBinaryName(filepath.Base(exe)) && !strings.Contains(exe, "go-build") {
			abs := mcpAbs(exe)
			return mcpBinaryResolution{Found: true, Path: abs, Command: abs, Source: "executable"}
		}
	}
	return mcpBinaryResolution{Found: false, Command: "fabrik", Source: "fallback"}
}

func mcpConfigTargets(repoPath, home string) []mcpConfigTarget {
	targets := make([]mcpConfigTarget, 0, 6)
	if repoPath != "" {
		targets = append(targets,
			mcpConfigTarget{
				Kind:   MCPConfigKindProjectMCPJSON,
				Scope:  "project",
				Path:   filepath.Join(repoPath, ".mcp.json"),
				Format: "mcpServers",
			},
			mcpConfigTarget{
				Kind:   MCPConfigKindProjectOpenCode,
				Scope:  "project",
				Path:   filepath.Join(repoPath, "opencode.json"),
				Format: "opencode",
			},
			mcpConfigTarget{
				Kind:   MCPConfigKindProjectCursor,
				Scope:  "project",
				Path:   filepath.Join(repoPath, ".cursor", "mcp.json"),
				Format: "mcpServers",
			},
		)
	}
	if home != "" {
		targets = append(targets,
			mcpConfigTarget{
				Kind:   MCPConfigKindClaudeUser,
				Scope:  "user",
				Path:   filepath.Join(home, ".claude.json"),
				Format: "mcpServers",
			},
			mcpConfigTarget{
				Kind:   MCPConfigKindCursorUser,
				Scope:  "user",
				Path:   filepath.Join(home, ".cursor", "mcp.json"),
				Format: "mcpServers",
			},
			mcpConfigTarget{
				Kind:   MCPConfigKindOpenCodeUser,
				Scope:  "user",
				Path:   filepath.Join(home, ".config", "opencode", "opencode.json"),
				Format: "opencode",
			},
		)
	}
	return targets
}

// mcpReadJSONObject reads a JSON object config. Missing files report
// exists=false without an error; malformed JSON reports exists=true and err.
func mcpReadJSONObject(path string) (map[string]any, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return map[string]any{}, true, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return nil, true, fmt.Errorf("invalid JSON: %w", err)
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, true, nil
}

func mcpStringSlice(v any) []string {
	switch typed := v.(type) {
	case []string:
		return append([]string(nil), typed...)
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		return []string{typed}
	default:
		return nil
	}
}

func mcpIsFabrikCommand(cmd string) bool {
	clean := strings.Trim(strings.TrimSpace(cmd), `"'`)
	clean = strings.ReplaceAll(clean, `\`, "/")
	if i := strings.LastIndex(clean, "/"); i >= 0 {
		clean = clean[i+1:]
	}
	base := strings.ToLower(clean)
	for _, ext := range []string{".exe", ".cmd", ".bat", ".ps1"} {
		base = strings.TrimSuffix(base, ext)
	}
	return base == "fabrik"
}

func mcpArgsRequestMCP(args []string) bool {
	for _, arg := range args {
		if strings.EqualFold(strings.TrimSpace(arg), "mcp") {
			return true
		}
	}
	return false
}

// mcpEntryLaunchesFabrikMCP reports whether one MCP server entry invokes
// `fabrik mcp` (stdio command shape from Claude/Cursor or OpenCode local
// command array shape).
func mcpEntryLaunchesFabrikMCP(entry any) bool {
	obj, ok := entry.(map[string]any)
	if !ok {
		return false
	}
	if enabled, ok := obj["enabled"].(bool); ok && !enabled {
		return false
	}
	switch cmd := obj["command"].(type) {
	case string:
		if !mcpIsFabrikCommand(cmd) {
			return false
		}
		return mcpArgsRequestMCP(mcpStringSlice(obj["args"]))
	case []any:
		parts := mcpStringSlice(cmd)
		if len(parts) == 0 || !mcpIsFabrikCommand(parts[0]) {
			return false
		}
		return mcpArgsRequestMCP(parts[1:])
	case []string:
		if len(cmd) == 0 || !mcpIsFabrikCommand(cmd[0]) {
			return false
		}
		return mcpArgsRequestMCP(cmd[1:])
	default:
		return false
	}
}

func mcpEntriesWired(entries any) bool {
	servers, ok := entries.(map[string]any)
	if !ok {
		return false
	}
	for _, entry := range servers {
		if mcpEntryLaunchesFabrikMCP(entry) {
			return true
		}
	}
	return false
}

func mcpConfigWired(root map[string]any, format string) bool {
	if root == nil {
		return false
	}
	key := "mcpServers"
	if format == "opencode" {
		key = "mcp"
	}
	return mcpEntriesWired(root[key])
}

func mcpInspectTarget(target mcpConfigTarget) MCPConfigStatus {
	st := MCPConfigStatus{
		Kind:  target.Kind,
		Scope: target.Scope,
		Path:  target.Path,
	}
	if strings.TrimSpace(target.Path) == "" {
		st.Error = "config path unavailable"
		return st
	}
	root, exists, err := mcpReadJSONObject(target.Path)
	st.Exists = exists
	if err != nil {
		st.Error = err.Error()
		return st
	}
	if !exists {
		return st
	}
	st.Wired = mcpConfigWired(root, target.Format)
	return st
}

// InspectFabrikMCPWiring checks whether the fabrik binary is discoverable and
// whether the project/user MCP configs expose `fabrik mcp`. It never writes.
func InspectFabrikMCPWiring(repoPath string) MCPWiringStatus {
	repo := strings.TrimSpace(repoPath)
	home := mcpHomeDir()
	bin := mcpResolveFabrikBinary()
	targets := mcpConfigTargets(repo, home)

	status := MCPWiringStatus{
		RepoPath:      repo,
		BinaryFound:   bin.Found,
		BinaryPath:    bin.Path,
		BinaryCommand: bin.Command,
		BinarySource:  bin.Source,
		Configs:       make([]MCPConfigStatus, 0, len(targets)),
	}
	for _, target := range targets {
		cfg := mcpInspectTarget(target)
		status.Configs = append(status.Configs, cfg)
		if cfg.Wired {
			if target.Scope == "project" {
				status.ProjectWired = true
			} else {
				status.UserWired = true
			}
		}
		if cfg.Error != "" {
			status.Warnings = append(status.Warnings, cfg.Path+": "+cfg.Error)
		}
	}
	status.Wired = status.ProjectWired || status.UserWired
	status.Ready = status.BinaryFound && status.Wired
	return status
}

// mcpWriteJSONAtomic writes doc as indented JSON through a temp file in the
// same directory and renames it over path.
func mcpWriteJSONAtomic(path string, doc any, perm os.FileMode) error {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".t3-mcp-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// mcpEnsureTargetWired additively wires `fabrik mcp` into one target config.
// Existing servers and unrelated keys are preserved; an existing wired entry
// is a no-op; a conflicting `fabrik` entry is left untouched and reported as
// an error. When create is false a missing file is not created.
func mcpEnsureTargetWired(target mcpConfigTarget, command string, create bool) error {
	root, exists, err := mcpReadJSONObject(target.Path)
	if err != nil {
		return fmt.Errorf("%s: %w", target.Path, err)
	}
	if !exists {
		if !create {
			return nil
		}
		root = map[string]any{}
	}
	if root == nil {
		root = map[string]any{}
	}
	if mcpConfigWired(root, target.Format) {
		return nil
	}
	key := "mcpServers"
	if target.Format == "opencode" {
		key = "mcp"
	}
	entries, ok := root[key].(map[string]any)
	if !ok {
		if existing, present := root[key]; present && existing != nil {
			return fmt.Errorf("%s: %q is not a JSON object; refusing to overwrite", target.Path, key)
		}
		entries = map[string]any{}
	}
	for name := range entries {
		if strings.EqualFold(strings.TrimSpace(name), "fabrik") {
			return fmt.Errorf(
				"%s: existing MCP entry %q does not launch `fabrik mcp`; refusing to overwrite",
				target.Path, name,
			)
		}
	}
	if target.Format == "opencode" {
		entries["fabrik"] = map[string]any{
			"type":    "local",
			"command": []any{command, "mcp"},
			"enabled": true,
		}
	} else {
		entries["fabrik"] = map[string]any{
			"command": command,
			"args":    []any{"mcp"},
		}
	}
	root[key] = entries
	if err := mcpWriteJSONAtomic(target.Path, root, 0o644); err != nil {
		return fmt.Errorf("%s: %w", target.Path, err)
	}
	return nil
}

// EnsureFabrikMCPConfig additively wires `fabrik mcp` into the repository's
// .mcp.json (creating it when missing) and into existing project opencode.json
// / .cursor/mcp.json files. User-level configs are inspect-only so unrelated
// host state is never rewritten. It is idempotent and never clobbers existing
// entries.
func EnsureFabrikMCPConfig(repoPath string) (MCPWiringStatus, error) {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return MCPWiringStatus{}, errors.New("t3engine: repo path is required")
	}
	bin := mcpResolveFabrikBinary()
	command := strings.TrimSpace(bin.Command)
	if command == "" {
		command = "fabrik"
	}
	home := mcpHomeDir()
	for _, target := range mcpConfigTargets(repo, home) {
		if target.Scope != "project" {
			continue
		}
		create := target.Kind == MCPConfigKindProjectMCPJSON
		if err := mcpEnsureTargetWired(target, command, create); err != nil {
			return InspectFabrikMCPWiring(repo), err
		}
	}
	return InspectFabrikMCPWiring(repo), nil
}

func isValidMCPTargetKind(kind string) (isProject bool, ok bool) {
	switch kind {
	case MCPConfigKindProjectMCPJSON, MCPConfigKindProjectOpenCode, MCPConfigKindProjectCursor:
		return true, true
	case MCPConfigKindClaudeUser, MCPConfigKindCursorUser, MCPConfigKindOpenCodeUser:
		return false, true
	default:
		return false, false
	}
}

// EnsureFabrikMCPTargets additively wires `fabrik mcp` into the requested MCP
// config targets. When targetKinds is empty, it behaves identically to
// EnsureFabrikMCPConfig. When non-empty, each selected target (project or
// opt-in user) is wired and created if missing, preserving all existing entries.
func EnsureFabrikMCPTargets(repoPath string, targetKinds []string) (MCPWiringStatus, error) {
	if len(targetKinds) == 0 {
		return EnsureFabrikMCPConfig(repoPath)
	}
	repo := strings.TrimSpace(repoPath)
	unique := make([]string, 0, len(targetKinds))
	seen := make(map[string]bool, len(targetKinds))
	for _, raw := range targetKinds {
		kind := strings.TrimSpace(raw)
		isProject, ok := isValidMCPTargetKind(kind)
		if !ok {
			return InspectFabrikMCPWiring(repo), fmt.Errorf("t3engine: unknown MCP target kind %q", raw)
		}
		if isProject && repo == "" {
			return MCPWiringStatus{}, errors.New("t3engine: repo path is required for project MCP target")
		}
		if !seen[kind] {
			seen[kind] = true
			unique = append(unique, kind)
		}
	}

	home := mcpHomeDir()
	byKind := make(map[string]mcpConfigTarget, 6)
	for _, target := range mcpConfigTargets(repo, home) {
		byKind[target.Kind] = target
	}
	for _, kind := range unique {
		if _, ok := byKind[kind]; !ok {
			return InspectFabrikMCPWiring(repo), fmt.Errorf("t3engine: config path unavailable for MCP target %q", kind)
		}
	}

	bin := mcpResolveFabrikBinary()
	command := strings.TrimSpace(bin.Command)
	if command == "" {
		command = "fabrik"
	}
	for _, kind := range unique {
		if err := mcpEnsureTargetWired(byKind[kind], command, true); err != nil {
			return InspectFabrikMCPWiring(repo), err
		}
	}
	return InspectFabrikMCPWiring(repo), nil
}
