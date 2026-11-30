package canvasacp

import (
	"path/filepath"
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

func antigravityAccessFlags(agent, accessMode string) []string {
	ag := strings.ToLower(strings.TrimSpace(agent))
	if ag == "" {
		ag = "canvas"
	}
	am := strings.ToLower(strings.TrimSpace(accessMode))
	if am == "" || am == "default" {
		am = "full"
	}
	if am == "readonly" {
		am = "read-only"
	}
	switch ag {
	case "plan", "explore", "reviewer", "researcher":
		return []string{"--mode", "plan"}
	default:
		switch am {
		case "read-only":
			return []string{"--mode", "plan"}
		case "auto":
			return []string{"--mode", "auto"}
		case "ask":
			return nil
		default:
			return []string{"--dangerously-skip-permissions"}
		}
	}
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

func antigravityRunArgs(h SessionHandle, userMsg, runtimeDir string) []string {
	return antigravityRunArgsWithOptions(h, AdapterOptions{}, userMsg, runtimeDir)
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
	args = append(args, antigravityAccessFlags(h.Agent, h.AccessMode)...)
	if sid := strings.TrimSpace(h.ProviderSessionID); sid != "" {
		args = append(args, "--conversation", sid)
	}
	args = append(args, "--output-format", "stream-json", "--print="+prompt)
	return args
}
