package wiki

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type configWrapper struct {
	Wiki Config `yaml:"wiki"`
}

// LoadConfig reads the optional `wiki:` block from .fabrik/config.yaml with defaults.
func LoadConfig(repoRoot string) Config {
	cfg := Config{
		Dir:         DefaultOutDirRel,
		Mode:        "auto",
		RootLLMsTxt: false,
	}
	siteDefault := true
	cfg.Site = &siteDefault

	//nolint:gosec // G304: fixed .fabrik/config.yaml joined to the repo root.
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".fabrik", "config.yaml"))
	if err != nil {
		return cfg
	}
	var parsed configWrapper
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		return cfg
	}
	if d := strings.TrimSpace(parsed.Wiki.Dir); d != "" {
		cfg.Dir = filepath.ToSlash(d)
	}
	if m := strings.ToLower(strings.TrimSpace(parsed.Wiki.Mode)); m == "auto" || m == "deterministic" || m == "ai" {
		cfg.Mode = m
	}
	if parsed.Wiki.Site != nil {
		cfg.Site = parsed.Wiki.Site
	}
	cfg.RootLLMsTxt = parsed.Wiki.RootLLMsTxt
	return cfg
}

// ResolveOutDir resolves the absolute output directory for a repo and optional override.
func ResolveOutDir(repoRoot, override string) string {
	dir := strings.TrimSpace(override)
	if dir == "" {
		dir = LoadConfig(repoRoot).Dir
	}
	if dir == "" {
		return store.WikiDir(repoRoot)
	}
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	return filepath.Join(repoRoot, filepath.FromSlash(dir))
}

// ResolveRepo locates the repository root from repoPath (or cwd).
func ResolveRepo(repoPath string) (string, error) {
	start := strings.TrimSpace(repoPath)
	if start == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		start = cwd
	}
	if root, ok := store.RepoRoot(start); ok {
		return root, nil
	}
	return filepath.Abs(start)
}
