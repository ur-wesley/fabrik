package reseter

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/deps"
	"github.com/ur-wesley/fabrik/cli/internal/migrater"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

func thinSkillNames() []string {
	var out []string
	for _, p := range tmpl.List("skills") {
		if base := strings.TrimSuffix(path.Base(p), ".md"); base != "" {
			out = append(out, base)
		}
	}
	return out
}

func fabrikSubagents() []string {
	pins, err := deps.Load()
	if err != nil {
		return nil
	}
	var out []string
	for _, a := range pins.Subagents {
		if a != "cta" {
			out = append(out, a)
		}
	}
	return out
}

func isFabrikSkill(filePath string, body []byte) bool {
	stem := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	if strings.EqualFold(stem, "SKILL") && isKnownSkill(filepath.Base(filepath.Dir(filePath))) {
		return true
	}
	if slices.Contains(thinSkillNames(), stem) {
		return true
	}
	content := string(body)
	return migrater.IsSkillShim(content) ||
		strings.Contains(content, "# Fabrik skill ") ||
		strings.Contains(content, "description: Fabrik skill ")
}

func isKnownSkill(name string) bool {
	return slices.Contains(thinSkillNames(), name)
}

func isFabrikAgent(filePath string, body []byte) bool {
	stem := strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	if slices.Contains(fabrikSubagents(), stem) {
		return true
	}
	content := string(body)
	return migrater.IsAgentShim(content) ||
		strings.Contains(content, "# Fabrik subagent ") ||
		strings.Contains(content, "# Fabrik agent ") ||
		strings.Contains(content, "description: Fabrik subagent ")
}

func newlineOf(body string) string {
	if strings.Contains(body, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

func splitLines(body string) ([]string, string) {
	nl := newlineOf(body)
	if nl == "\r\n" {
		body = strings.ReplaceAll(body, "\r\n", "\n")
	}
	return strings.Split(body, "\n"), nl
}

func stripFabrikWorkflow(body string) string {
	lines, nl := splitLines(body)
	var result []string
	inFabrik := false
	for _, line := range lines {
		trimmed := strings.TrimRight(line, "\r")
		if strings.HasPrefix(trimmed, "## Fabrik workflow") {
			inFabrik = true
			continue
		}
		if inFabrik {
			if strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "# ") {
				inFabrik = false
				result = append(result, line)
			}
			continue
		}
		result = append(result, line)
	}
	return strings.Join(result, nl)
}

func stripBeadsBlock(body string) string {
	lines, nl := splitLines(body)
	var result []string
	inBeads := false
	for _, line := range lines {
		trimmed := strings.TrimRight(line, "\r")
		if strings.Contains(trimmed, "BEGIN BEADS INTEGRATION") {
			inBeads = true
			continue
		}
		if inBeads {
			if strings.Contains(trimmed, "END BEADS INTEGRATION") {
				inBeads = false
			}
			continue
		}
		result = append(result, line)
	}
	return strings.Join(result, nl)
}

func stripAgentsMd(body string, removeBeads bool) (action AgentsMdAction, newContent string) {
	modified := body
	hasFabrik := strings.Contains(modified, "Fabrik workflow")
	if hasFabrik {
		modified = stripFabrikWorkflow(modified)
	}
	hasBeads := strings.Contains(modified, "BEGIN BEADS INTEGRATION")
	if removeBeads && hasBeads {
		modified = stripBeadsBlock(modified)
	}
	if !hasFabrik && (!removeBeads || !hasBeads) {
		return AgentsMdNone, body
	}
	trimmed := strings.TrimSpace(modified)
	if trimmed == "" || trimmed == "# Agent instructions" || trimmed == "# Agent Instructions" {
		return AgentsMdDelete, ""
	}
	return AgentsMdUpdate, strings.TrimRight(modified, "\r\n") + newlineOf(modified)
}

func planOpencode(filePath string) (OpencodeAction, string) {
	//nolint:gosec // G304: filePath is the in-plan opencode.json path, never user input.
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return OpencodeNone, ""
	}
	if !looksLikeFabrikOpencode(string(raw)) {
		return OpencodeNone, ""
	}
	var root map[string]interface{}
	if err := json.Unmarshal(raw, &root); err != nil {
		return OpencodeDelete, ""
	}
	agentsRaw, ok := root["agent"].(map[string]interface{})
	if !ok {
		return OpencodeDelete, ""
	}
	fabrikAgents := map[string]bool{}
	for _, a := range fabrikSubagents() {
		fabrikAgents[a] = true
	}
	if !hasCustomOpencodeContent(root, agentsRaw, fabrikAgents) {
		return OpencodeDelete, ""
	}
	return stripFabrikOpencode(root, agentsRaw, fabrikAgents)
}

func looksLikeFabrikOpencode(content string) bool {
	return strings.Contains(content, "fabrik show agent") ||
		strings.Contains(content, "# Fabrik agent") ||
		strings.Contains(content, "# Fabrik subagent") ||
		strings.Contains(content, "OpenCode-style plan step") ||
		strings.Contains(content, `"default_agent": "plan"`)
}

func hasCustomOpencodeContent(
	root map[string]interface{}, agentsRaw map[string]interface{}, fabrikAgents map[string]bool,
) bool {
	for name := range agentsRaw {
		if !fabrikAgents[name] {
			return true
		}
	}
	for k, v := range root {
		if k == "$schema" || k == "default_agent" || k == "agent" {
			continue
		}
		if k == "mcp" {
			if mcpMap, ok := v.(map[string]interface{}); ok {
				onlyFabrik := true
				for mk := range mcpMap {
					if mk != "fabrik" {
						onlyFabrik = false
						break
					}
				}
				if onlyFabrik {
					continue
				}
			}
		}
		return true
	}
	return false
}

func stripFabrikOpencode(
	root map[string]interface{}, agentsRaw map[string]interface{}, fabrikAgents map[string]bool,
) (OpencodeAction, string) {
	for a := range fabrikAgents {
		delete(agentsRaw, a)
	}
	if def, ok := root["default_agent"].(string); ok && def == "plan" {
		delete(root, "default_agent")
	}
	if mcpMap, ok := root["mcp"].(map[string]interface{}); ok {
		delete(mcpMap, "fabrik")
		if len(mcpMap) == 0 {
			delete(root, "mcp")
		}
	}
	updated, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return OpencodeDelete, ""
	}
	return OpencodeUpdate, string(updated) + "\n"
}

// Plan computes all files to delete, modify, or prune.
func Plan(repo string, cfg Config) (*PlanResult, error) {
	abs, err := filepath.Abs(repo)
	if err != nil {
		return nil, err
	}
	result := &PlanResult{
		RepoDir:       abs,
		RemoveBeads:   cfg.Beads,
		BeadsDirPath:  filepath.Join(abs, ".beads"),
		BeadsLockPath: filepath.Join(abs, ".beads.gate.lock"),
	}
	planOpencodeInto(result, abs)
	planSkillFilesInto(result, abs)
	planAgentFilesInto(result, abs)
	if result.RemoveBeads {
		planBeadsFilesInto(result, abs)
	}
	planAgentsMdInto(result, abs)
	planFabrikStateInto(result, abs)

	sort.Strings(result.FilesToDelete)
	sort.Strings(result.DirsToDelete)
	result.FilesToDelete = slices.Compact(result.FilesToDelete)
	return result, nil
}

func planOpencodeInto(result *PlanResult, abs string) {
	opencodePath := filepath.Join(abs, "opencode.json")
	if _, err := os.Stat(opencodePath); err == nil {
		action, updated := planOpencode(opencodePath)
		result.OpencodeAction = action
		result.OpencodePath = opencodePath
		result.OpencodeContent = updated
	}
	repoMCP := filepath.Join(abs, ".cursor", "mcp.json")
	if _, err := os.Stat(repoMCP); err == nil {
		result.FilesToDelete = append(result.FilesToDelete, repoMCP)
	}
}

func planSkillFilesInto(result *PlanResult, abs string) {
	for _, dir := range []string{
		filepath.Join(abs, ".cursor", "rules"),
		filepath.Join(abs, ".cursor", "rules", "agents"),
		filepath.Join(abs, ".opencode", "skills"),
		filepath.Join(abs, ".pi", "skills"),
		filepath.Join(abs, ".dsh", "skills"),
	} {
		walkQuiet(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				//nolint:nilerr // skip unreadable entries, continue walk
				return nil
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(p))
			if ext != ".md" && ext != ".mdc" {
				return nil
			}
			//nolint:gosec // G304: p comes from WalkDir under fixed repo dirs.
			body, rerr := os.ReadFile(p)
			if rerr == nil && isFabrikSkill(p, body) {
				result.FilesToDelete = append(result.FilesToDelete, p)
			}
			return nil
		})
	}
}

func planAgentFilesInto(result *PlanResult, abs string) {
	for _, dir := range []string{
		filepath.Join(abs, ".cursor", "agents"),
		filepath.Join(abs, ".pi", "agent", "agents"),
		filepath.Join(abs, ".opencode", "agents"),
	} {
		walkQuiet(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				//nolint:nilerr // skip unreadable entries, continue walk
				return nil
			}
			if d.IsDir() || strings.ToLower(filepath.Ext(p)) != ".md" {
				return nil
			}
			//nolint:gosec // G304: p comes from WalkDir under fixed repo dirs.
			body, rerr := os.ReadFile(p)
			if rerr == nil && isFabrikAgent(p, body) {
				result.FilesToDelete = append(result.FilesToDelete, p)
			}
			return nil
		})
	}
}

// walkQuiet walks dir for plan collection, dropping walk errors: plan inputs
// are best-effort over paths that may not exist.
func walkQuiet(dir string, fn fs.WalkDirFunc) {
	// Best-effort plan collection: nothing to report to the caller.
	if err := filepath.WalkDir(dir, fn); err != nil {
		return
	}
}

func planBeadsFilesInto(result *PlanResult, abs string) {
	beadsMdc := filepath.Join(abs, ".cursor", "rules", "beads.mdc")
	if _, err := os.Stat(beadsMdc); err == nil {
		result.FilesToDelete = append(result.FilesToDelete, beadsMdc)
	}
	hooksJSON := filepath.Join(abs, ".cursor", "hooks.json")
	if _, err := os.Stat(hooksJSON); err == nil {
		result.FilesToDelete = append(result.FilesToDelete, hooksJSON)
	}
}

func planAgentsMdInto(result *PlanResult, abs string) {
	agentsPath := filepath.Join(abs, "AGENTS.md")
	//nolint:gosec // G304: agentsPath is <abs>/AGENTS.md, a fixed filename.
	if body, err := os.ReadFile(agentsPath); err == nil {
		action, updated := stripAgentsMd(string(body), result.RemoveBeads)
		result.AgentsMdAction = action
		result.AgentsMdPath = agentsPath
		result.AgentsMdContent = updated
	}
}

func planFabrikStateInto(result *PlanResult, abs string) {
	fabrikDir := filepath.Join(abs, ".fabrik")
	if st, err := os.Stat(fabrikDir); err == nil && st.IsDir() {
		result.DirsToDelete = append(result.DirsToDelete,
			filepath.Join(fabrikDir, "dolt"),
			filepath.Join(fabrikDir, "export"),
		)
		for _, g := range []string{
			filepath.Join(fabrikDir, "graph.db"),
			filepath.Join(fabrikDir, "graph.db-wal"),
			filepath.Join(fabrikDir, "graph.db-shm"),
			filepath.Join(fabrikDir, "issues.db"),
			filepath.Join(fabrikDir, "issues.db-wal"),
			filepath.Join(fabrikDir, "issues.db-shm"),
		} {
			if _, err := os.Stat(g); err == nil {
				result.FilesToDelete = append(result.FilesToDelete, g)
			}
		}
	}
}
