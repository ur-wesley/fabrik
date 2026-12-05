package canvasapi

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type stubUsageRunner struct {
	bins    map[string]bool
	outputs map[string]string
	errs    map[string]error
}

func (r stubUsageRunner) LookPath(bin string) (string, error) {
	if r.bins[bin] {
		return bin, nil
	}
	return "", errors.New("not found")
}

func (r stubUsageRunner) Run(_ context.Context, bin string, args ...string) (string, error) {
	key := bin
	for _, a := range args {
		key += " " + a
	}
	if err, ok := r.errs[key]; ok {
		return "", err
	}
	return r.outputs[key], nil
}

func (r stubUsageRunner) RunIn(ctx context.Context, _ string, bin string, args ...string) (string, error) {
	return r.Run(ctx, bin, args...)
}

func (r stubUsageRunner) RunInteractive(ctx context.Context, _ string, bin string, args ...string) (string, error) {
	return r.Run(ctx, bin, args...)
}

func TestParseOpenCodeStatsAndAuth(t *testing.T) {
	raw := `{
		"sessions": 3,
		"tokens": {"input": 1000, "output": 250, "reasoning": 50, "cache": {"read": 400, "write": 0}},
		"cost": 0.42,
		"models": [
			{"id": "anthropic/claude-sonnet-4", "sessions": 3, "cost": 0.42,
				"tokens": {"input": 1000, "output": 250, "reasoning": 50, "cache": {"read": 400}}}
		]
	}`
	st, err := parseOpenCodeStatsJSON(raw)
	require.NoError(t, err)
	assert.Equal(t, 3, st.Sessions)
	assert.Equal(t, 1000, st.Tokens.Input)
	assert.Equal(t, 400, st.Tokens.Cache.Read)
	assert.InDelta(t, 0.42, st.Cost, 0.001)
	require.Len(t, st.Models, 1)
	assert.Equal(t, "anthropic/claude-sonnet-4", st.Models[0].ID)

	authOut := "\x1b[1mCredentials\x1b[0m\n" +
		"GitHub Copilot                   OAuth                       stored\n" +
		"OpenCode                         Default                     stored\n" +
		"OpenCode                         Default                     stored\n"
	auths := parseOpenCodeAuthOutput(authOut)
	assert.Equal(t, []string{"GitHub Copilot", "OpenCode"}, auths)
}

func TestGetACPProviderUsageWithRunnerAndStoreTotals(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(t.TempDir(), "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(t.TempDir(), "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(t.TempDir(), "missing-config.json"))
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", filepath.Join(t.TempDir(), "missing-cursor.json"))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "missing-claude.json"))
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(t.TempDir(), "missing-agy.json"))
	canvasstore.ResetSharedPoolForTest()
	clearUsageCache()
	t.Cleanup(clearUsageCache)

	ctx := t.Context()
	p, err := canvasstore.CreateProject(ctx, "P", "")
	require.NoError(t, err)
	b, err := canvasstore.CreateBoard(ctx, p.ID, "B")
	require.NoError(t, err)
	sess, err := canvasstore.CreateACPSession(ctx, b.ID, "opencode", "anthropic/claude-sonnet-4", "{}")
	require.NoError(t, err)
	_, err = canvasstore.AddACPSessionTokens(ctx, sess.ID, 500, 120)
	require.NoError(t, err)

	runner := stubUsageRunner{
		bins: map[string]bool{"opencode": true, "cursor-agent": true, "agy": true, "claude": true},
		outputs: map[string]string{
			"opencode stats --days 0 --models --json": `{"sessions":2,` +
				`"tokens":{"input":200,"output":50,"reasoning":10,"cache":{"read":100}},` +
				`"cost":0.11,"models":[]}`,
			"opencode stats --days 7 --models --json": `{"sessions":5,` +
				`"tokens":{"input":800,"output":200,"reasoning":20,"cache":{"read":300}},` +
				`"cost":0.55,"models":[{"id":"anthropic/claude-sonnet-4","sessions":5,"cost":0.55,` +
				`"tokens":{"input":800,"output":200,"reasoning":20,"cache":{"read":300}}}]}`,
			"opencode auth list": "OpenCode                         Default                     stored\n",
			"cursor-agent status --format json": `{"status":"authenticated",` +
				`"isAuthenticated":true,"userInfo":{"email":"wes@example.com"}}`,
			"cursor-agent about --format json": `{"cliVersion":"2026.11.22",` +
				`"model":"Composer 2.5","subscriptionTier":"Pro","userEmail":"wes@example.com"}`,
			"agy plugin list --json": `[{"name":"fabrik","enabled":true}]`,
			"claude auth status": `{"loggedIn":true,"authMethod":"oauth",` +
				`"email":"claude@example.com","subscriptionType":"Max"}`,
		},
	}

	report, err := getACPProviderUsageWithRunner(ctx, runner, true, true)
	require.NoError(t, err)
	require.Len(t, report.Providers, 5)

	oc := report.Providers[0]
	assert.Equal(t, "opencode", oc.Provider)
	assert.True(t, oc.Installed)
	assert.True(t, oc.Authenticated)
	assert.Equal(t, 300, oc.TodayTokensIn)
	assert.Equal(t, 60, oc.TodayTokensOut)
	assert.Equal(t, 1100, oc.WeekTokensIn)
	assert.Equal(t, 500, oc.FabrikChatTokensIn)
	assert.Equal(t, 120, oc.FabrikChatTokensOut)
	require.Len(t, oc.TopModels, 1)

	cu := report.Providers[1]
	assert.Equal(t, "cursor", cu.Provider)
	assert.True(t, cu.Installed)
	assert.True(t, cu.Authenticated)
	assert.Equal(t, "Pro", cu.PlanTier)
	assert.Equal(t, "wes@example.com", cu.AccountLabel)
	assert.Equal(t, "Composer 2.5", cu.ActiveModel)

	ag := report.Providers[2]
	assert.Equal(t, "antigravity", ag.Provider)
	assert.True(t, ag.Installed)
	assert.True(t, ag.Authenticated)
	assert.Equal(t, []string{"google-antigravity"}, ag.AuthProviders)

	cl := report.Providers[3]
	assert.Equal(t, "claude", cl.Provider)
	assert.True(t, cl.Installed)
	assert.True(t, cl.Authenticated)
	assert.Equal(t, "claude@example.com", cl.AccountLabel)
	assert.Equal(t, "Max", cl.PlanTier)

	acp := report.Providers[4]
	assert.Equal(t, "acp", acp.Provider)
	assert.False(t, acp.Installed)
	assert.False(t, acp.Authenticated)

	// Disabling an ACP provider skips probing it and invalidates cache on config save.
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	cCfg := cfg.ACP.Providers["cursor"]
	cCfg.Enabled = false
	cfg.ACP.Providers["cursor"] = cCfg
	_, err = SaveCanvasConfig(SaveCanvasConfigRequest{Config: cfg})
	require.NoError(t, err)

	disabledReport, err := getACPProviderUsageWithRunner(ctx, runner, false, true)
	require.NoError(t, err)
	require.Len(t, disabledReport.Providers, 5)
	assert.False(t, disabledReport.Providers[1].Enabled)
	assert.False(t, disabledReport.Providers[1].Installed)
	assert.False(t, disabledReport.Providers[1].Authenticated)
	assert.Empty(t, disabledReport.Providers[1].PlanTier)
}

func TestUsageCacheDoesNotServeNoQuotaForIncludeQuota(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(t.TempDir(), "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(t.TempDir(), "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(t.TempDir(), "missing-config.json"))
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", filepath.Join(t.TempDir(), "missing-cursor.json"))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "missing-claude.json"))
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(t.TempDir(), "missing-agy.json"))
	canvasstore.ResetSharedPoolForTest()
	clearUsageCache()
	t.Cleanup(clearUsageCache)

	ctx := t.Context()
	runner := stubUsageRunner{
		bins:    map[string]bool{"cursor-agent": true},
		outputs: map[string]string{},
	}

	// First call without quota populates cache with hasQuota=false.
	first, err := getACPProviderUsageWithRunner(ctx, runner, false, false)
	require.NoError(t, err)
	assert.Empty(t, first.QuotaProviders)

	// Second call with includeQuota=true must bypass the no-quota cache entry.
	cachedNoQuota, ok, _ := defaultUsageCache.snapshot(true)
	assert.False(t, ok)
	assert.Empty(t, cachedNoQuota.Providers)
}

func TestComputeChatTurnTokens(t *testing.T) {
	in, out := computeChatTurnTokens("hello world", "reply text", []PatchEvent{
		{Kind: canvasacp.EventKindActivity, Status: "finish", TokensIn: 420, TokensOut: 95},
		{Kind: canvasacp.EventKindActivity, Status: "finish", TokensIn: 180, TokensOut: 45},
	})
	assert.Equal(t, 600, in)
	assert.Equal(t, 140, out)

	fallbackIn, fallbackOut := computeChatTurnTokens("12345678", "1234", nil)
	assert.Equal(t, 2, fallbackIn)
	assert.Equal(t, 1, fallbackOut)
}
