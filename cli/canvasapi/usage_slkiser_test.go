package canvasapi

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

func TestParseCopilotInternalUserJSON(t *testing.T) {
	freeTier := `{
		"quota_reset_date_utc": "2026-12-01T00:00:00.000Z",
		"quota_snapshots": {
			"chat": {"has_quota": true, "entitlement": 200, "remaining": 150, "percent_remaining": 75.0},
			"completions": {"has_quota": true, "entitlement": 2000, "remaining": 2000, "percent_remaining": 100.0},
			"premium_interactions": {"has_quota": false, "entitlement": 0, "remaining": 0, "percent_remaining": 0.0}
		}
	}`
	windows, note := parseCopilotInternalUserJSON([]byte(freeTier))
	assert.Empty(t, note)
	require.Len(t, windows, 2)
	assert.Equal(t, "Chat", windows[0].Label)
	assert.Equal(t, 75, windows[0].PercentLeft)
	assert.Equal(t, "2026-12-01T00:00:00.000Z", windows[0].ResetsAt)
	assert.Equal(t, "Completions", windows[1].Label)
	assert.Equal(t, 100, windows[1].PercentLeft)
}

func TestParseMiniMaxAndOpenAIAndAnthropicJSON(t *testing.T) {
	mmOK := `{
		"base_resp": {"status_code": 0, "status_msg": "success"},
		"model_remains": [{
			"model_name": "MiniMax-M2.5",
			"current_interval_total_count": 100,
			"current_interval_usage_count": 40,
			"remains_time": 3600000,
			"current_weekly_total_count": 500,
			"current_weekly_usage_count": 250,
			"weekly_remains_time": 86400000
		}]
	}`
	mmWindows, mmNote := parseMiniMaxQuotaJSON([]byte(mmOK), false)
	assert.Empty(t, mmNote)
	require.Len(t, mmWindows, 2)
	assert.Equal(t, "5h", mmWindows[0].Label)
	assert.Equal(t, 40, mmWindows[0].PercentLeft)
	assert.Equal(t, "Weekly", mmWindows[1].Label)
	assert.Equal(t, 50, mmWindows[1].PercentLeft)

	mmNoPlan := `{"model_remains":null,"base_resp":{"status_code":2062,"status_msg":"no active token plan subscription"}}`
	mmNone, mmErr := parseMiniMaxQuotaJSON([]byte(mmNoPlan), false)
	assert.Empty(t, mmNone)
	assert.Equal(t, "no active token plan subscription", mmErr)

	oa := `{"rate_limit":{"primary_window":{"used_percent":25,"reset_after_seconds":1800},` +
		`"secondary_window":{"used_percent":60,"reset_at":1800000000}}}`
	oaWindows, oaNote := parseOpenAIUsageJSON([]byte(oa))
	assert.Empty(t, oaNote)
	require.Len(t, oaWindows, 2)
	assert.Equal(t, 75, oaWindows[0].PercentLeft)
	assert.Equal(t, 40, oaWindows[1].PercentLeft)

	ant := `{"five_hour":{"utilization":30,"resets_at":"2026-12-01T00:00:00Z"},` +
		`"seven_day":{"utilization":85,"resets_at":"2026-12-07T00:00:00Z"},` +
		`"limits":[{"kind":"session"}],"member_dashboard_available":false}`
	antWindows, antNote := parseAnthropicUsageJSON([]byte(ant))
	assert.Empty(t, antNote)
	require.Len(t, antWindows, 2)
	assert.Equal(t, 70, antWindows[0].PercentLeft)
	assert.Equal(t, 15, antWindows[1].PercentLeft)
}

func TestParseMistralBudgetJSON(t *testing.T) {
	raw := `{
		"api_budget": {"usage_percentage": 40, "reset_at": "2026-08-01T00:00:00Z"},
		"vibe_budget": {"usage_percentage": 12.5, "reset_at": "2026-08-01T00:00:00Z"}
	}`
	windows, note := parseMistralBudgetJSON([]byte(raw))
	assert.Empty(t, note)
	require.Len(t, windows, 2)
	assert.Equal(t, "API", windows[0].Label)
	assert.Equal(t, 60, windows[0].PercentLeft)
	assert.Equal(t, "Vibe", windows[1].Label)
	assert.Equal(t, 88, windows[1].PercentLeft)

	empty, emptyNote := parseMistralBudgetJSON([]byte(`{}`))
	assert.Empty(t, empty)
	assert.Equal(t, "No Mistral budget exposed for this account", emptyNote)
}

func TestParseCopilotAndOpenAIFreeTierRejected(t *testing.T) {
	copFree := `{"copilot_plan":"free","access_type_sku":"free_limited_copilot",` +
		`"quota_snapshots":{"chat":{"has_quota":true,"entitlement":50,"remaining":40}}}`
	w, note := parseCopilotInternalUserJSON([]byte(copFree))
	assert.Empty(t, w)
	assert.Contains(t, note, "Free")

	oaFree := `{"plan_type":"free","rate_limit":{"primary_window":{"used_percent":10}}}`
	ow, oNote := parseOpenAIUsageJSON([]byte(oaFree))
	assert.Empty(t, ow)
	assert.Contains(t, oNote, "Free")
}

func TestOpenCodeConfigPolicyJSONCAndDisabledEnabled(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "opencode.jsonc")
	raw := `{
		// Comment with URL "https://opencode.ai/config.json" inside string below
		"$schema": "https://opencode.ai/config.json",
		/* Block comment */
		"disabled_providers": ["github-copilot", "minimax-coding-plan", "opencode",],
	}`
	require.NoError(t, os.WriteFile(cfgPath, []byte(raw), 0o600))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", cfgPath)

	policy := readOpenCodeProviderPolicy()
	assert.False(t, policy.isAllowed("github-copilot", "copilot"))
	assert.False(t, policy.isAllowed("minimax-coding-plan", "minimax"))
	assert.False(t, policy.isAllowed("opencode", "opencode-zen"))
	assert.True(t, policy.isAllowed("opencode-go"))

	// When enabled_providers is set, only listed and non-disabled providers pass.
	cfgEnabled := filepath.Join(dir, "opencode-enabled.json")
	require.NoError(t, os.WriteFile(cfgEnabled,
		[]byte(`{"enabled_providers":["opencode-go","openai"],"disabled_providers":["openai"]}`), 0o600))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", cfgEnabled)

	policy2 := readOpenCodeProviderPolicy()
	assert.True(t, policy2.isAllowed("opencode-go"))
	assert.False(t, policy2.isAllowed("openai"))
	assert.False(t, policy2.isAllowed("mistral"))
}

func TestProbeNativeQuotasHttptest(t *testing.T) {
	dir := t.TempDir()
	authPath := filepath.Join(dir, "auth.json")

	claims := base64.RawURLEncoding.EncodeToString(
		[]byte(`{"https://api.openai.com/auth":{"chatgpt_account_id":"acct-123"}}`))
	jwt := "hdr." + claims + ".sig"

	authJSON, err := json.Marshal(map[string]any{
		"github-copilot":      map[string]any{"type": "oauth", "access": "gh-tok"},
		"minimax-coding-plan": map[string]any{"type": "api", "key": "mm-key"},
		"openai":              map[string]any{"type": "oauth", "access": jwt},
		"mistral":             map[string]any{"type": "api", "key": "ms-key"},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(authPath, authJSON, 0o600))
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", authPath)
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(dir, "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(dir, "missing-config.json"))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", filepath.Join(dir, "missing-claude.json"))
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(dir, "missing-agy.json"))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/copilot":
			assert.Equal(t, "Bearer gh-tok", r.Header.Get("Authorization"))
			writeTestStub(t, w,
				`{"quota_snapshots":{"premium_interactions":{"has_quota":true,`+
					`"entitlement":300,"remaining":216,"percent_remaining":72}}}`)
		case "/minimax":
			assert.Equal(t, "Bearer mm-key", r.Header.Get("Authorization"))
			writeTestStub(t, w,
				`{"model_remains":null,"base_resp":{"status_code":2062,`+
					`"status_msg":"no active token plan subscription"}}`)
		case "/openai":
			assert.Equal(t, "Bearer "+jwt, r.Header.Get("Authorization"))
			assert.Equal(t, "acct-123", r.Header.Get("ChatGPT-Account-Id"))
			writeTestStub(t, w,
				`{"rate_limit":{"primary_window":{"used_percent":10}}}`)
		case "/mistral":
			assert.Equal(t, "Bearer ms-key", r.Header.Get("Authorization"))
			writeTestStub(t, w,
				`{"api_budget":{"usage_percentage":25,"reset_at":"2026-08-01T00:00:00Z"},`+
					`"vibe_budget":{"usage_percentage":50,"reset_at":"2026-08-01T00:00:00Z"}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	origCopilot, origMM, origOpenAI := copilotInternalUserURL, minimaxIntlQuotaURL, openaiUsageURL
	origMistral := mistralBudgetURL
	copilotInternalUserURL = srv.URL + "/copilot"
	minimaxIntlQuotaURL = srv.URL + "/minimax"
	openaiUsageURL = srv.URL + "/openai"
	mistralBudgetURL = srv.URL + "/mistral"
	t.Cleanup(func() {
		copilotInternalUserURL = origCopilot
		minimaxIntlQuotaURL = origMM
		openaiUsageURL = origOpenAI
		mistralBudgetURL = origMistral
	})

	acp := []ProviderUsage{
		{
			Provider: "opencode",
			Enabled:  true,
		},
		{
			Provider:               "cursor",
			Enabled:                true,
			Installed:              true,
			Authenticated:          true,
			PlanIncludedLimitCents: 40000,
			PlanTotalPercentUsed:   70.87,
			PlanAutoPercentUsed:    69.72,
			PlanAPIPercentUsed:     93.91,
			BillingCycleEnd:        "2026-12-01T00:00:00Z",
		},
	}

	out := probeNativeQuotas(context.Background(), acp)
	require.Len(t, out, 5)

	byID := map[string]QuotaProvider{}
	for _, q := range out {
		byID[q.ID] = q
		if q.ID == "anthropic" {
			continue
		}
		assert.True(t, q.Supported)
		assert.NotEmpty(t, q.Windows)
	}

	// No Claude credentials in this fixture, so Anthropic surfaces a note
	// instead of silently disappearing.
	require.Contains(t, byID, "anthropic")
	assert.False(t, byID["anthropic"].Supported)
	assert.Empty(t, byID["anthropic"].Windows)
	assert.Equal(t, "no credentials", byID["anthropic"].Note)

	assert.Equal(t, 72, byID["copilot"].Windows[0].PercentLeft)
	assert.Equal(t, 90, byID["openai"].Windows[0].PercentLeft)
	assert.Equal(t, 29, byID["cursor"].Windows[0].PercentLeft)
	require.Len(t, byID["mistral"].Windows, 2)
	assert.Equal(t, 75, byID["mistral"].Windows[0].PercentLeft)
	assert.Equal(t, 50, byID["mistral"].Windows[1].PercentLeft)
	_, hasMiniMax := byID["minimax-coding-plan"]
	assert.False(t, hasMiniMax, "inactive minimax plan must be omitted")

	// Disabling providers in opencode.json omits copilot even with valid auth.json token.
	cfgPath := filepath.Join(dir, "opencode.json")
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{"disabled_providers":["github-copilot","mistral"]}`), 0o600))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", cfgPath)
	filteredOut := probeNativeQuotas(context.Background(), acp)
	require.Len(t, filteredOut, 3)
	assert.Equal(t, "anthropic", filteredOut[0].ID)
	assert.Equal(t, "cursor", filteredOut[1].ID)
	assert.Equal(t, "openai", filteredOut[2].ID)

	// Disabling cursor or opencode ACP in Fabrik omits their quotas.
	acp[1].Enabled = false
	noCursor := probeNativeQuotas(context.Background(), acp)
	require.Len(t, noCursor, 2)
	assert.Equal(t, "anthropic", noCursor[0].ID)
	assert.Equal(t, "openai", noCursor[1].ID)
}

func TestProbeAnthropicQuotaSurfaces401AsAuthExpired(t *testing.T) {
	resetLastGoodAnthropicQuota()
	t.Cleanup(resetLastGoodAnthropicQuota)
	dir := t.TempDir()
	creds := filepath.Join(dir, "claude-creds.json")
	require.NoError(t, os.WriteFile(creds,
		[]byte(`{"claudeAiOauth":{"accessToken":"expired-tok","subscriptionType":"max"}}`), 0o600))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", creds)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "missing-claude-dir"))
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(dir, "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(dir, "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(dir, "missing-config.json"))
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(dir, "missing-agy.json"))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer expired-tok", r.Header.Get("Authorization"))
		assert.Equal(t, "oauth-2025-04-20", r.Header.Get("Anthropic-Beta"))
		assert.Equal(t, "fabrik-quota/1.0", r.Header.Get("User-Agent"))
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	origAnthropic := anthropicUsageURL
	anthropicUsageURL = srv.URL
	t.Cleanup(func() { anthropicUsageURL = origAnthropic })

	out := probeNativeQuotas(context.Background(), []ProviderUsage{
		{Provider: "opencode", Enabled: false},
		{
			Provider: "claude", Enabled: true, Installed: true, Authenticated: true,
			PlanTier: "Max", AuthProviders: []string{"oauth"},
		},
	})
	require.Len(t, out, 1)
	assert.Equal(t, "anthropic", out[0].ID)
	assert.True(t, out[0].Supported)
	assert.True(t, out[0].AuthExpired)
	assert.False(t, out[0].Stale)
	assert.Empty(t, out[0].Windows)
	assert.Equal(t, "Session expired — open Claude Code to refresh", out[0].Note)
}

func TestProbeAnthropicQuotaSurfacesExpiredTokenAsAuthExpired(t *testing.T) {
	resetLastGoodAnthropicQuota()
	t.Cleanup(resetLastGoodAnthropicQuota)
	dir := t.TempDir()
	creds := filepath.Join(dir, "claude-creds.json")
	require.NoError(t, os.WriteFile(creds,
		[]byte(`{"claudeAiOauth":{"accessToken":"stale-tok","subscriptionType":"max",`+
			`"expiresAt":1700000000000}}`), 0o600))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", creds)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "missing-claude-dir"))
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(dir, "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(dir, "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(dir, "missing-config.json"))
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(dir, "missing-agy.json"))

	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		writeTestStub(t, w, `{"five_hour":{"utilization":20,"resets_at":"2026-12-01T00:00:00Z"}}`)
	}))
	t.Cleanup(srv.Close)
	origAnthropic := anthropicUsageURL
	anthropicUsageURL = srv.URL
	t.Cleanup(func() { anthropicUsageURL = origAnthropic })

	out := probeNativeQuotas(context.Background(), []ProviderUsage{
		{Provider: "opencode", Enabled: false},
		{
			Provider: "claude", Enabled: true, Installed: true, Authenticated: true,
			PlanTier: "Max", AuthProviders: []string{"oauth"},
		},
	})
	require.Len(t, out, 1)
	assert.Equal(t, "anthropic", out[0].ID)
	assert.True(t, out[0].Supported)
	assert.True(t, out[0].AuthExpired)
	assert.Equal(t, "Session expired — open Claude Code to refresh", out[0].Note)
	assert.Zero(t, calls, "expired token must not reach the usage endpoint")
}

// writeClaudeTestCreds writes a Claude credentials file with the given token and expiry (unix millis).
func writeClaudeTestCreds(t *testing.T, path, token string, expiresAt int64) {
	t.Helper()
	body := `{"claudeAiOauth":{"accessToken":"` + token + `","subscriptionType":"max","expiresAt":` +
		strconv.FormatInt(expiresAt, 10) + `}}`
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
}

// anthropicProbeTestAuth isolates the Anthropic probe from other credential sources
// and returns the single-provider usage list the native probe expects.
func anthropicProbeTestAuth(t *testing.T, dir, creds string) []ProviderUsage {
	t.Helper()
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", creds)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "missing-claude-dir"))
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(dir, "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(dir, "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(dir, "missing-config.json"))
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(dir, "missing-agy.json"))
	return []ProviderUsage{
		{Provider: "opencode", Enabled: false},
		{
			Provider: "claude", Enabled: true, Installed: true, Authenticated: true,
			PlanTier: "Max", AuthProviders: []string{"oauth"},
		},
	}
}

func TestProbeAnthropicQuotaStaleWindowsAfterExpiry(t *testing.T) {
	resetLastGoodAnthropicQuota()
	t.Cleanup(resetLastGoodAnthropicQuota)
	dir := t.TempDir()
	creds := filepath.Join(dir, "claude-creds.json")
	writeClaudeTestCreds(t, creds, "fresh-tok", time.Now().Add(time.Hour).UnixMilli())
	usage := anthropicProbeTestAuth(t, dir, creds)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestStub(t, w, `{"five_hour":{"utilization":20,"resets_at":"2026-12-01T00:00:00Z"}}`)
	}))
	t.Cleanup(srv.Close)
	origAnthropic := anthropicUsageURL
	anthropicUsageURL = srv.URL
	t.Cleanup(func() { anthropicUsageURL = origAnthropic })

	first := probeNativeQuotas(context.Background(), usage)
	require.Len(t, first, 1)
	require.True(t, first[0].Supported)
	require.NotEmpty(t, first[0].Windows)
	assert.False(t, first[0].Stale)

	writeClaudeTestCreds(t, creds, "stale-tok", 1700000000000)
	second := probeNativeQuotas(context.Background(), usage)
	require.Len(t, second, 1)
	assert.True(t, second[0].AuthExpired)
	assert.True(t, second[0].Stale)
	assert.Equal(t, first[0].Windows, second[0].Windows)
}

func TestProbeAnthropicQuotaSelfHealsWhenCredentialsRefreshed(t *testing.T) {
	resetLastGoodAnthropicQuota()
	t.Cleanup(resetLastGoodAnthropicQuota)
	dir := t.TempDir()
	creds := filepath.Join(dir, "claude-creds.json")
	writeClaudeTestCreds(t, creds, "stale-tok", 1700000000000)
	usage := anthropicProbeTestAuth(t, dir, creds)

	var gotAuth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = append(gotAuth, r.Header.Get("Authorization"))
		writeTestStub(t, w, `{"five_hour":{"utilization":35,"resets_at":"2026-12-01T00:00:00Z"}}`)
	}))
	t.Cleanup(srv.Close)
	origAnthropic := anthropicUsageURL
	anthropicUsageURL = srv.URL
	t.Cleanup(func() { anthropicUsageURL = origAnthropic })

	expired := probeNativeQuotas(context.Background(), usage)
	require.Len(t, expired, 1)
	require.True(t, expired[0].AuthExpired)
	assert.Empty(t, gotAuth, "expired token must not reach the usage endpoint")

	// Claude Code refreshes the file on disk; the next probe re-reads it.
	writeClaudeTestCreds(t, creds, "new-tok", time.Now().Add(time.Hour).UnixMilli())
	healed := probeNativeQuotas(context.Background(), usage)
	require.Len(t, healed, 1)
	assert.True(t, healed[0].Supported)
	assert.False(t, healed[0].AuthExpired)
	assert.False(t, healed[0].Stale)
	assert.NotEmpty(t, healed[0].Windows)
	assert.Equal(t, []string{"Bearer new-tok"}, gotAuth)
}

func TestProbeNativeQuotasSkipsDisabledClaudeAndFreeCursor(t *testing.T) {
	dir := t.TempDir()
	claudeCreds := filepath.Join(dir, "claude-creds.json")
	require.NoError(t, os.WriteFile(claudeCreds, []byte(`{"claudeAiOauth":{"accessToken":"cl-tok"}}`), 0o600))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", claudeCreds)
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(dir, "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(dir, "missing-config.json"))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestStub(t, w, `{"five_hour":{"utilization":20,"resets_at":"2026-12-01T00:00:00Z"}}`)
	}))
	t.Cleanup(srv.Close)
	origAnthropic := anthropicUsageURL
	anthropicUsageURL = srv.URL
	t.Cleanup(func() { anthropicUsageURL = origAnthropic })

	// Disabled Claude + Free Cursor without plan limit -> empty quota list.
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(dir, "missing-opencode.db"))
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(dir, "missing-agy.json"))
	out := probeNativeQuotas(context.Background(), []ProviderUsage{
		{Provider: "opencode", Enabled: false},
		{Provider: "claude", Enabled: false, Installed: true, Authenticated: true},
		{Provider: "cursor", Enabled: true, Installed: true, Authenticated: true, PlanTier: "Free"},
	})
	assert.Empty(t, out)

	// Enabled + authenticated Claude with Max plan -> anthropic quota included.
	outEnabled := probeNativeQuotas(context.Background(), []ProviderUsage{
		{Provider: "opencode", Enabled: false},
		{
			Provider: "claude", Enabled: true, Installed: true, Authenticated: true,
			PlanTier: "Max", AuthProviders: []string{"oauth"},
		},
	})
	require.Len(t, outEnabled, 1)
	assert.Equal(t, "anthropic", outEnabled[0].ID)
	assert.Equal(t, 80, outEnabled[0].Windows[0].PercentLeft)
}

func TestReadOpenCodeDBCredentialsAndAntigravityQuota(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "opencode.db")
	db, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = db.ExecContext(context.Background(), `
		CREATE TABLE credential (
			id TEXT PRIMARY KEY,
			integration_id TEXT,
			label TEXT NOT NULL,
			value TEXT NOT NULL,
			active INTEGER,
			time_updated INTEGER NOT NULL
		);
		INSERT INTO credential VALUES ('c1', 'mistral', 'Mistral', '{"type":"key","key":"ms-db-key"}', 1, 200);
		INSERT INTO credential VALUES ('c2', 'minimax-coding-plan', 'MiniMax', '{"type":"key","key":"inactive-key"}', 0, 300);
	`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	agyAuthPath := filepath.Join(dir, "agy-auth.json")
	require.NoError(t, os.WriteFile(agyAuthPath,
		[]byte(`{"token":{"access_token":"agy-tok","expiry":"2099-01-01T00:00:00Z"}}`), 0o600))

	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(dir, "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", dbPath)
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(dir, "missing-config.json"))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", filepath.Join(dir, "missing-claude.json"))
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", agyAuthPath)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/mistral":
			assert.Equal(t, "Bearer ms-db-key", r.Header.Get("Authorization"))
			writeTestStub(t, w,
				`{"vibe_budget":{"usage_percentage":0.0,"initial_budget":127.5,`+
					`"reset_at":"2026-12-01T00:00:00Z"},`+
					`"api_budget":{"usage_percentage":10.0,"initial_budget":12.75,`+
					`"reset_at":"2026-12-01T00:00:00Z"}}`)
		case "/agy":
			assert.Equal(t, "Bearer agy-tok", r.Header.Get("Authorization"))
			writeTestStub(t, w, `{"models":{
				"gemini-3-flash":{"displayName":"Gemini 3 Flash",`+
				`"quotaInfo":{"remainingFraction":0.96,"resetTime":"2026-11-26T21:21:53Z"}},
				"claude-sonnet-5-5-high":{"displayName":"Claude Sonnet 5.5 (High)",`+
				`"quotaInfo":{"remainingFraction":0.50,"resetTime":"2026-11-30T14:52:38Z"}},
				"tab_flash_lite_preview":{"quotaInfo":{"remainingFraction":1}}
			}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	origMistral, origAgy := mistralBudgetURL, antigravityFetchModelsURL
	mistralBudgetURL = srv.URL + "/mistral"
	antigravityFetchModelsURL = srv.URL + "/agy"
	t.Cleanup(func() {
		mistralBudgetURL = origMistral
		antigravityFetchModelsURL = origAgy
	})

	out := probeNativeQuotas(context.Background(), []ProviderUsage{
		{Provider: "opencode", Enabled: true},
		{Provider: "antigravity", Enabled: true, Installed: true, Authenticated: true},
	})
	require.Len(t, out, 3)
	assert.Equal(t, "anthropic", out[0].ID)
	assert.False(t, out[0].Supported)
	assert.Equal(t, "no credentials", out[0].Note)
	assert.Equal(t, "antigravity", out[1].ID)
	require.Len(t, out[1].Windows, 2)
	assert.Equal(t, "Gemini Flash", out[1].Windows[0].Label)
	assert.Equal(t, 96, out[1].Windows[0].PercentLeft)
	assert.Equal(t, "Claude / GPT-OSS", out[1].Windows[1].Label)
	assert.Equal(t, 50, out[1].Windows[1].PercentLeft)

	assert.Equal(t, "mistral", out[2].ID)
	require.Len(t, out[2].Windows, 2)
	assert.Equal(t, 90, out[2].Windows[0].PercentLeft)
	assert.Equal(t, 100, out[2].Windows[1].PercentLeft)

	// Zero-budget inactive Mistral response must be omitted.
	zeroW, _ := parseMistralBudgetJSON([]byte(`{"api_budget":{"usage_percentage":0,` +
		`"initial_budget":0},"vibe_budget":{"usage_percentage":0,"initial_budget":0}}`))
	assert.Empty(t, zeroW)
}

func TestParseAntigravityUsageJSON(t *testing.T) {
	raw := `{
		"status": "SUCCESS",
		"command": {
			"name": "usage",
			"data": {
				"groups": [
					{
						"name": "Gemini Models",
						"buckets": [
							{"id": "gemini-weekly", "name": "Weekly Limit Remaining",
								"window": "weekly", "remaining_fraction": 0.537228,
								"reset_time": "2026-12-08T11:05:45Z"},
							{"id": "gemini-5h", "name": "Five Hour Limit Remaining",
								"window": "5h", "remaining_fraction": 0.989986,
								"reset_time": "2026-12-03T14:06:07Z"}
						]
					},
					{
						"name": "Claude and GPT models",
						"buckets": [
							{"id": "3p-weekly", "name": "Weekly Limit Remaining",
								"window": "weekly", "remaining_fraction": 1,
								"reset_time": "1970-01-01T00:00:00Z"},
							{"id": "3p-5h", "name": "Five Hour Limit Remaining",
								"window": "5h", "remaining_fraction": 1,
								"reset_time": "1970-01-01T00:00:00Z"}
						]
					}
				]
			}
		}
	}`
	windows, ok := parseAntigravityUsageJSON([]byte(raw))
	require.True(t, ok)
	require.Len(t, windows, 4)

	// 5h buckets are ordered before weekly within each group.
	assert.Equal(t, "Gemini 5h", windows[0].Label)
	assert.Equal(t, 99, windows[0].PercentLeft)
	assert.Equal(t, "2026-12-03T14:06:07Z", windows[0].ResetsAt)
	assert.Equal(t, "Gemini Weekly", windows[1].Label)
	assert.Equal(t, 54, windows[1].PercentLeft)
	assert.Equal(t, "2026-12-08T11:05:45Z", windows[1].ResetsAt)

	assert.Equal(t, "Claude/GPT 5h", windows[2].Label)
	assert.Equal(t, 100, windows[2].PercentLeft)
	assert.Empty(t, windows[2].ResetsAt, "epoch-zero reset_time must be stripped")
	assert.Equal(t, "Claude/GPT Wk", windows[3].Label)
	assert.Empty(t, windows[3].ResetsAt, "epoch-zero reset_time must be stripped")
}

func TestParseAntigravityUsageJSONRejectsInvalid(t *testing.T) {
	_, ok := parseAntigravityUsageJSON([]byte(`{not json`))
	assert.False(t, ok)

	_, ok = parseAntigravityUsageJSON([]byte(
		`{"status":"ERROR","command":{"data":{"groups":[{"name":"Gemini Models"}]}}}`))
	assert.False(t, ok, "non-SUCCESS status must be rejected")

	_, ok = parseAntigravityUsageJSON([]byte(`{"status":"SUCCESS","command":{"data":{"groups":[]}}}`))
	assert.False(t, ok, "empty groups must be rejected")
}

func TestProbeAntigravityQuotaNativeAgyUsage(t *testing.T) {
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", "")
	runner := stubUsageRunner{
		bins: map[string]bool{"agy": true},
		outputs: map[string]string{
			"agy usage --json": `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
				{"name":"Gemini Models","buckets":[
					{"id":"gemini-5h","window":"5h","remaining_fraction":0.98,
					 "reset_time":"2026-12-03T14:06:07Z"},
					{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.53,
					 "reset_time":"2026-12-08T11:05:45Z"}
				]}
			]}}}`,
		},
	}
	acp := []ProviderUsage{
		{Provider: "antigravity", Enabled: true, Installed: true, Authenticated: true},
	}
	q, ok := probeAntigravityQuotaNative(context.Background(), runner, "agy", acp)
	require.True(t, ok)
	assert.Equal(t, "antigravity", q.ID)
	require.Len(t, q.Windows, 2)
	assert.Equal(t, "Gemini 5h", q.Windows[0].Label)
	assert.Equal(t, "Gemini Weekly", q.Windows[1].Label)
}

func TestProbeAntigravityQuotaNativeFallsBackToFetchModels(t *testing.T) {
	dir := t.TempDir()
	agyAuthPath := filepath.Join(dir, "agy-auth.json")
	require.NoError(t, os.WriteFile(agyAuthPath,
		[]byte(`{"token":{"access_token":"agy-tok","expiry":"2099-01-01T00:00:00Z"}}`), 0o600))
	// Setting the auth file forces the HTTP fallback path (and skips `agy usage`).
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", agyAuthPath)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer agy-tok", r.Header.Get("Authorization"))
		writeTestStub(t, w, `{"models":{
			"gemini-3-neon":{"displayName":"Gemini 3 Neon",
				"quotaInfo":{"remainingFraction":0.75,"resetTime":"2026-12-08T00:00:00Z"}}
		}}`)
	}))
	t.Cleanup(srv.Close)
	orig := antigravityFetchModelsURL
	antigravityFetchModelsURL = srv.URL
	t.Cleanup(func() { antigravityFetchModelsURL = orig })

	runner := stubUsageRunner{
		bins: map[string]bool{"agy": true},
		errs: map[string]error{"agy usage --json": assert.AnError},
	}
	acp := []ProviderUsage{
		{Provider: "antigravity", Enabled: true, Installed: true, Authenticated: true},
	}
	q, ok := probeAntigravityQuotaNative(context.Background(), runner, "agy", acp)
	require.True(t, ok)
	assert.Equal(t, "antigravity", q.ID)
	require.Len(t, q.Windows, 1)
	assert.Equal(t, "Gemini Pro", q.Windows[0].Label)
	assert.Equal(t, 75, q.Windows[0].PercentLeft)
}

func TestProbeAntigravityQuotaNativeUnauthenticatedNote(t *testing.T) {
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(t.TempDir(), "missing.json"))
	runner := stubUsageRunner{bins: map[string]bool{"agy": true}}
	acp := []ProviderUsage{
		{Provider: "antigravity", Enabled: true, Installed: true, Authenticated: false},
	}
	q, ok := probeAntigravityQuotaNative(context.Background(), runner, "agy", acp)
	require.True(t, ok, "enabled+installed+unauthenticated must surface a card, not hide it")
	assert.Equal(t, "antigravity", q.ID)
	assert.Equal(t, "Antigravity", q.Name)
	assert.False(t, q.Supported)
	assert.Empty(t, q.Windows)
	assert.Equal(t, "not authenticated, run `agy`", q.Note)
}

func TestProbeAntigravityQuotaNativeSkippedWhenNotInstalled(t *testing.T) {
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(t.TempDir(), "missing.json"))
	runner := stubUsageRunner{bins: map[string]bool{}}
	for _, acp := range [][]ProviderUsage{
		nil,
		{{Provider: "antigravity", Enabled: false, Installed: true, Authenticated: true}},
		{{Provider: "antigravity", Enabled: true, Installed: false, Authenticated: false}},
	} {
		_, ok := probeAntigravityQuotaNative(context.Background(), runner, "agy", acp)
		assert.False(t, ok, "disabled/missing/uninstalled must stay hidden (acp=%v)", acp)
	}
}

func TestProbeAntigravityQuotaNativeFailureNotes(t *testing.T) {
	cliErrRunner := func() stubUsageRunner {
		return stubUsageRunner{
			bins: map[string]bool{"agy": true},
			errs: map[string]error{"agy usage --json": assert.AnError},
		}
	}
	authed := []ProviderUsage{
		{Provider: "antigravity", Enabled: true, Installed: true, Authenticated: true},
	}

	t.Run("missing token", func(t *testing.T) {
		t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(t.TempDir(), "missing.json"))
		q, ok := probeAntigravityQuotaNative(context.Background(), cliErrRunner(), "agy", authed)
		require.True(t, ok)
		assert.Equal(t, "antigravity", q.ID)
		assert.False(t, q.Supported)
		assert.Empty(t, q.Windows)
		assert.Equal(t, "no credentials", q.Note)
	})

	t.Run("expired token", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "agy-auth.json")
		require.NoError(t, os.WriteFile(p,
			[]byte(`{"token":{"access_token":"agy-tok","expiry":"2000-01-01T00:00:00Z"}}`), 0o600))
		t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", p)
		q, ok := probeAntigravityQuotaNative(context.Background(), cliErrRunner(), "agy", authed)
		require.True(t, ok)
		assert.False(t, q.Supported)
		assert.Equal(t, "token expired, run `agy`", q.Note)
	})

	t.Run("request error", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "agy-auth.json")
		require.NoError(t, os.WriteFile(p,
			[]byte(`{"token":{"access_token":"agy-tok","expiry":"2099-01-01T00:00:00Z"}}`), 0o600))
		t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", p)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := srv.URL
		srv.Close() // refused connection => request error, no network dependency
		orig := antigravityFetchModelsURL
		antigravityFetchModelsURL = url
		t.Cleanup(func() { antigravityFetchModelsURL = orig })
		q, ok := probeAntigravityQuotaNative(context.Background(), cliErrRunner(), "agy", authed)
		require.True(t, ok)
		assert.False(t, q.Supported)
		assert.Equal(t, "request failed", q.Note)
	})

	t.Run("non-2xx status", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "agy-auth.json")
		require.NoError(t, os.WriteFile(p,
			[]byte(`{"token":{"access_token":"agy-tok","expiry":"2099-01-01T00:00:00Z"}}`), 0o600))
		t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", p)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		t.Cleanup(srv.Close)
		orig := antigravityFetchModelsURL
		antigravityFetchModelsURL = srv.URL
		t.Cleanup(func() { antigravityFetchModelsURL = orig })
		q, ok := probeAntigravityQuotaNative(context.Background(), cliErrRunner(), "agy", authed)
		require.True(t, ok)
		assert.False(t, q.Supported)
		assert.Equal(t, "HTTP 500", q.Note)
	})

	t.Run("empty windows", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "agy-auth.json")
		require.NoError(t, os.WriteFile(p,
			[]byte(`{"token":{"access_token":"agy-tok","expiry":"2099-01-01T00:00:00Z"}}`), 0o600))
		t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", p)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeTestStub(t, w, `{"models":{}}`)
		}))
		t.Cleanup(srv.Close)
		orig := antigravityFetchModelsURL
		antigravityFetchModelsURL = srv.URL
		t.Cleanup(func() { antigravityFetchModelsURL = orig })
		q, ok := probeAntigravityQuotaNative(context.Background(), cliErrRunner(), "agy", authed)
		require.True(t, ok)
		assert.False(t, q.Supported)
		assert.Equal(t, "unexpected response", q.Note)
	})

	t.Run("unparseable cli output falls back to http", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "agy-auth.json")
		require.NoError(t, os.WriteFile(p,
			[]byte(`{"token":{"access_token":"agy-tok","expiry":"2099-01-01T00:00:00Z"}}`), 0o600))
		t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", "")
		runner := stubUsageRunner{
			bins: map[string]bool{"agy": true},
			outputs: map[string]string{
				"agy usage --json": "not-json{{{",
			},
		}
		_ = p
		t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(t.TempDir(), "missing.json"))
		q, ok := probeAntigravityQuotaNative(context.Background(), runner, "agy", authed)
		require.True(t, ok)
		assert.False(t, q.Supported, "garbage CLI + missing token must surface a note, not success")
	})
}
