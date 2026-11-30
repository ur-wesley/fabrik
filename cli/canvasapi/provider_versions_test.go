package canvasapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type stubVersionRunner struct {
	mu      sync.Mutex
	bins    map[string]string
	outputs map[string]string
	errs    map[string]error
	calls   []string
	onRun   func(key string)
}

func (r *stubVersionRunner) LookPath(bin string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p, ok := r.bins[bin]; ok && p != "" {
		return p, nil
	}
	return "", errors.New("not found")
}

func (r *stubVersionRunner) Run(_ context.Context, bin string, args ...string) (string, error) {
	key := bin
	if len(args) > 0 {
		key += " " + strings.Join(args, " ")
	}
	r.mu.Lock()
	r.calls = append(r.calls, key)
	onRun := r.onRun
	err := r.errs[key]
	out := r.outputs[key]
	r.mu.Unlock()

	if onRun != nil {
		onRun(key)
	}
	if err != nil {
		return out, err
	}
	return out, nil
}

func (r *stubVersionRunner) RunIn(ctx context.Context, _ string, bin string, args ...string) (string, error) {
	return r.Run(ctx, bin, args...)
}

func (r *stubVersionRunner) RunInteractive(ctx context.Context, _ string, bin string, args ...string) (string, error) {
	return r.Run(ctx, bin, args...)
}

func TestNormalizeAndCompareProviderVersions(t *testing.T) {
	assert.Equal(t, "2.4.1", normalizeProviderVersion(canvasacp.ProviderOpenCode, "opencode v2.4.1\n"))
	assert.Equal(t, "2.1.63", normalizeProviderVersion(canvasacp.ProviderClaude, "2.1.63 (Claude Code)"))
	assert.Equal(t, "2026.11.22-e9042b2", normalizeProviderVersion(canvasacp.ProviderCursor, "2026.11.22-e9042b2"))
	assert.Equal(t, "1.5.18", normalizeProviderVersion(canvasacp.ProviderAntigravity, "1.5.18"))

	upd, cmp := compareProviderVersions(canvasacp.ProviderOpenCode, "2.4.1", "2.4.2")
	assert.True(t, cmp)
	assert.True(t, upd)

	upd, cmp = compareProviderVersions(canvasacp.ProviderClaude, "2.1.332", "2.1.332")
	assert.True(t, cmp)
	assert.False(t, upd)

	upd, cmp = compareProviderVersions(canvasacp.ProviderCursor, "2026.11.20-abc1234", "2026.11.22-e9042b2")
	assert.True(t, cmp)
	assert.True(t, upd)

	upd, cmp = compareProviderVersions(canvasacp.ProviderCursor, "2026.11.22-e9042b2", "2026.11.22-e9042b2")
	assert.True(t, cmp)
	assert.False(t, upd)
}

func TestCheckProviderVersionsWithDeps(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	clearProviderVersionCache()
	t.Cleanup(clearProviderVersionCache)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/opencode/latest":
			_, _ = w.Write([]byte(`{"version":"2.4.2"}`))
		case "/claude/latest":
			_, _ = w.Write([]byte("2.1.332\n"))
		case "/cursor/install":
			_, _ = w.Write([]byte(`$version = '2026.11.22-e9042b2'`))
		case "/agy/manifests/linux_amd64.json":
			_, _ = w.Write([]byte(`{"version":"1.5.19"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runner := &stubVersionRunner{
		bins: map[string]string{
			"opencode":     "/home/u/.bun/bin/opencode",
			"claude":       "/usr/local/bin/claude",
			"cursor-agent": "/usr/local/bin/cursor-agent",
		},
		outputs: map[string]string{
			"opencode --version":     "opencode v2.4.1",
			"claude --version":       "2.1.332 (Claude Code)",
			"cursor-agent --version": "2026.11.22-e9042b2",
		},
	}

	deps := providerVersionDeps{
		Runner:             runner,
		HTTPClient:         srv.Client(),
		GOOS:               "linux",
		GOARCH:             "amd64",
		OpenCodeLatestURL:  srv.URL + "/opencode/latest",
		OpenCodeNPMURL:     srv.URL + "/opencode/npm",
		ClaudeLatestURL:    srv.URL + "/claude/latest",
		ClaudeNPMURL:       srv.URL + "/claude/npm",
		CursorInstallURL:   srv.URL + "/cursor/install",
		AntigravityBaseURL: srv.URL + "/agy",
	}

	items, err := checkProviderVersionsWithDeps(t.Context(), true, deps)
	require.NoError(t, err)
	require.Len(t, items, 4)

	byID := map[string]ProviderVersionInfo{}
	for _, it := range items {
		byID[it.Provider] = it
	}

	assert.Equal(t, "update_available", byID["opencode"].Status)
	assert.True(t, byID["opencode"].UpdateAvailable)
	assert.Equal(t, "2.4.1", byID["opencode"].InstalledVersion)
	assert.Equal(t, "2.4.2", byID["opencode"].LatestVersion)
	assert.Contains(t, byID["opencode"].ManualCommand, "--method bun")

	assert.Equal(t, "up_to_date", byID["claude"].Status)
	assert.False(t, byID["claude"].UpdateAvailable)

	assert.Equal(t, "up_to_date", byID["cursor"].Status)

	assert.Equal(t, "not_installed", byID["antigravity"].Status)
	assert.False(t, byID["antigravity"].Installed)
	assert.True(t, byID["antigravity"].CanInstall)
	assert.Equal(t, "1.5.19", byID["antigravity"].LatestVersion)

	// Cached call should not re-invoke runner.
	prevCalls := len(runner.calls)
	cached, err := checkProviderVersionsWithDeps(t.Context(), false, deps)
	require.NoError(t, err)
	assert.Len(t, cached, 4)
	assert.Equal(t, prevCalls, len(runner.calls))
}

func TestInstallAndUpdateProviderWithDeps(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	clearProviderVersionCache()
	t.Cleanup(clearProviderVersionCache)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/opencode/latest":
			_, _ = w.Write([]byte(`{"version":"2.4.2"}`))
		case "/claude/latest":
			_, _ = w.Write([]byte("2.1.332\n"))
		case "/cursor/install":
			_, _ = w.Write([]byte(`$version = '2026.11.22-e9042b2'`))
		case "/agy/manifests/windows_amd64.json":
			_, _ = w.Write([]byte(`{"version":"1.5.18"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runner := &stubVersionRunner{
		bins: map[string]string{
			"opencode": `C:\Users\u\.bun\bin\opencode.exe`,
			"bun":      `C:\Users\u\.bun\bin\bun.exe`,
		},
		outputs: map[string]string{
			"opencode --version":              "opencode v2.4.1",
			"opencode upgrade --method bun":   "upgraded to 2.4.2",
		},
	}
	runner.onRun = func(key string) {
		runner.mu.Lock()
		defer runner.mu.Unlock()
		if key == "opencode upgrade --method bun" {
			runner.outputs["opencode --version"] = "opencode v2.4.2"
		}
		if strings.Contains(key, "claude.ai/install.ps1") {
			runner.bins["claude"] = `C:\Users\u\.local\bin\claude.exe`
			runner.outputs["claude --version"] = "2.1.332 (Claude Code)"
		}
	}

	deps := providerVersionDeps{
		Runner:             runner,
		HTTPClient:         srv.Client(),
		GOOS:               "windows",
		GOARCH:             "amd64",
		OpenCodeLatestURL:  srv.URL + "/opencode/latest",
		OpenCodeNPMURL:     srv.URL + "/opencode/npm",
		ClaudeLatestURL:    srv.URL + "/claude/latest",
		ClaudeNPMURL:       srv.URL + "/claude/npm",
		CursorInstallURL:   srv.URL + "/cursor/install",
		AntigravityBaseURL: srv.URL + "/agy",
	}

	updRes, err := installOrUpdateProviderWithDeps(t.Context(), "opencode", deps)
	require.NoError(t, err)
	assert.True(t, updRes.Success)
	assert.Equal(t, "update", updRes.Action)
	assert.Equal(t, "2.4.1", updRes.PreviousVersion)
	assert.Equal(t, "2.4.2", updRes.CurrentVersion)
	assert.Equal(t, "up_to_date", updRes.Status.Status)

	instRes, err := installOrUpdateProviderWithDeps(t.Context(), "claude", deps)
	require.NoError(t, err)
	assert.True(t, instRes.Success)
	assert.Equal(t, "install", instRes.Action)
	assert.Equal(t, "", instRes.PreviousVersion)
	assert.Equal(t, "2.1.332", instRes.CurrentVersion)
	assert.Equal(t, "up_to_date", instRes.Status.Status)
}

func TestUpdateAllProvidersWithDeps(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	clearProviderVersionCache()
	t.Cleanup(clearProviderVersionCache)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/opencode/latest":
			_, _ = w.Write([]byte(`{"version":"2.4.2"}`))
		case "/claude/latest":
			_, _ = w.Write([]byte("2.1.332\n"))
		case "/cursor/install":
			_, _ = w.Write([]byte(`$version = '2026.11.22-e9042b2'`))
		case "/agy/manifests/linux_amd64.json":
			_, _ = w.Write([]byte(`{"version":"1.5.19"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runner := &stubVersionRunner{
		bins: map[string]string{
			"opencode": "/usr/local/bin/opencode",
			"claude":   "/usr/local/bin/claude",
		},
		outputs: map[string]string{
			"opencode --version": "opencode v2.4.1",
			"claude --version":   "2.1.332 (Claude Code)",
			"opencode upgrade":   "upgraded",
		},
	}
	runner.onRun = func(key string) {
		if key == "opencode upgrade" {
			runner.mu.Lock()
			runner.outputs["opencode --version"] = "opencode v2.4.2"
			runner.mu.Unlock()
		}
	}

	deps := providerVersionDeps{
		Runner:             runner,
		HTTPClient:         srv.Client(),
		GOOS:               "linux",
		GOARCH:             "amd64",
		OpenCodeLatestURL:  srv.URL + "/opencode/latest",
		OpenCodeNPMURL:     srv.URL + "/opencode/npm",
		ClaudeLatestURL:    srv.URL + "/claude/latest",
		ClaudeNPMURL:       srv.URL + "/claude/npm",
		CursorInstallURL:   srv.URL + "/cursor/install",
		AntigravityBaseURL: srv.URL + "/agy",
	}

	results, err := updateAllProvidersWithDeps(t.Context(), deps)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "opencode", results[0].Provider)
	assert.True(t, results[0].Success)
	assert.Equal(t, "2.4.2", results[0].CurrentVersion)
}

func TestDetectInstallOriginAndSanitizeOutput(t *testing.T) {
	r := &stubVersionRunner{}
	assert.Equal(t, originWinGet, detectInstallOrigin(`C:\Users\u\AppData\Local\Microsoft\WinGet\Links\claude.exe`, r))
	assert.Equal(t, originBun, detectInstallOrigin(`C:\Users\u\.bun\bin\opencode.exe`, r))
	assert.Equal(t, originBrew, detectInstallOrigin(`/opt/homebrew/Cellar/claude/1.0/bin/claude`, r))
	assert.Equal(t, originNPM, detectInstallOrigin(`/usr/local/lib/node_modules/@opencode/cli/bin/opencode`, r))
	assert.Equal(t, originScoop, detectInstallOrigin(`C:\Users\u\scoop\shims\claude.exe`, r))
	assert.Equal(t, originNative, detectInstallOrigin(`/usr/local/bin/agy`, r))

	dirty := "\x1b[32mChecking...\x1b[0m\n[=  ] 25%\r[===] 100%\rDone!\n"
	assert.Equal(t, "Checking...\nDone!", sanitizeProviderOutput(dirty))
}

func TestClaudeWinGetAndSilentNoOpFailsClosed(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	clearProviderVersionCache()
	t.Cleanup(clearProviderVersionCache)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/opencode/latest":
			_, _ = w.Write([]byte(`{"version":"2.4.2"}`))
		case "/claude/latest":
			_, _ = w.Write([]byte("2.1.332\n"))
		case "/cursor/install":
			_, _ = w.Write([]byte(`$version = '2026.11.22-e9042b2'`))
		case "/agy/manifests/windows_amd64.json":
			_, _ = w.Write([]byte(`{"version":"1.5.18"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Case 1: Claude installed via WinGet runs winget upgrade directly.
	wingetCmd := "winget upgrade --id Anthropic.ClaudeCode -e --silent --accept-source-agreements --accept-package-agreements --disable-interactivity"
	runner1 := &stubVersionRunner{
		bins: map[string]string{
			"claude": `C:\Users\u\AppData\Local\Microsoft\WinGet\Links\claude.exe`,
			"winget": `C:\Windows\System32\winget.exe`,
		},
		outputs: map[string]string{
			"claude --version": "2.1.63 (Claude Code)",
			wingetCmd:          "Successfully installed",
		},
	}
	runner1.onRun = func(key string) {
		if key == wingetCmd {
			runner1.mu.Lock()
			runner1.outputs["claude --version"] = "2.1.332 (Claude Code)"
			runner1.mu.Unlock()
		}
	}

	deps1 := providerVersionDeps{
		Runner:             runner1,
		HTTPClient:         srv.Client(),
		GOOS:               "windows",
		GOARCH:             "amd64",
		OpenCodeLatestURL:  srv.URL + "/opencode/latest",
		OpenCodeNPMURL:     srv.URL + "/opencode/npm",
		ClaudeLatestURL:    srv.URL + "/claude/latest",
		ClaudeNPMURL:       srv.URL + "/claude/npm",
		CursorInstallURL:   srv.URL + "/cursor/install",
		AntigravityBaseURL: srv.URL + "/agy",
	}

	res1, err := installOrUpdateProviderWithDeps(t.Context(), "claude", deps1)
	require.NoError(t, err)
	assert.True(t, res1.Success)
	assert.Equal(t, "2.1.332", res1.CurrentVersion)
	assert.Equal(t, "WinGet", res1.Status.InstallSource)
	assert.Contains(t, runner1.calls, wingetCmd)

	// Case 2: Silent exit-0 no-op where version stays at 2.1.63 fails closed with preserved Output.
	runner2 := &stubVersionRunner{
		bins: map[string]string{
			"claude": `C:\Users\u\.local\bin\claude.exe`,
			"winget": `C:\Windows\System32\winget.exe`,
		},
		outputs: map[string]string{
			"claude --version": "2.1.63 (Claude Code)",
			"claude update":    "Claude is managed by winget.\nTo update, run: winget upgrade Anthropic.ClaudeCode",
			wingetCmd:          "No applicable update found.",
		},
	}
	deps2 := deps1
	deps2.Runner = runner2

	res2, err := installOrUpdateProviderWithDeps(t.Context(), "claude", deps2)
	require.NoError(t, err)
	assert.False(t, res2.Success)
	assert.Contains(t, res2.Error, "still at v2.1.63")
	assert.Contains(t, res2.Output, "Claude is managed by winget.")
	assert.Contains(t, runner2.calls, wingetCmd)

	// Case 3: OpenCode on bun falls back to `bun add -g @opencode/cli@latest` when self-upgrade leaves version unchanged.
	runner3 := &stubVersionRunner{
		bins: map[string]string{
			"opencode": `C:\Users\u\.bun\bin\opencode.exe`,
			"bun":      `C:\Users\u\.bun\bin\bun.exe`,
		},
		outputs: map[string]string{
			"opencode --version":                "opencode v2.4.1",
			"opencode upgrade --method bun":     "no change",
			"bun add -g @opencode/cli@latest":   "installed @opencode/cli@2.4.2",
		},
	}
	runner3.onRun = func(key string) {
		if key == "bun add -g @opencode/cli@latest" {
			runner3.mu.Lock()
			runner3.outputs["opencode --version"] = "opencode v2.4.2"
			runner3.mu.Unlock()
		}
	}
	deps3 := deps1
	deps3.Runner = runner3

	res3, err := installOrUpdateProviderWithDeps(t.Context(), "opencode", deps3)
	require.NoError(t, err)
	assert.True(t, res3.Success)
	assert.Equal(t, "2.4.2", res3.CurrentVersion)
	assert.Contains(t, runner3.calls, "bun add -g @opencode/cli@latest")
}
