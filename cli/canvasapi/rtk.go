package canvasapi

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/rtk"
)

// RTKStatus re-exports rtk binary health and configuration state for Wails/CLI.
type RTKStatus = rtk.Status

// RTKGainSummary re-exports `rtk gain --format json` statistics for Wails/CLI.
type RTKGainSummary = rtk.GainSummary

// CheckRTK probes the active rtk binary and returns its status + configured toggles.
func CheckRTK() RTKStatus {
	ctx := background()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	return rtk.Check(ctx, cfg.RTK.Enabled, cfg.RTK.AutoRewriteWorkflows, cfg.RTK.UltraCompact, cfg.RTK.BinaryPath)
}

// InstallOrUpdateRTK downloads and SHA-256-verifies rtk into ~/.fabrik/bin.
func InstallOrUpdateRTK() (RTKStatus, error) {
	ctx := background()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	st, err := rtk.InstallOrUpdate(ctx, rtk.InstallOptions{CustomPath: cfg.RTK.BinaryPath})
	if err != nil {
		return CheckRTK(), err
	}
	st.Enabled = cfg.RTK.Enabled
	st.AutoRewriteWorkflows = cfg.RTK.AutoRewriteWorkflows
	st.UltraCompact = cfg.RTK.UltraCompact
	RefreshACPFromConfig(cfg)
	return st, nil
}

// StageBundledRTK copies an adjacent bundled rtk sidecar to ~/.fabrik/bin when missing or older.
func StageBundledRTK() (bool, error) {
	ctx := background()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	return rtk.StageBundledToManaged(ctx, rtk.ResolveOptions{CustomPath: cfg.RTK.BinaryPath})
}

// GetRTKGain queries `rtk gain --format json` (globally, or scoped to repoPath when non-empty).
func GetRTKGain(repoPath string) RTKGainSummary {
	ctx := background()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	bin, src := rtk.ResolveCandidate(cfg.RTK.BinaryPath)
	if bin == "" || src == "missing" {
		return RTKGainSummary{ProjectOnly: strings.TrimSpace(repoPath) != ""}
	}
	return rtk.GetGain(ctx, bin, strings.TrimSpace(repoPath))
}

// ResolvedRTKEnv returns PATH/RTK_BIN overrides when rtk is enabled and resolved, or nil.
func ResolvedRTKEnv() []string {
	return resolvedRTKEnv(background())
}

// resolvedRTKEnv is the context-aware form for callers that already hold a ctx.
func resolvedRTKEnv(ctx context.Context) []string {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	if !cfg.RTK.Enabled {
		return nil
	}
	bin, src := rtk.ResolveCandidate(cfg.RTK.BinaryPath)
	if bin == "" || src == "missing" {
		return nil
	}
	injected := rtk.PrependPathEnv(os.Environ(), bin)
	var out []string
	for _, kv := range injected {
		k, _, ok := strings.Cut(kv, "=")
		if ok && (strings.EqualFold(k, "PATH") || k == "RTK_BIN") {
			out = append(out, kv)
		}
	}
	return out
}

func injectRTKIntoEnvMap(cfg canvasstore.CanvasConfig, base map[string]string) map[string]string {
	if !cfg.RTK.Enabled {
		return base
	}
	bin, src := rtk.ResolveCandidate(cfg.RTK.BinaryPath)
	if bin == "" || src == "missing" {
		return base
	}
	out := make(map[string]string, len(base)+2)
	pathKey := "PATH"
	curPath := os.Getenv("PATH")
	for k, v := range base {
		out[k] = v
		if strings.EqualFold(k, "PATH") {
			pathKey = k
			curPath = v
		}
	}
	dir := filepath.Clean(filepath.Dir(bin))
	sep := string(os.PathListSeparator)
	hasDir := false
	for _, part := range strings.Split(curPath, sep) {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		clean := filepath.Clean(p)
		if (runtime.GOOS == "windows" && strings.EqualFold(clean, dir)) || clean == dir {
			hasDir = true
			break
		}
	}
	if !hasDir {
		if strings.TrimSpace(curPath) == "" {
			out[pathKey] = dir
		} else {
			out[pathKey] = dir + sep + curPath
		}
	}
	out["RTK_BIN"] = filepath.Clean(bin)
	return out
}
