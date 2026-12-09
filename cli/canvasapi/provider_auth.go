// Provider auth status, logout, and login/logout command specs for ACP backends.
package canvasapi

import (
	"bytes"
	"context"
	"fmt"
	"os"
	osexec "os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

const providerAuthCacheTTL = 30 * time.Second

// ProviderAuthStatus is the auth card for one ACP provider.
type ProviderAuthStatus struct {
	Provider          string   `json:"provider"`
	Binary            string   `json:"binary"`
	Installed         bool     `json:"installed"`
	Enabled           bool     `json:"enabled"`
	Authenticated     bool     `json:"authenticated"`
	AccountLabel      string   `json:"account_label,omitempty"`
	DisplayName       string   `json:"display_name,omitempty"`
	AuthMethod        string   `json:"auth_method,omitempty"`
	PlanTier          string   `json:"plan_tier,omitempty"`
	AuthProviders     []string `json:"auth_providers,omitempty"`
	CanLogin          bool     `json:"can_login"`
	CanLogout         bool     `json:"can_logout"`
	LoginInteractive  bool     `json:"login_interactive"`
	LogoutInteractive bool     `json:"logout_interactive"`
	Note              string   `json:"note,omitempty"`
	Error             string   `json:"error,omitempty"`
	CheckedAt         string   `json:"checked_at"`
}

// ProviderAuthActionResult is the outcome of a logout action.
type ProviderAuthActionResult struct {
	Provider string             `json:"provider"`
	Action   string             `json:"action"`
	Success  bool               `json:"success"`
	Output   string             `json:"output,omitempty"`
	Error    string             `json:"error,omitempty"`
	Status   ProviderAuthStatus `json:"status"`
}

// ProviderAuthCommandSpec describes an interactive login/logout command.
type ProviderAuthCommandSpec struct {
	Provider    string
	Binary      string
	Args        []string
	Env         []string
	Interactive bool
}

type providerAuthCache struct {
	at   time.Time
	data []ProviderAuthStatus
	mu   sync.Mutex
}

//nolint:gochecknoglobals // auth cache is intentionally process-wide and mutex-guarded.
var defaultProviderAuthCache = &providerAuthCache{}

func (c *providerAuthCache) clear() {
	c.mu.Lock()
	c.at = time.Time{}
	c.data = nil
	c.mu.Unlock()
}

func (c *providerAuthCache) snapshot() ([]ProviderAuthStatus, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < providerAuthCacheTTL && len(c.data) > 0 {
		out := make([]ProviderAuthStatus, len(c.data))
		copy(out, c.data)
		return out, true
	}
	return nil, false
}

func (c *providerAuthCache) set(items []ProviderAuthStatus) {
	c.mu.Lock()
	c.at = time.Now()
	c.data = make([]ProviderAuthStatus, len(items))
	copy(c.data, items)
	c.mu.Unlock()
}

func clearAuthCache() {
	defaultProviderAuthCache.clear()
}

// InvalidateProviderAuthCaches clears auth, usage, and model caches.
func InvalidateProviderAuthCaches() {
	clearAuthCache()
	clearUsageCache()
	clearModelCache()
}

// providerAuthDisplayName maps a provider to its human-readable label.
func providerAuthDisplayName(p canvasacp.Provider) string {
	switch p {
	case canvasacp.ProviderOpenCode:
		return "OpenCode"
	case canvasacp.ProviderCursor:
		return "Cursor"
	case canvasacp.ProviderAntigravity:
		return "Antigravity"
	case canvasacp.ProviderClaude:
		return "Claude Code"
	case canvasacp.ProviderACP:
		return "ACP"
	default:
		return string(p)
	}
}

// providerAuthEnv merges os.Environ() + ResolvedRTKEnv() + provider env map.
func providerAuthEnv(pc canvasstore.ACPProviderConfig) []string {
	extra := ResolvedRTKEnv()
	for k, v := range pc.Env {
		if strings.TrimSpace(k) == "" {
			continue
		}
		extra = append(extra, k+"="+v)
	}
	return exec.MergeEnv(os.Environ(), extra)
}

// providerAuthEnvForProbe returns hermetic env for scripted runners (only
// pc.Env) while OSRunner merges host os.Environ() + pc.Env. This prevents host
// env vars from polluting unit tests using stubUsageRunner.
func providerAuthEnvForProbe(runner exec.Runner, pc canvasstore.ACPProviderConfig) []string {
	if _, ok := runner.(exec.OSRunner); ok {
		return providerAuthEnv(pc)
	}
	var out []string
	for k, v := range pc.Env {
		if strings.TrimSpace(k) == "" {
			continue
		}
		out = append(out, k+"="+v)
	}
	return out
}

func fakeProviderAuthStatuses() []ProviderAuthStatus {
	now := time.Now().UTC().Format(time.RFC3339)
	return []ProviderAuthStatus{
		{
			Provider: "opencode", Binary: "opencode", Installed: true, Enabled: true,
			Authenticated: true, AccountLabel: "anthropic, openai", DisplayName: "OpenCode",
			AuthMethod: "anthropic", AuthProviders: []string{"anthropic", "openai"},
			CanLogin: true, LoginInteractive: true, CanLogout: true, LogoutInteractive: true,
			CheckedAt: now,
		},
		{
			Provider: "cursor", Binary: "cursor-agent", Installed: true, Enabled: true,
			Authenticated: true, AccountLabel: "dev@example.com", DisplayName: "Cursor",
			AuthMethod: "oauth", PlanTier: "Pro", AuthProviders: []string{"oauth"},
			CanLogin: true, LoginInteractive: true, CanLogout: true, LogoutInteractive: false,
			CheckedAt: now,
		},
		{
			Provider: "antigravity", Binary: "agy", Installed: true, Enabled: true,
			Authenticated: true, AccountLabel: "Google Antigravity", DisplayName: "Antigravity",
			AuthMethod: "google-antigravity", AuthProviders: []string{"google-antigravity"},
			CanLogin: true, LoginInteractive: true, CanLogout: true, LogoutInteractive: false,
			CheckedAt: now,
		},
		{
			Provider: "claude", Binary: "claude", Installed: true, Enabled: true,
			Authenticated: true, AccountLabel: "Claude Code", DisplayName: "Claude Code",
			AuthMethod: "oauth", PlanTier: "Max", AuthProviders: []string{"oauth"},
			CanLogin: true, LoginInteractive: true, CanLogout: true, LogoutInteractive: false,
			CheckedAt: now,
		},
		{
			Provider: "acp", Binary: "", Installed: false, Enabled: false,
			Authenticated: false, DisplayName: "ACP",
			CanLogin: false, CanLogout: false,
			Note:      "Authentication is managed by the configured ACP binary or its environment.",
			CheckedAt: now,
		},
	}
}

// CheckProviderAuth probes auth state for all 5 ACP providers.
func CheckProviderAuth(ctx context.Context, force bool) ([]ProviderAuthStatus, error) {
	return checkProviderAuthWithDeps(ctx, exec.OSRunner{}, defaultProviderVersionDeps(), force)
}

func checkProviderAuthWithDeps(
	ctx context.Context,
	runner exec.Runner,
	deps providerVersionDeps,
	force bool,
) ([]ProviderAuthStatus, error) {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return fakeProviderAuthStatuses(), nil
	}
	deps = deps.withDefaults()
	if !force {
		if cached, ok := defaultProviderAuthCache.snapshot(); ok {
			return cached, nil
		}
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	providers := []canvasacp.Provider{
		canvasacp.ProviderOpenCode, canvasacp.ProviderCursor,
		canvasacp.ProviderAntigravity, canvasacp.ProviderClaude,
		canvasacp.ProviderACP,
	}
	out := make([]ProviderAuthStatus, len(providers))
	var wg sync.WaitGroup
	wg.Add(len(providers))
	for i, p := range providers {
		go func(idx int, prov canvasacp.Provider) {
			defer wg.Done()
			out[idx] = checkOneProviderAuth(ctx, runner, deps, cfg, prov)
		}(i, p)
	}
	wg.Wait()
	defaultProviderAuthCache.set(out)
	return out, nil
}

func checkOneProviderAuth(
	ctx context.Context,
	runner exec.Runner,
	deps providerVersionDeps,
	cfg canvasstore.CanvasConfig,
	prov canvasacp.Provider,
) ProviderAuthStatus {
	key := string(prov)
	pc, configuredBin, _ := canvasstore.ACPProviderSettings(cfg, key)
	effectiveBin, _, installed := resolveProviderBinary(runner, prov, configuredBin, deps)
	st := ProviderAuthStatus{
		Provider:          key,
		Binary:            effectiveBin,
		Installed:         installed,
		Enabled:           pc.Enabled,
		DisplayName:       providerAuthDisplayName(prov),
		LoginInteractive:  true,
		LogoutInteractive: prov == canvasacp.ProviderOpenCode,
		CheckedAt:         time.Now().UTC().Format(time.RFC3339),
	}
	switch prov {
	case canvasacp.ProviderOpenCode:
		st.CanLogin = true
	case canvasacp.ProviderCursor, canvasacp.ProviderAntigravity, canvasacp.ProviderClaude:
		st.CanLogin = true
	case canvasacp.ProviderACP:
		st.CanLogin = false
		st.CanLogout = false
		st.LoginInteractive = false
		st.Note = "Authentication is managed by the configured ACP binary or its environment."
		st.CheckedAt = time.Now().UTC().Format(time.RFC3339)
		if installed {
			var u ProviderUsage
			u.Provider = key
			u.Enabled = pc.Enabled
			probeACPGenericUsage(ctx, runner, effectiveBin, &u)
			st.Authenticated = u.Authenticated
		}
		return st
	default:
		st.CanLogin = false
	}
	if !installed {
		st.Authenticated = false
		st.CanLogout = false
		st.CheckedAt = time.Now().UTC().Format(time.RFC3339)
		return st
	}
	u := ProviderUsage{Provider: key, Enabled: pc.Enabled}
	opencodeMethod := ""
	switch prov {
	case canvasacp.ProviderOpenCode:
		opencodeMethod = probeOpenCodeAuthOnly(ctx, runner, effectiveBin, &u)
	case canvasacp.ProviderCursor:
		probeCursorUsageWithEnv(ctx, runner, effectiveBin, providerAuthEnvForProbe(runner, pc), pc.ExtraArgs, &u, false)
	case canvasacp.ProviderAntigravity:
		probeAntigravityUsage(ctx, runner, effectiveBin, &u)
	case canvasacp.ProviderClaude:
		probeClaudeUsage(ctx, runner, effectiveBin, &u)
	default:
		opencodeMethod = probeOpenCodeAuthOnly(ctx, runner, effectiveBin, &u)
	}
	st.Authenticated = u.Authenticated
	st.AccountLabel = u.AccountLabel
	if strings.TrimSpace(u.FirstName) != "" {
		st.DisplayName = strings.TrimSpace(u.FirstName)
	}
	st.PlanTier = u.PlanTier
	st.AuthProviders = u.AuthProviders
	st.Error = u.Error
	if len(u.AuthProviders) > 0 {
		st.AuthMethod = u.AuthProviders[0]
	}
	if prov == canvasacp.ProviderOpenCode && strings.TrimSpace(opencodeMethod) != "" {
		st.AuthMethod = opencodeMethod
	}
	st.CanLogout = st.Authenticated
	st.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	return st
}

// probeOpenCodeAuthOnly fills Installed/Authenticated/AccountLabel from
// `opencode auth list` without the heavier usage stats probes. It returns the
// auth method/type of the first integration (e.g. OAuth, API key, Default).
func probeOpenCodeAuthOnly(ctx context.Context, runner exec.Runner, bin string, u *ProviderUsage) string {
	if _, err := runner.LookPath(bin); err != nil {
		u.Installed = false
		return ""
	}
	u.Installed = true
	c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
	defer cancel()
	raw, err := runner.Run(c, bin, "auth", "list")
	if err != nil {
		u.Error = err.Error()
		return ""
	}
	details := parseOpenCodeAuthDetails(raw)
	if len(details) == 0 {
		return ""
	}
	u.Authenticated = true
	names := make([]string, 0, len(details))
	for _, d := range details {
		names = append(names, d.Name)
	}
	u.AuthProviders = names
	u.AccountLabel = strings.Join(names, ", ")
	return strings.TrimSpace(details[0].Method)
}

// runProviderAuthCmd runs a provider CLI command with merged env. Scripted
// runners ignore env; the real OS runner applies it.
func runProviderAuthCmd(
	ctx context.Context,
	runner exec.Runner,
	bin string,
	args []string,
	env []string,
) (string, error) {
	if _, ok := runner.(exec.OSRunner); !ok {
		return runner.Run(ctx, bin, args...)
	}
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(strings.TrimSpace(bin)), ".ps1") {
		bin, args = windowsPS1Command(runner, bin, args)
	}
	//nolint:gosec // G204: no shell involved; binary comes from provider config and args are built internally.
	cmd := osexec.CommandContext(ctx, bin, args...)
	if len(env) > 0 {
		cmd.Env = env
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		return "", err
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort stdin close; run error dominates.
		_ = null.Close()
	}()
	var out, errb bytes.Buffer
	cmd.Stdin = null
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if rerr := cmd.Run(); rerr != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = rerr.Error()
		}
		combined := strings.TrimSpace(out.String())
		if combined != "" {
			return combined, fmt.Errorf("%s", msg) //nolint:err113,goerr113 // runner error text passthrough.
		}
		return "", fmt.Errorf("%s", msg) //nolint:err113,goerr113 // runner error text passthrough.
	}
	return strings.TrimSpace(out.String()), nil
}

// LogoutProvider logs out one provider (non-interactive where supported).
func LogoutProvider(ctx context.Context, provider, target string) (ProviderAuthActionResult, error) {
	return logoutProviderWithDeps(ctx, exec.OSRunner{}, defaultProviderVersionDeps(), provider, target)
}

func logoutProviderWithDeps(
	ctx context.Context,
	runner exec.Runner,
	deps providerVersionDeps,
	provider, target string,
) (ProviderAuthActionResult, error) {
	prov, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return ProviderAuthActionResult{}, err
	}
	deps = deps.withDefaults()
	if prov == canvasacp.ProviderACP {
		return ProviderAuthActionResult{}, fmt.Errorf("fabrik: acp logout is not supported: %s",
			"authentication is managed by the configured ACP binary or its environment")
	}
	cfg, cerr := canvasstore.GetCanvasConfig(ctx)
	if cerr != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	pc, configuredBin, _ := canvasstore.ACPProviderSettings(cfg, string(prov))
	effectiveBin, _, installed := resolveProviderBinary(runner, prov, configuredBin, deps)
	env := providerAuthEnv(pc)

	res := ProviderAuthActionResult{Provider: string(prov), Action: "logout"}
	var out string
	var runErr error
	switch prov {
	case canvasacp.ProviderClaude:
		if !installed {
			return ProviderAuthActionResult{}, fmt.Errorf("fabrik: claude CLI is not installed")
		}
		out, runErr = runProviderAuthCmd(ctx, runner, effectiveBin, []string{"auth", "logout"}, env)
	case canvasacp.ProviderCursor:
		if !installed {
			return ProviderAuthActionResult{}, fmt.Errorf("fabrik: cursor CLI is not installed")
		}
		out, runErr = runProviderAuthCmd(ctx, runner, effectiveBin, []string{"logout"}, env)
	case canvasacp.ProviderAntigravity:
		if derr := deleteSystemAntigravityKeyring(ctx); derr != nil {
			runErr = derr
		}
		tokenPath := antigravityConfiguredTokenPath()
		if tokenPath != "" {
			//nolint:gosec // G304: logout removes the known Antigravity token file.
			if rerr := os.Remove(tokenPath); rerr != nil && !os.IsNotExist(rerr) {
				if runErr == nil {
					runErr = rerr
				} else {
					runErr = fmt.Errorf("%v; removing token file: %w", runErr, rerr)
				}
			}
		}
	case canvasacp.ProviderOpenCode:
		if strings.TrimSpace(target) == "" {
			return ProviderAuthActionResult{}, fmt.Errorf(
				"fabrik: opencode logout requires an interactive logout session or a target " +
					"(run `opencode auth logout` interactively or pass a target like `opencode auth logout <target>`)")
		}
		if !installed {
			return ProviderAuthActionResult{}, fmt.Errorf("fabrik: opencode CLI is not installed")
		}
		out, runErr = runProviderAuthCmd(ctx, runner, effectiveBin,
			[]string{"auth", "logout", strings.TrimSpace(target)}, env)
	default:
		return ProviderAuthActionResult{}, fmt.Errorf("fabrik: invalid ACP provider %q", provider)
	}

	InvalidateProviderAuthCaches()

	freshCfg, ferr := canvasstore.GetCanvasConfig(ctx)
	if ferr != nil {
		freshCfg = cfg
	}
	res.Status = checkOneProviderAuth(ctx, runner, deps, freshCfg, prov)
	res.Output = capProviderOutput(out)
	if runErr != nil {
		res.Success = false
		res.Error = runErr.Error()
		return res, nil
	}
	res.Success = true
	return res, nil
}

// ResolveProviderAuthCommand returns the interactive login (or opencode
// logout) command spec for a provider.
func ResolveProviderAuthCommand(
	ctx context.Context,
	provider, mode string,
) (ProviderAuthCommandSpec, error) {
	return resolveProviderAuthCommandWithDeps(ctx, exec.OSRunner{}, defaultProviderVersionDeps(), provider, mode)
}

func resolveProviderAuthCommandWithDeps(
	_ context.Context,
	runner exec.Runner,
	deps providerVersionDeps,
	provider, mode string,
) (ProviderAuthCommandSpec, error) {
	prov, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return ProviderAuthCommandSpec{}, err
	}
	deps = deps.withDefaults()
	m := strings.ToLower(strings.TrimSpace(mode))
	var args []string
	switch m {
	case "login":
		switch prov {
		case canvasacp.ProviderOpenCode:
			args = []string{"auth", "login"}
		case canvasacp.ProviderClaude:
			args = []string{"auth", "login"}
		case canvasacp.ProviderCursor:
			args = []string{"login"}
		case canvasacp.ProviderAntigravity:
			args = []string{"acp", "--login"}
		case canvasacp.ProviderACP:
			return ProviderAuthCommandSpec{}, fmt.Errorf("fabrik: acp login is not supported: " +
				"authentication is managed by the configured ACP binary or its environment")
		default:
			return ProviderAuthCommandSpec{}, fmt.Errorf("fabrik: invalid ACP provider %q", provider)
		}
	case "logout":
		switch prov {
		case canvasacp.ProviderOpenCode:
			args = []string{"auth", "logout"}
		default:
			return ProviderAuthCommandSpec{}, fmt.Errorf(
				"fabrik: %s logout uses LogoutProvider (non-interactive); "+
					"only opencode exposes an interactive logout command", prov)
		}
	default:
		return ProviderAuthCommandSpec{}, fmt.Errorf("fabrik: invalid auth mode %q (want login|logout)", mode)
	}
	cfg, cerr := canvasstore.GetCanvasConfig(background())
	if cerr != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	pc, configuredBin, _ := canvasstore.ACPProviderSettings(cfg, string(prov))
	effectiveBin, _, installed := resolveProviderBinary(runner, prov, configuredBin, deps)
	if !installed || strings.TrimSpace(effectiveBin) == "" {
		return ProviderAuthCommandSpec{}, fmt.Errorf("fabrik: %s CLI is not installed", prov)
	}
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(strings.TrimSpace(effectiveBin)), ".ps1") {
		effectiveBin, args = windowsPS1Command(runner, effectiveBin, args)
	}
	return ProviderAuthCommandSpec{
		Provider:    string(prov),
		Binary:      effectiveBin,
		Args:        args,
		Env:         providerAuthEnv(pc),
		Interactive: true,
	}, nil
}
