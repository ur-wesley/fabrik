package flowcatalog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

var agentMeta = map[string]struct {
	Category, Lane, Icon string
}{
	"explore":            {"Discovery & Research", "parallel", "i-mdi-magnify"},
	"researcher":         {"Discovery & Research", "parallel", "i-mdi-book-search-outline"},
	"briefer":            {"Discovery & Research", "parallel", "i-mdi-file-document-outline"},
	"wiki-writer":        {"Discovery & Research", "parallel", "i-mdi-book-open-page-variant-outline"},
	"canvas-context":     {"Discovery & Research", "parallel", "i-mdi-folder-pound-outline"},
	"visualize":          {"Discovery & Research", "parallel", "i-mdi-view-dashboard-outline"},
	"plan":               {"Architecture & Planning", "parallel", "i-mdi-map-outline"},
	"planner":            {"Architecture & Planning", "sequential", "i-mdi-clipboard-text-outline"},
	"backlog":            {"Architecture & Planning", "parallel", "i-mdi-format-list-bulleted"},
	"canvas-architect":   {"Architecture & Planning", "parallel", "i-mdi-draw"},
	"canvas-planner":     {"Architecture & Planning", "parallel", "i-mdi-calendar-edit"},
	"canvas-tasks":       {"Architecture & Planning", "parallel", "i-mdi-checkbox-multiple-marked-outline"},
	"canvas-discuss":     {"Architecture & Planning", "parallel", "i-mdi-forum-outline"},
	"builder":            {"Implementation & Testing", "sequential", "i-mdi-hammer-wrench"},
	"build":              {"Implementation & Testing", "sequential", "i-mdi-cog-outline"},
	"tester":             {"Implementation & Testing", "sequential", "i-mdi-test-tube"},
	"canvas-writer":      {"Implementation & Testing", "sequential", "i-mdi-pencil-outline"},
	"reviewer":           {"Review, Audit & Security", "parallel", "i-mdi-eye-outline"},
	"security":           {"Review, Audit & Security", "parallel", "i-mdi-shield-check-outline"},
	"style-smells":       {"Review, Audit & Security", "parallel", "i-mdi-broom"},
	"orchestrator":       {"Orchestration & Dispatch", "coordinator", "i-mdi-transit-connection-variant"},
	"canvas-dispatch":    {"Orchestration & Dispatch", "coordinator", "i-mdi-send-outline"},
	"canvas-queue":       {"Orchestration & Dispatch", "coordinator", "i-mdi-tray-full"},
	"canvas-fabrik":      {"Orchestration & Dispatch", "coordinator", "i-mdi-factory"},
	"agent":              {"Orchestration & Dispatch", "parallel", "i-mdi-robot-outline"},
	"canvas":             {"Orchestration & Dispatch", "parallel", "i-mdi-graph-outline"},
	"cta":                {"Orchestration & Dispatch", "coordinator", "i-mdi-gesture-tap-button"},
}

var nativeTools = []CatalogNativeTool{
	{Kind: "trigger.manual", Title: "Manual", Description: "Run from Flow Studio, Command Palette, or fabrik flow run", Icon: "i-mdi-play-circle-outline"},
	{Kind: "trigger.issue_ready", Title: "Ready Issue", Description: "Fire for one issue or iterate fabrik issue ready", Icon: "i-mdi-checkbox-marked-circle-outline"},
	{Kind: "trigger.canvas_thought", Title: "Canvas Thought", Description: "Start from an ideation canvas card", Icon: "i-mdi-graph-outline"},
	{Kind: "trigger.git_diff", Title: "Git Diff", Description: "Fires on working tree or branch diff", Icon: "i-mdi-source-commit"},
	{Kind: "trigger.webhook_event", Title: "Webhook", Description: "Inbound local webhook event", Icon: "i-mdi-webhook"},
	{Kind: "fabrik.graph_explore", Title: "Graph Context", Description: "graph smart / context360 against .fabrik/graph.db", Icon: "i-mdi-molecule"},
	{Kind: "fabrik.wiki_ops", Title: "Wiki Ops", Description: "Build, check freshness, or export repo wiki, llms.txt, fuzzy index, and GitBook site", Icon: "i-mdi-book-open-page-variant-outline"},
	{Kind: "fabrik.issue_ops", Title: "Issue Ops", Description: "claim, create, dep, note, close on issues.db", Icon: "i-mdi-clipboard-list-outline"},
	{Kind: "fabrik.memory_ops", Title: "Memory Ops", Description: "mem_context, mem_search, mem_save", Icon: "i-mdi-brain"},
	{Kind: "fabrik.git_worktree", Title: "Git Worktree", Description: "Create or clean up isolated git worktree sandboxes for clean CI runs", Icon: "i-mdi-source-branch-plus"},
	{Kind: "control.quality_gate", Title: "Quality Gate", Description: "Run auto-detected stack CI, git hygiene checks, or shell commands with pass/fail ports", Icon: "i-mdi-check-decagram-outline"},
	{Kind: "control.human_cta", Title: "Human CTA", Description: "Pause for APPROVE / REVIEW / STOP", Icon: "i-mdi-account-check-outline"},
	{Kind: "control.foreach_issue", Title: "For Each Issue", Description: "Iterate ready issues", Icon: "i-mdi-repeat"},
	{Kind: "control.parallel_rollup", Title: "Parallel Roll-up", Description: "Merge N parallel branch outputs", Icon: "i-mdi-merge"},
	{Kind: "control.condition", Title: "Condition", Description: "Branch true/false on upstream step output or status", Icon: "i-mdi-source-branch"},
	{Kind: "connector.mcp_tool", Title: "MCP Tool", Description: "Call any discovered MCP tool", Icon: "i-mdi-puzzle-outline"},
	{Kind: "connector.app_cli", Title: "App CLI", Description: "Run gh, docker, bun, custom CLIs", Icon: "i-mdi-console-line"},
	{Kind: "connector.http_request", Title: "HTTP Request", Description: "REST/webhook outbound", Icon: "i-mdi-earth"},
	{Kind: "connector.cross_repo", Title: "Cross Repo", Description: "Switch repo_path for downstream nodes", Icon: "i-mdi-folder-swap-outline"},
	{Kind: "connector.notify", Title: "Notify", Description: "Send native desktop notification on pass, fail, or completion", Icon: "i-mdi-bell-ring-outline"},
	{Kind: "sandbox.unkernel", Title: "Unkernel Sandbox", Description: "WebAssembly Linux sandbox (GUI / JSPI)", Icon: "i-mdi-linux"},
}

func Discover(repoRoot string) (CatalogResponse, error) {
	agents, err := discoverAgents()
	if err != nil {
		return CatalogResponse{}, err
	}
	skills, err := discoverSkills(repoRoot)
	if err != nil {
		return CatalogResponse{}, err
	}
	return CatalogResponse{
		Agents:      agents,
		Skills:      skills,
		NativeTools: fixNativeTools(),
		Presets:     presetCatalog(),
	}, nil
}

func fixNativeTools() []CatalogNativeTool {
	out := make([]CatalogNativeTool, len(nativeTools))
	copy(out, nativeTools)
	for i := range out {
		if out[i].Kind == "control.condition" && out[i].Title == "" {
			out[i].Title = "Condition"
		}
	}
	return out
}

func discoverAgents() ([]CatalogAgent, error) {
	paths := tmpl.List("agents")
	var out []CatalogAgent
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".md")
		meta, ok := agentMeta[name]
		if !ok {
			meta = struct{ Category, Lane, Icon string }{"Agents", "parallel", "i-mdi-robot-outline"}
		}
		body, err := tmpl.Read(p)
		if err != nil {
			return nil, err
		}
		title := firstHeading(body, humanTitle(name))
		out = append(out, CatalogAgent{
			ID:            "subagent." + name,
			Title:         title,
			Category:      meta.Category,
			ExecutionLane: meta.Lane,
			Description:   firstParagraph(body),
			Icon:          meta.Icon,
		})
	}
	return out, nil
}

func discoverSkills(repoRoot string) ([]CatalogSkill, error) {
	seen := map[string]CatalogSkill{}
	add := func(id, title, source, summary string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = CatalogSkill{ID: id, Title: title, Source: source, Summary: summary}
	}
	for _, p := range tmpl.List("skills") {
		id := strings.TrimSuffix(filepath.Base(p), ".md")
		body, err := tmpl.Read(p)
		if err != nil {
			return nil, err
		}
		add(id, humanTitle(id), "embedded", firstParagraph(body))
	}
	for _, root := range skillSearchRoots(repoRoot) {
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if filepath.Base(path) != "SKILL.md" {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			parts := strings.Split(filepath.ToSlash(rel), "/")
			if len(parts) < 2 {
				return nil
			}
			id := parts[len(parts)-2]
			b, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			body := string(b)
			add(id, humanTitle(id), filepath.Dir(path), firstParagraph(body))
			return nil
		})
	}
	out := make([]CatalogSkill, 0, len(seen))
	for _, s := range seen {
		out = append(out, s)
	}
	return out, nil
}

func skillSearchRoots(repoRoot string) []string {
	var roots []string
	if repoRoot != "" {
		roots = append(roots,
			filepath.Join(repoRoot, ".opencode", "skills"),
			filepath.Join(repoRoot, "skills"),
		)
	}
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, ".config", "opencode", "skills"))
	}
	return roots
}

func firstHeading(body, fallback string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	return fallback
}

func firstParagraph(body string) string {
	lines := strings.Split(body, "\n")
	var buf []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			if len(buf) > 0 {
				break
			}
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		buf = append(buf, line)
		if len(strings.Join(buf, " ")) > 240 {
			break
		}
	}
	s := strings.Join(buf, " ")
	if len(s) > 280 {
		s = s[:277] + "..."
	}
	return s
}

func humanTitle(id string) string {
	parts := strings.Split(strings.ReplaceAll(id, "-", " "), " ")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
	}
	return strings.Join(parts, " ")
}

func presetCatalog() []CatalogPreset {
	builtins := BuiltinPresets()
	out := make([]CatalogPreset, 0, len(builtins))
	for _, p := range builtins {
		out = append(out, CatalogPreset{
			Slug:        p.Slug,
			Title:       p.Title,
			Description: p.Description,
			Category:    p.Category,
		})
	}
	return out
}

// AgentTemplate returns embedded agent markdown for prompt compilation.
func AgentTemplate(agentID string) (string, error) {
	agentID = strings.TrimPrefix(strings.TrimSpace(agentID), "subagent.")
	if agentID == "" {
		return "", fmt.Errorf("fabrik: agent id required")
	}
	return tmpl.Read("agents/" + agentID + ".md")
}

// SkillTemplate returns skill markdown by id.
func SkillTemplate(skillID string) (string, error) {
	skillID = strings.TrimSpace(skillID)
	if skillID == "" {
		return "", fmt.Errorf("fabrik: skill id required")
	}
	return tmpl.Read("skills/" + skillID + ".md")
}