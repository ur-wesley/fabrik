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

func probeCursorUsage(ctx context.Context, runner exec.Runner, bin string, u *ProviderUsage, includeQuota bool) {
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
	if includeQuota {
		probeCursorPlanUsage(ctx, u)
	}
}

func probeAntigravityUsage(ctx context.Context, runner exec.Runner, bin string, u *ProviderUsage) {
	if _, err := runner.LookPath(bin); err != nil {
		u.Installed = false
		return
	}
	u.Installed = true

	c, cancel := context.WithTimeout(ctx, usageProbeTimeout)
	defer cancel()
	raw, err := runner.Run(c, bin, "plugin", "list", "--json")
	if err == nil && json.Valid([]byte(strings.TrimSpace(raw))) {
		u.Authenticated = true
		u.AuthProviders = []string{"google-antigravity"}
		if u.AccountLabel == "" {
			u.AccountLabel = "Google Antigravity"
		}
	} else if _, ok := runner.(exec.OSRunner); ok && hasAntigravityLocalState() {
		u.Authenticated = true
		u.AuthProviders = []string{"google-antigravity"}
		if u.AccountLabel == "" {
			u.AccountLabel = "Google Antigravity"
		}
	}
	if err != nil && !u.Authenticated {
		u.Error = err.Error()
	}
	if u.Authenticated && os.Getenv("FABRIK_ANTIGRAVITY_AUTH_FILE") == "" {
		if _, isOS := runner.(exec.OSRunner); isOS {
			if tok, expired := readAntigravityAccessToken(ctx); tok == "" || expired {
				mc, mcancel := context.WithTimeout(ctx, usageProbeTimeout)
				//nolint:errcheck,gosec // best-effort: refresh attempt; failure surfaces as missing quota below.
				runner.Run(mc, bin, "models")
				mcancel()
			}
		}
	}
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
