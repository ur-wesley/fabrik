package wiki

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// LoadConfig reads the optional `wiki:` block from .fabrik/config.toml (with a
// .fabrik/config.yaml fallback) and applies defaults.
func LoadConfig(repoRoot string) Config {
	cfg := Config{
		Dir:         DefaultOutDirRel,
		Mode:        "auto",
		RootLLMsTxt: false,
	}
	siteDefault := true
	cfg.Site = &siteDefault

	projectCfg, err := store.LoadProjectConfig(repoRoot)
	if err != nil {
		return cfg
	}
	if d := strings.TrimSpace(projectCfg.Wiki.Dir); d != "" {
		cfg.Dir = filepath.ToSlash(d)
	}
	if m := strings.ToLower(strings.TrimSpace(projectCfg.Wiki.Mode)); m == "auto" || m == "deterministic" || m == "ai" {
		cfg.Mode = m
	}
	if projectCfg.Wiki.Site != nil {
		cfg.Site = projectCfg.Wiki.Site
	}
	cfg.RootLLMsTxt = projectCfg.Wiki.RootLLMsTxt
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
