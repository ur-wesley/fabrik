package clirunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/proc"
)

// BinBaseName returns the OS-specific fabrik CLI binary filename.
func BinBaseName() string {
	if runtime.GOOS == "windows" {
		return "fabrik.exe"
	}
	return "fabrik"
}

// ManagedBinPath returns the user-writable managed CLI install path (~/.fabrik/bin/fabrik[.exe]).
func ManagedBinPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", errors.New("cannot resolve user home directory")
	}
	return filepath.Join(home, ".fabrik", "bin", BinBaseName()), nil
}

// CustomConfigPath returns the persisted custom CLI override config path (~/.fabrik/gui-cli.json).
func CustomConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", errors.New("cannot resolve user home directory")
	}
	return filepath.Join(home, ".fabrik", "gui-cli.json"), nil
}

type guiCLIConfig struct {
	Path string `json:"path"`
}

// LoadCustomBinPath reads the custom GUI-selected CLI path if configured.
func LoadCustomBinPath() string {
	cfgPath, err := CustomConfigPath()
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return ""
	}
	var cfg guiCLIConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.Path)
}

// SaveCustomBinPath persists a user-selected CLI path to ~/.fabrik/gui-cli.json.
func SaveCustomBinPath(binPath string) error {
	clean := strings.TrimSpace(binPath)
	if clean == "" {
		return errors.New("CLI path is empty")
	}
	cfgPath, err := CustomConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(guiCLIConfig{Path: filepath.Clean(clean)}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(cfgPath, append(data, '\n'), 0o644)
}

// ClearCustomBinPath removes ~/.fabrik/gui-cli.json if present.
func ClearCustomBinPath() error {
	cfgPath, err := CustomConfigPath()
	if err != nil {
		return err
	}
	if err := os.Remove(cfgPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type candidateEntry struct {
	path   string
	source string
}

func orderedCandidateEntries(repo string) []candidateEntry {
	base := BinBaseName()
	seen := map[string]bool{}
	var out []candidateEntry
	add := func(p, src string) {
		if strings.TrimSpace(p) == "" {
			return
		}
		p = filepath.Clean(p)
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, candidateEntry{path: p, source: src})
	}

	if bin := os.Getenv("FABRIK_BIN"); bin != "" {
		add(bin, "env")
	}
	if custom := LoadCustomBinPath(); custom != "" {
		add(custom, "custom")
	}
	if repo != "" {
		add(filepath.Join(repo, "cli", base), "repo")
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		add(filepath.Join(exeDir, base), "adjacent")
		add(filepath.Join(exeDir, "..", "cli", base), "adjacent")
	}
	if wd, err := os.Getwd(); err == nil {
		for i := 0; i < 5; i++ {
			add(filepath.Join(wd, "cli", base), "cwd")
			add(filepath.Join(wd, "..", "cli", base), "cwd")
			parent := filepath.Dir(wd)
			if parent == wd {
				break
			}
			wd = parent
		}
	}
	if managed, err := ManagedBinPath(); err == nil {
		add(managed, "managed")
	}
	if p, err := exec.LookPath("fabrik"); err == nil {
		add(p, "path")
	}
	return out
}

// OrderedCandidates returns probe order: explicit env, custom GUI config, repo cli,
// executable-relative, cwd walk (wails dev), managed ~/.fabrik/bin, then PATH.
func OrderedCandidates(repo string) []string {
	entries := orderedCandidateEntries(repo)
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.path
	}
	return out
}

// AttemptedPaths lists every location probed for the Fabrik CLI binary.
func AttemptedPaths(repo string) []string {
	paths := make([]string, 0, 10)
	if bin := os.Getenv("FABRIK_BIN"); bin != "" {
		paths = append(paths, "FABRIK_BIN="+bin)
	} else {
		paths = append(paths, "FABRIK_BIN=(unset)")
	}
	return append(paths, OrderedCandidates(repo)...)
}

// supportsSnapshot rejects legacy CLI installs missing `graph snapshot`.
func supportsSnapshot(bin string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "graph", "snapshot", "--help")
	proc.HideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return false
	}
	text := string(out) + stderr.String()
	lower := strings.ToLower(text)
	if strings.Contains(lower, "unknown flag") || strings.Contains(lower, "unknown command") {
		return false
	}
	if err != nil && !strings.Contains(text, "--json") {
		return false
	}
	return strings.Contains(text, "--json") || strings.Contains(text, "snapshot")
}

// ResolveCandidate returns the best candidate binary path and its source ("env", "custom",
// "repo", "adjacent", "cwd", "managed", "path", or "missing").
func ResolveCandidate(repo string) (string, string) {
	entries := orderedCandidateEntries(repo)
	for _, e := range entries {
		info, err := os.Stat(e.path)
		if err != nil || info.IsDir() {
			continue
		}
		if supportsSnapshot(e.path) {
			return e.path, e.source
		}
	}
	for _, e := range entries {
		info, err := os.Stat(e.path)
		if err == nil && !info.IsDir() {
			return e.path, e.source
		}
	}
	return "", "missing"
}

func probeFabrikBin(repo string) string {
	if resolved, _ := ResolveCandidate(repo); resolved != "" {
		return resolved
	}
	return BinBaseName()
}
