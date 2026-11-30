package rtk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

const probeTimeout = 2500 * time.Millisecond

// Status reports resolved binary presence, version, source, and configured toggles.
type Status struct {
	Version              string `json:"version"`
	ResolvedPath         string `json:"resolved_path"`
	Source               string `json:"source"`
	ManagedInstallPath   string `json:"managed_install_path"`
	Error                string `json:"error,omitempty"`
	Installed            bool   `json:"installed"`
	Enabled              bool   `json:"enabled"`
	AutoRewriteWorkflows bool   `json:"auto_rewrite_workflows"`
	UltraCompact         bool   `json:"ultra_compact"`
}

// GainSummary mirrors `rtk gain --format json` output.
//
//nolint:govet // fieldalignment: stable JSON field order; layout churn not worth it.
type GainSummary struct {
	TotalCommands int     `json:"total_commands"`
	TotalInput    int64   `json:"total_input"`
	TotalOutput   int64   `json:"total_output"`
	TotalSaved    int64   `json:"total_saved"`
	AvgSavingsPct float64 `json:"avg_savings_pct"`
	TotalTimeMS   int64   `json:"total_time_ms"`
	AvgTimeMS     int64   `json:"avg_time_ms"`
	Available     bool    `json:"available"`
	ProjectOnly   bool    `json:"project_only"`
	Error         string  `json:"error,omitempty"`
}

// ProbeVersion runs `rtk --version` and returns the parsed semver token.
func ProbeVersion(ctx context.Context, bin string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, "--version")
	iexec.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(cctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("rtk --version timed out")
		}
		return "", err
	}
	return ParseVersion(stdout.String() + "\n" + stderr.String()), nil
}

// ParseVersion extracts the version string from `rtk --version` output.
func ParseVersion(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 {
			continue
		}
		if strings.EqualFold(fields[0], "rtk") || strings.EqualFold(fields[0], "rtk.exe") {
			if len(fields) >= 2 {
				return strings.TrimPrefix(fields[1], "v")
			}
		}
		if strings.HasPrefix(fields[0], "v") {
			return strings.TrimPrefix(fields[0], "v")
		}
	}
	return ""
}

// Check inspects the currently resolved rtk binary with default paths.
func Check(ctx context.Context, enabled, autoRewrite, ultraCompact bool, customPath string) Status {
	return CheckWithOptions(ctx, enabled, autoRewrite, ultraCompact, ResolveOptions{CustomPath: customPath})
}

// CheckWithOptions inspects rtk using injectable test seams.
func CheckWithOptions(ctx context.Context, enabled, autoRewrite, ultraCompact bool, opts ResolveOptions) Status {
	managed := opts.ManagedPath
	if managed == "" {
		if m, err := ManagedBinPath(); err == nil {
			managed = m
		}
	}
	resolved, source := ResolveCandidateWithOptions(opts)
	st := Status{
		Installed:            resolved != "",
		ResolvedPath:         resolved,
		Source:               source,
		ManagedInstallPath:   managed,
		Enabled:              enabled,
		AutoRewriteWorkflows: autoRewrite,
		UltraCompact:         ultraCompact,
	}
	if resolved == "" {
		return st
	}
	ver, err := ProbeVersion(ctx, resolved)
	if err != nil {
		st.Error = err.Error()
		return st
	}
	st.Version = ver
	return st
}

// GetGain runs `rtk gain --format json` (scoped to projectDir when non-empty).
func GetGain(ctx context.Context, rtkBin, projectDir string) GainSummary {
	projectOnly := strings.TrimSpace(projectDir) != ""
	out := GainSummary{ProjectOnly: projectOnly}
	if strings.TrimSpace(rtkBin) == "" {
		return out
	}

	cctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	args := []string{"gain"}
	if projectOnly {
		args = append(args, "--project")
	}
	args = append(args, "--format", "json")

	cmd := exec.CommandContext(cctx, rtkBin, args...)
	iexec.HideWindow(cmd)
	if projectOnly {
		cmd.Dir = projectDir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		out.Error = msg
		return out
	}
	var payload struct {
		Summary struct {
			TotalCommands int     `json:"total_commands"`
			TotalInput    int64   `json:"total_input"`
			TotalOutput   int64   `json:"total_output"`
			TotalSaved    int64   `json:"total_saved"`
			AvgSavingsPct float64 `json:"avg_savings_pct"`
			TotalTimeMS   int64   `json:"total_time_ms"`
			AvgTimeMS     int64   `json:"avg_time_ms"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &payload); err != nil {
		out.Error = fmt.Sprintf("parse rtk gain: %v", err)
		return out
	}
	out.Available = true
	out.TotalCommands = payload.Summary.TotalCommands
	out.TotalInput = payload.Summary.TotalInput
	out.TotalOutput = payload.Summary.TotalOutput
	out.TotalSaved = payload.Summary.TotalSaved
	out.AvgSavingsPct = payload.Summary.AvgSavingsPct
	out.TotalTimeMS = payload.Summary.TotalTimeMS
	out.AvgTimeMS = payload.Summary.AvgTimeMS
	return out
}
