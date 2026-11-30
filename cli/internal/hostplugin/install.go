package hostplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/plugin"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

const PluginVersion = "0.3.0"

func Install(ctx context.Context, selectedApps []string, repoAbs string, dryRun bool, out io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	pluginsRoot, err := store.PluginsDir()
	if err != nil {
		return err
	}
	w := writeSink{dry: dryRun, out: out}

	hosts := installHosts(selectedApps)
	for _, h := range hosts {
		staging := filepath.Join(pluginsRoot, h.name)
		if err := h.build(staging, repoAbs, w); err != nil {
			return err
		}
		for _, dest := range h.publish(home, staging) {
			if filepath.Clean(dest) == filepath.Clean(staging) {
				if dryRun {
					reportf(out, "dry-run: materialize %s\n", staging)
				}
				continue
			}
			if err := publishTree(staging, dest, dryRun, out); err != nil {
				return err
			}
		}
		if err := h.afterPublish(ctx, home, repoAbs, staging, dryRun, out, w); err != nil {
			return err
		}
		reportf(out, "plugin %s %s installed\n", h.name, PluginVersion)
	}
	return nil
}

type hostInstaller struct {
	build        func(staging, repoAbs string, w writeSink) error
	publish      func(home, staging string) []string
	afterPublish func(ctx context.Context, home, repoAbs, staging string, dryRun bool, out io.Writer, w writeSink) error
	name         string
}

func installHosts(selected []string) []hostInstaller {
	var out []hostInstaller
	if apps.Contains(selected, apps.Cursor) {
		out = append(out, hostInstaller{
			name: "cursor", build: buildCursor, publish: publishCursor,
			afterPublish: func(context.Context, string, string, string, bool, io.Writer, writeSink) error { return nil },
		})
	}
	if apps.Contains(selected, apps.Pi) {
		out = append(out, hostInstaller{
			name: "pi", build: buildPi, publish: publishPi, afterPublish: afterPublishPi,
		})
	}
	if apps.Contains(selected, apps.OpenCode) {
		out = append(out, hostInstaller{
			name: "opencode", build: buildOpenCode,
			publish: publishOpenCode, afterPublish: afterPublishOpenCode,
		})
	}
	if apps.Contains(selected, apps.Antigravity) || apps.Contains(selected, apps.Gemini) {
		out = append(out, hostInstaller{
			name: "antigravity", build: buildAntigravity,
			publish: publishAntigravity, afterPublish: afterPublishAntigravity,
		})
	}
	return out
}

func NativeHosts(selected []string) map[string]bool {
	m := make(map[string]bool)
	for _, h := range installHosts(selected) {
		m[h.name] = true
	}
	return m
}

func UsesNativeShims(app string) bool {
	switch strings.ToLower(app) {
	case apps.Cursor, apps.Pi, apps.OpenCode, apps.Antigravity, apps.Gemini:
		return true
	default:
		return false
	}
}

func FilterRegisterMCP(selected []string) []string {
	native := NativeHosts(selected)
	var out []string
	for _, a := range selected {
		switch a {
		case apps.Cursor:
			if native["cursor"] {
				continue
			}
		case apps.Pi:
			if native["pi"] {
				continue
			}
		case apps.OpenCode:
			if native["opencode"] {
				continue
			}
		case apps.Antigravity, apps.Gemini:
			if native["antigravity"] {
				continue
			}
		}
		out = append(out, a)
	}
	return out
}

func buildCursor(staging, _ string, w writeSink) error {
	if err := w.write(joinPath(staging, ".cursor-plugin", "plugin.json"), cursorPluginJSON()); err != nil {
		return err
	}
	if err := w.write(joinPath(staging, "mcp.json"), cursorMCPJSON()); err != nil {
		return err
	}
	if err := w.write(joinPath(staging, "hooks", "hooks.json"), cursorHooksJSON()); err != nil {
		return err
	}
	rules, err := readPluginEmbedded("rules/AGENTS.md")
	if err == nil {
		wrapped := "---\ndescription: Fabrik workflow rules\nalwaysApply: true\n---\n\n" + string(rules)
		if err := w.write(joinPath(staging, "rules", "fabrik.mdc"), wrapped); err != nil {
			return err
		}
	}
	if err := seedPluginCommands(staging, w); err != nil {
		return err
	}
	if err := materializeSkills(staging, w); err != nil {
		return err
	}
	return materializeAgents(staging, "cursor", w)
}

func publishCursor(home, staging string) []string {
	return []string{filepath.Join(home, ".cursor", "plugins", "local", plugin.PluginName)}
}

func buildAntigravity(staging, _ string, w writeSink) error {
	if err := seedPluginStatic(staging, w); err != nil {
		return err
	}
	if err := w.write(joinPath(staging, "plugin.json"), antigravityPluginJSON()); err != nil {
		return err
	}
	if err := w.write(joinPath(staging, "hooks.json"), antigravityHooksJSON()); err != nil {
		return err
	}
	if err := w.write(joinPath(staging, "mcp_config.json"), antigravityMCPJSON()); err != nil {
		return err
	}
	if err := materializeSkills(staging, w); err != nil {
		return err
	}
	return materializeAgents(staging, "antigravity", w)
}

func publishAntigravity(home, staging string) []string {
	return []string{
		filepath.Join(home, ".gemini", "antigravity-cli", "plugins", plugin.PluginName),
		plugin.Dir(home),
	}
}

func seedPluginCommands(staging string, w writeSink) error {
	for _, f := range plugin.Files() {
		rel := f[len("fabrik/"):]
		if len(rel) < 9 || rel[:9] != "commands/" {
			continue
		}
		data, err := plugin.ReadEmbedded(rel)
		if err != nil {
			return err
		}
		if err := w.copyFile(joinPath(staging, rel), data); err != nil {
			return err
		}
	}
	return nil
}

func joinPath(base string, parts ...string) string {
	all := append([]string{base}, parts...)
	return filepath.Join(all...)
}

func cursorPluginJSON() string {
	return fmt.Sprintf(`{
  "name": "fabrik",
  "displayName": "Fabrik",
  "version": "%s",
  "description": "Fabrik workflow: skills, agents, MCP tools, usage tracking."
}
`, PluginVersion)
}

func cursorMCPJSON() string {
	return `{
  "mcpServers": {
    "fabrik": {
      "command": "fabrik",
      "args": ["mcp"]
    }
  }
}
`
}

func cursorHooksJSON() string {
	return `{
  "version": 1,
  "hooks": {
    "sessionStart": [{"command": "fabrik usage hook cursor sessionStart"}],
    "sessionEnd": [{"command": "fabrik usage hook cursor sessionEnd"}],
    "beforeSubmitPrompt": [{"command": "fabrik usage hook cursor beforeSubmitPrompt"}],
    "postToolUse": [{"command": "fabrik usage hook cursor postToolUse"}],
    "postToolUseFailure": [{"command": "fabrik usage hook cursor postToolUseFailure"}],
    "subagentStart": [{"command": "fabrik usage hook cursor subagentStart"}],
    "subagentStop": [{"command": "fabrik usage hook cursor subagentStop"}]
  }
}
`
}

func antigravityPluginJSON() string {
	return `{
  "$schema": "https://antigravity.google/schemas/v1/plugin.json",
  "name": "fabrik",
  "description": "Cross-platform AI workflow for Cursor, OpenCode, Pi, Antigravity and Gemini CLI."
}
`
}

func antigravityIDEPluginJSON() string {
	return fmt.Sprintf(`{
  "name": "fabrik",
  "displayName": "Fabrik",
  "version": "%s",
  "description": "Cross-platform AI workflow for Cursor, OpenCode, Pi, Antigravity and Gemini CLI."
}
`, PluginVersion)
}

func antigravityHooksJSON() string {
	return `{
  "fabrik-usage": {
    "SessionStart": [
      {"type": "command", "command": "fabrik usage hook antigravity sessionStart"}
    ],
    "PreInvocation": [
      {"type": "command", "command": "fabrik usage hook antigravity PreInvocation"}
    ],
    "PostToolUse": [
      {
        "matcher": "*",
        "hooks": [
          {"type": "command", "command": "fabrik usage hook antigravity postToolUse"}
        ]
      }
    ],
    "Stop": [
      {"type": "command", "command": "fabrik usage hook antigravity stop"}
    ]
  }
}
`
}

func antigravityMCPJSON() string {
	return `{
  "mcpServers": {
    "fabrik": {
      "command": "fabrik",
      "args": ["mcp"]
    }
  }
}
`
}

func patchJSONFile(path string, mutate func(map[string]any), dry bool, out io.Writer) error {
	if dry {
		reportf(out, "dry-run: patch %s\n", path)
		return nil
	}
	var root map[string]any
	data, err := os.ReadFile(filepath.Clean(path)) //nolint:gosec // path is a known settings/config file
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(strings.TrimSpace(string(data))) > 0 {
		if uerr := json.Unmarshal(data, &root); uerr != nil {
			return uerr
		}
	}
	if root == nil {
		root = map[string]any{}
	}
	mutate(root)
	outBytes, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	outBytes = append(outBytes, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, outBytes, 0o600)
}
