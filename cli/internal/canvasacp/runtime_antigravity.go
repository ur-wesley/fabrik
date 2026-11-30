package canvasacp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

func writeAntigravityCanvasRuntime(dir, repoPath string, profile RuntimeProfile) error {
	agentsRoot := filepath.Join(dir, ".agents")
	agentsDir := filepath.Join(agentsRoot, "agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		return err
	}
	if err := writeFileIfChanged(filepath.Join(agentsRoot, "mcp_config.json"), []byte(antigravityCanvasMCPJSON(repoPath)), 0o644); err != nil {
		return err
	}
	for _, spec := range openCodeCanvasAgentSpecs("default", profile) {
		body, err := tmpl.Read(spec.template)
		if err != nil {
			return err
		}
		mainAgent := spec.mode == "primary"
		content := antigravityCanvasAgentFile(spec.name, spec.desc, body, mainAgent)
		if err := writeFileIfChanged(filepath.Join(agentsDir, spec.name+".md"), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return writeAntigravityBuildAgents(agentsDir, profile)
}

func writeAntigravityBuildAgents(agentsDir string, profile RuntimeProfile) error {
	for _, primary := range []string{agentdef.BuildOrchestratorOrchestrator, agentdef.BuildOrchestratorBuild} {
		d, err := agentdef.Load(primary)
		if err != nil {
			return err
		}
		if err := writeFileIfChanged(filepath.Join(agentsDir, primary+".md"), []byte(d.Antigravity()), 0o644); err != nil {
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
		rendered := d.AntigravityWithModel(profile.SubagentModels[name], profile.FastModel)
		if err := writeFileIfChanged(target, []byte(rendered), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func antigravityCanvasMCPJSON(repoPath string) string {
	bin := resolveFabrikMCPBin(repoPath)
	envMap := map[string]string{
		"FABRIK_MCP_TOOLS": "all",
		FabrikMCPAgentEnv:  "1",
	}
	if canvasDir, err := store.CanvasDir(); err == nil && strings.TrimSpace(canvasDir) != "" {
		envMap["FABRIK_CANVAS_DIR"] = canvasDir
	}
	doc := map[string]any{
		"mcpServers": map[string]any{
			"fabrik": map[string]any{
				"command": bin,
				"args":    []string{"mcp"},
				"env":     envMap,
			},
		},
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return `{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp"],"env":{"FABRIK_MCP_TOOLS":"all","FABRIK_MCP_AGENT":"1"}}}}` + "\n"
	}
	return string(raw) + "\n"
}

func antigravityCanvasAgentFile(name, desc, body string, mainAgent bool) string {
	if strings.TrimSpace(desc) == "" {
		desc = "Fabrik canvas agent " + name
	}
	fm := fmt.Sprintf("---\nname: %q\ndescription: %q\nmainAgent: %t\nsubagent: true\n---\n\n", name, desc, mainAgent)
	return agentdef.Managed(fm, strings.TrimSpace(body)+"\n")
}
