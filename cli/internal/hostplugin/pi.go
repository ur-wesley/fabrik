package hostplugin

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/deps"
	"github.com/ur-wesley/fabrik/cli/internal/mcpconfig"
)

func buildPi(staging, _ string, w writeSink) error {
	if err := w.write(filepath.Join(staging, "package.json"), piPackageJSON()); err != nil {
		return err
	}
	if err := w.write(filepath.Join(staging, "extensions", "fabrik-usage.ts"), piExtensionTS()); err != nil {
		return err
	}
	if err := materializeSkills(staging, w); err != nil {
		return err
	}
	pins, err := deps.Load()
	if err != nil {
		return err
	}
	roster, err := agentdef.Roster(pins.Subagents)
	if err != nil {
		return err
	}
	for _, d := range roster {
		dst := joinPath(staging, "prompts", d.Name+".md")
		if err := w.write(dst, d.Pi()); err != nil {
			return err
		}
	}
	return nil
}

func publishPi(home, staging string) []string {
	_ = home
	return []string{staging}
}

func afterPublishPi(ctx context.Context, home, _, staging string, dryRun bool, out io.Writer, _ writeSink) error {
	settings := filepath.Join(home, ".pi", "agent", "settings.json")
	if err := patchJSONFile(settings, func(root map[string]any) {
		pkgs, ok := root["packages"].([]any)
		if !ok {
			pkgs = nil
		}
		want := staging
		found := false
		for _, p := range pkgs {
			if s, ok := p.(string); ok && s == want {
				found = true
				break
			}
		}
		if !found {
			pkgs = append(pkgs, want)
		}
		root["packages"] = pkgs
	}, dryRun, out); err != nil {
		return err
	}
	return patchJSONFile(mcpconfig.PiMCPConfigPath(home), func(root map[string]any) {
		servers, ok := root["mcpServers"].(map[string]any)
		if !ok || servers == nil {
			servers = map[string]any{}
		}
		servers["fabrik"] = map[string]any{"command": mcpconfig.Command(), "args": []any{"mcp"}}
		root["mcpServers"] = servers
	}, dryRun, out)
}

func piPackageJSON() string {
	raw := map[string]any{
		"name":        "@fabrik/pi-plugin",
		"version":     PluginVersion,
		"description": "Fabrik skills, prompts, and usage hooks for Pi",
		"keywords":    []string{"pi-package"},
		"pi": map[string]any{
			"extensions": []string{"./extensions/fabrik-usage.ts"},
			"skills":     []string{"./skills"},
			"prompts":    []string{"./prompts"},
		},
	}
	b, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return ""
	}
	return string(b) + "\n"
}

func piExtensionTS() string {
	return `import { spawnSync } from "node:child_process";

function hook(event: string, payload: Record<string, unknown>) {
  spawnSync("fabrik", ["usage", "hook", "pi", event], {
    input: JSON.stringify(payload ?? {}),
    encoding: "utf8",
    stdio: ["pipe", "ignore", "ignore"],
  });
}

export default function (api: { on: (ev: string, fn: (event: unknown, ctx: unknown) => void) => void }) {
  api.on("session_start", (event) => hook("session_start", (event ?? {}) as Record<string, unknown>));
  api.on("session_shutdown", (event) => hook("session_shutdown", (event ?? {}) as Record<string, unknown>));
  api.on("tool_execution_end", (event) => hook("tool_execution_end", (event ?? {}) as Record<string, unknown>));
  api.on("agent_start", (event) => hook("agent_start", (event ?? {}) as Record<string, unknown>));
  api.on("turn_end", (event) => hook("turn_end", (event ?? {}) as Record<string, unknown>));
}
`
}
