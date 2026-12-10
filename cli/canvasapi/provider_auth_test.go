package canvasapi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func writeTempAntigravityAuthFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "agy-auth.json")
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", p)
	return p
}

func TestParseAntigravityTokenInfo(t *testing.T) {
	info := parseAntigravityTokenInfo(`{"access_token":"tok","expiry":"2099-01-01T00:00:00Z",` +
		`"id_token_email":"agy-user@example.com","auth_method":"oauth"}`)
	assert.Equal(t, "tok", info.AccessToken)
	assert.False(t, info.Expired)
	assert.Equal(t, "agy-user@example.com", info.Email)
	assert.Equal(t, "oauth", info.AuthMethod)

	nested := parseAntigravityTokenInfo(`{"token":{"access_token":"tok2","expiry":"2099-01-01T00:00:00Z",` +
		`"id_token_email":"nested@example.com","authMethod":"google"}}`)
	assert.Equal(t, "tok2", nested.AccessToken)
	assert.False(t, nested.Expired)
	assert.Equal(t, "nested@example.com", nested.Email)
	assert.Equal(t, "google", nested.AuthMethod)

	expired := parseAntigravityTokenInfo(`{"access_token":"tok","expiry":"2000-01-01T00:00:00Z"}`)
	assert.Equal(t, "tok", expired.AccessToken)
	assert.True(t, expired.Expired)

	assert.Equal(t, antigravityTokenInfo{}, parseAntigravityTokenInfo("not json"))
	assert.Equal(t, antigravityTokenInfo{}, parseAntigravityTokenInfo(""))

	// parseAntigravityTokenJSON keeps its exact legacy contract.
	tok, exp := parseAntigravityTokenJSON(`{"token":{"access_token":"agy-tok","expiry":"2099-01-01T00:00:00Z"}}`)
	assert.Equal(t, "agy-tok", tok)
	assert.False(t, exp)
	tok, exp = parseAntigravityTokenJSON(`{"token":{"access_token":"agy-tok","expiry":"2000-01-01T00:00:00Z"}}`)
	assert.Equal(t, "agy-tok", tok)
	assert.True(t, exp)
}

func TestReadAntigravityAuthInfoTempFile(t *testing.T) {
	writeTempAntigravityAuthFile(t, `{"access_token":"tok","expiry":"2099-01-01T00:00:00Z",`+
		`"id_token_email":"file-user@example.com","auth_method":"oauth"}`)
	info := readAntigravityAuthInfo(t.Context())
	assert.Equal(t, "tok", info.AccessToken)
	assert.False(t, info.Expired)
	assert.Equal(t, "file-user@example.com", info.Email)
	assert.Equal(t, "oauth", info.AuthMethod)

	tok, expired := readAntigravityAccessToken(t.Context())
	assert.Equal(t, "tok", tok)
	assert.False(t, expired)
}

func TestParseOpenCodeAuthDetails(t *testing.T) {
	raw := "\x1b[1mCredentials\x1b[0m\n" +
		"GitHub Copilot                   OAuth                       stored\n" +
		"OpenCode                         Default                     stored\n"
	details := parseOpenCodeAuthDetails(raw)
	require.Len(t, details, 2)
	assert.Equal(t, "GitHub Copilot", details[0].Name)
	assert.Equal(t, "OAuth", details[0].Method)
	assert.Equal(t, "OpenCode", details[1].Name)
	assert.Equal(t, "Default", details[1].Method)
	assert.Empty(t, parseOpenCodeAuthDetails(""))
}

func TestProbeCursorUsageExposesFirstName(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	runner := stubUsageRunner{
		bins: map[string]bool{"cursor-agent": true},
		outputs: map[string]string{
			"cursor-agent status --format json": `{"status":"authenticated",` +
				`"isAuthenticated":true,"userInfo":{"email":"wes@example.com","firstName":"Wes"}}`,
			"cursor-agent about --format json": `{"userEmail":"wes@example.com"}`,
		},
	}
	var u ProviderUsage
	probeCursorUsage(t.Context(), runner, "cursor-agent", &u, false)
	assert.True(t, u.Authenticated)
	assert.Equal(t, "wes@example.com", u.AccountLabel)
	assert.Equal(t, "Wes", u.FirstName)
	assert.Equal(t, "Wes", cursorFirstNameFromStatus(
		`{"userInfo":{"email":"wes@example.com","firstName":"Wes"}}`))
}

func authTestRunner() stubUsageRunner {
	return stubUsageRunner{
		bins: map[string]bool{"opencode": true, "cursor-agent": true, "agy": true, "claude": true},
		outputs: map[string]string{
			"opencode auth list": "GitHub Copilot                   OAuth                       stored\n" +
				"OpenCode                         Default                     stored\n",
			"cursor-agent status --format json": `{"status":"authenticated",` +
				`"isAuthenticated":true,"userInfo":{"email":"wes@example.com","firstName":"Wes"}}`,
			"cursor-agent about --format json": `{"cliVersion":"2026.11.22",` +
				`"model":"Composer 2.5","subscriptionTier":"Pro","userEmail":"wes@example.com"}`,
			"claude auth status": `{"loggedIn":true,"authMethod":"oauth",` +
				`"email":"claude@example.com","subscriptionType":"Max"}`,
		},
	}
}

func setupAuthTestStore(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", filepath.Join(t.TempDir(), "missing-auth.json"))
	t.Setenv("FABRIK_OPENCODE_DB_FILE", filepath.Join(t.TempDir(), "missing-opencode.db"))
	t.Setenv("FABRIK_OPENCODE_CONFIG_FILE", filepath.Join(t.TempDir(), "missing-config.json"))
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", filepath.Join(t.TempDir(), "missing-cursor.json"))
	t.Setenv("FABRIK_CLAUDE_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "missing-claude.json"))
	canvasstore.ResetSharedPoolForTest()
	clearAuthCache()
	clearUsageCache()
	t.Cleanup(func() {
		clearAuthCache()
		clearUsageCache()
	})
}

func byProvider(t *testing.T, statuses []ProviderAuthStatus) map[string]ProviderAuthStatus {
	t.Helper()
	require.Len(t, statuses, 5)
	out := map[string]ProviderAuthStatus{}
	for _, st := range statuses {
		out[st.Provider] = st
	}
	for _, p := range []string{"opencode", "cursor", "antigravity", "claude", "acp"} {
		require.Contains(t, out, p)
	}
	return out
}

func TestCheckProviderAuthAcrossProviders(t *testing.T) {
	setupAuthTestStore(t)
	writeTempAntigravityAuthFile(t, `{"access_token":"tok","expiry":"2099-01-01T00:00:00Z",`+
		`"id_token_email":"agy-user@example.com","auth_method":"oauth"}`)

	statuses, err := checkProviderAuthWithDeps(t.Context(), authTestRunner(), defaultProviderVersionDeps(), true)
	require.NoError(t, err)
	by := byProvider(t, statuses)

	oc := by["opencode"]
	assert.True(t, oc.Installed)
	assert.True(t, oc.Enabled)
	assert.True(t, oc.Authenticated)
	assert.Equal(t, "OpenCode", oc.DisplayName)
	assert.Equal(t, "GitHub Copilot, OpenCode", oc.AccountLabel)
	assert.True(t, oc.CanLogin)
	assert.True(t, oc.LoginInteractive)
	assert.True(t, oc.CanLogout)
	assert.True(t, oc.LogoutInteractive)

	cu := by["cursor"]
	assert.True(t, cu.Installed)
	assert.True(t, cu.Authenticated)
	assert.Equal(t, "wes@example.com", cu.AccountLabel)
	assert.Equal(t, "Pro", cu.PlanTier)
	assert.True(t, cu.CanLogin)
	assert.True(t, cu.LoginInteractive)
	assert.True(t, cu.CanLogout)
	assert.False(t, cu.LogoutInteractive)

	ag := by["antigravity"]
	assert.True(t, ag.Installed)
	assert.True(t, ag.Authenticated)
	assert.Equal(t, "agy-user@example.com", ag.AccountLabel)
	assert.Equal(t, []string{"oauth"}, ag.AuthProviders)
	assert.True(t, ag.CanLogin)
	assert.True(t, ag.LoginInteractive)
	assert.True(t, ag.CanLogout)
	assert.False(t, ag.LogoutInteractive)

	cl := by["claude"]
	assert.True(t, cl.Installed)
	assert.True(t, cl.Authenticated)
	assert.Equal(t, "claude@example.com", cl.AccountLabel)
	assert.Equal(t, "Max", cl.PlanTier)
	assert.True(t, cl.CanLogin)
	assert.True(t, cl.CanLogout)
	assert.False(t, cl.LogoutInteractive)

	acp := by["acp"]
	assert.False(t, acp.Installed)
	assert.False(t, acp.Authenticated)
	assert.False(t, acp.CanLogin)
	assert.False(t, acp.CanLogout)
	assert.Contains(t, acp.Note, "managed by the configured ACP binary")
}

func TestCheckProviderAuthDisabledStillProbedAndNotInstalled(t *testing.T) {
	setupAuthTestStore(t)
	writeTempAntigravityAuthFile(t, `{"access_token":"tok","expiry":"2099-01-01T00:00:00Z"}`)

	ctx := t.Context()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	require.NoError(t, err)
	cCfg := cfg.ACP.Providers["cursor"]
	cCfg.Enabled = false
	cfg.ACP.Providers["cursor"] = cCfg
	_, err = SaveCanvasConfig(SaveCanvasConfigRequest{Config: cfg})
	require.NoError(t, err)

	// claude binary missing from the stub runner.
	runner := authTestRunner()
	delete(runner.bins, "claude")

	statuses, err := checkProviderAuthWithDeps(ctx, runner, defaultProviderVersionDeps(), true)
	require.NoError(t, err)
	by := byProvider(t, statuses)

	assert.False(t, by["cursor"].Enabled, "disabled provider row must stay disabled")
	assert.True(t, by["cursor"].Installed, "disabled provider must still be probed")
	assert.True(t, by["cursor"].Authenticated, "disabled provider must still be probed")

	assert.False(t, by["claude"].Installed)
	assert.False(t, by["claude"].Authenticated)
	assert.True(t, by["claude"].CanLogin)
	assert.False(t, by["claude"].CanLogout)
	assert.NotEmpty(t, by["claude"].CheckedAt)

	// Cached second call serves the same rows without force.
	cached, err := checkProviderAuthWithDeps(ctx, runner, defaultProviderVersionDeps(), false)
	require.NoError(t, err)
	assert.Equal(t, statuses, cached)
}

func TestCheckProviderAuthFake(t *testing.T) {
	setupAuthTestStore(t)
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	statuses, err := checkProviderAuthWithDeps(t.Context(), authTestRunner(), defaultProviderVersionDeps(), true)
	require.NoError(t, err)
	by := byProvider(t, statuses)
	assert.True(t, by["opencode"].Authenticated)
	assert.True(t, by["claude"].Authenticated)
	assert.False(t, by["acp"].CanLogin)
}

func TestLogoutAntigravityRemovesTempFile(t *testing.T) {
	setupAuthTestStore(t)
	p := writeTempAntigravityAuthFile(t, `{"access_token":"tok","expiry":"2099-01-01T00:00:00Z",`+
		`"id_token_email":"bye@example.com","auth_method":"oauth"}`)
	runner := stubUsageRunner{bins: map[string]bool{"agy": true}, outputs: map[string]string{}}

	res, err := logoutProviderWithDeps(t.Context(), runner, defaultProviderVersionDeps(), "antigravity", "")
	require.NoError(t, err)
	assert.Equal(t, "antigravity", res.Provider)
	assert.Equal(t, "logout", res.Action)
	assert.True(t, res.Success, "logout should succeed, got error %q", res.Error)
	_, statErr := os.Stat(p)
	assert.True(t, os.IsNotExist(statErr), "token file must be removed")
	assert.False(t, res.Status.Authenticated, "post-logout status must be unauthenticated")
}

func TestLogoutProviderClaudeCursorOpenCodeACP(t *testing.T) {
	setupAuthTestStore(t)
	t.Setenv("FABRIK_ANTIGRAVITY_AUTH_FILE", filepath.Join(t.TempDir(), "missing-agy.json"))
	runner := stubUsageRunner{
		bins: map[string]bool{"opencode": true, "cursor-agent": true, "claude": true},
		outputs: map[string]string{
			"claude auth logout":            "logged out",
			"cursor-agent logout":           "signed out",
			"opencode auth logout mytarget": "removed mytarget",
			"claude auth status": `{"loggedIn":true,"authMethod":"oauth",` +
				`"email":"claude@example.com","subscriptionType":"Max"}`,
			"cursor-agent status --format json": `{"isAuthenticated":true,` +
				`"userInfo":{"email":"wes@example.com","firstName":"Wes"}}`,
			"cursor-agent about --format json":        `{"userEmail":"wes@example.com"}`,
			"opencode auth list":                      "OpenCode                         Default                     stored\n",
			"opencode stats --days 0 --models --json": `{"sessions":0}`,
			"opencode stats --days 7 --models --json": `{"sessions":0}`,
		},
	}
	deps := defaultProviderVersionDeps()
	ctx := t.Context()

	claude, err := logoutProviderWithDeps(ctx, runner, deps, "claude", "")
	require.NoError(t, err)
	assert.True(t, claude.Success)
	assert.Equal(t, "claude", claude.Provider)

	cursor, err := logoutProviderWithDeps(ctx, runner, deps, "cursor", "")
	require.NoError(t, err)
	assert.True(t, cursor.Success)
	assert.Equal(t, "cursor", cursor.Provider)

	targeted, err := logoutProviderWithDeps(ctx, runner, deps, "opencode", "mytarget")
	require.NoError(t, err)
	assert.True(t, targeted.Success, "opencode logout with target should succeed: %q", targeted.Error)

	_, err = logoutProviderWithDeps(ctx, runner, deps, "opencode", "")
	require.Error(t, err, "opencode logout without a target must require interactive session or target")
	assert.Contains(t, err.Error(), "target")

	_, err = logoutProviderWithDeps(ctx, runner, deps, "acp", "")
	require.Error(t, err, "acp logout must be unsupported")

	_, err = logoutProviderWithDeps(ctx, runner, deps, "nope", "")
	require.Error(t, err, "unknown provider must fail validation")

	_, err = logoutProviderWithDeps(ctx, stubUsageRunner{bins: map[string]bool{}}, deps, "claude", "")
	require.Error(t, err, "missing binary must fail")
}

func TestResolveProviderAuthCommand(t *testing.T) {
	setupAuthTestStore(t)
	runner := authTestRunner()
	deps := defaultProviderVersionDeps()
	ctx := t.Context()

	loginCases := map[string][]string{
		"opencode":    {"auth", "login"},
		"claude":      {"auth", "login"},
		"cursor":      {"login"},
		"antigravity": {"acp", "--login"},
	}
	for provider, wantArgs := range loginCases {
		spec, err := resolveProviderAuthCommandWithDeps(ctx, runner, deps, provider, "login")
		require.NoError(t, err, "login %s", provider)
		assert.Equal(t, provider, spec.Provider)
		assert.Equal(t, wantArgs, spec.Args)
		assert.NotEmpty(t, spec.Binary)
		assert.NotEmpty(t, spec.Env)
		assert.True(t, spec.Interactive)
	}

	out, err := resolveProviderAuthCommandWithDeps(ctx, runner, deps, "opencode", "logout")
	require.NoError(t, err)
	assert.Equal(t, []string{"auth", "logout"}, out.Args)
	assert.True(t, out.Interactive)

	_, err = resolveProviderAuthCommandWithDeps(ctx, runner, deps, "cursor", "logout")
	require.Error(t, err, "non-opencode logout must direct to LogoutProvider")

	_, err = resolveProviderAuthCommandWithDeps(ctx, runner, deps, "acp", "login")
	require.Error(t, err, "acp login must be unsupported")

	_, err = resolveProviderAuthCommandWithDeps(ctx, runner, deps, "opencode", "bogus")
	require.Error(t, err, "invalid mode must fail")

	_, err = resolveProviderAuthCommandWithDeps(ctx, stubUsageRunner{bins: map[string]bool{}}, deps, "cursor", "login")
	require.Error(t, err, "missing binary must fail")

	_, err = resolveProviderAuthCommandWithDeps(ctx, runner, deps, "nope", "login")
	require.Error(t, err, "unknown provider must fail")
}

func TestInvalidateProviderAuthCaches(t *testing.T) {
	setupAuthTestStore(t)
	writeTempAntigravityAuthFile(t, `{"access_token":"tok","expiry":"2099-01-01T00:00:00Z"}`)
	_, err := checkProviderAuthWithDeps(t.Context(), authTestRunner(), defaultProviderVersionDeps(), true)
	require.NoError(t, err)
	if _, ok := defaultProviderAuthCache.snapshot(); !ok {
		t.Fatal("auth cache should be populated")
	}
	InvalidateProviderAuthCaches()
	_, ok := defaultProviderAuthCache.snapshot()
	assert.False(t, ok, "auth cache must be cleared")
}

func cursorUnauthenticatedRunner() stubUsageRunner {
	return stubUsageRunner{
		bins: map[string]bool{"cursor-agent": true},
		outputs: map[string]string{
			"cursor-agent status --format json": `{"status":"unauthenticated","isAuthenticated":false}`,
			"cursor-agent about --format json":  `{}`,
		},
	}
}

func TestCheckOneProviderAuthCursorEnvOverrides(t *testing.T) {
	cases := []struct {
		name       string
		envKey     string
		wantMethod string
		wantLabel  string
	}{
		{"grok-build-api-key", "GROK_BUILD_API_KEY", "api-key", "API key (env)"},
		{"cursor-api-key", "CURSOR_API_KEY", "api-key", "API key (env)"},
		{"cursor-auth-token", "CURSOR_AUTH_TOKEN", "auth-token", "Auth token (env)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupAuthTestStore(t)
			t.Setenv("CURSOR_API_KEY", "")
			t.Setenv("GROK_BUILD_API_KEY", "")
			t.Setenv("CURSOR_AUTH_TOKEN", "")
			t.Setenv("GROK_BUILD_AUTH_TOKEN", "")
			cursorTokenStatusReader = nil
			t.Cleanup(func() { cursorTokenStatusReader = nil })

			ctx := t.Context()
			cfg, err := canvasstore.GetCanvasConfig(ctx)
			require.NoError(t, err)
			pc := cfg.ACP.Providers["cursor"]
			if pc.Env == nil {
				pc.Env = map[string]string{}
			}
			pc.Env[tc.envKey] = "secret-value"
			pc.Enabled = true
			cfg.ACP.Providers["cursor"] = pc

			st := checkOneProviderAuth(ctx, cursorUnauthenticatedRunner(), defaultProviderVersionDeps(), cfg,
				canvasacp.ProviderCursor)
			assert.True(t, st.Installed)
			assert.True(t, st.Authenticated, "env %s must authenticate cursor", tc.envKey)
			assert.Equal(t, []string{tc.wantMethod}, st.AuthProviders)
			assert.Equal(t, tc.wantMethod, st.AuthMethod)
			assert.Equal(t, tc.wantLabel, st.AccountLabel)
			assert.Empty(t, st.Error)

			// Even when stale local OAuth makes `status` return isAuthenticated:true
			// without user details, env override still surfaces its method/label.
			staleStatusRunner := stubUsageRunner{
				bins: map[string]bool{"cursor-agent": true},
				outputs: map[string]string{
					"cursor-agent status --format json": `{"status":"authenticated","isAuthenticated":true,` +
						`"message":"Logged in (unable to fetch user details)"}`,
					"cursor-agent about --format json": `{"userEmail":null}`,
				},
			}
			st2 := checkOneProviderAuth(ctx, staleStatusRunner, defaultProviderVersionDeps(), cfg, canvasacp.ProviderCursor)
			assert.True(t, st2.Authenticated)
			assert.Equal(t, []string{tc.wantMethod}, st2.AuthProviders)
			assert.Equal(t, tc.wantLabel, st2.AccountLabel)
			assert.Empty(t, st2.Error)
		})
	}
}
