package mcpconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/dshpatch"
	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

func fabrikEntry() map[string]any {
	return map[string]any{
		"command": "fabrik",
		"args":    []any{"mcp"},
	}
}

// fabrikOpenCodeEntry is the OpenCode mcp.fabrik shape per
// https://opencode.ai/docs/mcp-servers/ (local server: type local,
// command array, enabled flag). Cursor/Pi/Antigravity/Gemini CLI keep the
// mcpServers shape (command string + args) via fabrikEntry. DeepSeek Harness
// uses its own Cordis patch row (deepSeekMCPEntry).
func fabrikOpenCodeEntry() map[string]any {
	return map[string]any{
		"type":    "local",
		"command": []any{"fabrik", "mcp"},
		"enabled": true,
	}
}

func Register(selected []string, repoRoot string) error {
	for _, app := range selected {
		switch app {
		case apps.Cursor:
			if err := registerCursor(repoRoot); err != nil {
				return err
			}
		case apps.OpenCode:
			if err := registerOpenCode(repoRoot); err != nil {
				return err
			}
		case apps.Pi:
			if err := registerPi(); err != nil {
				return err
			}
		case apps.Antigravity:
			if err := registerAntigravity(); err != nil {
				return err
			}
		case apps.Gemini:
			if err := registerGemini(); err != nil {
				return err
			}
		case apps.DeepSeek:
			if err := registerDeepSeek(repoRoot); err != nil {
				return err
			}
		}
	}
	return nil
}

func registerCursor(repoRoot string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if err := patchCursorMCP(filepath.Join(home, ".cursor", "mcp.json")); err != nil {
		return err
	}
	if repoRoot != "" {
		return patchCursorMCP(filepath.Join(repoRoot, ".cursor", "mcp.json"))
	}
	return nil
}

func patchCursorMCP(path string) error {
	root, err := readJSONObject(path)
	if err != nil {
		if os.IsNotExist(err) {
			root = map[string]any{}
		} else {
			return err
		}
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	removeLegacyMCP(servers)
	servers["fabrik"] = fabrikEntry()
	root["mcpServers"] = servers
	return writeJSON(path, root)
}

func registerOpenCode(repoRoot string) error {
	path := filepath.Join(repoRoot, "opencode.json")
	root, err := readJSONObject(path)
	if err != nil {
		if os.IsNotExist(err) {
			root = map[string]any{}
		} else {
			return err
		}
	}
	mcp, _ := root["mcp"].(map[string]any)
	if mcp == nil {
		mcp = map[string]any{}
	}
	removeLegacyMCP(mcp)
	mcp["fabrik"] = fabrikOpenCodeEntry()
	root["mcp"] = mcp
	return writeJSON(path, root)
}

func registerPi() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return patchCursorMCP(PiMCPConfigPath(home))
}

// PiMCPConfigPath is where Pi reads global MCP servers (same as registerPi).
func PiMCPConfigPath(home string) string {
	return filepath.Join(home, ".pi", "agent", "mcp.json")
}

func registerAntigravity() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return patchCursorMCP(filepath.Join(home, ".gemini", "antigravity", "mcp.json"))
}

func registerGemini() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return patchCursorMCP(filepath.Join(home, ".gemini", "settings.json"))
}

// deepSeekMCPBlock is the managed Cordis patch that mounts dsh-mcp-client
// with the Fabrik stdio server. DeepSeek Harness has no project-level MCP
// file: servers live in each profile's ~/.dsh/profiles/<profile>/cordis.patch.yml.
// The row must sit inside an "- insert:" list; a bare "- id: mcp-fabrik"
// entry only targets an existing row and is skipped with a warning.
func deepSeekMCPBlock(repoRoot string) string {
	row := `    - id: mcp-fabrik
      name: '@deepseek-ai/dsh-mcp-client'
      config:
        serverName: fabrik
        transport: stdio
        command: fabrik
        args: ['mcp']`
	if repoRoot != "" {
		row += "\n        cwd: '" + strings.ReplaceAll(repoRoot, "'", "''") + "'"
	}
	return "- insert:\n" + row
}

// registerDeepSeek patches every installed DSH profile. A missing profiles
// directory means DeepSeek Harness is not installed; that is not an error.
func registerDeepSeek(repoRoot string) error {
	home, err := dshpatch.Home()
	if err != nil {
		return err
	}
	profiles, err := dshpatch.Profiles(home)
	if err != nil {
		return err
	}
	for _, dir := range profiles {
		if err := patchDeepSeekProfile(filepath.Join(dir, "cordis.patch.yml"), repoRoot); err != nil {
			return err
		}
	}
	return nil
}

// patchDeepSeekProfile writes the managed Fabrik MCP block, preserving the
// profile patch's comments and user entries. Re-running init replaces the
// managed block, so another repo updates cwd instead of duplicating the row.
// Legacy bare override rows are removed because the Loader skips them.
func patchDeepSeekProfile(path, repoRoot string) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	content := stripLegacyMCPOverride(string(data))
	updated := dshpatch.Upsert(content, dshpatch.MCPKey, deepSeekMCPBlock(repoRoot))
	if updated == string(data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), fileutil.DirPerm); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(updated), fileutil.ConfigPerm)
}

// stripLegacyMCPOverride removes pre-managed Fabrik MCP override rows from a
// Cordis patch document. Those bare top-level rows never mounted the server.
// A dangling empty "- insert:" immediately before the legacy row is removed
// with it. Rows inside Fabrik's managed block are indented and are kept.
func stripLegacyMCPOverride(content string) string {
	crlf := strings.Contains(content, "\r\n")
	lf := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(lf, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "- id: mcp-fabrik" {
			continue
		}
		if indentWidth(lines[i]) >= 4 {
			continue
		}
		end := i + 1
		for end < len(lines) && indentWidth(lines[end]) > 0 {
			end++
		}
		start := i
		if start > 0 && strings.TrimSpace(lines[start-1]) == "- insert:" {
			start--
		}
		lines = append(append([]string{}, lines[:start]...), lines[end:]...)
		i = start - 1
	}
	out := strings.TrimRight(strings.Join(lines, "\n"), "\n")
	if out == "" {
		return out
	}
	if crlf {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return out + "\n"
}

func indentWidth(line string) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return n
}

// removeLegacyMCP strips pre-Fabrik MCP servers so registration stays
// Fabrik-only. Covers engram plus the older beads/bd names; matching is
// case-insensitive. The migrater importBeads/importEngram one-time path
// (cli/internal/migrater) still reads legacy data on demand — this only
// stops new projects from wiring legacy servers.
func removeLegacyMCP(servers map[string]any) {
	for k := range servers {
		lower := strings.ToLower(k)
		if lower == "engram" || lower == "beads" || lower == "bd" {
			delete(servers, k)
		}
	}
}

// removeEngram is kept for compatibility with older callers/tests;
// it now delegates to removeLegacyMCP.
func removeEngram(servers map[string]any) {
	removeLegacyMCP(servers)
}

func readJSONObject(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return map[string]any{}, nil
	}
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if root == nil {
		root = map[string]any{}
	}
	return root, nil
}

func writeJSON(path string, root map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), fileutil.DirPerm); err != nil {
		return err
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	return os.WriteFile(path, out, fileutil.ConfigPerm)
}
