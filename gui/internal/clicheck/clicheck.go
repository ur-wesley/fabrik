package clicheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/clirunner"
	"github.com/ur-wesley/fabrik/gui/internal/proc"
)

const (
	probeTimeout = 5 * time.Second
	// installTimeout bounds a whole install/update (download, verify, swap).
	installTimeout = 10 * time.Minute
)

// updateCLI is the install/update entry point. A var so tests can stub it.
//
//nolint:gochecknoglobals // install entry point as a var so tests can stub it.
var updateCLI = canvasapi.UpdateCLI

// CLIStatus describes the detected Fabrik CLI binary, capabilities, and version alignment.
type CLIStatus struct {
	Status             string   `json:"status"` // "ok" | "missing" | "outdated" | "mismatch" | "broken"
	GUIVersion         string   `json:"gui_version"`
	CLIVersion         string   `json:"cli_version"`
	ResolvedPath       string   `json:"resolved_path"`
	Source             string   `json:"source"`
	ManagedInstallPath string   `json:"managed_install_path"`
	CustomPath         string   `json:"custom_path"`
	Warning            string   `json:"warning,omitempty"`
	Error              string   `json:"error,omitempty"`
	AttemptedPaths     []string `json:"attempted_paths"`
	SupportsMCP        bool     `json:"supports_mcp"`
	SupportsSnapshot   bool     `json:"supports_snapshot"`
}

// ProbeFn runs a CLI subcommand against bin and returns combined output and error.
type ProbeFn func(ctx context.Context, bin string, args ...string) (string, error)

// Options provides injectable seams for unit tests.
type Options struct {
	Probe            ProbeFn
	APIBase          string
	DownloadBase     string
	VerifyRun        func(ctx context.Context, exe string) (string, error)
	HTTPClient       *http.Client
	PlatformKey      func() (string, error)
	ManagedPath      string
	ResolveCandidate func(repo string) (string, string)
	AttemptedPaths   func(repo string) []string
	CustomPath       string
}

func defaultProbe(ctx context.Context, bin string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, args...) //nolint:gosec // resolved CLI path, fixed probe args
	proc.HideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	combined := strings.TrimSpace(stdout.String() + "\n" + stderr.String())
	if errors.Is(cctx.Err(), context.DeadlineExceeded) {
		return combined, fmt.Errorf("command timed out after %s", probeTimeout)
	}
	return combined, err
}

func (o *Options) withDefaults() Options {
	out := *o
	if out.Probe == nil {
		out.Probe = defaultProbe
	}
	if out.ManagedPath == "" {
		if p, err := clirunner.ManagedBinPath(); err == nil {
			out.ManagedPath = p
		}
	}
	if out.ResolveCandidate == nil {
		out.ResolveCandidate = clirunner.ResolveCandidate
	}
	if out.AttemptedPaths == nil {
		out.AttemptedPaths = clirunner.AttemptedPaths
	}
	if out.CustomPath == "" {
		out.CustomPath = clirunner.LoadCustomBinPath()
	}
	return out
}

// ParseCLIVersion extracts the version token from `fabrik version` output.
func ParseCLIVersion(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) == 0 {
			continue
		}
		if strings.EqualFold(fields[0], "fabrik") && len(fields) >= 2 {
			return strings.TrimPrefix(fields[1], "v")
		}
		if strings.HasPrefix(fields[0], "v") || fields[0] == "dev" {
			return strings.TrimPrefix(fields[0], "v")
		}
	}
	return ""
}

func normSemver(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "dev" {
		return ""
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !semver.IsValid(v) {
		return ""
	}
	return v
}

func classifyStatus(guiVersion, cliVersion string, supportsMCP, supportsSnapshot bool, probeErr string) string {
	if probeErr != "" || !supportsMCP || !supportsSnapshot || cliVersion == "" {
		return "broken"
	}
	gNorm := normSemver(guiVersion)
	cNorm := normSemver(cliVersion)
	if gNorm != "" && cNorm != "" {
		cmp := semver.Compare(cNorm, gNorm)
		switch {
		case cmp == 0:
			return "ok"
		case cmp < 0:
			return "outdated"
		default:
			return "mismatch"
		}
	}
	if gNorm != "" && cNorm == "" {
		return "outdated"
	}
	return "ok"
}

func checkHelpFlag(ctx context.Context, probe ProbeFn, bin string, args []string, expectedTokens ...string) bool {
	out, err := probe(ctx, bin, args...)
	lower := strings.ToLower(out)
	if strings.Contains(lower, "unknown flag") || strings.Contains(lower, "unknown command") {
		return false
	}
	if err != nil {
		return false
	}
	for _, tok := range expectedTokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return out != ""
}

// Check inspects the currently resolved Fabrik CLI binary, MCP capability, and version parity.
func Check(ctx context.Context, guiVersion string) CLIStatus {
	return CheckWithOptions(ctx, guiVersion, Options{})
}

// CheckWithOptions performs Check using injectable test seams.
func CheckWithOptions(ctx context.Context, guiVersion string, opts Options) CLIStatus {
	o := opts.withDefaults()
	resolved, source := o.ResolveCandidate("")
	status := CLIStatus{
		Status:             "missing",
		GUIVersion:         strings.TrimPrefix(strings.TrimSpace(guiVersion), "v"),
		ResolvedPath:       resolved,
		Source:             source,
		ManagedInstallPath: o.ManagedPath,
		CustomPath:         o.CustomPath,
		AttemptedPaths:     o.AttemptedPaths(""),
	}
	if status.GUIVersion == "" {
		status.GUIVersion = "dev"
	}
	if resolved == "" || source == "missing" {
		status.Error = "Fabrik CLI binary not found in FABRIK_BIN, managed AppData bin, or PATH"
		return status
	}

	verOut, verErr := o.Probe(ctx, resolved, "version")
	cliVer := ParseCLIVersion(verOut)
	status.CLIVersion = cliVer
	status.SupportsMCP = checkHelpFlag(ctx, o.Probe, resolved, []string{"mcp", "--help"}, "mcp", "stdio")
	status.SupportsSnapshot = checkHelpFlag(
		ctx, o.Probe, resolved, []string{"graph", "snapshot", "--help"}, "--json", "snapshot",
	)

	var errMsg string
	if verErr != nil {
		errMsg = fmt.Sprintf("failed to run %s version: %v", resolved, verErr)
	} else if cliVer == "" {
		errMsg = fmt.Sprintf("could not parse version from %s version output", resolved)
	} else if !status.SupportsMCP {
		errMsg = fmt.Sprintf("%s does not support `fabrik mcp`", resolved)
	} else if !status.SupportsSnapshot {
		errMsg = fmt.Sprintf("%s is missing `graph snapshot` (legacy CLI)", resolved)
	}

	status.Status = classifyStatus(
		status.GUIVersion, status.CLIVersion, status.SupportsMCP, status.SupportsSnapshot, errMsg,
	)
	status.Error = errMsg
	return status
}

// InstallOrUpdate downloads the checksum-verified Fabrik CLI into ~/.fabrik/bin and re-checks status.
func InstallOrUpdate(ctx context.Context, runner *clirunner.Runner, guiVersion string) (CLIStatus, error) {
	return InstallOrUpdateWithOptions(ctx, runner, guiVersion, Options{})
}

// InstallOrUpdateWithOptions runs InstallOrUpdate with injectable test seams.
func InstallOrUpdateWithOptions(
	ctx context.Context,
	runner *clirunner.Runner,
	guiVersion string,
	opts Options,
) (CLIStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	o := opts.withDefaults()
	target := o.ManagedPath
	if target == "" {
		return CheckWithOptions(ctx, guiVersion, o), errors.New("cannot determine managed CLI install path")
	}

	current := "0.0.0"
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		if verOut, verErr := o.Probe(ctx, target, "version"); verErr == nil {
			if parsed := ParseCLIVersion(verOut); parsed != "" {
				current = parsed
			}
		}
	}

	wantTag := ""
	if gNorm := normSemver(guiVersion); gNorm != "" {
		wantTag = gNorm
	}

	var pendingNote string
	runUpdate := func(tag string) error {
		var logBuf bytes.Buffer
		return updateCLI(ctx, canvasapi.CLIUpdateConfig{
			WantVersion:       tag,
			ExactVersion:      true,
			Yes:               true,
			AllowFreshInstall: true,
		}, updateDeps(o, target, current, &logBuf, func(note string) { pendingNote = note }))
	}

	var fellBack bool
	err := runUpdate(wantTag)
	if err != nil && wantTag != "" &&
		(errors.Is(err, canvasapi.ErrCLIReleaseNotFound) || errors.Is(err, canvasapi.ErrCLIAssetMissing)) {
		// The exact GUI version is not published (or has no binary for this platform): install latest.
		fellBack = true
		err = runUpdate("")
	}
	if err != nil {
		return CheckWithOptions(ctx, guiVersion, o), err
	}

	if runner != nil {
		runner.InvalidateCache()
	}
	st := CheckWithOptions(ctx, guiVersion, o)
	var warnings []string
	if fellBack {
		installed := "unknown version"
		if st.CLIVersion != "" {
			installed = "v" + strings.TrimPrefix(st.CLIVersion, "v")
		}
		warnings = append(warnings, fmt.Sprintf("CLI v%s not published yet; installed latest (%s) instead",
			strings.TrimPrefix(wantTag, "v"), installed))
	}
	if pendingNote != "" {
		st.Status = "pending_restart"
		warnings = append(warnings, pendingNote)
	}
	st.Warning = strings.Join(warnings, "; ")
	return st, nil
}

// updateDeps builds the selfupdate seams shared by every managed CLI install.
func updateDeps(o Options, target, current string, out io.Writer, onPending func(string)) canvasapi.CLIUpdateDeps {
	return canvasapi.CLIUpdateDeps{
		Out:          out,
		APIBase:      o.APIBase,
		DownloadBase: o.DownloadBase,
		VerifyRun:    o.VerifyRun,
		Client:       o.HTTPClient,
		ExecPath:     target,
		PlatformKey:  o.PlatformKey,
		Current:      current,
		OnPending:    onPending,
	}
}

// ManagedCLI reports the CLI binary the GUI resolves and whether it is the
// GUI-managed install (the binary InstallOrUpdate writes). Only a managed CLI is
// updated by the app updater; env, custom, repo, PATH and npm CLIs are left alone.
func ManagedCLI() (string, bool) {
	opts := Options{}
	o := opts.withDefaults()
	resolved, _ := o.ResolveCandidate("")
	if resolved == "" || o.ManagedPath == "" {
		return resolved, false
	}
	return resolved, samePath(resolved, o.ManagedPath)
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// InstallOrUpdateExact installs exactly tag (for example "v3.3.0") into the
// GUI-managed CLI path, and verifies the binary against expectedSHA256 from the
// signed update manifest. Unlike InstallOrUpdate it never falls back to another
// release, and it fails unless the CLI reports exactly tag afterwards.
func InstallOrUpdateExact(ctx context.Context, runner *clirunner.Runner, tag, expectedSHA256 string) (CLIStatus, error) {
	return installOrUpdateExact(ctx, runner, tag, expectedSHA256, Options{})
}

func installOrUpdateExact(
	ctx context.Context,
	runner *clirunner.Runner,
	tag, expectedSHA256 string,
	opts Options,
) (CLIStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	o := opts.withDefaults()
	want := normSemver(tag)
	if want == "" {
		return CLIStatus{}, fmt.Errorf("invalid CLI version %q", tag)
	}
	target := o.ManagedPath
	if target == "" {
		return CLIStatus{}, errors.New("cannot determine managed CLI install path")
	}

	current := "0.0.0"
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		if verOut, verErr := o.Probe(ctx, target, "version"); verErr == nil {
			if parsed := ParseCLIVersion(verOut); parsed != "" {
				current = parsed
			}
		}
	}

	var pendingNote string
	var logBuf bytes.Buffer
	err := updateCLI(ctx, canvasapi.CLIUpdateConfig{
		WantVersion:    want,
		ExactVersion:   true,
		Yes:            true,
		ExpectedSHA256: expectedSHA256,
	}, updateDeps(o, target, current, &logBuf, func(note string) { pendingNote = note }))
	if err != nil {
		return CheckWithOptions(ctx, tag, o), err
	}
	if runner != nil {
		runner.InvalidateCache()
	}
	st := CheckWithOptions(ctx, tag, o)
	if pendingNote != "" {
		return st, fmt.Errorf("CLI update to %s is waiting for a restart: %s", want, pendingNote)
	}
	if got := strings.TrimPrefix(want, "v"); st.CLIVersion != got {
		return st, fmt.Errorf("CLI reports version %q after update, want %s", st.CLIVersion, got)
	}
	return st, nil
}

// SetCustomPath validates and persists a custom CLI binary path, returning updated status.
func SetCustomPath(runner *clirunner.Runner, binPath, guiVersion string) (CLIStatus, error) {
	info, err := os.Stat(binPath)
	if err != nil {
		return Check(context.Background(), guiVersion), fmt.Errorf("cannot access %s: %w", binPath, err)
	}
	if info.IsDir() {
		return Check(context.Background(), guiVersion), fmt.Errorf("%s is a directory, select the fabrik binary", binPath)
	}
	if err := clirunner.SaveCustomBinPath(binPath); err != nil {
		return Check(context.Background(), guiVersion), err
	}
	if runner != nil {
		runner.InvalidateCache()
	}
	return Check(context.Background(), guiVersion), nil
}

// ClearCustomPath removes any saved custom CLI binary path and re-checks.
func ClearCustomPath(runner *clirunner.Runner, guiVersion string) (CLIStatus, error) {
	if err := clirunner.ClearCustomBinPath(); err != nil {
		return Check(context.Background(), guiVersion), err
	}
	if runner != nil {
		runner.InvalidateCache()
	}
	return Check(context.Background(), guiVersion), nil
}
