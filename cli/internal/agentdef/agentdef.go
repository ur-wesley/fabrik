// Package agentdef is the single source of truth for Fabrik agent metadata.
//
// Every agent template (tmpl agents/<name>.md) carries YAML frontmatter
// (description, role, edit, bash, delegates, model, steps). All host
// renderers (Cursor, Antigravity/Gemini, Pi, OpenCode, DeepSeek) derive their
// files from it, so descriptions and permissions never drift between apps.
package agentdef

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

// ManagedMarker tags files Fabrik wrote, so re-init may refresh them while
// leaving hand-edited files alone.
const ManagedMarker = "<!-- fabrik:managed -->"

// Build orchestration constants shared across agentdef, canvasstore, and canvasacp.
const (
	BuildOrchestratorOrchestrator = "orchestrator"
	BuildOrchestratorQueueBuild   = "queue-build"
	BuildOrchestratorBuild        = "build"
)

// BuildOrchestrators lists supported build coordinator modes.
//
//nolint:gochecknoglobals // public API list, intentionally package-level and read-only.
var BuildOrchestrators = []string{
	BuildOrchestratorOrchestrator,
	BuildOrchestratorQueueBuild,
	BuildOrchestratorBuild,
}

// BuildSubagents lists every coding subagent selectable for build orchestration.
//
//nolint:gochecknoglobals // public API list, intentionally package-level and read-only.
var BuildSubagents = []string{
	"explore",
	"researcher",
	"planner",
	"builder",
	"tester",
	"reviewer",
	"style-smells",
	"security",
	"briefer",
}

// DefaultBuildSubagents lists the Standard Wave subagent preset.
//
//nolint:gochecknoglobals // public API list, intentionally package-level and read-only.
var DefaultBuildSubagents = []string{
	"explore",
	"builder",
	"tester",
	"reviewer",
}

// IsBuildSubagent reports whether name is a recognized coding build subagent.
func IsBuildSubagent(name string) bool {
	clean := strings.ToLower(strings.TrimSpace(name))
	for _, s := range BuildSubagents {
		if s == clean {
			return true
		}
	}
	return false
}

// SubagentModelInherit forces a subagent to inherit the primary/job model even when
// its template defaults to the fast tier. SubagentModelFast delegates to FastModel.
const (
	SubagentModelInherit = "inherit"
	SubagentModelFast    = "fast"
)

// OpenCodeRenderOptions customizes rendered OpenCode agent permissions and model tiers.
//
//nolint:govet // fieldalignment: stable option order; layout churn not worth it.
type OpenCodeRenderOptions struct {
	AllowedDelegates  []string // nil = use d.Delegates; non-nil = exact allowlist (empty denies all)
	FastModel         string   // optional model ID assigned when d.Model == "fast" or override == "fast"
	ModelOverride     string   // optional explicit model ID, "fast", or "inherit"
	ExternalDirectory bool     // set external_directory: "allow" when true
}

// ResolveSubagentModel resolves the concrete model ID for a subagent given its
// template tier (`defModel`), optional per-subagent override (`override`), and
// configured `fastModel`. Returns "" when the subagent should inherit the primary model.
func ResolveSubagentModel(defModel, override, fastModel string) string {
	ov := strings.TrimSpace(override)
	fm := strings.TrimSpace(fastModel)
	switch strings.ToLower(ov) {
	case SubagentModelInherit:
		return ""
	case SubagentModelFast:
		return fm
	case "":
		if strings.EqualFold(strings.TrimSpace(defModel), SubagentModelFast) {
			return fm
		}
		return ""
	default:
		return ov
	}
}

// Def is one agent: parsed frontmatter plus prompt body (no frontmatter).
//
//nolint:govet // fieldalignment: stable schema order matching YAML; layout churn not worth it.
type Def struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Role        string   `yaml:"role"`      // primary | subagent
	Edit        bool     `yaml:"edit"`      // may modify files
	Bash        []string `yaml:"bash"`      // allowlist; empty = deny; ["*"] = allow all
	Delegates   []string `yaml:"delegates"` // subagents it may spawn
	Model       string   `yaml:"model"`     // fast | inherit
	Steps       int      `yaml:"steps"`     // max agent iterations (0 = host default)
	Body        string   `yaml:"-"`
}

// Primary reports whether the agent is user-selectable (not a worker).
func (d Def) Primary() bool { return d.Role == "primary" }

// Parse splits frontmatter from a template body.
func Parse(name, src string) (Def, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	d := Def{Name: name, Role: "subagent", Model: "inherit"}
	if !strings.HasPrefix(src, "---\n") {
		return d, fmt.Errorf("agent %s: missing frontmatter", name)
	}
	end := strings.Index(src[4:], "\n---\n")
	if end < 0 {
		return d, fmt.Errorf("agent %s: unterminated frontmatter", name)
	}
	if err := yaml.Unmarshal([]byte(src[4:4+end]), &d); err != nil {
		return d, fmt.Errorf("agent %s: %w", name, err)
	}
	d.Name = name
	d.Body = strings.TrimLeft(src[4+end+5:], "\n")
	if d.Description == "" {
		return d, fmt.Errorf("agent %s: empty description", name)
	}
	return d, nil
}

// Load parses the embedded template agents/<name>.md.
func Load(name string) (Def, error) {
	src, err := tmpl.Read("agents/" + name + ".md")
	if err != nil {
		return Def{}, err
	}
	return Parse(name, src)
}

// Roster loads every non-shared agent in the given order (cta/contract are
// shared fragments, not agents).
func Roster(names []string) ([]Def, error) {
	var out []Def
	for _, n := range names {
		if IsShared(n) {
			continue
		}
		d, err := Load(n)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// IsShared reports shared prompt fragments that are not agents.
func IsShared(name string) bool { return name == "cta" || name == "contract" }

// Prompt is the full system prompt: body plus, for workers, the shared
// handoff contract.
func (d Def) Prompt() string {
	if d.Primary() {
		return normalizeLines(d.Body)
	}
	c, err := tmpl.Read("agents/contract.md")
	if err != nil {
		return normalizeLines(d.Body)
	}
	c = normalizeLines(c)
	body := normalizeLines(d.Body)
	return strings.TrimRight(body, "\n") + "\n\n" + strings.TrimLeft(c, "\n")
}

// normalizeLines canonicalizes embedded template output to LF so generated
// files are stable regardless of git core.autocrlf checkout conversions.
func normalizeLines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// ReadOnly mirrors Cursor's `readonly`: no edits and no state-changing shell.
func (d Def) ReadOnly() bool {
	if d.Edit {
		return false
	}
	for _, p := range d.Bash {
		if !strings.HasPrefix(p, "git ") {
			return false
		}
	}
	return true
}

// Managed wraps a rendered file with the managed marker after frontmatter.
func Managed(frontmatter, body string) string {
	return frontmatter + ManagedMarker + "\n\n" + body
}

// IsManaged reports whether an existing file may be refreshed: it carries the
// marker or is a legacy 3-line `fabrik show agent` placeholder.
func IsManaged(content string) bool {
	return strings.Contains(content, ManagedMarker) ||
		strings.Contains(content, "Run: fabrik show agent ")
}

// Cursor renders .cursor/agents/<name>.md.
func (d Def) Cursor() string {
	return d.CursorWithModel("", "")
}

// CursorWithModel renders .cursor/agents/<name>.md with an optional per-subagent
// model override and fast-tier fallback model.
func (d Def) CursorWithModel(override, fastModel string) string {
	model := ResolveSubagentModel(d.Model, override, fastModel)
	if model == "" {
		switch strings.ToLower(strings.TrimSpace(override)) {
		case SubagentModelInherit:
			model = SubagentModelInherit
		case SubagentModelFast:
			model = SubagentModelFast
		default:
			model = strings.TrimSpace(d.Model)
			if model == "" {
				model = SubagentModelInherit
			}
		}
	}
	fm := fmt.Sprintf(
		"---\nname: %s\ndescription: %s\nmodel: %s\nreadonly: %t\n---\n\n",
		d.Name, yamlStr(d.Description), model, d.ReadOnly(),
	)
	return Managed(fm, d.Prompt())
}

// Antigravity renders .agents/agents and .gemini/agents files. Only primary
// agents are main agents; workers are subagents only.
func (d Def) Antigravity() string {
	return d.AntigravityWithModel("", "")
}

// AntigravityWithModel renders an Antigravity agent markdown file with an optional
// concrete model assignment when resolved from override/fastModel.
func (d Def) AntigravityWithModel(override, fastModel string) string {
	model := ResolveSubagentModel(d.Model, override, fastModel)
	if model != "" {
		fm := fmt.Sprintf(
			"---\nname: %q\ndescription: %q\nmainAgent: %t\nsubagent: true\nmodel: %q\n---\n\n",
			d.Name, d.Description, d.Primary(), model,
		)
		return Managed(fm, d.Prompt())
	}
	fm := fmt.Sprintf(
		"---\nname: %q\ndescription: %q\nmainAgent: %t\nsubagent: true\n---\n\n",
		d.Name, d.Description, d.Primary(),
	)
	return Managed(fm, d.Prompt())
}

// Pi renders .pi/agent/agents/<name>.md (name + description frontmatter).
func (d Def) Pi() string {
	fm := fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\n", d.Name, yamlStr(d.Description))
	return Managed(fm, d.Prompt())
}

// OpenCode renders one entry of opencode.json's `agent` map.
func (d Def) OpenCode() map[string]any {
	return d.OpenCodeWithOptions(OpenCodeRenderOptions{})
}

// OpenCodeWithOptions renders one entry of opencode.json's `agent` map with
// optional delegate allowlist overrides, fast-tier model assignment, and external_directory.
func (d Def) OpenCodeWithOptions(opts OpenCodeRenderOptions) map[string]any {
	perm := map[string]any{"edit": allowDeny(d.Edit)}
	switch {
	case len(d.Bash) == 0:
		perm["bash"] = "deny"
	case len(d.Bash) == 1 && d.Bash[0] == "*":
		perm["bash"] = "allow"
	default:
		b := map[string]any{"*": "deny"}
		for _, p := range d.Bash {
			b[p] = "allow"
		}
		perm["bash"] = b
	}
	if d.Name == "researcher" {
		perm["webfetch"] = "allow"
	}
	if opts.ExternalDirectory {
		perm["external_directory"] = "allow"
	}
	delegates := d.Delegates
	if opts.AllowedDelegates != nil {
		delegates = opts.AllowedDelegates
	}
	if opts.AllowedDelegates != nil || len(delegates) > 0 {
		t := map[string]any{"*": "deny"}
		for _, n := range delegates {
			clean := strings.TrimSpace(n)
			if clean != "" {
				t[clean] = "allow"
			}
		}
		perm["task"] = t
	}
	mode := "subagent"
	if d.Primary() {
		mode = "primary"
	}
	entry := map[string]any{
		"description": d.Description,
		"mode":        mode,
		"permission":  perm,
		"prompt":      d.Prompt(),
	}
	if d.Steps > 0 {
		entry["steps"] = d.Steps
	}
	if model := ResolveSubagentModel(d.Model, opts.ModelOverride, opts.FastModel); model != "" {
		entry["model"] = model
	}
	return entry
}

// OpenCodeConfig builds the complete opencode.json document for the given
// agent roster names.
func OpenCodeConfig(names []string) (map[string]any, error) {
	roster, err := Roster(names)
	if err != nil {
		return nil, err
	}
	agents := make(map[string]any, len(roster))
	for _, d := range roster {
		agents[d.Name] = d.OpenCode()
	}
	return map[string]any{
		"$schema":       "https://opencode.ai/config.json",
		"default_agent": "plan",
		"agent":         agents,
		"mcp": map[string]any{
			"fabrik": map[string]any{
				"type":    "local",
				"command": []string{"fabrik", "mcp"},
				"enabled": true,
			},
		},
	}, nil
}

func allowDeny(b bool) string {
	if b {
		return "allow"
	}
	return "deny"
}

// yamlStr quotes a scalar only when YAML would misparse it.
func yamlStr(s string) string {
	if strings.ContainsAny(s, ":#\"'") || strings.HasPrefix(s, "-") {
		return fmt.Sprintf("%q", s)
	}
	return s
}
