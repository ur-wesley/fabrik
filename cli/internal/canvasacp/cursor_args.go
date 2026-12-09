package canvasacp

import (
	"fmt"
	"path/filepath"
	"strings"
)

func cursorWorkspaceDir(pluginDir string) string {
	parent := filepath.Dir(pluginDir)
	if filepath.Base(parent) == "cursor-profiles" {
		parent = filepath.Dir(parent)
	}
	return filepath.Join(parent, "cursor-workspace")
}

func cursorWorkspace(h SessionHandle, fallback string) string {
	if rp := strings.TrimSpace(h.RepoPath); rp != "" {
		return rp
	}
	return fallback
}

func cursorAccessFlags(agent, accessMode string) []string {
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
	// --mode ask/plan without --auto-review makes cursor-agent reject every MCP
	// call ("User rejected MCP: fabrik-issue_ready") even with --approve-mcps.
	// --auto-review keeps MCP calls approved (skipApproval) while the mode
	// still restricts edits, so every non-coding tier pairs the two.
	switch ag {
	case "plan":
		return []string{"--auto-review", "--mode", "plan"}
	case "explore", "reviewer", "researcher":
		return []string{"--auto-review", "--mode", "ask"}
	}
	policy := ToolPolicyForAgent(ag)
	if am == "read-only" || policy == ToolPolicyNonCode {
		// Non-code chat agents (canvas, discuss, architect, dispatch)
		// never get --force: they stay in ask mode. general is
		// ToolPolicyCodeEdit now, so full -> --force --sandbox disabled,
		// auto/ask -> --auto-review, read-only -> --auto-review --mode ask.
		return []string{"--auto-review", "--mode", "ask"}
	}
	if policy == ToolPolicyVerifyOnly {
		// queue-verify, tester, verify run gates but must never edit files, so
		// they get auto-approved MCP/shell without the --force escape hatch.
		return []string{"--auto-review"}
	}
	switch am {
	case "auto", "ask":
		return []string{"--auto-review"}
	default:
		return []string{"--force", "--sandbox", "disabled"}
	}
}

func cursorRunArgs(h SessionHandle, userMsg, pluginDir, workspace string) []string {
	return cursorRunArgsWithOptions(h, AdapterOptions{}, userMsg, pluginDir, workspace)
}

func cursorRunArgsWithOptions(h SessionHandle, opts AdapterOptions, userMsg, pluginDir, workspace string) []string {
	prompt := buildCursorPrompt(h, userMsg)
	enabled, level := ResolveThinking(h.ThinkingLevel, opts)
	model := strings.TrimSpace(h.Model)
	if enabled {
		switch level {
		case "minimal", "low", "medium", "high", "xhigh", "max":
			model = withCursorEffort(model, level)
		}
	}
	args := []string{
		"--trust",
		"--workspace", workspace,
		"--plugin-dir", pluginDir,
		"--approve-mcps",
	}
	args = append(args, cursorAccessFlags(h.Agent, h.AccessMode)...)
	args = append(args,
		"-p", prompt,
		"--output-format", "stream-json",
		"--stream-partial-output",
		"--model", model,
	)
	if sid := strings.TrimSpace(h.ProviderSessionID); sid != "" {
		args = append(args, "--resume", sid)
	}
	return args
}

// withCursorEffort updates/inserts effort=<level> inside a parameterized
// bracketed Cursor model slug (e.g. "m[effort=low]").
func withCursorEffort(model, level string) string {
	open := strings.Index(model, "[")
	closeIdx := strings.LastIndex(model, "]")
	if open < 0 || closeIdx < 0 || closeIdx <= open {
		return model
	}
	prefix := model[:open]
	inner := strings.TrimSpace(model[open+1 : closeIdx])
	suffix := model[closeIdx+1:]
	if strings.TrimSpace(suffix) != "" {
		return model
	}
	var parts []string
	if inner != "" {
		for _, p := range strings.Split(inner, ",") {
			t := strings.TrimSpace(p)
			if t == "" {
				continue
			}
			name := t
			if i := strings.Index(t, "="); i >= 0 {
				name = strings.TrimSpace(t[:i])
			}
			if strings.EqualFold(name, "effort") {
				continue
			}
			parts = append(parts, t)
		}
	}
	parts = append(parts, "effort="+level)
	return prefix + "[" + strings.Join(parts, ",") + "]"
}

func buildCursorPrompt(h SessionHandle, userMsg string) string {
	base := buildOpenCodePrompt(h, userMsg)
	agent := strings.ToLower(strings.TrimSpace(h.Agent))
	if agent != "" && agent != "agent" {
		return fmt.Sprintf("Active primary agent mode: %s.\n\n%s", resolveOpenCodeAgent(agent, h.AccessMode), base)
	}
	return base
}
