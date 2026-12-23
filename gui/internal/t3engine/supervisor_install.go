package t3engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var installScriptRunner = runOfficialInstaller

func runOfficialInstaller(ctx context.Context, timeout time.Duration) ([]byte, error) {
	if runtime.GOOS == "windows" {
		return runCapture(
			ctx, timeout,
			"powershell.exe",
			"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
			"-Command", "irm https://t3.codes/install.ps1 | iex",
		)
	}
	return runCapture(ctx, timeout, "/bin/sh", "-c", "curl -fsSL https://t3.codes/install.sh | sh")
}

// InstallOrUpdate updates an existing t3 CLI via `t3 update --yes` or runs the
// official installer when t3 is missing. All subprocesses run hidden and are
// capped by an install timeout.
func (s *Supervisor) InstallOrUpdate(ctx context.Context) (InstallResult, error) {
	result := InstallResult{}
	bin := discoverBinary(s.configSnapshot().BinaryPath)
	result.BinaryPath = bin

	if bin != "" && binaryUsable(bin) {
		out, err := runCapture(ctx, updateCommandTimeout, bin, "update", "--yes")
		result.Output = strings.TrimSpace(string(out))
		if err != nil {
			installErr := fmt.Errorf("update t3: %w%s", err, outputSuffix(out))
			s.recordInstallError(installErr)
			return result, installErr
		}
		result.Installed = true
		result.Updated = true
	} else {
		out, err := installScriptRunner(ctx, s.installTimeout())
		result.Output = strings.TrimSpace(string(out))
		if err != nil {
			installErr := fmt.Errorf("install t3: %w%s", err, outputSuffix(out))
			s.recordInstallError(installErr)
			return result, installErr
		}
		result.Updated = false
		bin = discoverBinary(s.configSnapshot().BinaryPath)
		result.BinaryPath = bin
		if bin == "" || !binaryUsable(bin) {
			installErr := errors.New("installer finished but the t3 binary was not found (checked FABRIK_T3_BIN, ~/.fabrik/tools/t3/bin, ~/.t3/bin, /opt/fabrik/tools/bin and PATH)")
			s.recordInstallError(installErr)
			return result, installErr
		}
		result.Installed = true
	}

	version := ""
	if vout, verr := runCapture(ctx, versionCommandTimeout, bin, "--version"); verr == nil {
		version = parseVersion(string(vout))
	}
	result.Version = version

	s.mu.Lock()
	if s.status.State == StateNotInstalled && s.proc == nil {
		s.status.State = StateStopped
	}
	s.status.BinaryPath = bin
	if version != "" {
		s.status.Version = version
	}
	s.status.LastError = ""
	st := s.status
	s.mu.Unlock()
	s.emit(st)
	return result, nil
}

func (s *Supervisor) recordInstallError(err error) {
	s.mu.Lock()
	s.status.LastError = err.Error()
	st := s.status
	s.mu.Unlock()
	s.emit(st)
}

// DiscoverBinary locates the t3 binary using explicit path, FABRIK_T3_BIN,
// standard install directories, and PATH.
func DiscoverBinary(explicit string) string {
	return discoverBinary(explicit)
}

// EnrichedProcessEnv returns a copy of base with standard t3 and Fabrik tool
// directories appended to PATH without duplicates, preserving existing order
// and all non-PATH entries. If base has no PATH entry, one is added.
func EnrichedProcessEnv(base []string) []string {
	out := make([]string, len(base))
	copy(out, base)

	caseInsensitive := runtime.GOOS == "windows"
	dirs := standardToolDirs(out)

	pathIdx := -1
	pathKey := "PATH"
	var rawPath string
	for i, entry := range out {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if (caseInsensitive && strings.EqualFold(k, "PATH")) || (!caseInsensitive && k == "PATH") {
			pathIdx = i
			pathKey = k
			rawPath = v
			break
		}
	}

	existing := filepath.SplitList(rawPath)
	merged := make([]string, 0, len(existing)+len(dirs))
	seen := make(map[string]struct{}, len(existing)+len(dirs))
	normalize := func(dir string) string {
		cleaned := filepath.Clean(dir)
		if caseInsensitive {
			return strings.ToLower(cleaned)
		}
		return cleaned
	}

	for _, dir := range existing {
		if dir == "" {
			continue
		}
		seen[normalize(dir)] = struct{}{}
		merged = append(merged, dir)
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		key := normalize(dir)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		merged = append(merged, dir)
	}

	joined := strings.Join(merged, string(os.PathListSeparator))
	if pathIdx >= 0 {
		out[pathIdx] = pathKey + "=" + joined
	} else {
		out = append(out, pathKey+"="+joined)
	}
	return out
}

func lookupEnvEntry(base []string, key string, caseInsensitive bool) (string, bool) {
	for _, entry := range base {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		if (caseInsensitive && strings.EqualFold(k, key)) || (!caseInsensitive && k == key) {
			return v, true
		}
	}
	return "", false
}

func standardToolDirs(base []string) []string {
	if runtime.GOOS == "windows" {
		localAppData, ok := lookupEnvEntry(base, "LOCALAPPDATA", true)
		if !ok {
			localAppData = os.Getenv("LOCALAPPDATA")
		}
		userProfile, ok := lookupEnvEntry(base, "USERPROFILE", true)
		if !ok {
			userProfile = os.Getenv("USERPROFILE")
			if strings.TrimSpace(userProfile) == "" {
				if home, err := os.UserHomeDir(); err == nil {
					userProfile = home
				}
			}
		}
		var dirs []string
		if strings.TrimSpace(localAppData) != "" {
			dirs = append(dirs, filepath.Join(localAppData, "Programs", "t3code"))
		}
		if strings.TrimSpace(userProfile) != "" {
			dirs = append(dirs,
				filepath.Join(userProfile, ".fabrik", "tools", "t3", "bin"),
				filepath.Join(userProfile, ".t3", "bin"),
				filepath.Join(userProfile, ".fabrik", "bin"),
			)
		}
		return dirs
	}

	home, ok := lookupEnvEntry(base, "HOME", false)
	if !ok {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	var dirs []string
	if strings.TrimSpace(home) != "" {
		dirs = append(dirs,
			filepath.Join(home, ".t3", "bin"),
			filepath.Join(home, ".fabrik", "tools", "t3", "bin"),
			filepath.Join(home, ".fabrik", "bin"),
			filepath.Join(home, ".local", "bin"),
		)
	}
	dirs = append(dirs,
		"/opt/fabrik/tools/bin",
		"/opt/fabrik/providers/bin",
	)
	return dirs
}

func discoverBinary(explicit string) string {
	if path := strings.TrimSpace(explicit); path != "" {
		return resolveExplicitBinary(path)
	}
	if env := strings.TrimSpace(os.Getenv("FABRIK_T3_BIN")); env != "" {
		return resolveExplicitBinary(env)
	}
	names := platformBinaryNames()
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, dir := range []string{
			filepath.Join(home, ".fabrik", "tools", "t3", "bin"),
			filepath.Join(home, ".t3", "bin"),
		} {
			for _, name := range names {
				candidate := filepath.Join(dir, name)
				if isRegularFile(candidate) {
					return candidate
				}
			}
		}
	}
	for _, candidate := range []string{"/opt/fabrik/tools/bin/t3"} {
		if isRegularFile(candidate) {
			return candidate
		}
	}
	for _, name := range names {
		if resolved, err := exec.LookPath(name); err == nil && resolved != "" {
			return resolved
		}
	}
	return ""
}

func platformBinaryNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"t3.exe", "t3.cmd", "t3"}
	}
	return []string{"t3", "t3.exe", "t3.cmd"}
}

func resolveExplicitBinary(path string) string {
	expanded := expandHomePath(strings.TrimSpace(path))
	if expanded == "" {
		return ""
	}
	if !filepath.IsAbs(expanded) && !strings.ContainsAny(expanded, `/\`) {
		if resolved, err := exec.LookPath(expanded); err == nil && resolved != "" {
			return resolved
		}
	}
	return expanded
}

func expandHomePath(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func binaryUsable(path string) bool {
	if path == "" {
		return false
	}
	if isRegularFile(path) {
		return true
	}
	if !filepath.IsAbs(path) && !strings.ContainsAny(path, `/\`) {
		_, err := exec.LookPath(path)
		return err == nil
	}
	return false
}
