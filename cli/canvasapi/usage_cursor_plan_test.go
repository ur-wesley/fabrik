package canvasapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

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
