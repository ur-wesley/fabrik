package flowtrigger

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

const (
	hookMarkerBegin = "# BEGIN FABRIK FLOW HOOK"
	hookMarkerEnd   = "# END FABRIK FLOW HOOK"
)

// SupportedGitHooks lists all git hooks managed by Flow Studio.
//
//nolint:gochecknoglobals // immutable hook event list shared across CLI and GUI.
var SupportedGitHooks = []string{
	"pre-commit",
	"post-commit",
	"pre-push",
	"post-checkout",
	"post-merge",
}

type GitHookEntry struct {
	Event     string   `json:"event"`
	Workflows []string `json:"workflows,omitempty"`
	Installed bool     `json:"installed"`
	Blocking  bool     `json:"blocking"`
}

type GitHooksStatus struct {
	RepoPath  string         `json:"repo_path"`
	HooksDir  string         `json:"hooks_dir"`
	Hooks     []GitHookEntry `json:"hooks"`
	AllSynced bool           `json:"all_synced"`
}

type GitHookDispatchResult struct {
	Message string   `json:"message,omitempty"`
	RunIDs  []string `json:"run_ids,omitempty"`
	Matched int      `json:"matched"`
	Failed  int      `json:"failed"`
	Blocked bool     `json:"blocked"`
}

// ResolveHooksDir resolves the active git hooks directory respecting core.hooksPath.
func ResolveHooksDir(ctx context.Context, repoPath string) (string, error) {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return "", fmt.Errorf("fabrik: repo path required")
	}
	// #nosec G204 G702 -- fixed git binary with constant flags against validated repoPath.
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "rev-parse", "--git-path", "hooks")
	iexec.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("fabrik: resolve git hooks path: %w", err)
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return "", fmt.Errorf("fabrik: empty git hooks path")
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(repo, filepath.FromSlash(p))
	}
	return filepath.Clean(p), nil
}

func hookScriptBlock(event string) string {
	return fmt.Sprintf(`%s
if command -v fabrik >/dev/null 2>&1; then
  fabrik flow trigger git-hook %s --repo "$(pwd)" -- "$@" || exit $?
fi
%s`, hookMarkerBegin, event, hookMarkerEnd)
}

// InstallHooks writes or updates the managed Fabrik block for each requested hook event.
func InstallHooks(ctx context.Context, repoPath string, events []string) (GitHooksStatus, error) {
	hooksDir, err := ResolveHooksDir(ctx, repoPath)
	if err != nil {
		return GitHooksStatus{}, err
	}
	if err := os.MkdirAll(hooksDir, 0o750); err != nil {
		return GitHooksStatus{}, err
	}
	targetSet := map[string]bool{}
	for _, ev := range events {
		clean := strings.TrimSpace(ev)
		if isSupportedGitHook(clean) {
			targetSet[clean] = true
		}
	}
	for _, ev := range SupportedGitHooks {
		if !targetSet[ev] {
			continue
		}
		hookPath := filepath.Join(hooksDir, ev)
		existing := ""
		// #nosec G304 -- hookPath is inside git-resolved hooksDir for a constant SupportedGitHooks name.
		if raw, rerr := os.ReadFile(hookPath); rerr == nil {
			existing = string(raw)
		}
		updated := upsertHookBlock(existing, hookScriptBlock(ev))
		// #nosec G306 G703 -- hook files need 0755; path is inside the resolved hooks dir.
		if werr := os.WriteFile(hookPath, []byte(updated), 0o755); werr != nil {
			return GitHooksStatus{}, werr
		}
	}
	desired := map[string][]string{}
	for ev := range targetSet {
		desired[ev] = []string{"requested"}
	}
	return HooksStatus(ctx, repoPath, desired, nil)
}

// UninstallHooks removes managed Fabrik blocks from all supported git hook files in repoPath.
func UninstallHooks(ctx context.Context, repoPath string) (GitHooksStatus, error) {
	hooksDir, err := ResolveHooksDir(ctx, repoPath)
	if err != nil {
		return GitHooksStatus{}, err
	}
	for _, ev := range SupportedGitHooks {
		hookPath := filepath.Join(hooksDir, ev)
		// #nosec G304 -- hookPath is inside git-resolved hooksDir for a constant SupportedGitHooks name.
		raw, rerr := os.ReadFile(hookPath)
		if rerr != nil {
			continue
		}
		cleaned, empty := removeHookBlock(string(raw))
		if empty {
			_ = os.Remove(hookPath) //nolint:errcheck // best-effort removal of an emptied managed hook file.
			continue
		}
		// #nosec G306 G703 -- hook files need 0755; path is inside the resolved hooks dir.
		if werr := os.WriteFile(hookPath, []byte(cleaned), 0o755); werr != nil {
			return GitHooksStatus{}, werr
		}
	}
	return HooksStatus(ctx, repoPath, nil, nil)
}

// HooksStatus reports installed vs desired hook coverage for repoPath.
func HooksStatus(ctx context.Context, repoPath string, desiredWorkflows map[string][]string,
	blockingEvents map[string]bool) (GitHooksStatus, error) {
	hooksDir, err := ResolveHooksDir(ctx, repoPath)
	if err != nil {
		return GitHooksStatus{}, err
	}
	st := GitHooksStatus{
		RepoPath:  repoPath,
		HooksDir:  hooksDir,
		AllSynced: true,
	}
	for _, ev := range SupportedGitHooks {
		hookPath := filepath.Join(hooksDir, ev)
		installed := false
		// #nosec G304 -- hookPath is inside git-resolved hooksDir for a constant SupportedGitHooks name.
		if raw, rerr := os.ReadFile(hookPath); rerr == nil {
			installed = strings.Contains(string(raw), hookMarkerBegin)
		}
		wfs := desiredWorkflows[ev]
		if len(wfs) > 0 && !installed {
			st.AllSynced = false
		}
		st.Hooks = append(st.Hooks, GitHookEntry{
			Event:     ev,
			Installed: installed,
			Blocking:  blockingEvents[ev],
			Workflows: wfs,
		})
	}
	return st, nil
}

func isSupportedGitHook(ev string) bool {
	for _, s := range SupportedGitHooks {
		if s == ev {
			return true
		}
	}
	return false
}

func upsertHookBlock(existing, block string) string {
	cleaned, _ := removeHookBlock(existing)
	cleaned = strings.TrimRight(cleaned, "\r\n")
	if strings.TrimSpace(cleaned) == "" {
		return "#!/bin/sh\n" + block + "\n"
	}
	return cleaned + "\n\n" + block + "\n"
}

func removeHookBlock(raw string) (string, bool) {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	start := strings.Index(norm, hookMarkerBegin)
	end := strings.Index(norm, hookMarkerEnd)
	if start >= 0 && end >= start {
		after := end + len(hookMarkerEnd)
		before := strings.TrimRight(norm[:start], "\n")
		rest := strings.TrimLeft(norm[after:], "\n")
		if before == "" {
			norm = rest
		} else if rest == "" {
			norm = before
		} else {
			norm = before + "\n\n" + rest
		}
	}
	trimmed := strings.TrimSpace(norm)
	onlyShebang := trimmed == "" || trimmed == "#!/bin/sh" || trimmed == "#!/usr/bin/env sh" || trimmed == "#!/bin/bash"
	if norm != "" && !strings.HasSuffix(norm, "\n") {
		norm += "\n"
	}
	return norm, onlyShebang
}

// CollectGitContext gathers branch, HEAD sha, commit message, and changed files for a git hook run.
func CollectGitContext(ctx context.Context, repoPath, event string, args []string) map[string]any {
	branch := gitOutput(ctx, repoPath, "rev-parse", "--abbrev-ref", "HEAD")
	sha := gitOutput(ctx, repoPath, "rev-parse", "--short", "HEAD")
	msg := gitOutput(ctx, repoPath, "log", "-1", "--pretty=%s")

	var files []string
	switch event {
	case "pre-commit":
		files = gitLines(ctx, repoPath, "diff", "--cached", "--name-only")
	case "post-commit", "pre-push", "post-merge":
		files = gitLines(ctx, repoPath, "diff", "--name-only", "HEAD~1..HEAD")
		if len(files) == 0 {
			files = gitLines(ctx, repoPath, "diff", "--name-only")
		}
	default:
		files = gitLines(ctx, repoPath, "status", "--porcelain")
	}

	return map[string]any{
		"hook":           event,
		"branch":         branch,
		"sha":            sha,
		"commit_message": msg,
		"files":          files,
		"args":           args,
	}
}

func gitOutput(ctx context.Context, repoPath string, args ...string) string {
	// #nosec G204 G702 -- fixed git binary with constant read-only flags.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repoPath}, args...)...)
	iexec.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(bytes.TrimSpace(out)))
}

func gitLines(ctx context.Context, repoPath string, args ...string) []string {
	raw := gitOutput(ctx, repoPath, args...)
	if raw == "" {
		return nil
	}
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		clean := strings.TrimSpace(line)
		if clean != "" {
			out = append(out, filepath.ToSlash(clean))
		}
	}
	return out
}
