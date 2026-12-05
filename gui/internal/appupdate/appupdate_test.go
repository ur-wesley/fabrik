package appupdate

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var fixedNow = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

func nowFixed() time.Time { return fixedNow }

// stubRelease serves a fake GitHub /releases/latest endpoint.
func stubRelease(
	t *testing.T,
	tag, htmlURL, publishedAt string,
	assets map[string]string,
	handler func(w http.ResponseWriter, r *http.Request),
) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handler != nil {
			handler(w, r)
			return
		}
		if r.URL.Path != "/repos/ur-wesley/fabrik/releases/latest" {
			http.NotFound(w, r)
			return
		}
		assetJSON := ""
		for name := range assets {
			if assetJSON != "" {
				assetJSON += ","
			}
			assetJSON += fmt.Sprintf(`{"name":%q,"browser_download_url":%q}`, name, srv.URL+"/dl/"+name)
		}
		htmlField := ""
		if htmlURL != "" {
			htmlField = fmt.Sprintf(`,"html_url":%q`, htmlURL)
		}
		pubField := ""
		if publishedAt != "" {
			pubField = fmt.Sprintf(`,"published_at":%q`, publishedAt)
		}
		_, _ = fmt.Fprintf(w, `{"tag_name":%q%s%s,"assets":[%s]}`, tag, htmlField, pubField, assetJSON)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func optsFor(srv *httptest.Server, goos, goarch string) Options {
	return Options{
		APIBase:     srv.URL,
		HTTPClient:  srv.Client(),
		GOOS:        goos,
		GOARCH:      goarch,
		Now:         nowFixed,
		BypassCache: true,
	}
}

func TestPlatformAssetMatching(t *testing.T) {
	assets := map[string]string{
		"fabrik-gui-windows-amd64-installer.exe": "",
		"fabrik-gui-darwin-arm64.dmg":            "",
		"fabrik-gui-linux-amd64.AppImage":        "",
		"fabrik-gui-linux-amd64.deb":             "",
	}
	srv := stubRelease(t, "v3.2.0", "https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", "2026-12-01T00:00:00Z", assets, nil)
	cases := []struct {
		name      string
		goos      string
		goarch    string
		wantAsset string
		wantDL    string
	}{
		{"windows", "windows", "amd64", "fabrik-gui-windows-amd64-installer.exe", srv.URL + "/dl/fabrik-gui-windows-amd64-installer.exe"},
		{"darwin", "darwin", "arm64", "fabrik-gui-darwin-arm64.dmg", srv.URL + "/dl/fabrik-gui-darwin-arm64.dmg"},
		{"linux_appimage", "linux", "amd64", "fabrik-gui-linux-amd64.AppImage", srv.URL + "/dl/fabrik-gui-linux-amd64.AppImage"},
		{
			"unsupported_arch_falls_back_to_release",
			"linux", "arm64", "",
			"https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := CheckWithOptions(context.Background(), "3.1.0", true, optsFor(srv, tc.goos, tc.goarch))
			assert.Equal(t, "update_available", st.Status)
			assert.True(t, st.UpdateAvailable)
			assert.Equal(t, "3.1.0", st.CurrentVersion)
			assert.Equal(t, "3.2.0", st.LatestVersion)
			assert.Equal(t, tc.wantAsset, st.AssetName)
			assert.Equal(t, tc.wantDL, st.DownloadURL)
			assert.Equal(t, "https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", st.ReleaseURL)
			assert.Equal(t, "2026-12-01T00:00:00Z", st.PublishedAt)
			assert.Equal(t, fixedNow.UTC().Format(time.RFC3339), st.CheckedAt)
			assert.Empty(t, st.Error)
		})
	}
}

func TestLinuxDebFallback(t *testing.T) {
	// AppImage missing: the .deb fallback must be used.
	srv := stubRelease(t, "v3.2.0",
		"https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", "2026-12-01T00:00:00Z",
		map[string]string{"fabrik-gui-linux-amd64.deb": ""}, nil)
	st := CheckWithOptions(context.Background(), "3.1.0", true, optsFor(srv, "linux", "amd64"))
	assert.Equal(t, "update_available", st.Status)
	assert.Equal(t, "fabrik-gui-linux-amd64.deb", st.AssetName)
	assert.Equal(t, srv.URL+"/dl/fabrik-gui-linux-amd64.deb", st.DownloadURL)
}

func TestMissingAssetFallsBackToReleaseURL(t *testing.T) {
	// No asset for windows: download falls back to the release page.
	srv := stubRelease(t, "v3.2.0",
		"https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", "",
		map[string]string{"fabrik-gui-darwin-arm64.dmg": ""}, nil)
	st := CheckWithOptions(context.Background(), "3.1.0", true, optsFor(srv, "windows", "amd64"))
	assert.Equal(t, "update_available", st.Status)
	assert.Empty(t, st.AssetName)
	assert.Equal(t, "https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", st.DownloadURL)
}

func TestEmptyHTMLURLConstructsReleaseURL(t *testing.T) {
	srv := stubRelease(t, "v3.2.0", "", "2026-12-01T00:00:00Z",
		map[string]string{"fabrik-gui-windows-amd64-installer.exe": ""}, nil)
	st := CheckWithOptions(context.Background(), "3.1.0", true, optsFor(srv, "windows", "amd64"))
	assert.Equal(t, "https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", st.ReleaseURL)
	assert.Equal(t, srv.URL+"/dl/fabrik-gui-windows-amd64-installer.exe", st.DownloadURL)
}

func TestUpToDate(t *testing.T) {
	srv := stubRelease(t, "v3.2.0",
		"https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", "2026-12-01T00:00:00Z",
		map[string]string{"fabrik-gui-linux-amd64.AppImage": ""}, nil)
	for _, cur := range []string{"3.2.0", "v3.2.0", "3.3.0"} {
		st := CheckWithOptions(context.Background(), cur, true, optsFor(srv, "linux", "amd64"))
		assert.Equal(t, "up_to_date", st.Status, "cur=%s", cur)
		assert.False(t, st.UpdateAvailable)
		assert.Equal(t, "3.2.0", st.LatestVersion)
		assert.Empty(t, st.Error)
	}
}

func TestDevBuild(t *testing.T) {
	srv := stubRelease(t, "v3.2.0",
		"https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", "2026-12-01T00:00:00Z",
		map[string]string{"fabrik-gui-linux-amd64.AppImage": ""}, nil)
	for _, cur := range []string{"", "dev", "not-a-version"} {
		st := CheckWithOptions(context.Background(), cur, true, optsFor(srv, "linux", "amd64"))
		assert.Equal(t, "dev", st.Status, "cur=%q", cur)
		assert.False(t, st.UpdateAvailable)
		// Latest release info is still populated when the fetch succeeded.
		assert.Equal(t, "3.2.0", st.LatestVersion, "cur=%q", cur)
		assert.Equal(t, "https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", st.ReleaseURL, "cur=%q", cur)
		assert.Equal(t, srv.URL+"/dl/fabrik-gui-linux-amd64.AppImage", st.DownloadURL, "cur=%q", cur)
		assert.Equal(t, "fabrik-gui-linux-amd64.AppImage", st.AssetName, "cur=%q", cur)
		assert.Empty(t, st.Error)
	}
}

func TestStripsLeadingV(t *testing.T) {
	srv := stubRelease(t, "v3.2.0",
		"https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0", "",
		map[string]string{}, nil)
	st := CheckWithOptions(context.Background(), "v3.1.0", true, optsFor(srv, "linux", "arm64"))
	assert.Equal(t, "3.1.0", st.CurrentVersion)
	assert.Equal(t, "3.2.0", st.LatestVersion)
}

func TestCacheHitVsForceBypass(t *testing.T) {
	ClearCache()
	t.Cleanup(ClearCache)
	var tag atomic.Value
	tag.Store("v3.2.0")
	srv := stubRelease(t, "", "", "", nil, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://github.com/ur-wesley/fabrik/releases/tag/%s","assets":[]}`,
			tag.Load().(string), tag.Load().(string))
	})
	base := Options{
		APIBase:    srv.URL,
		HTTPClient: srv.Client(),
		GOOS:       "linux",
		GOARCH:     "amd64",
		Now:        nowFixed,
	}
	first := CheckWithOptions(context.Background(), "3.1.0", false, base)
	require.Equal(t, "3.2.0", first.LatestVersion)

	// Server moves on, but the cached entry wins without force.
	tag.Store("v9.9.9")
	second := CheckWithOptions(context.Background(), "3.1.0", false, base)
	assert.Equal(t, "3.2.0", second.LatestVersion, "cache hit must return the first result")

	// force=true bypasses the cache.
	third := CheckWithOptions(context.Background(), "3.1.0", true, base)
	assert.Equal(t, "9.9.9", third.LatestVersion, "force must bypass the cache")
}

func TestOfflineFailSoft(t *testing.T) {
	ClearCache()
	t.Cleanup(ClearCache)
	// Unreachable API base: fail soft with unknown status, never cached.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // now the base refuses connections
	st := CheckWithOptions(context.Background(), "3.1.0", true, Options{
		APIBase:    url,
		HTTPClient: &http.Client{Timeout: 2 * time.Second},
		GOOS:       "linux",
		GOARCH:     "amd64",
		Now:        nowFixed,
	})
	assert.Equal(t, "unknown", st.Status)
	assert.False(t, st.UpdateAvailable)
	assert.NotEmpty(t, st.Error)
	assert.Equal(t, "3.1.0", st.CurrentVersion)
}

func TestHTTP403FailSoft(t *testing.T) {
	ClearCache()
	t.Cleanup(ClearCache)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)
	st := CheckWithOptions(context.Background(), "3.1.0", true, Options{
		APIBase:    srv.URL,
		HTTPClient: srv.Client(),
		GOOS:       "linux",
		GOARCH:     "amd64",
		Now:        nowFixed,
	})
	assert.Equal(t, "unknown", st.Status)
	assert.False(t, st.UpdateAvailable)
	assert.Contains(t, st.Error, "403")
}

func TestFakeMode(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	st := CheckWithOptions(context.Background(), "3.1.0", true, Options{
		GOOS: "windows", GOARCH: "amd64", Now: nowFixed, BypassCache: true,
	})
	assert.Equal(t, "update_available", st.Status)
	assert.True(t, st.UpdateAvailable)
	assert.Equal(t, "3.1.0", st.CurrentVersion)
	assert.Equal(t, "3.2.0", st.LatestVersion)
	assert.NotEmpty(t, st.ReleaseURL)
	assert.NotEmpty(t, st.DownloadURL)
}
