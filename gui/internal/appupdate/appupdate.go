// Package appupdate checks the Fabrik GUI release channel for updates.
//
// It reuses the CLI release feed (cli/canvasapi.LatestFabrikRelease, backed by
// cli/internal/selfupdate) so App, CLI, and Provider notifications share one
// version source. GUI cannot import cli/internal/*, so all GitHub access goes
// through canvasapi.
package appupdate

import (
	"context"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// CacheTTL is how long a successful check is reused.
const CacheTTL = 15 * time.Minute

// httpTimeout bounds the GitHub release probe.
const httpTimeout = 6 * time.Second

// AppUpdateStatus describes the GUI update state for the frontend.
type AppUpdateStatus struct {
	Status          string `json:"status"` // "up_to_date" | "update_available" | "dev" | "unknown"
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version,omitempty"`
	UpdateAvailable bool   `json:"update_available"`
	ReleaseURL      string `json:"release_url,omitempty"`
	DownloadURL     string `json:"download_url,omitempty"`
	AssetName       string `json:"asset_name,omitempty"`
	PublishedAt     string `json:"published_at,omitempty"`
	CheckedAt       string `json:"checked_at"`
	Error           string `json:"error,omitempty"`
}

// Options provides injectable seams for unit tests.
type Options struct {
	// APIBase overrides the GitHub API (tests). Default https://api.github.com.
	APIBase string
	// HTTPClient for the release probe. Defaults to a 6s-timeout client.
	HTTPClient *http.Client
	// GOOS/GOARCH override runtime.GOOS/runtime.GOARCH (tests).
	GOOS   string
	GOARCH string
	// Now overrides time.Now (tests).
	Now func() time.Time
	// BypassCache skips the process-wide cache (tests).
	BypassCache bool
}

type cacheEntry struct {
	status    AppUpdateStatus
	expiresAt time.Time
	key       string
}

var (
	cacheMu sync.Mutex
	cached  *cacheEntry
)

// ClearCache resets the process-wide successful-check cache (tests).
func ClearCache() {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	cached = nil
}

// Check inspects the latest Fabrik GUI release against currentVersion.
func Check(ctx context.Context, currentVersion string, force bool) AppUpdateStatus {
	return CheckWithOptions(ctx, currentVersion, force, Options{})
}

// CheckWithOptions performs Check using injectable test seams.
func CheckWithOptions(ctx context.Context, currentVersion string, force bool, opts Options) AppUpdateStatus {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	goarch := opts.GOARCH
	if goarch == "" {
		goarch = runtime.GOARCH
	}

	rawCur := strings.TrimSpace(currentVersion)
	cur := strings.TrimPrefix(rawCur, "v")
	curDisplay := cur
	if curDisplay == "" {
		curDisplay = "dev"
	}

	// Fake mode for frontend development without network.
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		fakeCur := curDisplay
		if fakeCur == "" || fakeCur == "dev" {
			fakeCur = "3.1.0"
		}
		releaseURL := "https://github.com/ur-wesley/fabrik/releases/tag/v3.2.0"
		asset := platformAsset(goos, goarch)
		downloadURL := releaseURL
		if asset != "" {
			downloadURL = "https://github.com/ur-wesley/fabrik/releases/download/v3.2.0/" + asset
		}
		return AppUpdateStatus{
			Status:          "update_available",
			CurrentVersion:  fakeCur,
			LatestVersion:   "3.2.0",
			UpdateAvailable: true,
			ReleaseURL:      releaseURL,
			DownloadURL:     downloadURL,
			AssetName:       asset,
			CheckedAt:       now.UTC().Format(time.RFC3339),
		}
	}

	apiBase := opts.APIBase
	key := curDisplay + "|" + goos + "|" + goarch + "|" + apiBase
	if !force && !opts.BypassCache {
		cacheMu.Lock()
		c := cached
		cacheMu.Unlock()
		if c != nil && c.key == key && now.Before(c.expiresAt) {
			return c.status
		}
	}

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: httpTimeout}
	}
	rel, err := canvasapi.LatestFabrikRelease(ctx, canvasapi.CLIUpdateDeps{
		APIBase: apiBase,
		Client:  client,
	})
	if err != nil {
		return AppUpdateStatus{
			Status:         "unknown",
			CurrentVersion: curDisplay,
			CheckedAt:      now.UTC().Format(time.RFC3339),
			Error:          err.Error(),
		}
	}

	latest := strings.TrimPrefix(strings.TrimSpace(rel.Tag), "v")
	releaseURL := strings.TrimSpace(rel.HTMLURL)
	if releaseURL == "" {
		releaseURL = "https://github.com/ur-wesley/fabrik/releases/tag/" + strings.TrimSpace(rel.Tag)
	}
	asset, downloadURL := matchAsset(rel, goos, goarch, releaseURL)

	isDev := rawCur == "" || rawCur == "dev" || !isValidSemver(cur)
	st := AppUpdateStatus{
		CurrentVersion: curDisplay,
		LatestVersion:  latest,
		ReleaseURL:     releaseURL,
		DownloadURL:    downloadURL,
		AssetName:      asset,
		PublishedAt:    rel.PublishedAt,
		CheckedAt:      now.UTC().Format(time.RFC3339),
	}
	switch {
	case isDev:
		st.Status = "dev"
		st.UpdateAvailable = false
	case canvasapi.IsNewerSemver(cur, latest):
		st.Status = "update_available"
		st.UpdateAvailable = true
	default:
		st.Status = "up_to_date"
		st.UpdateAvailable = false
	}

	// Cache only successful checks so transient offline failures retry cleanly.
	cacheMu.Lock()
	cached = &cacheEntry{status: st, expiresAt: now.Add(CacheTTL), key: key}
	cacheMu.Unlock()
	return st
}

// platformAsset returns the exact GUI release filename for goos/goarch,
// or "" when the platform has no prebuilt GUI asset.
func platformAsset(goos, goarch string) string {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return "fabrik-gui-windows-amd64-installer.exe"
	case "darwin/arm64":
		return "fabrik-gui-darwin-arm64.dmg"
	case "linux/amd64":
		return "fabrik-gui-linux-amd64.AppImage"
	default:
		return ""
	}
}

// matchAsset resolves the download URL + asset name for the platform.
// Falls back to the .deb on linux/amd64, then to the release page URL.
func matchAsset(rel canvasapi.FabrikRelease, goos, goarch, releaseURL string) (string, string) {
	name := platformAsset(goos, goarch)
	if name != "" {
		if url, ok := rel.Assets[name]; ok {
			return name, url
		}
	}
	if goos == "linux" && goarch == "amd64" {
		const deb = "fabrik-gui-linux-amd64.deb"
		if url, ok := rel.Assets[deb]; ok {
			return deb, url
		}
	}
	return "", releaseURL
}

func isValidSemver(stripped string) bool {
	v := strings.TrimSpace(stripped)
	if v == "" || v == "dev" {
		return false
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return semver.IsValid(v)
}
