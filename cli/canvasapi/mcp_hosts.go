package canvasapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/dshpatch"
	"github.com/ur-wesley/fabrik/cli/internal/mcpconfig"
)

// MCPHostRegistration reports whether the local `fabrik mcp` stdio server is
// registered in a supported IDE or agent harness configuration file.
type MCPHostRegistration struct {
	App        string `json:"app"`
	Label      string `json:"label"`
	ConfigPath string `json:"config_path"`
	Registered bool   `json:"registered"`
	Command    string `json:"command,omitempty"`
	Scope      string `json:"scope"`
	Error      string `json:"error,omitempty"`
}

// CanvasGetMCPHostStatus inspects all supported IDEs and harnesses to report
// whether `fabrik` MCP registration is present for each host.
func CanvasGetMCPHostStatus(repoPath string) ([]MCPHostRegistration, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	cleanRepo := cleanOptionalRepoPath(repoPath)

	out := make([]MCPHostRegistration, 0, len(apps.All))
	for _, app := range apps.All {
		switch app {
		case apps.Cursor:
			out = append(out, inspectCursorRegistration(home, cleanRepo))
		case apps.OpenCode:
			out = append(out, inspectOpenCodeRegistration(cleanRepo))
		case apps.Pi:
			out = append(out, inspectJSONHostRegistration(app, "global", mcpconfig.PiMCPConfigPath(home), "mcpServers"))
		case apps.Antigravity:
			path := filepath.Join(home, ".gemini", "antigravity", "mcp.json")
			out = append(out, inspectJSONHostRegistration(app, "global", path, "mcpServers"))
		case apps.Gemini:
			path := filepath.Join(home, ".gemini", "settings.json")
			out = append(out, inspectJSONHostRegistration(app, "global", path, "mcpServers"))
		case apps.DeepSeek:
			out = append(out, inspectDeepSeekRegistration())
		}
	}
	return out, nil
}

// CanvasRegisterFabrikMCP writes the `fabrik mcp` server configuration into
// the selected IDE/harness config files via mcpconfig.Register and returns the
// updated registration status list.
func CanvasRegisterFabrikMCP(selectedApps []string, repoPath string) ([]MCPHostRegistration, error) {
	if len(selectedApps) == 0 {
		return nil, errors.New("select at least one IDE or harness to register")
	}
	normalized, err := apps.Normalize(selectedApps)
	if err != nil {
		return nil, err
	}
	if len(normalized) == 0 {
		return nil, errors.New("select at least one IDE or harness to register")
	}
	cleanRepo := cleanOptionalRepoPath(repoPath)
	if slices.Contains(normalized, apps.OpenCode) && cleanRepo == "" {
		return nil, errors.New("OpenCode registration requires an active repository path")
	}
	if err := mcpconfig.Register(normalized, cleanRepo); err != nil {
		return nil, err
	}
	return CanvasGetMCPHostStatus(cleanRepo)
}

func cleanOptionalRepoPath(repoPath string) string {
	trimmed := strings.TrimSpace(repoPath)
	if trimmed == "" {
		return ""
	}
	return filepath.Clean(trimmed)
}

func inspectCursorRegistration(home, repoPath string) MCPHostRegistration {
	globalPath := filepath.Join(home, ".cursor", "mcp.json")
	global := inspectJSONHostRegistration(apps.Cursor, "global", globalPath, "mcpServers")
	if repoPath == "" {
		return global
	}
	global.Scope = "global + repo"
	repoPathCfg := filepath.Join(repoPath, ".cursor", "mcp.json")
	repoStatus := inspectJSONHostRegistration(apps.Cursor, "global + repo", repoPathCfg, "mcpServers")
	if repoStatus.Registered {
		return repoStatus
	}
	if global.Registered {
		return global
	}
	if global.Error != "" {
		return global
	}
	return repoStatus
}

func inspectOpenCodeRegistration(repoPath string) MCPHostRegistration {
	if repoPath == "" {
		return MCPHostRegistration{
			App:        apps.OpenCode,
			Label:      apps.DisplayName(apps.OpenCode),
			ConfigPath: "opencode.json",
			Scope:      "repo",
			Error:      "Select a repository to inspect or register opencode.json",
		}
	}
	path := filepath.Join(repoPath, "opencode.json")
	return inspectJSONHostRegistration(apps.OpenCode, "repo", path, "mcp")
}

func inspectJSONHostRegistration(app, scope, path, rootKey string) MCPHostRegistration {
	status := MCPHostRegistration{
		App:        app,
		Label:      apps.DisplayName(app),
		ConfigPath: path,
		Scope:      scope,
	}
	cleanPath := filepath.Clean(path)
	//nolint:gosec // G304: path is computed from fixed known user home / repo config locations
	raw, err := os.ReadFile(cleanPath)
	if err != nil {
		if os.IsNotExist(err) {
			return status
		}
		status.Error = err.Error()
		return status
	}
	if strings.TrimSpace(string(raw)) == "" {
		return status
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		status.Error = fmt.Sprintf("invalid JSON: %v", err)
		return status
	}
	servers, ok := doc[rootKey].(map[string]any)
	if !ok || servers == nil {
		return status
	}
	entryRaw, exists := findCaseInsensitiveEntry(servers, "fabrik")
	if !exists {
		return status
	}
	status.Registered = true
	status.Command = extractMCPCommand(entryRaw)
	return status
}

func inspectDeepSeekRegistration() MCPHostRegistration {
	status := MCPHostRegistration{
		App:   apps.DeepSeek,
		Label: apps.DisplayName(apps.DeepSeek),
		Scope: "global",
	}
	home, err := dshpatch.Home()
	if err != nil {
		status.Error = err.Error()
		return status
	}
	status.ConfigPath = filepath.Join(home, "profiles", "*", "cordis.patch.yml")
	profiles, err := dshpatch.Profiles(home)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	if len(profiles) == 0 {
		return status
	}
	status.ConfigPath = filepath.Join(profiles[0], "cordis.patch.yml")
	for _, dir := range profiles {
		patchPath := filepath.Join(dir, "cordis.patch.yml")
		//nolint:gosec // G304: patchPath comes from dshpatch.Profiles under user's DSH home
		raw, rerr := os.ReadFile(filepath.Clean(patchPath))
		if rerr != nil {
			continue
		}
		text := string(raw)
		if strings.Contains(text, "id: mcp-fabrik") {
			status.Registered = true
			status.ConfigPath = patchPath
			status.Command = extractYAMLCommand(text)
			return status
		}
	}
	return status
}

func findCaseInsensitiveEntry(m map[string]any, target string) (any, bool) {
	if v, ok := m[target]; ok {
		return v, true
	}
	for k, v := range m {
		if strings.EqualFold(strings.TrimSpace(k), target) {
			return v, true
		}
	}
	return nil, false
}

func extractMCPCommand(entry any) string {
	obj, ok := entry.(map[string]any)
	if !ok || obj == nil {
		return ""
	}
	switch cmd := obj["command"].(type) {
	case string:
		return strings.TrimSpace(cmd)
	case []any:
		parts := make([]string, 0, len(cmd))
		for _, item := range cmd {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, strings.TrimSpace(s))
			}
		}
		return strings.Join(parts, " ")
	default:
		return ""
	}
}

func extractYAMLCommand(content string) string {
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "command:") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, "command:"))
			return strings.Trim(val, `"'`)
		}
	}
	return ""
}
