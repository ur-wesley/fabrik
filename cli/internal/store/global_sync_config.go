package store

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// GlobalSyncConfig is the [sync.global] section of the machine settings.toml.
//
// Quick Reach is intentionally absent: global sync never touches
// quick-reach.db. Do not add a quickreach/quick_reach field.
type GlobalSyncConfig struct {
	Dir      string   `toml:"dir" json:"dir"`
	Remote   string   `toml:"remote" json:"remote"`
	Branch   string   `toml:"branch" json:"branch"`
	Include  []string `toml:"include" json:"include"`
	Enabled  bool     `toml:"enabled" json:"enabled"`
	AutoSync bool     `toml:"auto_sync" json:"auto_sync"`
}

// DefaultGlobalSyncInclude is the portable global data set. Sessions are
// machine-local and Quick Reach is never synced.
func DefaultGlobalSyncInclude() []string {
	return []string{"memory", "canvas", "flows"}
}

// DefaultGlobalSyncConfig returns the settings used when settings.toml omits
// the [sync.global] section.
func DefaultGlobalSyncConfig() GlobalSyncConfig {
	return GlobalSyncConfig{
		Enabled:  false,
		Remote:   "",
		Branch:   "main",
		Include:  DefaultGlobalSyncInclude(),
		AutoSync: false,
	}
}

// GlobalSyncSettingsPath returns <FabrikDir>/settings.toml.
func GlobalSyncSettingsPath() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.toml"), nil
}

// GlobalSyncRepoDir returns the default managed clone directory for the
// personal global sync repo.
func GlobalSyncRepoDir() (string, error) {
	dir, err := FabrikDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "global-sync"), nil
}

// LoadGlobalSyncConfig reads [sync.global] from <FabrikDir>/settings.toml.
// Missing files and sections fall back to defaults.
func LoadGlobalSyncConfig() (GlobalSyncConfig, error) {
	path, err := GlobalSyncSettingsPath()
	if err != nil {
		return GlobalSyncConfig{}, err
	}
	cfg := DefaultGlobalSyncConfig()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			dir, derr := GlobalSyncRepoDir()
			if derr != nil {
				return GlobalSyncConfig{}, derr
			}
			cfg.Dir = dir
			return cfg, nil
		}
		return GlobalSyncConfig{}, err
	}
	var doc struct {
		Sync struct {
			Global GlobalSyncConfig `toml:"global"`
		} `toml:"sync"`
	}
	if derr := toml.Unmarshal(raw, &doc); derr != nil {
		return GlobalSyncConfig{}, derr
	}
	cfg = doc.Sync.Global
	normalizeGlobalSyncConfig(&cfg)
	return cfg, nil
}

// SaveGlobalSyncConfig updates only [sync.global] and preserves every other
// section and unknown key in settings.toml.
func SaveGlobalSyncConfig(cfg GlobalSyncConfig) error {
	normalizeGlobalSyncConfig(&cfg)
	path, err := GlobalSyncSettingsPath()
	if err != nil {
		return err
	}
	root := map[string]any{}
	if raw, rerr := os.ReadFile(filepath.Clean(path)); rerr == nil {
		if derr := toml.Unmarshal(raw, &root); derr != nil {
			return derr
		}
	} else if !errors.Is(rerr, fs.ErrNotExist) {
		return rerr
	}

	syncSection := mapAt(root, "sync")
	globalSection := mapAt(syncSection, "global")
	globalSection["enabled"] = cfg.Enabled
	globalSection["dir"] = cfg.Dir
	globalSection["remote"] = cfg.Remote
	globalSection["branch"] = cfg.Branch
	globalSection["include"] = cfg.Include
	globalSection["auto_sync"] = cfg.AutoSync
	syncSection["global"] = globalSection
	root["sync"] = syncSection

	var buf bytes.Buffer
	if encErr := toml.NewEncoder(&buf).Encode(root); encErr != nil {
		return encErr
	}
	return writeFileAtomic(path, buf.Bytes(), 0o644)
}

func mapAt(root map[string]any, key string) map[string]any {
	if root == nil {
		return map[string]any{}
	}
	if existing, ok := root[key].(map[string]any); ok && existing != nil {
		return existing
	}
	return map[string]any{}
}

func normalizeGlobalSyncConfig(cfg *GlobalSyncConfig) {
	cfg.Dir = strings.TrimSpace(cfg.Dir)
	if cfg.Dir == "" {
		if dir, derr := GlobalSyncRepoDir(); derr == nil {
			cfg.Dir = dir
		}
	}
	cfg.Remote = strings.TrimSpace(cfg.Remote)
	if strings.TrimSpace(cfg.Branch) == "" {
		cfg.Branch = "main"
	}
	cfg.Branch = strings.TrimSpace(cfg.Branch)
	cfg.Include = normalizeGlobalSyncInclude(cfg.Include)
}

func normalizeGlobalSyncInclude(in []string) []string {
	allowed := map[string]bool{"memory": true, "canvas": true, "flows": true}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "quickreach" || v == "quick-reach" || v == "quick_reach" {
			continue
		}
		if !allowed[v] || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	if len(out) == 0 {
		return DefaultGlobalSyncInclude()
	}
	return out
}
