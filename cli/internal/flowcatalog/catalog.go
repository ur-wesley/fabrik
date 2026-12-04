package flowcatalog

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

//nolint:gochecknoglobals // agentMeta is static display metadata for embedded agents.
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

//nolint:gochecknoglobals // nativeTools is the static built-in tool palette.
var nativeTools = []CatalogNativeTool{
	{
		Kind: "trigger.manual", Title: "Manual Dispatch",
		Description: "Run manually with optional typed inputs from Flow Studio or fabrik flow run",
		Icon:        "i-mdi-play-circle-outline",
	},
	{
		Kind: "trigger.git_hook", Title: "Git Hook",
		Description: "Fires on git pre-commit, post-commit, pre-push, post-checkout, or post-merge with branch/path filters",
		Icon:        "i-mdi-source-branch-check",
	},
	{
		Kind: "trigger.file_watch", Title: "File Watcher",
		Description: "Fires debounced runs when matching repo files are created, modified, or removed",
		Icon:        "i-mdi-file-eye-outline",
	},
	{
		Kind: "trigger.schedule", Title: "Schedule (Cron)",
		Description: "Runs automatically on a 5-field cron expression or @every interval",
		Icon:        "i-mdi-clock-outline",
	},
	{
		Kind: "trigger.webhook_event", Title: "Local Webhook",
		Description: "Inbound loopback HTTP webhook with optional HMAC-SHA256 / Bearer secret",
		Icon:        "i-mdi-webhook",
	},
	{
		Kind: "trigger.fabrik_event", Title: "Fabrik Event",
		Description: "Fires on issue (created/ready/claimed/closed) or canvas (thought/decision) events",
		Icon:        "i-mdi-lightning-bolt-outline",
	},
	{
		Kind: "trigger.issue_ready", Title: "Ready Issue",
		Description: "Fire for one issue or iterate fabrik issue ready",
		Icon:        "i-mdi-checkbox-marked-circle-outline",
	},
	{
		Kind: "trigger.canvas_thought", Title: "Canvas Thought",
		Description: "Start from an ideation canvas card",
		Icon:        "i-mdi-graph-outline",
	},
	{
		Kind: "trigger.git_diff", Title: "Git Diff",
		Description: "Fires on working tree or branch diff",
		Icon:        "i-mdi-source-commit",
	},
	{
		Kind: "fabrik.graph_explore", Title: "Graph Context",
		Description: "graph smart / context360 against .fabrik/graph.db",
		Icon:        "i-mdi-molecule",
	},
	{
		Kind: "fabrik.wiki_ops", Title: "Wiki Ops",
		Description: "Build, check freshness, or export repo wiki, llms.txt, fuzzy index, and GitBook site",
		Icon:        "i-mdi-book-open-page-variant-outline",
	},
	{
		Kind: "fabrik.issue_ops", Title: "Issue Ops",
		Description: "claim, create, dep, note, close on issues.db",
		Icon:        "i-mdi-clipboard-list-outline",
	},
	{
		Kind: "fabrik.memory_ops", Title: "Memory Ops",
		Description: "mem_context, mem_search, mem_save",
		Icon:        "i-mdi-brain",
	},
	{
		Kind: "fabrik.git_worktree", Title: "Git Worktree",
		Description: "Create or clean up isolated git worktree sandboxes for clean CI runs",
		Icon:        "i-mdi-source-branch-plus",
	},
	{
		Kind: "control.quality_gate", Title: "Quality Gate",
		Description: "Run auto-detected stack CI, git hygiene checks, or shell commands with pass/fail ports",
		Icon:        "i-mdi-check-decagram-outline",
	},
	{
		Kind: "control.human_cta", Title: "Human CTA",
		Description: "Pause for APPROVE / REVIEW / STOP",
		Icon:        "i-mdi-account-check-outline",
	},
	{
		Kind: "control.foreach_issue", Title: "For Each Issue",
		Description: "Iterate ready issues",
		Icon:        "i-mdi-repeat",
	},
	{
		Kind: "control.parallel_rollup", Title: "Parallel Roll-up",
		Description: "Merge N parallel branch outputs",
		Icon:        "i-mdi-merge",
	},
	{
		Kind: "control.condition", Title: "Condition",
		Description: "Branch true/false on upstream step output or status",
		Icon:        "i-mdi-source-branch",
	},
	{
		Kind: "connector.mcp_tool", Title: "MCP Tool",
		Description: "Call any discovered MCP tool",
		Icon:        "i-mdi-puzzle-outline",
	},
	{
		Kind: "connector.app_cli", Title: "App CLI",
		Description: "Run gh, docker, bun, custom CLIs",
		Icon:        "i-mdi-console-line",
	},
	{
		Kind: "connector.http_request", Title: "HTTP Request",
		Description: "REST/webhook outbound",
		Icon:        "i-mdi-earth",
	},
	{
		Kind: "connector.cross_repo", Title: "Cross Repo",
		Description: "Switch repo_path for downstream nodes",
		Icon:        "i-mdi-folder-swap-outline",
	},
	{
		Kind: "connector.notify", Title: "Notify",
		Description: "Send native desktop notification on pass, fail, or completion",
		Icon:        "i-mdi-bell-ring-outline",
	},
	{
		Kind: "sandbox.unkernel", Title: "Unkernel Sandbox",
		Description: "WebAssembly Linux sandbox (GUI / JSPI)",
		Icon:        "i-mdi-linux",
	},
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

type skillSearchRoot struct {
	dir   string
	scope string
}

// DiscoverDetailedSkills lists skills from workspace roots, user roots, and embedded
// Fabrik templates (in priority order, deduplicated by id).
func DiscoverDetailedSkills(repoRoot string) ([]CatalogSkill, error) {
	seen := map[string]CatalogSkill{}
	add := func(id, title, source, summary, scope string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = CatalogSkill{
			ID:      id,
			Title:   title,
			Source:  source,
			Summary: summary,
			Scope:   scope,
		}
	}
	for _, root := range skillSearchRoots(repoRoot) {
		// #nosec G122 -- WalkDir callback reads markdown under known skill roots; symlink
		// traversal is acceptable for local config discovery.
		if werr := filepath.WalkDir(root.dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil //nolint:nilerr // best-effort discovery: skip unreadable entries.
			}
			base := filepath.Base(path)
			var id string
			if base == "SKILL.md" {
				rel, rerr := filepath.Rel(root.dir, path)
				if rerr != nil {
					return nil //nolint:nilerr // best-effort discovery: skip unresolvable paths.
				}
				parts := strings.Split(filepath.ToSlash(rel), "/")
				if len(parts) < 2 {
					return nil
				}
				id = parts[len(parts)-2]
			} else if strings.HasSuffix(base, ".md") || strings.HasSuffix(base, ".mdc") {
				rel, rerr := filepath.Rel(root.dir, path)
				if rerr != nil {
					return nil //nolint:nilerr // best-effort discovery: skip unresolvable paths.
				}
				parts := strings.Split(filepath.ToSlash(rel), "/")
				if len(parts) != 1 {
					return nil
				}
				id = strings.TrimSuffix(strings.TrimSuffix(base, ".mdc"), ".md")
			} else {
				return nil
			}
			// #nosec G304 -- path comes from WalkDir under known skill roots, not user input.
			b, err := os.ReadFile(path)
			if err != nil {
				return nil //nolint:nilerr // best-effort discovery: skip unreadable files.
			}
			body := string(b)
			title, summary := skillMetaFromMarkdown(id, body)
			add(id, title, filepath.Dir(path), summary, root.scope)
			return nil
		}); werr != nil {
			return nil, werr
		}
	}
	for _, p := range tmpl.List("skills") {
		id := strings.TrimSuffix(filepath.Base(p), ".md")
		body, err := tmpl.Read(p)
		if err != nil {
			return nil, err
		}
		title, summary := skillMetaFromMarkdown(id, body)
		add(id, title, "embedded", summary, "fabrik")
	}
	out := make([]CatalogSkill, 0, len(seen))
	for _, s := range seen {
		out = append(out, s)
	}
	scopeRank := func(s string) int {
		switch s {
		case "workspace":
			return 0
		case "user":
			return 1
		default:
			return 2
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := scopeRank(out[i].Scope), scopeRank(out[j].Scope)
		if ri != rj {
			return ri < rj
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func discoverSkills(repoRoot string) ([]CatalogSkill, error) {
	return DiscoverDetailedSkills(repoRoot)
}

func skillSearchRoots(repoRoot string) []skillSearchRoot {
	var roots []skillSearchRoot
	if repoRoot != "" {
		roots = append(roots,
			skillSearchRoot{dir: filepath.Join(repoRoot, ".opencode", "skills"), scope: "workspace"},
			skillSearchRoot{dir: filepath.Join(repoRoot, ".agents", "skills"), scope: "workspace"},
			skillSearchRoot{dir: filepath.Join(repoRoot, ".claude", "skills"), scope: "workspace"},
			skillSearchRoot{dir: filepath.Join(repoRoot, ".cursor", "rules"), scope: "workspace"},
			skillSearchRoot{dir: filepath.Join(repoRoot, "skills"), scope: "workspace"},
		)
	}
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		roots = append(roots,
			skillSearchRoot{dir: filepath.Join(home, ".config", "opencode", "skills"), scope: "user"},
			skillSearchRoot{dir: filepath.Join(home, ".agents", "skills"), scope: "user"},
			skillSearchRoot{dir: filepath.Join(home, ".claude", "skills"), scope: "user"},
		)
	}
	return roots
}

func skillMetaFromMarkdown(id, body string) (title, summary string) {
	title = humanTitle(id)
	rest := body
	if strings.HasPrefix(body, "---\n") || strings.HasPrefix(body, "---\r\n") {
		lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				rest = strings.Join(lines[i+1:], "\n")
				break
			}
			key, val, ok := strings.Cut(lines[i], ":")
			if !ok {
				continue
			}
			val = strings.TrimSpace(strings.Trim(val, `"'`))
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "name":
				if val != "" {
					title = val
				}
			case "description":
				if val != "" {
					summary = val
				}
			}
		}
	}
	if summary == "" {
		summary = firstParagraph(rest)
	}
	if len(summary) > 280 {
		summary = summary[:277] + "..."
	}
	return title, summary
}

// ReadSkillBody loads skill markdown from workspace/user roots first, falling back to embedded Fabrik skills.
func ReadSkillBody(repoRoot, skillID string) (string, error) {
	id := strings.TrimSpace(skillID)
	if id == "" {
		return "", fmt.Errorf("fabrik: skill id required")
	}
	for _, root := range skillSearchRoots(repoRoot) {
		for _, candidate := range []string{
			filepath.Join(root.dir, id, "SKILL.md"),
			filepath.Join(root.dir, id+".md"),
			filepath.Join(root.dir, id+".mdc"),
		} {
			// #nosec G304 -- candidate is a skill path under known roots; id is a skill slug, not a path.
			if b, err := os.ReadFile(candidate); err == nil {
				return string(b), nil
			}
		}
	}
	return SkillTemplate(id)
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