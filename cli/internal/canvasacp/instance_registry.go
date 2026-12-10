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

// DriverExec is the generic headless-CLI driver: Fabrik runs one configured
// command template per turn, writes the prompt as configured, and reads the
// agent's stdout. Providers without a bespoke adapter (e.g. Mistral Vibe with
// `vibe --output streaming`) are driven this way.
const DriverExec = "exec"

// ProviderInstanceConfig is one named provider instance (e.g. "claude:work").
// The bare driver name ("claude") always resolves to the driver's default.
// Command, Output, PromptMode, Models and TimeoutSec configure the generic
// "exec" driver; Command doubles as an explicit launch argv for the "acp"
// driver instead of BinaryPath+ExtraArgs.
type ProviderInstanceConfig struct { //nolint:govet // fieldalignment: persisted row shape; order is documented.
	Env       map[string]string `json:"env,omitempty"`
	ExtraArgs []string          `json:"extra_args,omitempty"`
	Command   []string          `json:"command,omitempty"`
	Models    []string          `json:"models,omitempty"`
	// AccessArgs maps a session access mode ("read-only", "full", ...) to argv
	// elements the exec driver appends for that mode. A read-only session on an
	// exec instance without a "read-only" entry is refused (fail closed).
	AccessArgs   map[string][]string `json:"access_args,omitempty"`
	ID           string              `json:"id"`
	Driver       string              `json:"driver"`
	DisplayName  string              `json:"display_name,omitempty"`
	AccentColor  string              `json:"accent_color,omitempty"`
	BinaryPath   string              `json:"binary_path,omitempty"`
	DefaultModel string              `json:"default_model,omitempty"`
	Output       string              `json:"output,omitempty"`
	PromptMode   string              `json:"prompt_mode,omitempty"`
	TimeoutSec   int                 `json:"timeout_sec,omitempty"`
	Enabled      bool                `json:"enabled"`
}

// NormalizeInstanceDriver canonicalizes an instance driver name: every
// NormalizeProvider driver plus the generic "exec" driver.
func NormalizeInstanceDriver(s string) (Provider, error) {
	if p, err := NormalizeProvider(s); err == nil {
		return p, nil
	}
	if strings.EqualFold(strings.TrimSpace(s), DriverExec) {
		return Provider(DriverExec), nil
	}
	return "", fmt.Errorf(
		"fabrik: invalid provider driver %q (want opencode|cursor|antigravity|claude|acp|exec)", s,
	)
}

// Validate checks the driver name and the launch settings for that driver:
// exec needs a non-empty command template and known output/prompt modes, and
// no instance may carry a negative timeout.
func (c ProviderInstanceConfig) Validate() error {
	driver, err := NormalizeInstanceDriver(c.Driver)
	if err != nil {
		return err
	}
	if _, err := normalizeExecOutput(c.Output); err != nil {
		return err
	}
	if _, err := normalizeExecPromptMode(c.PromptMode); err != nil {
		return err
	}
	if c.TimeoutSec < 0 {
		return fmt.Errorf("fabrik: provider instance %q has a negative timeout_sec", instanceLabel(c.ID))
	}
	if driver != DriverExec {
		return nil
	}
	if len(c.Command) == 0 {
		return fmt.Errorf("fabrik: exec provider instance %q requires a command template", instanceLabel(c.ID))
	}
	for _, arg := range c.Command {
		if strings.TrimSpace(arg) == "" {
			return fmt.Errorf("fabrik: exec provider instance %q has an empty command element", instanceLabel(c.ID))
		}
	}
	return nil
}

// instanceLabel renders an instance id for error messages.
func instanceLabel(id string) string {
	if clean := strings.TrimSpace(id); clean != "" {
		return clean
	}
	return "(unnamed)"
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
		if p, err := NormalizeInstanceDriver(clean); err == nil {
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

// ResolveTarget parses "<instance>[:<model>]" into an instance and its model
// override. The split happens on the first ":" only when the prefix names a
// registered instance or a known driver, so model ids that themselves contain
// ":" or "/" (e.g. "opencode:opencode-go/deepseek-v4-flash") survive intact.
// A target without a model falls back to the instance default model.
func (r *InstanceRegistry) ResolveTarget(
	target string,
) (ProviderInstanceConfig, string, error) {
	clean := strings.TrimSpace(target)
	if clean == "" {
		return ProviderInstanceConfig{}, "", fmt.Errorf("fabrik: provider target is required")
	}
	inst, model, err := r.resolveExactTarget(clean)
	if err == nil {
		return inst, model, nil
	}
	prefix, rest, found := strings.Cut(clean, ":")
	if !found || strings.TrimSpace(rest) == "" || !r.knownTargetPrefix(prefix) {
		return ProviderInstanceConfig{}, "", err
	}
	inst, err = r.Resolve(strings.TrimSpace(prefix))
	if err != nil {
		return ProviderInstanceConfig{}, "", err
	}
	return inst, strings.TrimSpace(rest), nil
}

// resolveExactTarget resolves a full instance id or bare driver name plus the
// model it implies.
func (r *InstanceRegistry) resolveExactTarget(id string) (ProviderInstanceConfig, string, error) {
	inst, err := r.Resolve(id)
	if err != nil {
		return ProviderInstanceConfig{}, "", err
	}
	return inst, strings.TrimSpace(inst.DefaultModel), nil
}

// knownTargetPrefix reports whether prefix is a registered instance id or a
// known driver name, which is what licenses splitting a target there.
func (r *InstanceRegistry) knownTargetPrefix(prefix string) bool {
	clean := strings.TrimSpace(prefix)
	if clean == "" {
		return false
	}
	r.mu.Lock()
	_, isInstance := r.instances[clean]
	r.mu.Unlock()
	if isInstance {
		return true
	}
	_, err := NormalizeInstanceDriver(clean)
	return err == nil
}

// suggestMaxDistance bounds how far a candidate may be from the query before it
// stops being a useful "did you mean" hint.
const suggestMaxDistance = 3

// Suggest returns up to n registered instance ids closest to name, ranked by
// edit distance then by id. It powers "did you mean" hints for typos; unknown
// names yield nothing when no instance is close enough.
func (r *InstanceRegistry) Suggest(name string, n int) []string {
	query := strings.ToLower(strings.TrimSpace(name))
	if query == "" || n <= 0 {
		return nil
	}
	type candidate struct {
		id   string
		dist int
	}
	ranked := make([]candidate, 0, len(r.instances))
	r.mu.Lock()
	for id := range r.instances {
		dist := editDistance(query, strings.ToLower(id))
		if dist > suggestMaxDistance && !strings.HasPrefix(strings.ToLower(id), query) {
			continue
		}
		ranked = append(ranked, candidate{id: id, dist: dist})
	}
	r.mu.Unlock()
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].dist != ranked[j].dist {
			return ranked[i].dist < ranked[j].dist
		}
		return ranked[i].id < ranked[j].id
	})
	if len(ranked) > n {
		ranked = ranked[:n]
	}
	out := make([]string, 0, len(ranked))
	for _, c := range ranked {
		out = append(out, c.id)
	}
	return out
}

// editDistance is the Levenshtein distance between a and b, counted in runes.
func editDistance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	if len(ar) == 0 {
		return len(br)
	}
	prev := make([]int, len(br)+1)
	cur := make([]int, len(br)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ar); i++ {
		cur[0] = i
		for j := 1; j <= len(br); j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			cur[j] = min3(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(br)]
}

// min3 returns the smallest of a, b and c.
func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		return c
	}
	return a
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
	case ProviderACP:
		// The generic ACP driver runs whatever binary the user configured.
		return ""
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
