package canvasapi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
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

	details := parseOpenCodeAuthDetails(authOut)
	require.Len(t, details, 2)
	assert.Equal(t, "GitHub Copilot", details[0].Name)
	assert.Equal(t, "OAuth", details[0].Method)
	assert.Equal(t, "OpenCode", details[1].Name)
	assert.Equal(t, "Default", details[1].Method)
}

func TestGetACPProviderUsageWithRunnerAndStoreTotals(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(t.TempDir(), "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(t.TempDir(), "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(t.TempDir(), "missing-config.json"))
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", filepath.Join(t.TempDir(), "missing-cursor.json"))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "missing-claude.json"))
	// Empty auth file override keeps the `agy usage --json` CLI path active.
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", "")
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
			"agy usage --json": `{"status":"SUCCESS","command":{"name":"usage",` +
				`"data":{"groups":[{"name":"Gemini Models","buckets":[` +
				`{"id":"gemini-5h","window":"5h","remaining_fraction":0.9,` +
				`"reset_time":"2026-12-03T14:06:07Z"},` +
				`{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.5,` +
				`"reset_time":"2026-12-08T11:05:45Z"}]}]}}}`,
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

func TestResolveProviderBinaryFindsNonPathAgyCandidate(t *testing.T) {
	// Simulate %LOCALAPPDATA%\agy\bin\agy.exe installed but not on PATH.
	localApp := t.TempDir()
	candidate := filepath.Join(localApp, "agy", "bin", "agy.exe")
	require.NoError(t, os.MkdirAll(filepath.Dir(candidate), 0o755))
	require.NoError(t, os.WriteFile(candidate, []byte("fake"), 0o755))

	deps := defaultProviderVersionDeps()
	deps.GOOS = "windows"
	deps.LocalAppData = localApp
	deps.HomeDir = t.TempDir()
	deps.Stat = os.Stat

	// Stub runner misses "agy" on PATH, so resolution must fall back to
	// probing the OS filesystem candidate dir.
	missRunner := stubUsageRunner{bins: map[string]bool{}}
	effective, resolved, installed := resolveProviderBinary(missRunner, canvasacp.ProviderAntigravity, "agy", deps)
	require.True(t, installed, "non-PATH agy candidate should resolve")
	assert.Equal(t, candidate, effective)
	assert.Equal(t, candidate, resolved)
}

func TestGetACPProviderUsageNonPathAgyBinary(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(t.TempDir(), "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(t.TempDir(), "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(t.TempDir(), "missing-config.json"))
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", filepath.Join(t.TempDir(), "missing-cursor.json"))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "missing-claude.json"))
	// Empty auth file override keeps the `agy usage --json` CLI path active.
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", "")
	canvasstore.ResetSharedPoolForTest()
	clearUsageCache()
	t.Cleanup(clearUsageCache)

	// Fake agy binary at a non-PATH absolute location.
	dir := t.TempDir()
	agyBin := filepath.Join(dir, "agy-bin", "agy")
	require.NoError(t, os.MkdirAll(filepath.Dir(agyBin), 0o755))
	require.NoError(t, os.WriteFile(agyBin, []byte("fake"), 0o755))

	ctx := t.Context()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	agCfg := cfg.ACP.Providers["antigravity"]
	agCfg.Enabled = true
	agCfg.BinaryPath = agyBin
	cfg.ACP.Providers["antigravity"] = agCfg
	_, err = SaveCanvasConfig(SaveCanvasConfigRequest{Config: cfg})
	require.NoError(t, err)
	clearUsageCache()

	runner := stubUsageRunner{
		bins: map[string]bool{agyBin: true},
		outputs: map[string]string{
			agyBin + " usage --json": `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[` +
				`{"name":"Gemini Models","buckets":[` +
				`{"id":"gemini-5h","window":"5h","remaining_fraction":0.9,` +
				`"reset_time":"2026-12-03T14:06:07Z"},` +
				`{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.5,` +
				`"reset_time":"2026-12-08T11:05:45Z"}]}` +
				`]}}}`,
		},
	}

	report, err := getACPProviderUsageWithRunner(ctx, runner, true, true)
	require.NoError(t, err)
	require.Len(t, report.Providers, 5)

	var ag *ProviderUsage
	for i := range report.Providers {
		if report.Providers[i].Provider == "antigravity" {
			ag = &report.Providers[i]
			break
		}
	}
	require.NotNil(t, ag, "antigravity provider row must exist")
	assert.True(t, ag.Installed, "non-PATH agy binary should count as installed")
	assert.True(t, ag.Authenticated)
	assert.Equal(t, []string{"google-antigravity"}, ag.AuthProviders)

	byID := map[string]QuotaProvider{}
	for _, q := range report.QuotaProviders {
		byID[q.ID] = q
	}
	q, ok := byID["antigravity"]
	require.True(t, ok, "antigravity quota card should be present, got %v", report.QuotaProviders)
	require.True(t, q.Supported)
	require.Len(t, q.Windows, 2)
	assert.Equal(t, "Gemini 5h", q.Windows[0].Label)
	assert.Equal(t, "Gemini Weekly", q.Windows[1].Label)
}

// countingUsageRunner records how many times each command line runs so tests
// can assert probes do not spawn the same CLI twice.
type countingUsageRunner struct {
	stubUsageRunner
	calls map[string]int
	mu    sync.Mutex
}

func (r *countingUsageRunner) Run(ctx context.Context, bin string, args ...string) (string, error) {
	key := bin
	for _, a := range args {
		key += " " + a
	}
	r.mu.Lock()
	r.calls[key]++
	r.mu.Unlock()
	return r.stubUsageRunner.Run(ctx, bin, args...)
}

func (r *countingUsageRunner) count(key string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls[key]
}

func setAntigravityTestEnv(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(t.TempDir(), "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(t.TempDir(), "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(t.TempDir(), "missing-config.json"))
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", filepath.Join(t.TempDir(), "missing-cursor.json"))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "missing-claude.json"))
	// Empty auth file override keeps the `agy usage --json` CLI path active.
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", "")
	canvasstore.ResetSharedPoolForTest()
	clearUsageCache()
	t.Cleanup(clearUsageCache)
}

func TestGetACPProviderUsageRunsAgyUsageOnce(t *testing.T) {
	setAntigravityTestEnv(t)

	usageJSON := `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[` +
		`{"name":"Gemini Models","buckets":[` +
		`{"id":"gemini-5h","window":"5h","remaining_fraction":0.9,` +
		`"reset_time":"2026-12-03T14:06:07Z"},` +
		`{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.5,` +
		`"reset_time":"2026-12-08T11:05:45Z"}]}]}}}`
	runner := &countingUsageRunner{
		stubUsageRunner: stubUsageRunner{
			bins:    map[string]bool{"agy": true},
			outputs: map[string]string{"agy usage --json": usageJSON},
		},
		calls: map[string]int{},
	}

	report, err := getACPProviderUsageWithRunner(t.Context(), runner, true, true)
	require.NoError(t, err)
	assert.Equal(t, 1, runner.count("agy usage --json"),
		"auth probe and quota probe must share one `agy usage --json` call")

	var ag *ProviderUsage
	for i := range report.Providers {
		if report.Providers[i].Provider == "antigravity" {
			ag = &report.Providers[i]
			break
		}
	}
	require.NotNil(t, ag)
	assert.True(t, ag.Authenticated)

	byID := map[string]QuotaProvider{}
	for _, q := range report.QuotaProviders {
		byID[q.ID] = q
	}
	q, ok := byID["antigravity"]
	require.True(t, ok, "antigravity quota card should be present, got %v", report.QuotaProviders)
	require.True(t, q.Supported)
	require.Len(t, q.Windows, 2)
	assert.Equal(t, "Gemini 5h", q.Windows[0].Label)
	assert.Equal(t, "Gemini Weekly", q.Windows[1].Label)
}

func TestGetACPProviderUsageAntigravityTimeoutNote(t *testing.T) {
	setAntigravityTestEnv(t)

	runner := stubUsageRunner{
		bins: map[string]bool{"agy": true},
		errs: map[string]error{"agy usage --json": context.DeadlineExceeded},
	}
	report, err := getACPProviderUsageWithRunner(t.Context(), runner, true, true)
	require.NoError(t, err)

	byID := map[string]QuotaProvider{}
	for _, q := range report.QuotaProviders {
		byID[q.ID] = q
	}
	q, ok := byID["antigravity"]
	require.True(t, ok, "unauthenticated antigravity should still surface a card")
	assert.False(t, q.Supported)
	assert.Equal(t, "quota check timed out — refresh to retry", q.Note,
		"a CLI timeout must not be reported as a missing login")
}

// refreshTokenUsageRunner simulates `agy` refreshing the OAuth token file before
// exiting with a timeout, then fails the run.
type refreshTokenUsageRunner struct {
	stubUsageRunner
	tokenPath string
}

func (r *refreshTokenUsageRunner) Run(ctx context.Context, bin string, args ...string) (string, error) {
	if err := os.WriteFile(r.tokenPath,
		[]byte(`{"token":{"access_token":"fresh-token","expiry":"2099-01-01T00:00:00Z"}}`), 0o600); err != nil {
		return "", err
	}
	return "", context.DeadlineExceeded
}

func TestProbeAntigravityUsageReReadsRefreshedTokenAfterCLIError(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", "")

	tokenPath := filepath.Join(home, ".gemini", "antigravity-cli", "antigravity-oauth-token")
	require.NoError(t, os.MkdirAll(filepath.Dir(tokenPath), 0o755))
	require.NoError(t, os.WriteFile(tokenPath,
		[]byte(`{"token":{"access_token":"stale-token","expiry":"2000-01-01T00:00:00Z"}}`), 0o600))

	// Installing the reader seam also enables token probing for scripted runners.
	antigravityAuthInfoReader = readAntigravityAuthInfo
	t.Cleanup(func() { antigravityAuthInfoReader = nil })

	runner := &refreshTokenUsageRunner{
		stubUsageRunner: stubUsageRunner{bins: map[string]bool{"agy": true}},
		tokenPath:       tokenPath,
	}
	u := ProviderUsage{Provider: "antigravity", Enabled: true}

	res := probeAntigravityUsageWithQuota(context.Background(), runner, "agy", &u, false)

	assert.True(t, res.ranCLI)
	assert.ErrorIs(t, res.cliErr, context.DeadlineExceeded)
	assert.True(t, u.Installed)
	assert.True(t, u.Authenticated, "a token refreshed by `agy` must be re-read after the CLI error")
	assert.Equal(t, []string{"google-antigravity"}, u.AuthProviders)
}
