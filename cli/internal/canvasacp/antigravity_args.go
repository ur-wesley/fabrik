package canvasacp

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
)

func antigravityWorkspaceDir(runtimeDir string) string {
	parent := filepath.Dir(runtimeDir)
	if filepath.Base(parent) == "antigravity-profiles" {
		parent = filepath.Dir(parent)
	}
	return filepath.Join(parent, "antigravity-workspace")
}

func antigravityWorkspace(h SessionHandle, fallback string) string {
	if rp := strings.TrimSpace(h.RepoPath); rp != "" {
		return rp
	}
	return fallback
}

// antigravityAccessFlags maps a chat agent and access mode to agy permission
// flags. agy has no usable mode for headless work: `--mode plan` injects the
// /plan slash command into every prompt and leaves permission_mode at
// request-review, `--mode auto` is rejected on consumer accounts, and asking
// falls back to request-review too, which soft-denies ungranted MCP tools and
// aborts the turn. So the adapter always skips permissions and re-imposes the
// applicable limits through a permissions.deny list in --settings.
func antigravityAccessFlags(agent, accessMode string) []string {
	return antigravityAccessFlagsWithOverrides(agent, accessMode, nil)
}

// antigravityAccessFlagsWithOverrides is antigravityAccessFlags plus the MCP
// servers the session switched off.
func antigravityAccessFlagsWithOverrides(agent, accessMode string, overrides map[string]bool) []string {
	ag := strings.ToLower(strings.TrimSpace(agent))
	if ag == "" {
		ag = "general"
	}
	am := strings.ToLower(strings.TrimSpace(accessMode))
	if am == "" || am == "default" {
		am = "full"
	}
	if am == "readonly" {
		am = "read-only"
	}
	flags := []string{"--dangerously-skip-permissions"}
	if settings := antigravitySettingsJSON(antigravityDenyRules(ag, am, overrides)); settings != "" {
		flags = append(flags, "--settings", settings)
	}
	return flags
}

// antigravityDenyRules computes the deny patterns for --settings, sorted and
// deduplicated so the argv is stable across runs. write_file(*) also blocks
// edit_file in agy, and command(*) blocks every shell invocation.
func antigravityDenyRules(ag, am string, overrides map[string]bool) []string {
	var deny []string
	switch {
	case am == "read-only":
		// Read-only keeps read tools but no shell, no writes, no Fabrik mutations.
		deny = append(deny, "command(*)", "write_file(*)")
		for _, name := range claudeFabrikWriteTools {
			deny = append(deny, "mcp(fabrik/"+name+")")
		}
	case ToolPolicyForAgent(ag) == ToolPolicyNonCode:
		// Chat agents plan instead of editing: no shell, no file writes.
		deny = append(deny, "command(*)", "write_file(*)")
	case ToolPolicyForAgent(ag) == ToolPolicyVerifyOnly:
		// Verify needs test/lint/build commands but must not change files.
		deny = append(deny, "write_file(*)")
	}
	for name, enabled := range overrides {
		clean := strings.TrimSpace(name)
		if clean != "" && !enabled {
			deny = append(deny, "mcp("+clean+"/*)")
		}
	}
	seen := make(map[string]bool, len(deny))
	out := make([]string, 0, len(deny))
	for _, rule := range deny {
		if seen[rule] {
			continue
		}
		seen[rule] = true
		out = append(out, rule)
	}
	sort.Strings(out)
	return out
}

// antigravitySettingsJSON renders the deny list as the --settings payload agy
// accepts. An empty deny list returns "" so no flag is passed.
func antigravitySettingsJSON(deny []string) string {
	if len(deny) == 0 {
		return ""
	}
	raw, err := json.Marshal(map[string]map[string][]string{
		"permissions": {"deny": deny},
	})
	if err != nil {
		return ""
	}
	return string(raw)
}

func antigravityModelHasEffortSuffix(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	for _, suffix := range []string{"-low", "-medium", "-high", "-xhigh", "-max"} {
		if strings.HasSuffix(m, suffix) {
			return true
		}
	}
	return false
}

func antigravityEffortFlag(model string, thinkingEnabled bool, level string) string {
	if !thinkingEnabled || antigravityModelHasEffortSuffix(model) {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "minimal", "low":
		return "low"
	case "medium", "high", "xhigh", "max":
		return strings.ToLower(strings.TrimSpace(level))
	default:
		return ""
	}
}

func antigravityRunArgsWithOptions(h SessionHandle, opts AdapterOptions, userMsg, runtimeDir string) []string {
	prompt := buildOpenCodePrompt(h, userMsg)
	agent := resolveOpenCodeAgent(h.Agent, h.AccessMode)
	enabled, level := ResolveThinking(h.ThinkingLevel, opts)
	model := strings.TrimSpace(h.Model)

	args := []string{
		"--add-dir", runtimeDir,
		"--agent", agent,
		"--model", model,
	}
	if eff := antigravityEffortFlag(model, enabled, level); eff != "" {
		args = append(args, "--effort", eff)
	}
	args = append(args, antigravityAccessFlagsWithOverrides(h.Agent, h.AccessMode, h.MCPOverrides)...)
	if sid := strings.TrimSpace(h.ProviderSessionID); sid != "" {
		args = append(args, "--conversation", sid)
	}
	args = append(args, "--output-format", "stream-json", "--print="+prompt)
	return args
}
