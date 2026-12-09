package canvasapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
)

type openCodeStatsPayload struct {
	Models []struct {
		ID       string  `json:"id"`
		Model    string  `json:"model"`
		Name     string  `json:"name"`
		Sessions int     `json:"sessions"`
		Cost     float64 `json:"cost"`
		Tokens   struct {
			Input     int `json:"input"`
			Output    int `json:"output"`
			Reasoning int `json:"reasoning"`
			Cache     struct {
				Read int `json:"read"`
			} `json:"cache"`
		} `json:"tokens"`
	} `json:"models"`
	Tokens struct {
		Input     int `json:"input"`
		Output    int `json:"output"`
		Reasoning int `json:"reasoning"`
		Cache     struct {
			Read  int `json:"read"`
			Write int `json:"write"`
		} `json:"cache"`
	} `json:"tokens"`
	Sessions int     `json:"sessions"`
	Cost     float64 `json:"cost"`
}

func parseOpenCodeStatsJSON(raw string) (openCodeStatsPayload, error) {
	var out openCodeStatsPayload
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return out, nil
	}
	if err := json.Unmarshal([]byte(extractJSONObject(trimmed)), &out); err != nil {
		return openCodeStatsPayload{}, err
	}
	return out, nil
}

var (
	ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
	multiSpaceRe = regexp.MustCompile(`\s{2,}`)
)

// openCodeAuthDetail is one row of `opencode auth list`: integration name
// plus the auth method/type column (e.g. OAuth, API key, Default).
type openCodeAuthDetail struct {
	Name   string
	Method string
}

func parseOpenCodeAuthOutput(raw string) []string {
	clean := ansiEscapeRe.ReplaceAllString(raw, "")
	var providers []string
	seen := map[string]bool{}
	for _, line := range strings.Split(clean, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		lower := strings.ToLower(t)
		if strings.HasPrefix(lower, "credentials") || strings.HasPrefix(lower, "┌") ||
			strings.HasPrefix(lower, "└") || strings.HasPrefix(lower, "│") ||
			strings.HasPrefix(lower, "no ") || strings.HasPrefix(lower, "use ") {
			continue
		}
		cols := multiSpaceRe.Split(t, -1)
		name := strings.TrimSpace(strings.Trim(cols[0], "•●-*│"))
		if name == "" || strings.HasPrefix(name, "~") || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") {
			continue
		}
		key := strings.ToLower(name)
		if !seen[key] {
			seen[key] = true
			providers = append(providers, name)
		}
	}
	return providers
}

// parseOpenCodeAuthDetails parses integration name + method/type (e.g.
// OAuth, API key, Default) from `opencode auth list` lines.
func parseOpenCodeAuthDetails(raw string) []openCodeAuthDetail {
	clean := ansiEscapeRe.ReplaceAllString(raw, "")
	var details []openCodeAuthDetail
	seen := map[string]bool{}
	for _, line := range strings.Split(clean, "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		lower := strings.ToLower(t)
		if strings.HasPrefix(lower, "credentials") || strings.HasPrefix(lower, "┌") ||
			strings.HasPrefix(lower, "└") || strings.HasPrefix(lower, "│") ||
			strings.HasPrefix(lower, "no ") || strings.HasPrefix(lower, "use ") {
			continue
		}
		cols := multiSpaceRe.Split(t, -1)
		name := strings.TrimSpace(strings.Trim(cols[0], "•●-*│"))
		if name == "" || strings.HasPrefix(name, "~") || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") {
			continue
		}
		method := ""
		if len(cols) > 1 {
			method = strings.TrimSpace(cols[1])
		}
		key := strings.ToLower(name)
		if !seen[key] {
			seen[key] = true
			details = append(details, openCodeAuthDetail{Name: name, Method: method})
		}
	}
	return details
}

type cursorStatusPayload struct {
	UserInfo struct {
		Email     string `json:"email"`
		FirstName string `json:"firstName"`
	} `json:"userInfo"`
	Status          string `json:"status"`
	IsAuthenticated bool   `json:"isAuthenticated"`
}

type cursorAboutPayload struct {
	CLIVersion       string `json:"cliVersion"`
	Model            string `json:"model"`
	SubscriptionTier string `json:"subscriptionTier"`
	UserEmail        string `json:"userEmail"`
}

func extractJSONObject(raw string) string {
	trimmed := strings.TrimSpace(raw)
	start := strings.IndexByte(trimmed, '{')
	end := strings.LastIndexByte(trimmed, '}')
	if start >= 0 && end > start {
		return trimmed[start : end+1]
	}
	return trimmed
}

func parseCursorStatusJSON(raw string) (cursorStatusPayload, error) {
	var out cursorStatusPayload
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	if err := json.Unmarshal([]byte(extractJSONObject(raw)), &out); err != nil {
		return cursorStatusPayload{}, err
	}
	return out, nil
}

func parseCursorAboutJSON(raw string) (cursorAboutPayload, error) {
	var out cursorAboutPayload
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	if err := json.Unmarshal([]byte(extractJSONObject(raw)), &out); err != nil {
		return cursorAboutPayload{}, err
	}
	return out, nil
}

// cursorFirstNameFromStatus extracts userInfo.firstName from a
// `cursor-agent status --format json` payload.
func cursorFirstNameFromStatus(raw string) string {
	st, err := parseCursorStatusJSON(raw)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(st.UserInfo.FirstName)
}

func probeOpenCodeUsage(ctx context.Context, runner exec.Runner, bin string, u *ProviderUsage) {
	if _, err := runner.LookPath(bin); err != nil {
		u.Installed = false
		return
	}
	u.Installed = true

	var wg sync.WaitGroup
	var todayRaw, weekRaw, authRaw string
	var todayErr, weekErr error

	wg.Add(3)
	go func() {
		defer wg.Done()
		c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
		defer cancel()
		todayRaw, todayErr = runner.Run(c, bin, "stats", "--days", "0", "--models", "--json")
	}()
	go func() {
		defer wg.Done()
		c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
		defer cancel()
		weekRaw, weekErr = runner.Run(c, bin, "stats", "--days", "7", "--models", "--json")
	}()
	go func() {
		defer wg.Done()
		c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
		defer cancel()
		if raw, aerr := runner.Run(c, bin, "auth", "list"); aerr == nil {
			authRaw = raw
		}
	}()
	wg.Wait()

	if authProviders := parseOpenCodeAuthOutput(authRaw); len(authProviders) > 0 {
		u.AuthProviders = authProviders
		u.Authenticated = true
		u.AccountLabel = strings.Join(authProviders, ", ")
	}
	if todayErr == nil {
		if st, err := parseOpenCodeStatsJSON(todayRaw); err == nil {
			u.TodayTokensIn = st.Tokens.Input + st.Tokens.Cache.Read
			u.TodayTokensOut = st.Tokens.Output + st.Tokens.Reasoning
			u.TodayCostUSD = st.Cost
			u.SessionsToday = st.Sessions
		}
	} else {
		u.Error = todayErr.Error()
	}
	if weekErr == nil {
		if st, err := parseOpenCodeStatsJSON(weekRaw); err == nil {
			u.WeekTokensIn = st.Tokens.Input + st.Tokens.Cache.Read
			u.WeekTokensOut = st.Tokens.Output + st.Tokens.Reasoning
			u.WeekCostUSD = st.Cost
			u.SessionsWeek = st.Sessions
			u.TopModels = topOpenCodeModels(st)
		}
	} else if u.Error == "" {
		u.Error = weekErr.Error()
	}
}

func topOpenCodeModels(st openCodeStatsPayload) []ModelUsageStat {
	var models []ModelUsageStat
	for _, m := range st.Models {
		name := strings.TrimSpace(m.ID)
		if name == "" {
			name = strings.TrimSpace(m.Model)
		}
		if name == "" {
			name = strings.TrimSpace(m.Name)
		}
		if name == "" {
			continue
		}
		models = append(models, ModelUsageStat{
			Model:     name,
			TokensIn:  m.Tokens.Input + m.Tokens.Cache.Read,
			TokensOut: m.Tokens.Output + m.Tokens.Reasoning,
			CostUSD:   m.Cost,
			Sessions:  m.Sessions,
		})
	}
	sort.Slice(models, func(i, j int) bool {
		return (models[i].TokensIn + models[i].TokensOut) > (models[j].TokensIn + models[j].TokensOut)
	})
	if len(models) > 5 {
		models = models[:5]
	}
	return models
}

// cursorTokenStatusReader is a test seam over readCursorTokenStatus. When
// installed it also enables token-file probing for scripted runners so tests can
// simulate expired tokens without touching the filesystem.
//
//nolint:gochecknoglobals // test seam; nil in production.
var cursorTokenStatusReader func() cursorTokenStatus

// cursorEnvAuthOverride reports env/CLI-arg auth that `cursor-agent status`
// does not inspect: CURSOR_API_KEY / GROK_BUILD_API_KEY (or --api-key) and
// CURSOR_AUTH_TOKEN / GROK_BUILD_AUTH_TOKEN (or --auth-token).
func cursorEnvAuthOverride(env []string, extraArgs []string) (method, label string, ok bool) {
	for _, kv := range env {
		k, v, hasEq := strings.Cut(kv, "=")
		if !hasEq {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if strings.EqualFold(k, "CURSOR_API_KEY") || strings.EqualFold(k, "GROK_BUILD_API_KEY") {
			return "api-key", "API key (env)", true
		}
	}
	for _, kv := range env {
		k, v, hasEq := strings.Cut(kv, "=")
		if !hasEq {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if strings.EqualFold(k, "CURSOR_AUTH_TOKEN") || strings.EqualFold(k, "GROK_BUILD_AUTH_TOKEN") {
			return "auth-token", "Auth token (env)", true
		}
	}
	for _, a := range extraArgs {
		t := strings.TrimSpace(a)
		if t == "--api-key" || strings.HasPrefix(t, "--api-key=") {
			return "api-key", "API key (CLI args)", true
		}
	}
	for _, a := range extraArgs {
		t := strings.TrimSpace(a)
		if t == "--auth-token" || strings.HasPrefix(t, "--auth-token=") {
			return "auth-token", "Auth token (CLI args)", true
		}
	}
	return "", "", false
}

func probeCursorUsage(ctx context.Context, runner exec.Runner, bin string, u *ProviderUsage, includeQuota bool) {
	probeCursorUsageWithEnv(ctx, runner, bin, nil, nil, u, includeQuota)
}

func probeCursorUsageWithEnv(ctx context.Context, runner exec.Runner, bin string, env []string, extraArgs []string, u *ProviderUsage, includeQuota bool) {
	if _, err := runner.LookPath(bin); err != nil {
		u.Installed = false
		return
	}
	u.Installed = true

	var wg sync.WaitGroup
	var statusRaw, aboutRaw string
	var statusErr, aboutErr error

	wg.Add(2)
	go func() {
		defer wg.Done()
		c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
		defer cancel()
		statusRaw, statusErr = runner.Run(c, bin, "status", "--format", "json")
	}()
	go func() {
		defer wg.Done()
		c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
		defer cancel()
		aboutRaw, aboutErr = runner.Run(c, bin, "about", "--format", "json")
	}()
	wg.Wait()

	if statusErr == nil {
		if st, err := parseCursorStatusJSON(statusRaw); err == nil {
			u.Authenticated = st.IsAuthenticated || strings.EqualFold(st.Status, "authenticated")
			if strings.TrimSpace(st.UserInfo.Email) != "" {
				u.AccountLabel = strings.TrimSpace(st.UserInfo.Email)
			}
			u.FirstName = strings.TrimSpace(st.UserInfo.FirstName)
		}
	} else {
		u.Error = statusErr.Error()
	}
	if aboutErr == nil {
		if ab, err := parseCursorAboutJSON(aboutRaw); err == nil {
			u.PlanTier = strings.TrimSpace(ab.SubscriptionTier)
			u.ActiveModel = strings.TrimSpace(ab.Model)
			if u.AccountLabel == "" && strings.TrimSpace(ab.UserEmail) != "" {
				u.AccountLabel = strings.TrimSpace(ab.UserEmail)
			}
		}
	} else if u.Error == "" {
		u.Error = aboutErr.Error()
	}
	effectiveEnv := env
	if _, isOS := runner.(exec.OSRunner); isOS {
		effectiveEnv = exec.MergeEnv(os.Environ(), env)
	}
	method, label, hasEnvAuth := cursorEnvAuthOverride(effectiveEnv, extraArgs)
	if u.Authenticated && strings.TrimSpace(u.AccountLabel) == "" {
		if hasEnvAuth {
			u.AuthProviders = []string{method}
			u.AccountLabel = label
			u.Error = ""
		} else {
			allowToken := false
			if _, isOS := runner.(exec.OSRunner); isOS {
				allowToken = true
			} else if strings.TrimSpace(os.Getenv("FABRIK_CURSOR_AUTH_FILE")) != "" || cursorTokenStatusReader != nil {
				allowToken = true
			}
			if allowToken {
				var tokStatus cursorTokenStatus
				if cursorTokenStatusReader != nil {
					tokStatus = cursorTokenStatusReader()
				} else {
					tokStatus = readCursorTokenStatus()
				}
				if tokStatus.HasLocalTokens && tokStatus.AccessExpired && (tokStatus.RefreshExpired || strings.TrimSpace(tokStatus.RefreshToken) == "") {
					u.Authenticated = false
					u.Error = "Session expired — click Start login (or run cursor-agent login) to re-authenticate, or configure CURSOR_API_KEY / GROK_BUILD_API_KEY."
				}
			}
		}
	}
	if !u.Authenticated && hasEnvAuth {
		u.Authenticated = true
		u.AuthProviders = []string{method}
		u.AccountLabel = label
		u.Error = ""
	}
	if includeQuota {
		probeCursorPlanUsage(ctx, u)
	}
}

// antigravityProbeResult carries the outcome of one Antigravity probe so the
// quota prober can reuse the `agy usage --json` output instead of spawning the
// CLI a second time.
type antigravityProbeResult struct {
	windows []QuotaWindow
	cliErr  error
	ranCLI  bool
}

// antigravityAuthInfoReader is a test seam over readAntigravityAuthInfo. When
// installed it also enables token-file probing for scripted runners so tests can
// simulate a token refresh without touching the OS keyring.
//
//nolint:gochecknoglobals // test seam; nil in production.
var antigravityAuthInfoReader func(context.Context) antigravityTokenInfo

func probeAntigravityUsage(ctx context.Context, runner exec.Runner, bin string, u *ProviderUsage) {
	probeAntigravityUsageWithQuota(ctx, runner, bin, u, false)
}

func probeAntigravityUsageWithQuota(
	ctx context.Context,
	runner exec.Runner,
	bin string,
	u *ProviderUsage,
	wantQuota bool,
) antigravityProbeResult {
	var res antigravityProbeResult
	if _, err := runner.LookPath(bin); err != nil {
		u.Installed = false
		return res
	}
	u.Installed = true

	// A valid token proves auth. Only touch the real OS keyring/filesystem
	// when running against the real OS or when the auth-file override is set,
	// so scripted runners stay hermetic.
	readAuthInfo := readAntigravityAuthInfo
	allowToken := strings.TrimSpace(os.Getenv("FABRIK_ANTIGRAVITY_AUTH_FILE")) != ""
	if _, ok := runner.(exec.OSRunner); ok {
		allowToken = true
	}
	if antigravityAuthInfoReader != nil {
		readAuthInfo = antigravityAuthInfoReader
		allowToken = true
	}
	var info antigravityTokenInfo
	hasToken := false
	if allowToken {
		info = readAuthInfo(ctx)
		hasToken = strings.TrimSpace(info.AccessToken) != "" && !info.Expired
	}

	// `agy usage --json` proves auth when it returns SUCCESS groups and, when
	// quota is requested, is the cheapest source of quota windows. It needs
	// the real CLI auth state, so skip it when the auth-file override pins
	// token probing to a file.
	usageOK := false
	var usageErr error
	if strings.TrimSpace(os.Getenv("FABRIK_ANTIGRAVITY_AUTH_FILE")) == "" && (wantQuota || !hasToken) {
		c, cancel := context.WithTimeout(ctx, antigravityUsageProbeTimeout)
		raw, err := runner.Run(c, bin, "usage", "--json")
		cancel()
		res.ranCLI = true
		res.cliErr = err
		if err == nil {
			if windows, ok := parseAntigravityUsageJSON([]byte(extractJSONObject(raw))); ok {
				usageOK = true
				res.windows = windows
			}
		} else {
			usageErr = err
		}
	}

	// `agy` may refresh the OAuth token file before it exits (or before a slow
	// auto-updater trips the timeout), so re-read the token once after a CLI
	// error instead of reporting a stale "unauthenticated".
	if !hasToken && !usageOK && allowToken && res.ranCLI {
		info = readAuthInfo(ctx)
		hasToken = strings.TrimSpace(info.AccessToken) != "" && !info.Expired
	}

	// Authenticated ONLY on a non-empty valid token or SUCCESS usage groups.
	// plugin-list success and bare user_settings.pb presence are not auth.
	if hasToken || usageOK {
		u.Authenticated = true
		if email := strings.TrimSpace(info.Email); email != "" {
			u.AccountLabel = email
		} else if u.AccountLabel == "" {
			u.AccountLabel = "Google Antigravity"
		}
		method := strings.TrimSpace(info.AuthMethod)
		if method == "" {
			method = "google-antigravity"
		}
		u.AuthProviders = []string{method}
		return res
	}
	if usageErr != nil {
		u.Error = usageErr.Error()
	}
	return res
}

func hasAntigravityLocalState() bool {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return false
	}
	for _, p := range []string{
		filepath.Join(home, ".gemini", "antigravity", "user_settings.pb"),
		filepath.Join(home, ".gemini", "antigravity-cli", "installation_id"),
	} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Size() > 0 {
			return true
		}
	}
	return false
}

type claudeAuthStatusPayload struct {
	AuthMethod       string `json:"authMethod"`
	APIProvider      string `json:"apiProvider"`
	Email            string `json:"email"`
	SubscriptionType string `json:"subscriptionType"`
	LoggedIn         bool   `json:"loggedIn"`
}

func probeClaudeUsage(ctx context.Context, runner exec.Runner, bin string, u *ProviderUsage) {
	if _, err := runner.LookPath(bin); err != nil {
		u.Installed = false
		return
	}
	u.Installed = true

	c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
	defer cancel()
	raw, err := runner.Run(c, bin, "auth", "status")
	if applyClaudeAuthStatus(u, raw, err) {
		return
	}
	if applyClaudeOAuthFallback(u, runner) {
		return
	}
	if err != nil && !u.Authenticated {
		u.Error = err.Error()
	}
}

// applyClaudeAuthStatus folds `auth status` output into u, reporting whether it handled auth.
func applyClaudeAuthStatus(u *ProviderUsage, raw string, runErr error) bool {
	if runErr != nil {
		return false
	}
	var st claudeAuthStatusPayload
	if json.Unmarshal([]byte(extractJSONObject(raw)), &st) != nil {
		return false
	}
	u.Authenticated = st.LoggedIn
	if !st.LoggedIn {
		return true
	}
	method := strings.TrimSpace(st.AuthMethod)
	if method == "" {
		method = "anthropic"
	}
	u.AuthProviders = []string{method}
	u.AccountLabel = strings.TrimSpace(st.Email)
	if u.AccountLabel == "" {
		u.AccountLabel = "Claude Code (" + method + ")"
	}
	u.PlanTier = strings.TrimSpace(st.SubscriptionType)
	return true
}

// applyClaudeOAuthFallback folds OAuth token-file auth into u when the CLI probe failed.
func applyClaudeOAuthFallback(u *ProviderUsage, runner exec.Runner) bool {
	if _, ok := runner.(exec.OSRunner); !ok {
		return false
	}
	info := readClaudeOAuthInfoForSources(nil, true, false)
	if info.AccessToken == "" {
		return false
	}
	u.Authenticated = true
	u.AuthProviders = []string{"oauth"}
	if u.AccountLabel == "" {
		u.AccountLabel = "Claude Code (OAuth)"
	}
	if u.PlanTier == "" && info.SubscriptionType != "" {
		u.PlanTier = info.SubscriptionType
	}
	return true
}
