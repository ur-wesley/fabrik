package canvasacp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

func writeClaudeCanvasRuntime(dir, repoPath string, profile RuntimeProfile) error {
	pluginDir := filepath.Join(dir, ".claude-plugin")
	agentsDir := filepath.Join(dir, "agents")
	if err := os.MkdirAll(pluginDir, 0o750); err != nil {
		return err
	}
	if err := os.MkdirAll(agentsDir, 0o750); err != nil {
		return err
	}
	if err := writeFileIfChanged(
		filepath.Join(pluginDir, "plugin.json"), []byte(claudeCanvasPluginJSON()), 0o644,
	); err != nil {
		return err
	}
	mcpJSON := []byte(claudeCanvasMCPJSON(repoPath, profile))
	if err := writeFileIfChanged(filepath.Join(dir, "mcp.json"), mcpJSON, 0o644); err != nil {
		return err
	}
	if err := writeFileIfChanged(filepath.Join(dir, ".mcp.json"), mcpJSON, 0o644); err != nil {
		return err
	}
	// A restricted turn loads mcp-display.json instead of mcp.json, so the
	// display tool survives the turn policy without any other server or tool.
	if _, err := writeDisplayMCPConfig(dir, repoPath, profile); err != nil {
		return err
	}
	if err := syncRuntimeSkills(filepath.Join(dir, "skills"), profile, true); err != nil {
		return err
	}
	for _, spec := range openCodeCanvasAgentSpecs("default", ProviderClaude, profile) {
		body, err := tmpl.Read(spec.template)
		if err != nil {
			return err
		}
		var disallowed []string
		switch spec.name {
		case "general", "queue-build":
			disallowed = nil
		case "queue-verify":
			disallowed = []string{"Edit", "Write", "NotebookEdit"}
		default:
			disallowed = []string{"Edit", "Write", "NotebookEdit", "Bash"}
		}
		content := claudeCanvasAgentFile(spec.name, spec.desc, "inherit", body, disallowed)
		if err := writeFileIfChanged(filepath.Join(agentsDir, spec.name+".md"), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return writeClaudeBuildAgents(agentsDir, profile)
}

func writeClaudeBuildAgents(agentsDir string, profile RuntimeProfile) error {
	for _, primary := range []string{agentdef.BuildOrchestratorOrchestrator, agentdef.BuildOrchestratorBuild} {
		d, err := agentdef.Load(primary)
		if err != nil {
			return err
		}
		var disallowed []string
		if !d.Edit {
			disallowed = []string{"Edit", "Write", "NotebookEdit"}
		}
		content := claudeCanvasAgentFile(d.Name, d.Description, "inherit", d.Prompt(), disallowed)
		if err := writeFileIfChanged(filepath.Join(agentsDir, primary+".md"), []byte(content), 0o644); err != nil {
			return err
		}
	}
	enabled := map[string]bool{}
	for _, name := range resolveAllowedBuildSubagents(profile) {
		enabled[name] = true
	}
	for _, name := range agentdef.BuildSubagents {
		target := filepath.Join(agentsDir, name+".md")
		if !enabled[name] || isCrossProviderSubagent(profile, string(ProviderClaude), name) {
			if err := removeDisabledAgent(target); err != nil {
				return err
			}
			continue
		}
		d, err := agentdef.Load(name)
		if err != nil {
			return err
		}
		model := nativeBuildSubagentModel(profile, string(ProviderClaude), name)
		if model == "" {
			model = agentdef.SubagentModelInherit
		}
		var disallowed []string
		if d.ReadOnly() {
			disallowed = []string{"Edit", "Write", "NotebookEdit"}
			if len(d.Bash) == 0 {
				disallowed = append(disallowed, "Bash")
			}
		}
		content := claudeCanvasAgentFile(d.Name, d.Description, model, d.Prompt(), disallowed)
		if err := writeFileIfChanged(target, []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func claudeCanvasPluginJSON() string {
	return `{
  "name": "fabrik-canvas",
  "version": "0.0.1",
  "description": "Isolated thinking-canvas and build-orchestration agents for Fabrik."
}
`
}

func claudeCanvasMCPJSON(repoPath string, profile RuntimeProfile) string {
	doc := map[string]any{
		"mcpServers": buildStandardMCPServersMap(repoPath, profile),
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fallbackCanvasMCPJSON
	}
	return string(raw) + "\n"
}

func claudeCanvasAgentFile(name, desc, model, body string, disallowedTools []string) string {
	if strings.TrimSpace(desc) == "" {
		desc = "Fabrik canvas agent " + name
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "---\nname: %s\ndescription: %q\n", name, desc)
	if m := strings.TrimSpace(model); m != "" {
		fmt.Fprintf(&sb, "model: %s\n", m)
	}
	if len(disallowedTools) > 0 {
		fmt.Fprintf(&sb, "disallowedTools: %s\n", strings.Join(disallowedTools, ", "))
	}
	sb.WriteString("---\n\n")
	sb.WriteString(agentdef.Managed("", strings.TrimSpace(body)+"\n"))
	return sb.String()
}
