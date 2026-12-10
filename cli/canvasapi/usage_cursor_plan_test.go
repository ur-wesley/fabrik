package canvasapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseCursorPeriodUsageJSON(t *testing.T) {
	raw := `{
		"billingCycleEnd": "1771077734000",
		"displayMessage": "You've used 46% of your usage limit",
		"planUsage": {
			"includedSpend": 23222,
			"remaining": 16778,
			"limit": 40000,
			"autoPercentUsed": 0,
			"apiPercentUsed": "46.444",
			"totalPercentUsed": 15.48
		},
		"spendLimitUsage": {
			"individualLimit": 10000,
			"individualUsed": 1200,
			"individualRemaining": 8800
		}
	}`
	got, err := parseCursorPeriodUsageJSON([]byte(raw))
	require.NoError(t, err)
	var u ProviderUsage
	applyCursorPeriodPayload(&u, got)
	assert.Equal(t, 40000, u.PlanIncludedLimitCents)
	assert.Equal(t, 23222, u.PlanIncludedUsedCents)
	assert.Equal(t, 16778, u.PlanIncludedRemainingCents)
	assert.InDelta(t, 15.48, u.PlanTotalPercentUsed, 0.001)
	assert.InDelta(t, 46.444, u.PlanAPIPercentUsed, 0.001)
	assert.Equal(t, 10000, u.OnDemandLimitCents)
	assert.Equal(t, 8800, u.OnDemandRemainingCents)
	assert.Contains(t, u.BillingCycleEnd, "T")
	assert.Equal(t, "You've used 46% of your usage limit", u.PlanDisplayMessage)
}

func TestReadCursorAccessTokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "auth.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"accessToken":"tok-test-123"}`), 0o600))
	tok, ok := readCursorAccessTokenFile(path)
	assert.True(t, ok)
	assert.Equal(t, "tok-test-123", tok)
}

func TestReadCursorAccessTokenGrokBuildFallbacks(t *testing.T) {
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", "")
	t.Setenv("CURSOR_ACCESS_TOKEN", "")
	t.Setenv("GROK_BUILD_ACCESS_TOKEN", "grok-tok-42")

	home := t.TempDir()
	cfg := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", cfg)
	t.Setenv("XDG_CONFIG_HOME", cfg)

	assert.Equal(t, "grok-tok-42", readCursorAccessToken())

	expectedCfg, err := os.UserConfigDir()
	require.NoError(t, err)
	authPaths := cursorAuthFilePaths()
	assert.Contains(t, authPaths, filepath.Join(home, ".grok-build", "auth.json"))
	assert.Contains(t, authPaths, filepath.Join(expectedCfg, "Grok Build", "auth.json"))
	if runtime.GOOS != "windows" {
		assert.Contains(t, authPaths, filepath.Join(expectedCfg, "grok-build", "auth.json"))
	}

	dpapiPaths := cursorDPAPIFilePaths()
	assert.Contains(t, dpapiPaths, filepath.Join(expectedCfg, "Grok Build", "auth.dpapi"))
	assert.Contains(t, dpapiPaths, filepath.Join(home, ".grok-build", "auth.dpapi"))
}

func TestFetchCursorPeriodUsageHttptest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
		assert.Equal(t, "1", r.Header.Get("Connect-Protocol-Version"))
		if err := json.NewEncoder(w).Encode(map[string]any{
			"billingCycleEnd": "1771077734000",
			"displayMessage":  "15% used",
			"planUsage": map[string]any{
				"limit":            50000,
				"includedSpend":    7500,
				"remaining":        42500,
				"totalPercentUsed": 15,
				"autoPercentUsed":  10,
				"apiPercentUsed":   5,
			},
		}); err != nil {
			assert.NoError(t, err)
		}
	}))
	t.Cleanup(srv.Close)

	t.Setenv("FABRIK_CURSOR_GET_PERIOD_USAGE_URL", srv.URL)
	ctx := t.Context()
	payload, err := fetchCursorPeriodUsage(ctx, "secret")
	require.NoError(t, err)
	var u ProviderUsage
	applyCursorPeriodPayload(&u, payload)
	assert.Equal(t, 42500, u.PlanIncludedRemainingCents)
	assert.Equal(t, 15.0, u.PlanTotalPercentUsed)
}

func makeCursorTestJWT(expUnix int64) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"exp":` + itoa(expUnix) + `}`))
	return header + "." + payload + ".sig"
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [32]byte
	pos := len(buf)
	for v > 0 {
		pos--
		buf[pos] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

func TestIsCursorJWTExpired(t *testing.T) {
	now := time.Now()
	expiredTok := makeCursorTestJWT(now.Add(-time.Hour).Unix())
	expired, isJWT := isCursorJWTExpired(expiredTok, now)
	assert.True(t, isJWT)
	assert.True(t, expired)

	futureTok := makeCursorTestJWT(now.Add(time.Hour).Unix())
	expired, isJWT = isCursorJWTExpired(futureTok, now)
	assert.True(t, isJWT)
	assert.False(t, expired)

	expired, isJWT = isCursorJWTExpired("opaque-non-jwt-token", now)
	assert.False(t, isJWT)
	assert.False(t, expired)

	expired, isJWT = isCursorJWTExpired("", now)
	assert.False(t, isJWT)
	assert.False(t, expired)
}

func TestReadCursorTokensFileBothTokens(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "auth.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"accessToken":"a-123","refreshToken":"r-456"}`), 0o600))
	access, refresh, ok := readCursorTokensFile(path)
	assert.True(t, ok)
	assert.Equal(t, "a-123", access)
	assert.Equal(t, "r-456", refresh)

	tok, ok := readCursorAccessTokenFile(path)
	assert.True(t, ok)
	assert.Equal(t, "a-123", tok)
}

func TestReadCursorTokenStatusExpiredFile(t *testing.T) {
	now := time.Now()
	expiredAccess := makeCursorTestJWT(now.Add(-2 * time.Hour).Unix())
	expiredRefresh := makeCursorTestJWT(now.Add(-time.Hour).Unix())
	p := filepath.Join(t.TempDir(), "auth.json")
	require.NoError(t, os.WriteFile(p,
		[]byte(`{"accessToken":"`+expiredAccess+`","refreshToken":"`+expiredRefresh+`"}`), 0o600))
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", p)

	st := readCursorTokenStatus()
	assert.True(t, st.HasLocalTokens)
	assert.Equal(t, expiredAccess, st.AccessToken)
	assert.Equal(t, expiredRefresh, st.RefreshToken)
	assert.True(t, st.AccessExpired)
	assert.True(t, st.RefreshExpired)
}

func cursorUnableToFetchDetailsRunner() stubUsageRunner {
	return stubUsageRunner{
		bins: map[string]bool{"cursor-agent": true},
		outputs: map[string]string{
			"cursor-agent status --format json": `{"status":"authenticated","isAuthenticated":true,` +
				`"hasAccessToken":true,"hasRefreshToken":true,` +
				`"message":"Logged in (unable to fetch user details)"}`,
			"cursor-agent about --format json": `{"userEmail":null}`,
		},
	}
}

func TestProbeCursorUsageExpiredTokensMarksUnauthenticated(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	now := time.Now()
	p := filepath.Join(t.TempDir(), "auth.json")
	require.NoError(t, os.WriteFile(p,
		[]byte(`{"accessToken":"`+makeCursorTestJWT(now.Add(-2*time.Hour).Unix())+`",`+
			`"refreshToken":"`+makeCursorTestJWT(now.Add(-time.Hour).Unix())+`"}`), 0o600))
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", p)
	t.Setenv("CURSOR_API_KEY", "")
	t.Setenv("GROK_BUILD_API_KEY", "")
	t.Setenv("CURSOR_AUTH_TOKEN", "")
	t.Setenv("GROK_BUILD_AUTH_TOKEN", "")
	cursorTokenStatusReader = nil
	t.Cleanup(func() { cursorTokenStatusReader = nil })

	var u ProviderUsage
	probeCursorUsage(t.Context(), cursorUnableToFetchDetailsRunner(), "cursor-agent", &u, false)
	assert.True(t, u.Installed)
	assert.False(t, u.Authenticated)
	assert.Contains(t, u.Error, "Session expired")
}

func TestProbeCursorUsageValidTokensKeepsAuthenticated(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	now := time.Now()
	p := filepath.Join(t.TempDir(), "auth.json")
	require.NoError(t, os.WriteFile(p,
		[]byte(`{"accessToken":"`+makeCursorTestJWT(now.Add(2*time.Hour).Unix())+`",`+
			`"refreshToken":"`+makeCursorTestJWT(now.Add(24*time.Hour).Unix())+`"}`), 0o600))
	t.Setenv("FABRIK_CURSOR_AUTH_FILE", p)
	t.Setenv("CURSOR_API_KEY", "")
	t.Setenv("GROK_BUILD_API_KEY", "")
	t.Setenv("CURSOR_AUTH_TOKEN", "")
	t.Setenv("GROK_BUILD_AUTH_TOKEN", "")
	cursorTokenStatusReader = nil
	t.Cleanup(func() { cursorTokenStatusReader = nil })

	var u ProviderUsage
	probeCursorUsage(t.Context(), cursorUnableToFetchDetailsRunner(), "cursor-agent", &u, false)
	assert.True(t, u.Installed)
	assert.True(t, u.Authenticated)
	assert.NotContains(t, u.Error, "Session expired")
}

func TestCursorEnvAuthOverride(t *testing.T) {
	method, label, ok := cursorEnvAuthOverride([]string{"GROK_BUILD_API_KEY=secret"}, nil)
	assert.True(t, ok)
	assert.Equal(t, "api-key", method)
	assert.Equal(t, "API key (env)", label)

	method, label, ok = cursorEnvAuthOverride([]string{"cursor_auth_token=tok"}, nil)
	assert.True(t, ok)
	assert.Equal(t, "auth-token", method)
	assert.Equal(t, "Auth token (env)", label)

	method, label, ok = cursorEnvAuthOverride(nil, []string{"--api-key=xyz"})
	assert.True(t, ok)
	assert.Equal(t, "api-key", method)
	assert.Equal(t, "API key (CLI args)", label)

	method, label, ok = cursorEnvAuthOverride(nil, []string{"--auth-token"})
	assert.True(t, ok)
	assert.Equal(t, "auth-token", method)
	assert.Equal(t, "Auth token (CLI args)", label)

	_, _, ok = cursorEnvAuthOverride(nil, nil)
	assert.False(t, ok)
}
