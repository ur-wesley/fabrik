package canvasacp

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// ProviderInstanceConfig is one named provider instance (e.g. "claude:work").
// The bare driver name ("claude") always resolves to the driver's default.
type ProviderInstanceConfig struct {
	Env          map[string]string `json:"env,omitempty"`
	ExtraArgs    []string          `json:"extra_args,omitempty"`
	ID           string            `json:"id"`
	Driver       string            `json:"driver"`
	DisplayName  string            `json:"display_name,omitempty"`
	AccentColor  string            `json:"accent_color,omitempty"`
	BinaryPath   string            `json:"binary_path,omitempty"`
	DefaultModel string            `json:"default_model,omitempty"`
	Enabled      bool              `json:"enabled"`
}

// ProviderSetupError is the typed compatibility-gate failure returned when a
// provider binary is missing or unexecutable.
type ProviderSetupError struct {
	Provider string
	Reason   string
	Hint     string
}

func (e *ProviderSetupError) Error() string {
	return fmt.Sprintf("fabrik: provider %q unavailable: %s (%s)", e.Provider, e.Reason, e.Hint)
}

// InstanceRegistry resolves named provider instances ("claude:work") and bare
// driver names ("claude"), carries live presentation metadata, and gates turns
// on a binary health check before they start.
type InstanceRegistry struct {
	instances map[string]ProviderInstanceConfig
	mu        sync.Mutex
}

// NewInstanceRegistry builds a registry from an instance map. Nil maps yield
// an empty registry that still resolves bare driver names to defaults.
func NewInstanceRegistry(instances map[string]ProviderInstanceConfig) *InstanceRegistry {
	cp := make(map[string]ProviderInstanceConfig, len(instances))
	for id, inst := range instances {
		clean := strings.TrimSpace(id)
		if clean == "" {
			continue
		}
		inst.ID = clean
		cp[clean] = inst
	}
	return &InstanceRegistry{instances: cp}
}

// Resolve returns the instance for id: an exact instance ID ("claude:work"),
// or the default for a bare driver name ("claude"). Unknown ids fail closed.
func (r *InstanceRegistry) Resolve(id string) (ProviderInstanceConfig, error) {
	clean := strings.TrimSpace(id)
	if clean == "" {
		return ProviderInstanceConfig{}, fmt.Errorf("fabrik: provider instance id is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if inst, ok := r.instances[clean]; ok {
		if !inst.Enabled {
			return ProviderInstanceConfig{}, &ProviderSetupError{
				Provider: clean, Reason: "instance is disabled",
				Hint: "enable it in Canvas config ACP instances",
			}
		}
		return inst, nil
	}
	if !strings.Contains(clean, ":") {
		if p, err := NormalizeProvider(clean); err == nil {
			for _, inst := range r.instances {
				if strings.EqualFold(strings.TrimSpace(inst.Driver), string(p)) && inst.Enabled {
					return inst, nil
				}
			}
			return ProviderInstanceConfig{
				ID: clean, Driver: string(p), DisplayName: clean, Enabled: true,
			}, nil
		}
	}
	return ProviderInstanceConfig{}, &ProviderSetupError{
		Provider: clean, Reason: "unknown provider instance",
		Hint: "register it in Canvas config ACP instances or use a bare driver name",
	}
}

// List returns every registered instance ordered by ID.
func (r *InstanceRegistry) List() []ProviderInstanceConfig {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]ProviderInstanceConfig, 0, len(r.instances))
	for _, inst := range r.instances {
		out = append(out, inst)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// UpdatePresentation replaces the live display name and accent color of an
// instance without touching its driver or launch settings.
func (r *InstanceRegistry) UpdatePresentation(id, displayName, accentColor string) error {
	clean := strings.TrimSpace(id)
	if clean == "" {
		return fmt.Errorf("fabrik: provider instance id is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	inst, ok := r.instances[clean]
	if !ok {
		return &ProviderSetupError{
			Provider: clean, Reason: "unknown provider instance",
			Hint: "register it in Canvas config ACP instances first",
		}
	}
	inst.DisplayName = displayName
	inst.AccentColor = accentColor
	r.instances[clean] = inst
	return nil
}

// CheckProviderCompatibility gates a turn on the provider binary: it must be
// set, resolvable (absolute path or on PATH), and executable. Failures return
// a typed *ProviderSetupError with a fix hint.
func (r *InstanceRegistry) CheckProviderCompatibility(
	ctx context.Context, binary string, provider Provider,
) error {
	_ = ctx
	bin := strings.TrimSpace(binary)
	if bin == "" {
		if def := defaultBinaryForProvider(provider); def != "" {
			bin = def
		}
	}
	if bin == "" {
		return &ProviderSetupError{
			Provider: string(provider), Reason: "no binary configured",
			Hint: "set a binary path in Canvas config ACP providers",
		}
	}
	path := bin
	if !filepath.IsAbs(path) {
		resolved, err := lookPath(path)
		if err != nil {
			return &ProviderSetupError{
				Provider: string(provider), Reason: fmt.Sprintf("binary %q not found on PATH", bin),
				Hint: fmt.Sprintf("install %s or set its full path in Canvas config", bin),
			}
		}
		path = resolved
	}
	if err := checkExecutable(path); err != nil {
		return &ProviderSetupError{
			Provider: string(provider), Reason: fmt.Sprintf("binary %q is not executable", bin),
			Hint: "check file permissions and reinstall the provider CLI",
		}
	}
	return nil
}

// defaultBinaryForProvider maps a provider to its PATH binary name.
func defaultBinaryForProvider(p Provider) string {
	switch p {
	case ProviderOpenCode:
		return "opencode"
	case ProviderCursor:
		return "cursor-agent"
	case ProviderAntigravity:
		return "agy"
	case ProviderClaude:
		return "claude"
	default:
		return ""
	}
}

// lookPath is exec.LookPath as a variable so tests can stub PATH resolution.
//
//nolint:gochecknoglobals // test seam for PATH resolution.
var lookPath = exec.LookPath

// checkExecutable reports whether path exists and is runnable. On Unix at
// least one execute bit must be set; on Windows existence is enough.
//
//nolint:gochecknoglobals // test seam for permission checks.
var checkExecutable = func(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return fmt.Errorf("not a file")
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	if fi.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("no execute bit set")
	}
	return nil
}
