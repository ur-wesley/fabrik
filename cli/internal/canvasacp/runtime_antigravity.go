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

func writeAntigravityCanvasRuntime(dir, repoPath string, profile RuntimeProfile) error {
	agentsRoot := filepath.Join(dir, ".agents")
	agentsDir := filepath.Join(agentsRoot, "agents")
	if err := os.MkdirAll(agentsDir, 0o750); err != nil {
		return err
	}
	if err := writeFileIfChanged(
		filepath.Join(agentsRoot, "mcp_config.json"), []byte(antigravityCanvasMCPJSON(repoPath, profile)), 0o644,
	); err != nil {
		return err
	}
	if err := syncRuntimeSkills(filepath.Join(agentsRoot, "skills"), profile, true); err != nil {
		return err
	}
	for _, spec := range openCodeCanvasAgentSpecs("default", ProviderAntigravity, profile) {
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
	return writeBuildAgents(agentsDir, ProviderAntigravity, profile, agentRenderer{
		primary: func(d agentdef.Def) string { return d.Antigravity() },
		sub: func(d agentdef.Def, model, fast, parentProvider string) string {
			return d.AntigravityWithModelForProvider(model, fast, parentProvider)
		},
	})
}

func antigravityCanvasMCPJSON(repoPath string, profile RuntimeProfile) string {
	doc := map[string]any{
		"mcpServers": buildStandardMCPServersMap(repoPath, profile),
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fallbackCanvasMCPJSON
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
