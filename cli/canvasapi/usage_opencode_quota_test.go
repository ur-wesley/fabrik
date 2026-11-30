package canvasapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseConsoleGoStatusJSONRounding(t *testing.T) {
	body := []byte(`{
		"product": "go-plus",
		"access": {
			"meters": {
				"fiveHour": {"usedMicroCents": "4369000000", "limitMicroCents": "100000000000", "resetsAt": "2026-12-01T18:06:00Z"},
				"week": {"usedMicroCents": "17657000000", "limitMicroCents": "100000000000", "resetsAt": "2026-12-08T01:00:00Z"},
				"month": {"usedMicroCents": "26896000000", "limitMicroCents": "100000000000", "resetsAt": "2026-12-09T09:01:00Z"}
			}
		}
	}`)
	windows, note := parseConsoleGoStatusJSON(body)
	assert.Empty(t, note)
	require.Len(t, windows, 3)
	assert.Equal(t, 96, windows[0].PercentLeft)
	assert.Equal(t, 82, windows[1].PercentLeft)
	assert.Equal(t, 73, windows[2].PercentLeft)
}

func TestParseZenGoUsageJSON(t *testing.T) {
	body := []byte(`{"usage":{"rolling":{"percent":5,"resetsAt":"2026-12-01T18:06:00Z"},` +
		`"weekly":{"percent":28,"resetsAt":"2026-12-08T01:00:00Z"},` +
		`"monthly":{"percent":25,"resetsAt":"2026-12-09T09:01:00Z"}}}`)
	windows, note := parseZenGoUsageJSON(body)
	assert.Empty(t, note)
	require.Len(t, windows, 3)
	assert.Equal(t, 95, windows[0].PercentLeft)
}

func TestProbeOpenCodeGoAndZenHttptest(t *testing.T) {
	dir := t.TempDir()
	authPath := filepath.Join(dir, "auth.json")
	authJSON, err := json.Marshal(map[string]any{
		"opencode-go": map[string]any{"type": "api", "key": "go-key"},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(authPath, authJSON, 0o600))
	t.Setenv("FABRIK_OPENCODE_AUTH_FILE", authPath)

	var hitStatus, hitUsage, hitBilling int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/console/go/status":
			hitStatus++
			if r.Header.Get("Authorization") != "Bearer go-key" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			writeTestStub(t, w, `{"product":"other"}`)
		case r.URL.Path == "/zen/go/v1/usage":
			hitUsage++
			assert.Equal(t, openCodeSessionHeaderValue, r.Header.Get("x-opencode-session"))
			writeTestStub(t, w, `{"usage":{"rolling":{"percent":5,"resetsAt":"2026-12-01T00:00:00Z"}}}`)
		case strings.HasPrefix(r.URL.Path, "/usage/models"):
			assert.Equal(t, openCodeSessionHeaderValue, r.Header.Get("x-opencode-session"))
			rangeQ := r.URL.Query().Get("range")
			n := 0
			switch rangeQ {
			case "24h", "7d":
				n = 2
			case "30d":
				n = 7
			}
			writeTestStub(t, w,
				`{"items":[{"provider":"opencode","model":"x","totalRequests":`+
					strconv.Itoa(n)+`}],"pageInfo":{"pageCount":1}}`)
		case r.URL.Path == "/console/billing/status":
			hitBilling++
			writeTestStub(t, w, `{"availableMicroCents":"100000000"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	origGo, origConsole, origBilling, origBase := openCodeZenGoUsageURL, openCodeConsoleGoStatusURL,
		openCodeConsoleBillingURL, openCodeConsoleAPIBase
	openCodeConsoleGoStatusURL = srv.URL + "/console/go/status"
	openCodeZenGoUsageURL = srv.URL + "/zen/go/v1/usage"
	openCodeConsoleBillingURL = srv.URL + "/console/billing/status"
	openCodeConsoleAPIBase = srv.URL
	t.Cleanup(func() {
		openCodeZenGoUsageURL = origGo
		openCodeConsoleGoStatusURL = origConsole
		openCodeConsoleBillingURL = origBilling
		openCodeConsoleAPIBase = origBase
	})
	origRunner := openCodeQuotaRunner
	openCodeQuotaRunner = stubUsageRunner{}
	t.Cleanup(func() { openCodeQuotaRunner = origRunner })

	auth := readOpenCodeAuthMap(context.Background())
	goProv, ok := probeOpenCodeGoQuotaNative(context.Background(), auth)
	require.True(t, ok)
	require.GreaterOrEqual(t, hitStatus, 1)
	require.GreaterOrEqual(t, hitUsage, 1)
	assert.Equal(t, "opencode-go", goProv.ID)
	require.NotEmpty(t, goProv.Windows)

	// opencode-go key alone must not probe opencode-zen.
	_, zenFromGo := probeOpenCodeZenQuotaNative(context.Background(), auth)
	assert.False(t, zenFromGo)

	// Explicit opencode key with active requests probes opencode-zen.
	zenAuth := map[string]opencodeAuthEntry{
		"opencode": {Type: "api", Key: "zen-key"},
	}
	zenProv, ok := probeOpenCodeZenQuotaNative(context.Background(), zenAuth)
	require.True(t, ok)
	assert.Equal(t, "opencode-zen", zenProv.ID)
	require.Len(t, zenProv.Windows, 3)
	assert.Equal(t, "2 requests", zenProv.Windows[0].ValueLabel)
	assert.Equal(t, 0, hitBilling)
}

func TestConsoleGoStatusFallbackToUsageAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/console/go/status" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path == "/zen/go/v1/usage" {
			writeTestStub(t, w, `{"usage":{"monthly":{"percent":75,"resetsAt":"2026-12-09T09:01:00Z"}}}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	origGo, origConsole := openCodeZenGoUsageURL, openCodeConsoleGoStatusURL
	openCodeConsoleGoStatusURL = srv.URL + "/console/go/status"
	openCodeZenGoUsageURL = srv.URL + "/zen/go/v1/usage"
	t.Cleanup(func() {
		openCodeZenGoUsageURL = origGo
		openCodeConsoleGoStatusURL = origConsole
	})
	origRunner := openCodeQuotaRunner
	openCodeQuotaRunner = stubUsageRunner{}
	t.Cleanup(func() { openCodeQuotaRunner = origRunner })

	windows, note := fetchOpenCodeGoWindows(
		context.Background(), openCodeConsoleCredential{}, openCodeAPIKeyCredential{Key: "k"},
	)
	assert.Empty(t, note)
	require.Len(t, windows, 1)
	assert.Equal(t, 25, windows[0].PercentLeft)
}

func TestParseOpenCodeUsageLimitsJSON(t *testing.T) {
	body := []byte(`{
		"location":{"directory":"C:\\Users\\parac"},
		"data":{
			"workspace":{"id":"wrk_01","name":"Default"},
			"go":{
				"rolling":{"percent":24,"limited":false,"resetsAt":1795626406000},
				"weekly":{"percent":80,"limited":false,"resetsAt":1795996800000},
				"monthly":{"percent":78,"limited":false,"resetsAt":1796198518000}
			},
			"budgets":[]
		}
	}`)
	windows, ok := parseOpenCodeUsageLimitsJSON(body)
	require.True(t, ok)
	require.Len(t, windows, 3)
	assert.Equal(t, 76, windows[0].PercentLeft)
	assert.Equal(t, 20, windows[1].PercentLeft)
	assert.Equal(t, 22, windows[2].PercentLeft)
}

func TestOpenCodeAPIKeyExpiredNote(t *testing.T) {
	body := []byte(`{"error":{"code":"api_key_expired"}}`)
	assert.True(t, openCodeResponseAPIKeyExpired(body))
	assert.Equal(t, openCodeGoExpiredKeyNote,
		openCodeQuotaHTTPAuthNote(body, openCodeGoExpiredKeyNote, "OpenCode Go authentication failed"))
	assert.Equal(t, openCodeZenExpiredKeyNote,
		openCodeQuotaHTTPAuthNote(body, openCodeZenExpiredKeyNote, "OpenCode Zen authentication failed"))
}

func TestFetchOpenCodeGoWindowsFromCLI(t *testing.T) {
	orig := openCodeQuotaRunner
	t.Cleanup(func() { openCodeQuotaRunner = orig })
	openCodeQuotaRunner = stubUsageRunner{
		bins: map[string]bool{"opencode": true},
		outputs: map[string]string{
			"opencode api get /api/experimental/usage/limits": `{"data":{"go":{"rolling":` +
				`{"percent":5,"resetsAt":"2026-12-01T00:00:00Z"}}}}`,
		},
	}
	windows, ok := fetchOpenCodeGoWindowsFromCLI(context.Background())
	require.True(t, ok)
	require.Len(t, windows, 1)
	assert.Equal(t, 95, windows[0].PercentLeft)
}

func TestFetchOpenCodeGoWindowsPrefersCLI(t *testing.T) {
	orig := openCodeQuotaRunner
	t.Cleanup(func() { openCodeQuotaRunner = orig })
	openCodeQuotaRunner = stubUsageRunner{
		bins: map[string]bool{"opencode": true},
		outputs: map[string]string{
			"opencode api get /api/experimental/usage/limits": `{"data":{"go":{"monthly":` +
				`{"percent":10,"resetsAt":"2026-12-01T00:00:00Z"}}}}`,
		},
	}
	windows, note := fetchOpenCodeGoWindows(
		context.Background(), openCodeConsoleCredential{}, openCodeAPIKeyCredential{Key: "unused"},
	)
	assert.Empty(t, note)
	require.Len(t, windows, 1)
	assert.Equal(t, 90, windows[0].PercentLeft)
	assert.Equal(t, "Monthly", windows[0].Label)
}

func TestFetchOpenCodeGoExpiredKeyNote(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/console/go/status" {
			w.WriteHeader(http.StatusUnauthorized)
			writeTestStub(t, w, `{"code":"api_key_expired"}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	orig := openCodeConsoleGoStatusURL
	openCodeConsoleGoStatusURL = srv.URL + "/console/go/status"
	t.Cleanup(func() { openCodeConsoleGoStatusURL = orig })
	origRunner := openCodeQuotaRunner
	openCodeQuotaRunner = stubUsageRunner{}
	t.Cleanup(func() { openCodeQuotaRunner = origRunner })

	_, note := fetchOpenCodeGoWindows(
		context.Background(), openCodeConsoleCredential{}, openCodeAPIKeyCredential{Key: "k"},
	)
	assert.Equal(t, openCodeGoExpiredKeyNote, note)
}

func TestFetchConsoleBillingMicroCents(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeTestStub(t, w, `{"availableMicroCents":100000000}`)
	}))
	t.Cleanup(srv.Close)

	orig := openCodeConsoleBillingURL
	openCodeConsoleBillingURL = srv.URL
	t.Cleanup(func() { openCodeConsoleBillingURL = orig })

	label, ok := fetchConsoleBilling(context.Background(), "tok", "org_TEST")
	assert.True(t, ok)
	assert.Equal(t, "$1.00", label)
}
