// Package rtk manages bundled/managed rtk binary resolution, checksum-verified
// installation, PATH injection, command rewriting, and token-savings telemetry.
package rtk

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

// BinBaseName returns the OS-specific rtk executable filename.
func BinBaseName() string {
	if runtime.GOOS == "windows" {
		return "rtk.exe"
	}
	return "rtk"
}

// ManagedBinPath returns ~/.fabrik/bin/rtk[.exe].
func ManagedBinPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", errors.New("cannot resolve user home directory")
	}
	return filepath.Join(home, ".fabrik", "bin", BinBaseName()), nil
}

type candidate struct {
	path   string
	source string
}

// ResolveOptions allows tests to override executable path, managed path, and LookPath.
//
//nolint:govet // fieldalignment: stable test-seam order; layout churn not worth it.
type ResolveOptions struct {
	CustomPath     string
	EnvBin         string
	ExecutablePath string
	ManagedPath    string
	LookPath       func(string) (string, error)
}

func isRegularFile(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func buildCandidates(opts ResolveOptions) []candidate {
	base := BinBaseName()
	seen := make(map[string]bool)
	var out []candidate
	add := func(p, src string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		key := clean
		if runtime.GOOS == "windows" {
			key = strings.ToLower(clean)
		}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, candidate{path: clean, source: src})
	}

	envBin := opts.EnvBin
	if envBin == "" {
		envBin = os.Getenv("RTK_BIN")
	}
	add(envBin, "env")
	add(opts.CustomPath, "custom")

	exePath := opts.ExecutablePath
	if exePath == "" {
		if exe, err := os.Executable(); err == nil {
			exePath = exe
		}
	}
	if exePath != "" {
		exeDir := filepath.Dir(exePath)
		add(filepath.Join(exeDir, base), "bundled")
		add(filepath.Join(exeDir, "..", "lib", "fabrik-gui", base), "bundled")
	}

	managed := opts.ManagedPath
	if managed == "" {
		if m, err := ManagedBinPath(); err == nil {
			managed = m
		}
	}
	add(managed, "managed")

	look := opts.LookPath
	if look == nil {
		look = exec.LookPath
	}
	if p, err := look("rtk"); err == nil {
		add(p, "path")
	}
	return out
}

// ResolveCandidate returns the first usable rtk binary path and its source
// ("env", "custom", "bundled", "managed", "path", or "missing").
func ResolveCandidate(customPath string) (string, string) {
	return ResolveCandidateWithOptions(ResolveOptions{CustomPath: customPath})
}

// ResolveCandidateWithOptions resolves rtk using injectable test seams.
func ResolveCandidateWithOptions(opts ResolveOptions) (string, string) {
	for _, c := range buildCandidates(opts) {
		if isRegularFile(c.path) {
			return c.path, c.source
		}
	}
	return "", "missing"
}

// StageBundledToManaged copies a bundled sidecar rtk binary into ~/.fabrik/bin/rtk[.exe]
// when missing or older than the bundled binary. Best-effort; returns whether a copy occurred.
func StageBundledToManaged(ctx context.Context, opts ResolveOptions) (bool, error) {
	managed := opts.ManagedPath
	if managed == "" {
		var err error
		managed, err = ManagedBinPath()
		if err != nil {
			return false, err
		}
	}

	var bundledPath string
	for _, c := range buildCandidates(opts) {
		if c.source == "bundled" && isRegularFile(c.path) {
			bundledPath = c.path
			break
		}
	}
	if bundledPath == "" {
		return false, nil
	}

	if isRegularFile(managed) {
		bundledVer, bErr := ProbeVersion(ctx, bundledPath)
		managedVer, mErr := ProbeVersion(ctx, managed)
		if bErr == nil && mErr == nil && !isOlderSemver(managedVer, bundledVer) {
			return false, nil
		}
	}

	if err := copyBinaryAtomic(bundledPath, managed); err != nil {
		return false, err
	}
	return true, nil
}

func isOlderSemver(cur, target string) bool {
	c := normSemver(cur)
	t := normSemver(target)
	if t == "" {
		return false
	}
	if c == "" {
		return true
	}
	return semver.Compare(c, t) < 0
}

func normSemver(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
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

func copyBinaryAtomic(src, dst string) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, fileutil.DirPerm); err != nil {
		return err
	}
	in, err := os.Open(src) // #nosec G304 -- src is a resolved rtk binary path, not user input.
	if err != nil {
		return err
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort read cleanup; copy result carries any failure.
		in.Close()
	}()

	tmp, err := os.CreateTemp(dir, ".rtk-stage-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		//nolint:errcheck,gosec // best-effort temp cleanup; copy result carries any failure.
		tmp.Close()
		//nolint:errcheck,gosec // best-effort temp cleanup; copy result carries any failure.
		os.Remove(tmpName)
	}

	if _, err := io.Copy(tmp, in); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		//nolint:errcheck,gosec // best-effort temp cleanup; close error carries the failure.
		os.Remove(tmpName)
		return err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpName, fileutil.ExePerm); err != nil {
			//nolint:errcheck,gosec // best-effort temp cleanup; chmod error carries the failure.
			os.Remove(tmpName)
			return err
		}
	}
	if err := os.Rename(tmpName, dst); err != nil {
		//nolint:errcheck,gosec // best-effort temp cleanup; rename error carries the failure.
		os.Remove(tmpName)
		return err
	}
	return nil
}
