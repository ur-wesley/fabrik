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
	"testing"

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
	require.Len(t, out, 4)

	byID := map[string]QuotaProvider{}
	for _, q := range out {
		byID[q.ID] = q
		assert.True(t, q.Supported)
		assert.NotEmpty(t, q.Windows)
	}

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
	require.Len(t, filteredOut, 2)
	assert.Equal(t, "cursor", filteredOut[0].ID)
	assert.Equal(t, "openai", filteredOut[1].ID)

	// Disabling cursor or opencode ACP in Fabrik omits their quotas.
	acp[1].Enabled = false
	noCursor := probeNativeQuotas(context.Background(), acp)
	require.Len(t, noCursor, 1)
	assert.Equal(t, "openai", noCursor[0].ID)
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
	require.Len(t, out, 2)
	assert.Equal(t, "antigravity", out[0].ID)
	require.Len(t, out[0].Windows, 2)
	assert.Equal(t, "Gemini Flash", out[0].Windows[0].Label)
	assert.Equal(t, 96, out[0].Windows[0].PercentLeft)
	assert.Equal(t, "Claude / GPT-OSS", out[0].Windows[1].Label)
	assert.Equal(t, 50, out[0].Windows[1].PercentLeft)

	assert.Equal(t, "mistral", out[1].ID)
	require.Len(t, out[1].Windows, 2)
	assert.Equal(t, 90, out[1].Windows[0].PercentLeft)
	assert.Equal(t, 100, out[1].Windows[1].PercentLeft)

	// Zero-budget inactive Mistral response must be omitted.
	zeroW, _ := parseMistralBudgetJSON([]byte(`{"api_budget":{"usage_percentage":0,` +
		`"initial_budget":0},"vibe_budget":{"usage_percentage":0,"initial_budget":0}}`))
	assert.Empty(t, zeroW)
}
