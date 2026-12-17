// Package guiinstall detects, launches and records the Fabrik desktop GUI
// installation across Windows, macOS and Linux.
package guiinstall

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/hostipc"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// ErrGUINotInstalled is returned when no desktop GUI installation can be found.
var ErrGUINotInstalled = errors.New("fabrik desktop GUI is not installed")

const (
	installRecordFile    = "gui-install.json"
	defaultLaunchTimeout = 15 * time.Second
)

// InstallRecord is the persisted <globalDir>/gui-install.json record.
type InstallRecord struct {
	ExePath    string `json:"exe_path"`
	AppImage   string `json:"app_image,omitempty"`
	AppVersion string `json:"app_version,omitempty"`
	Platform   string `json:"platform,omitempty"`
	UpdatedAt  string `json:"updated_at"`
}

// InstallInfo describes the detected desktop GUI installation.
type InstallInfo struct {
	Installed  bool   `json:"installed"`
	ExePath    string `json:"exe_path,omitempty"`
	Source     string `json:"source,omitempty"` // "env", "live", "record", "os"
	Running    bool   `json:"running"`
	PID        int    `json:"pid,omitempty"`
	HostKind   string `json:"host_kind,omitempty"`
	AppVersion string `json:"app_version,omitempty"`
}

// WriteInstallRecord atomically writes <dir>/gui-install.json (0600).
// When dir is blank, store.DefaultGlobalDir() is used.
func WriteInstallRecord(dir string, rec InstallRecord) error {
	if strings.TrimSpace(dir) == "" {
		resolved, err := store.DefaultGlobalDir()
		if err != nil {
			return err
		}
		dir = resolved
	}
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, fileutil.DirPerm); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gui-install-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName) //nolint:errcheck // best-effort temp cleanup.
		}
	}()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close() //nolint:errcheck // the write error is what gets reported.
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, fileutil.SecretPerm); err != nil {
		return err
	}
	if err := os.Rename(tmpName, filepath.Join(dir, installRecordFile)); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// ReadInstallRecord reads <dir>/gui-install.json.
// When dir is blank, store.DefaultGlobalDir() is used.
func ReadInstallRecord(dir string) (InstallRecord, error) {
	if strings.TrimSpace(dir) == "" {
		resolved, err := store.DefaultGlobalDir()
		if err != nil {
			return InstallRecord{}, err
		}
		dir = resolved
	}
	return readInstallRecord(filepath.Clean(dir))
}

func readInstallRecord(dir string) (InstallRecord, error) {
	//nolint:gosec // G304: path is our own install record under the global dir.
	raw, err := os.ReadFile(filepath.Join(dir, installRecordFile))
	if err != nil {
		return InstallRecord{}, err
	}
	var rec InstallRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return InstallRecord{}, err
	}
	return rec, nil
}

// DetectDeps carries injectable seams for DetectWithDeps.
// Zero fields fall back to the real implementations.
type DetectDeps struct {
	Getenv           func(string) string
	DefaultGlobalDir func() (string, error)
	LoadClient       func(string) (*hostipc.Client, error)
	StatExecutable   func(string) bool
	CandidatePaths   func() []string
}

func (d DetectDeps) normalized() DetectDeps {
	if d.Getenv == nil {
		d.Getenv = os.Getenv
	}
	if d.DefaultGlobalDir == nil {
		d.DefaultGlobalDir = store.DefaultGlobalDir
	}
	if d.LoadClient == nil {
		d.LoadClient = hostipc.LoadClient
	}
	if d.StatExecutable == nil {
		d.StatExecutable = isExecutableFile
	}
	if d.CandidatePaths == nil {
		d.CandidatePaths = platformCandidates
	}
	return d
}

// Detect finds the desktop GUI installation using env, live host, record and OS
// detection in that order.
func Detect(ctx context.Context) (InstallInfo, error) {
	return DetectWithDeps(ctx, DetectDeps{})
}

// DetectWithDeps is Detect with injectable dependencies for tests.
func DetectWithDeps(ctx context.Context, deps DetectDeps) (InstallInfo, error) {
	d := deps.normalized()

	// a) FABRIK_GUI_BIN override.
	if envVal := strings.TrimSpace(d.Getenv("FABRIK_GUI_BIN")); envVal != "" {
		switch strings.ToLower(envVal) {
		case "none", "0", "false":
			return InstallInfo{}, ErrGUINotInstalled
		}
		if d.StatExecutable(envVal) {
			info := InstallInfo{Installed: true, ExePath: envVal, Source: "env"}
			if health, ok := liveGUIHealth(ctx, d.LoadClient); ok {
				info.Running = true
				info.PID = health.PID
				info.HostKind = "gui"
			}
			return info, nil
		}
	}

	// b) Live GUI host (kind must be "gui", never "server").
	if health, ok := liveGUIHealth(ctx, d.LoadClient); ok {
		exe := strings.TrimSpace(health.ExePath)
		if exe != "" && d.StatExecutable(exe) {
			return InstallInfo{
				Installed: true,
				ExePath:   exe,
				Source:    "live",
				Running:   true,
				PID:       health.PID,
				HostKind:  "gui",
			}, nil
		}
	}

	// c) Recorded install (only if the binary still exists).
	if dir, err := d.DefaultGlobalDir(); err == nil && strings.TrimSpace(dir) != "" {
		if rec, rerr := readInstallRecord(filepath.Clean(dir)); rerr == nil {
			path := strings.TrimSpace(rec.AppImage)
			if path == "" {
				path = strings.TrimSpace(rec.ExePath)
			}
			if path != "" && d.StatExecutable(path) {
				return InstallInfo{
					Installed:  true,
					ExePath:    path,
					Source:     "record",
					AppVersion: rec.AppVersion,
				}, nil
			}
		}
	}

	// d) OS-specific candidate paths.
	for _, cand := range d.CandidatePaths() {
		cand = strings.TrimSpace(cand)
		if cand != "" && d.StatExecutable(cand) {
			return InstallInfo{Installed: true, ExePath: cand, Source: "os"}, nil
		}
	}

	return InstallInfo{}, ErrGUINotInstalled
}

func liveGUIHealth(ctx context.Context, load func(string) (*hostipc.Client, error)) (hostipc.HealthInfo, bool) {
	_, health, ok := tryConnectGUI(ctx, load)
	return health, ok
}

func tryConnectGUI(ctx context.Context, load func(string) (*hostipc.Client, error)) (*hostipc.Client, hostipc.HealthInfo, bool) {
	if load == nil {
		return nil, hostipc.HealthInfo{}, false
	}
	c, err := load("")
	if err != nil {
		return nil, hostipc.HealthInfo{}, false
	}
	health, err := c.Health(ctx)
	if err != nil || health.Kind != "gui" {
		return nil, hostipc.HealthInfo{}, false
	}
	return c, health, true
}

func isExecutableFile(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" {
		return false
	}
	info, err := os.Stat(filepath.Clean(path))
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return false
	}
	return true
}

// CheckEngineConflict reports an actionable error when fabrik-server is alive
// and holds <globalDir>/server/engine.lock.
func CheckEngineConflict(globalDir string) error {
	if strings.TrimSpace(globalDir) == "" {
		resolved, err := store.DefaultGlobalDir()
		if err != nil {
			return nil //nolint:nilerr // no dir -> no readable lock -> no conflict.
		}
		globalDir = resolved
	}
	cleanLock := filepath.Clean(filepath.Join(globalDir, "server", "engine.lock"))
	//nolint:gosec // G304: path is our own engine lock under the global dir.
	raw, err := os.ReadFile(cleanLock)
	if err != nil {
		return nil //nolint:nilerr // missing/unreadable lock -> no conflict.
	}
	var holder struct {
		PID   int       `json:"pid"`
		Host  string    `json:"host"`
		Kind  string    `json:"kind"`
		Since time.Time `json:"since"`
	}
	if err := json.Unmarshal(raw, &holder); err != nil {
		return nil //nolint:nilerr // corrupt lock -> treat as no conflict.
	}
	if holder.Kind != "server" {
		return nil
	}
	c, err := hostipc.LoadClient("")
	if err != nil {
		return nil //nolint:nilerr // no live host -> stale lock -> no conflict.
	}
	health, err := c.Health(context.Background())
	if err != nil || health.Kind != "server" {
		return nil //nolint:nilerr // server not alive -> stale lock -> no conflict.
	}
	return fmt.Errorf("fabrik-server (pid %d) holds the local engine lock; stop fabrik-server before starting the desktop GUI", holder.PID)
}

// LaunchOptions controls EnsureRunning.
type LaunchOptions struct {
	Background bool
	Timeout    time.Duration
}

type ensureDeps struct {
	detect        func(context.Context) (InstallInfo, error)
	loadClient    func(string) (*hostipc.Client, error)
	checkConflict func(string) error
	spawn         func(exePath string, args []string, background bool) (wait func() error, err error)
}

func defaultEnsureDeps() ensureDeps {
	return ensureDeps{
		detect:        Detect,
		loadClient:    hostipc.LoadClient,
		checkConflict: CheckEngineConflict,
		spawn:         spawnDetached,
	}
}

// EnsureRunning returns an admin-authenticated client for a running desktop
// GUI, launching it detached when necessary.
func EnsureRunning(ctx context.Context, opts LaunchOptions) (*hostipc.Client, InstallInfo, error) {
	return ensureRunning(ctx, opts, defaultEnsureDeps())
}

func ensureRunning(ctx context.Context, opts LaunchOptions, deps ensureDeps) (*hostipc.Client, InstallInfo, error) {
	if deps.detect == nil {
		deps.detect = Detect
	}
	if deps.loadClient == nil {
		deps.loadClient = hostipc.LoadClient
	}
	if deps.checkConflict == nil {
		deps.checkConflict = CheckEngineConflict
	}
	if deps.spawn == nil {
		deps.spawn = spawnDetached
	}

	info, err := deps.detect(ctx)
	if err != nil {
		return nil, info, err
	}

	// Already running?
	if client, health, ok := tryConnectGUI(ctx, deps.loadClient); ok {
		return authenticateGUI(client, health, info)
	}

	if err := deps.checkConflict(""); err != nil {
		return nil, info, err
	}

	var args []string
	if opts.Background {
		args = []string{"--background"}
	}
	wait, err := deps.spawn(info.ExePath, args, opts.Background)
	if err != nil {
		return nil, info, fmt.Errorf("start fabrik desktop GUI (%s): %w", info.ExePath, err)
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultLaunchTimeout
	}
	deadline := time.Now().Add(timeout)

	waitCh := make(chan error, 1)
	go func() { waitCh <- wait() }()

	exited := false
	intervals := []time.Duration{50 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond}
	attempt := 0

	for {
		if !exited {
			select {
			case werr := <-waitCh:
				exited = true
				if werr != nil {
					return nil, info, fmt.Errorf("fabrik desktop GUI exited before becoming ready: %w", werr)
				}
				// Exit 0: single-instance handoff to an existing GUI; keep polling.
			default:
			}
		}

		if client, health, ok := tryConnectGUI(ctx, deps.loadClient); ok {
			return authenticateGUI(client, health, info)
		}

		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, info, ctxErr
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, info, fmt.Errorf("timed out waiting for fabrik desktop GUI to become ready after %s", timeout)
		}
		idx := attempt
		if idx >= len(intervals) {
			idx = len(intervals) - 1
		}
		interval := intervals[idx]
		if interval > remaining {
			interval = remaining
		}
		attempt++

		timer := time.NewTimer(interval)
		if !exited {
			select {
			case werr := <-waitCh:
				timer.Stop()
				exited = true
				if werr != nil {
					return nil, info, fmt.Errorf("fabrik desktop GUI exited before becoming ready: %w", werr)
				}
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return nil, info, ctx.Err()
			}
		} else {
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return nil, info, ctx.Err()
			}
		}
	}
}

func authenticateGUI(client *hostipc.Client, health hostipc.HealthInfo, info InstallInfo) (*hostipc.Client, InstallInfo, error) {
	tok, err := client.MintAdmin()
	if err != nil {
		return nil, info, err
	}
	info.Running = true
	info.PID = health.PID
	if strings.TrimSpace(info.ExePath) == "" {
		info.ExePath = health.ExePath
	}
	info.HostKind = "gui"
	return client.WithToken(tok), info, nil
}

// configureDetached delegates to the platform-specific setup while keeping the
// helper name the repository's Windows console-window guard recognizes.
func configureDetached(cmd *exec.Cmd, background bool) {
	configureDetachedProcess(cmd, background)
}

func spawnDetached(exePath string, args []string, background bool) (func() error, error) {
	clean := filepath.Clean(exePath)
	//nolint:gosec // G204: exePath comes from explicit detection/record/env.
	cmd := exec.CommandContext(context.Background(), clean, args...)
	configureDetached(cmd, background)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Wait, nil
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
