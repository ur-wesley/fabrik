package canvasapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type stubVersionRunner struct {
	bins       map[string]string
	outputs    map[string]string
	errs       map[string]error
	onRun      func(key string)
	lookPathFn func(bin string) (string, error)
	calls      []string
	mu         sync.Mutex
}

func (r *stubVersionRunner) LookPath(bin string) (string, error) {
	r.mu.Lock()
	fn := r.lookPathFn
	p := r.bins[bin]
	r.mu.Unlock()
	if fn != nil {
		return fn(bin)
	}
	if p != "" {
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
			writeTestStub(t, w, `{"version":"2.4.2"}`)
		case "/claude/latest":
			writeTestStub(t, w, "2.1.332\n")
		case "/cursor/install":
			writeTestStub(t, w, `$version = '2026.11.22-e9042b2'`)
		case "/agy/manifests/linux_amd64.json":
			writeTestStub(t, w, `{"version":"1.5.19"}`)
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
	require.Len(t, items, 5)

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
	assert.Len(t, cached, 5)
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
			writeTestStub(t, w, `{"version":"2.4.2"}`)
		case "/claude/latest":
			writeTestStub(t, w, "2.1.332\n")
		case "/cursor/install":
			writeTestStub(t, w, `$version = '2026.11.22-e9042b2'`)
		case "/agy/manifests/windows_amd64.json":
			writeTestStub(t, w, `{"version":"1.5.18"}`)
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
			"opencode --version":            "opencode v2.4.1",
			"opencode upgrade --method bun": "upgraded to 2.4.2",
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
			writeTestStub(t, w, `{"version":"2.4.2"}`)
		case "/claude/latest":
			writeTestStub(t, w, "2.1.332\n")
		case "/cursor/install":
			writeTestStub(t, w, `$version = '2026.11.22-e9042b2'`)
		case "/agy/manifests/linux_amd64.json":
			writeTestStub(t, w, `{"version":"1.5.19"}`)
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
			writeTestStub(t, w, `{"version":"2.4.2"}`)
		case "/claude/latest":
			writeTestStub(t, w, "2.1.332\n")
		case "/cursor/install":
			writeTestStub(t, w, `$version = '2026.11.22-e9042b2'`)
		case "/agy/manifests/windows_amd64.json":
			writeTestStub(t, w, `{"version":"1.5.18"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Case 1: Claude installed via WinGet runs winget upgrade directly.
	wingetCmd := "winget upgrade --id Anthropic.ClaudeCode -e --silent " +
		"--accept-source-agreements --accept-package-agreements --disable-interactivity"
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
			"opencode --version":              "opencode v2.4.1",
			"opencode upgrade --method bun":   "no change",
			"bun add -g @opencode/cli@latest": "installed @opencode/cli@2.4.2",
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

type stubFileInfo struct {
	name string
	mode os.FileMode
}

func (i stubFileInfo) Name() string       { return i.name }
func (i stubFileInfo) Size() int64        { return 0 }
func (i stubFileInfo) Mode() os.FileMode  { return i.mode }
func (i stubFileInfo) ModTime() time.Time { return time.Time{} }
func (i stubFileInfo) IsDir() bool        { return i.mode.IsDir() }
func (i stubFileInfo) Sys() any           { return nil }

type stubProviderFS struct {
	files    map[string]bool
	symlinks map[string]string
	removed  []string
	mu       sync.Mutex
}

func newStubProviderFS() *stubProviderFS {
	return &stubProviderFS{
		files:    map[string]bool{},
		symlinks: map[string]string{},
	}
}

func normTestPath(p string) string {
	return path.Clean(filepath.ToSlash(strings.TrimSpace(p)))
}

func (fs *stubProviderFS) stat(p string) (os.FileInfo, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	cur := normTestPath(p)
	for range 8 {
		if target, ok := fs.symlinks[cur]; ok {
			if strings.HasPrefix(target, "/") {
				cur = normTestPath(target)
			} else {
				cur = normTestPath(path.Join(path.Dir(cur), target))
			}
			continue
		}
		if fs.files[cur] {
			return stubFileInfo{name: path.Base(cur), mode: 0o755}, nil
		}
		return nil, os.ErrNotExist
	}
	return nil, os.ErrInvalid
}

func (fs *stubProviderFS) lstat(p string) (os.FileInfo, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	cur := normTestPath(p)
	if _, ok := fs.symlinks[cur]; ok {
		return stubFileInfo{name: path.Base(cur), mode: os.ModeSymlink | 0o777}, nil
	}
	if fs.files[cur] {
		return stubFileInfo{name: path.Base(cur), mode: 0o755}, nil
	}
	return nil, os.ErrNotExist
}

func (fs *stubProviderFS) readlink(p string) (string, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	cur := normTestPath(p)
	if target, ok := fs.symlinks[cur]; ok {
		return target, nil
	}
	return "", os.ErrInvalid
}

func (fs *stubProviderFS) remove(p string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	cur := normTestPath(p)
	fs.removed = append(fs.removed, cur)
	if _, ok := fs.symlinks[cur]; ok {
		delete(fs.symlinks, cur)
		return nil
	}
	if fs.files[cur] {
		delete(fs.files, cur)
		return nil
	}
	return os.ErrNotExist
}

func (fs *stubProviderFS) symlink(oldname, newname string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	cur := normTestPath(newname)
	if _, ok := fs.symlinks[cur]; ok {
		return os.ErrExist
	}
	if fs.files[cur] {
		return os.ErrExist
	}
	fs.symlinks[cur] = oldname
	return nil
}

func (fs *stubProviderFS) hasSymlink(p string) (string, bool) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	t, ok := fs.symlinks[normTestPath(p)]
	return t, ok
}

func (fs *stubProviderFS) hasFile(p string) bool {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return fs.files[normTestPath(p)]
}

func newSandboxVersionTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/opencode/latest":
			writeTestStub(t, w, `{"version":"2.4.2"}`)
		case "/claude/latest":
			writeTestStub(t, w, "2.1.332\n")
		case "/cursor/install":
			writeTestStub(t, w, `$version = '2026.11.22-e9042b2'`)
		case "/agy/manifests/linux_amd64.json":
			writeTestStub(t, w, `{"version":"1.5.19"}`)
		default:
			http.NotFound(w, r)
		}
	}))
}

func sandboxTestDeps(srv *httptest.Server, runner *stubVersionRunner, fs *stubProviderFS) providerVersionDeps {
	return providerVersionDeps{
		Runner:             runner,
		HTTPClient:         srv.Client(),
		Stat:               fs.stat,
		Lstat:              fs.lstat,
		Readlink:           fs.readlink,
		Remove:             fs.remove,
		Symlink:            fs.symlink,
		GOOS:               "linux",
		GOARCH:             "amd64",
		HomeDir:            "/home/fabrik",
		OpenCodeLatestURL:  srv.URL + "/opencode/latest",
		OpenCodeNPMURL:     srv.URL + "/opencode/npm",
		ClaudeLatestURL:    srv.URL + "/claude/latest",
		ClaudeNPMURL:       srv.URL + "/claude/npm",
		CursorInstallURL:   srv.URL + "/cursor/install",
		AntigravityBaseURL: srv.URL + "/agy",
	}
}

func TestSandboxSymlinkUpdateReplacesIntoHome(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	clearProviderVersionCache()
	t.Cleanup(clearProviderVersionCache)

	srv := newSandboxVersionTestServer(t)
	defer srv.Close()

	fs := newStubProviderFS()
	fs.files["/opt/fabrik/providers/bin/opencode"] = true
	fs.symlinks["/home/fabrik/.local/bin/opencode"] = "/opt/fabrik/providers/bin/opencode"

	runner := &stubVersionRunner{
		outputs: map[string]string{
			"opencode --version": "opencode v2.4.1",
			"bash -c curl -fsSL https://opencode.ai/v2/install | bash": "installed opencode 2.4.2",
		},
	}
	runner.lookPathFn = func(bin string) (string, error) {
		if bin != "opencode" {
			return "", errors.New("not found")
		}
		if _, ok := fs.hasSymlink("/home/fabrik/.local/bin/opencode"); ok || fs.hasFile("/home/fabrik/.local/bin/opencode") {
			return "/home/fabrik/.local/bin/opencode", nil
		}
		if fs.hasFile("/opt/fabrik/providers/bin/opencode") {
			return "/opt/fabrik/providers/bin/opencode", nil
		}
		return "", errors.New("not found")
	}
	symlinkRemovedBeforeInstall := false
	runner.onRun = func(key string) {
		if key == "bash -c curl -fsSL https://opencode.ai/v2/install | bash" {
			_, stillHasLink := fs.hasSymlink("/home/fabrik/.local/bin/opencode")
			symlinkRemovedBeforeInstall = !stillHasLink
			fs.mu.Lock()
			fs.files["/home/fabrik/.opencode/bin/opencode"] = true
			fs.mu.Unlock()
			runner.mu.Lock()
			runner.outputs[filepath.Join("/home/fabrik", ".opencode", "bin", "opencode")+" --version"] = "opencode v2.4.2"
			runner.mu.Unlock()
		}
	}

	deps := sandboxTestDeps(srv, runner, fs)
	res, err := installOrUpdateProviderWithDeps(t.Context(), "opencode", deps)
	require.NoError(t, err)
	assert.True(t, symlinkRemovedBeforeInstall)
	assert.True(t, res.Success)
	assert.Equal(t, "update", res.Action)
	assert.Equal(t, "2.4.1", res.PreviousVersion)
	assert.Equal(t, "2.4.2", res.CurrentVersion)
	assert.Equal(t, "up_to_date", res.Status.Status)
	assert.Equal(t, "/home/fabrik/.opencode/bin/opencode", filepath.ToSlash(res.Status.ResolvedPath))
	assert.NotContains(t, runner.calls, "opencode upgrade")
	assert.True(t, fs.hasFile("/opt/fabrik/providers/bin/opencode"))
	_, linkStillPresent := fs.hasSymlink("/home/fabrik/.local/bin/opencode")
	assert.False(t, linkStillPresent)
}

func TestSandboxSymlinkUpdateRollbackOnFailure(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	clearProviderVersionCache()
	t.Cleanup(clearProviderVersionCache)

	srv := newSandboxVersionTestServer(t)
	defer srv.Close()

	// Case 1: Installer exits with error -> symlink is restored so provider stays usable.
	fs1 := newStubProviderFS()
	fs1.files["/opt/fabrik/providers/bin/claude"] = true
	fs1.symlinks["/home/fabrik/.local/bin/claude"] = "/opt/fabrik/providers/bin/claude"

	installCmd := "bash -c curl -fsSL https://claude.ai/install.sh | bash"
	runner1 := &stubVersionRunner{
		outputs: map[string]string{
			"claude --version": "2.1.63 (Claude Code)",
			installCmd:         "network error",
		},
		errs: map[string]error{
			installCmd: errors.New("exit status 1"),
		},
	}
	runner1.lookPathFn = func(bin string) (string, error) {
		if bin != "claude" {
			return "", errors.New("not found")
		}
		if _, ok := fs1.hasSymlink("/home/fabrik/.local/bin/claude"); ok {
			return "/home/fabrik/.local/bin/claude", nil
		}
		if fs1.hasFile("/opt/fabrik/providers/bin/claude") {
			return "/opt/fabrik/providers/bin/claude", nil
		}
		return "", errors.New("not found")
	}

	res1, err := installOrUpdateProviderWithDeps(t.Context(), "claude", sandboxTestDeps(srv, runner1, fs1))
	require.NoError(t, err)
	assert.False(t, res1.Success)
	assert.Equal(t, "update", res1.Action)
	assert.Contains(t, res1.Error, "exit status 1")
	assert.True(t, res1.Status.Installed)
	assert.Equal(t, "2.1.63", res1.CurrentVersion)
	restoredTarget1, ok1 := fs1.hasSymlink("/home/fabrik/.local/bin/claude")
	assert.True(t, ok1)
	assert.Equal(t, "/opt/fabrik/providers/bin/claude", restoredTarget1)

	// Case 2: Installer exits 0 without placing a binary in $HOME (with /opt/fabrik/providers/bin on PATH) -> restored.
	fs2 := newStubProviderFS()
	fs2.files["/opt/fabrik/providers/bin/cursor-agent"] = true
	fs2.symlinks["/home/fabrik/.local/bin/cursor-agent"] = "/opt/fabrik/providers/bin/cursor-agent"

	cursorInstallCmd := "bash -c curl -fsSL https://cursor.com/install | bash"
	runner2 := &stubVersionRunner{
		outputs: map[string]string{
			"cursor-agent --version": "2026.11.20-abc1234",
			cursorInstallCmd:         "nothing written",
		},
	}
	runner2.lookPathFn = func(bin string) (string, error) {
		if bin != "cursor-agent" {
			return "", errors.New("not found")
		}
		if _, ok := fs2.hasSymlink("/home/fabrik/.local/bin/cursor-agent"); ok {
			return "/home/fabrik/.local/bin/cursor-agent", nil
		}
		if fs2.hasFile("/opt/fabrik/providers/bin/cursor-agent") {
			return "/opt/fabrik/providers/bin/cursor-agent", nil
		}
		return "", errors.New("not found")
	}

	res2, err := installOrUpdateProviderWithDeps(t.Context(), "cursor", sandboxTestDeps(srv, runner2, fs2))
	require.NoError(t, err)
	assert.False(t, res2.Success)
	assert.Equal(t, "update", res2.Action)
	assert.Contains(t, res2.Error, "restored sandbox symlink")
	assert.True(t, res2.Status.Installed)
	restoredTarget2, ok2 := fs2.hasSymlink("/home/fabrik/.local/bin/cursor-agent")
	assert.True(t, ok2)
	assert.Equal(t, "/opt/fabrik/providers/bin/cursor-agent", restoredTarget2)
}

func TestResolveProviderBinaryHomeCandidatesAndNonSandboxUntouched(t *testing.T) {
	fs := newStubProviderFS()
	fs.files["/opt/fabrik/providers/bin/opencode"] = true
	fs.files["/opt/fabrik/providers/bin/cursor-agent"] = true
	fs.files["/opt/fabrik/providers/bin/agy"] = true
	fs.files["/opt/fabrik/providers/bin/claude"] = true
	fs.files["/home/fabrik/.opencode/bin/opencode"] = true
	fs.files["/home/fabrik/.cursor/bin/cursor-agent"] = true
	fs.files["/home/fabrik/.antigravity/bin/agy"] = true
	fs.files["/home/fabrik/.local/bin/claude"] = true
	// Sandbox symlink at ~/.local/bin/agy should be skipped when ~/.antigravity/bin/agy exists.
	fs.symlinks["/home/fabrik/.local/bin/agy"] = "/opt/fabrik/providers/bin/agy"

	runner := &stubVersionRunner{
		lookPathFn: func(bin string) (string, error) {
			if bin == "agy" {
				return "/home/fabrik/.local/bin/agy", nil
			}
			if bin == "opencode" {
				return "/opt/fabrik/providers/bin/opencode", nil
			}
			return "", errors.New("not found")
		},
	}
	deps := providerVersionDeps{
		Runner:   runner,
		Stat:     fs.stat,
		Lstat:    fs.lstat,
		Readlink: fs.readlink,
		Remove:   fs.remove,
		Symlink:  fs.symlink,
		GOOS:     "linux",
		HomeDir:  "/home/fabrik",
	}

	for _, tc := range []struct {
		provider canvasacp.Provider
		wantPath string
	}{
		{canvasacp.ProviderOpenCode, "/home/fabrik/.opencode/bin/opencode"},
		{canvasacp.ProviderCursor, "/home/fabrik/.cursor/bin/cursor-agent"},
		{canvasacp.ProviderAntigravity, "/home/fabrik/.antigravity/bin/agy"},
		{canvasacp.ProviderClaude, "/home/fabrik/.local/bin/claude"},
	} {
		eff, res, ok := resolveProviderBinary(runner, tc.provider, "", deps)
		assert.True(t, ok, "provider %s should resolve", tc.provider)
		assert.Equal(t, tc.wantPath, filepath.ToSlash(eff))
		assert.Equal(t, tc.wantPath, filepath.ToSlash(res))
	}

	// Non-sandbox symlink inside $HOME must not be treated as sandbox-managed.
	fs.symlinks["/home/fabrik/.local/bin/custom-agy"] = "/usr/local/share/agy/agy"
	_, isSandbox := sandboxProviderSymlinkTarget(deps, "/home/fabrik/.local/bin/custom-agy")
	assert.False(t, isSandbox)

	// macOS must ignore Linux /opt/fabrik/providers/ symlink handling.
	darwinDeps := deps
	darwinDeps.GOOS = "darwin"
	_, isSandboxDarwin := sandboxProviderSymlinkTarget(darwinDeps, "/home/fabrik/.local/bin/agy")
	assert.False(t, isSandboxDarwin)
}

func TestUpdateOpenCodeNativeFallbackToInstallerOnLinux(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	clearProviderVersionCache()
	t.Cleanup(clearProviderVersionCache)

	srv := newSandboxVersionTestServer(t)
	defer srv.Close()

	fs := newStubProviderFS()
	fs.files["/home/fabrik/.local/bin/opencode"] = true

	installCmd := "bash -c curl -fsSL https://opencode.ai/v2/install | bash"
	runner := &stubVersionRunner{
		outputs: map[string]string{
			"opencode --version": "opencode v2.4.1",
			"opencode upgrade":   "Could not detect the installation method",
			installCmd:           "installed opencode 2.4.2",
		},
		errs: map[string]error{
			"opencode upgrade": errors.New("exit status 1"),
		},
	}
	runner.lookPathFn = func(bin string) (string, error) {
		if bin != "opencode" {
			return "", errors.New("not found")
		}
		if fs.hasFile("/home/fabrik/.local/bin/opencode") {
			return "/home/fabrik/.local/bin/opencode", nil
		}
		if fs.hasFile("/home/fabrik/.opencode/bin/opencode") {
			return "/home/fabrik/.opencode/bin/opencode", nil
		}
		return "", errors.New("not found")
	}
	runner.onRun = func(key string) {
		if key != installCmd {
			return
		}
		fs.mu.Lock()
		fs.files["/home/fabrik/.local/bin/opencode"] = true
		fs.mu.Unlock()
		runner.mu.Lock()
		runner.outputs["opencode --version"] = "opencode v2.4.2"
		runner.mu.Unlock()
	}

	res, err := installOrUpdateProviderWithDeps(t.Context(), "opencode", sandboxTestDeps(srv, runner, fs))
	require.NoError(t, err)
	assert.True(t, res.Success)
	assert.Equal(t, "update", res.Action)
	assert.Equal(t, "2.4.1", res.PreviousVersion)
	assert.Equal(t, "2.4.2", res.CurrentVersion)
	assert.Equal(t, "up_to_date", res.Status.Status)
	assert.Contains(t, runner.calls, "opencode upgrade")
	assert.Contains(t, runner.calls, installCmd)
	assert.Contains(t, res.Output, "Could not detect the installation method")
	assert.Contains(t, res.Output, "installed opencode 2.4.2")
}

func TestUpdateClaudeNativeSelfHealsNonNativeLauncher(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	canvasstore.ResetSharedPoolForTest()
	clearProviderVersionCache()
	t.Cleanup(clearProviderVersionCache)

	srv := newSandboxVersionTestServer(t)
	defer srv.Close()

	fs := newStubProviderFS()
	fs.files["/home/fabrik/.local/bin/claude"] = true

	installCmd := "bash -c curl -fsSL https://claude.ai/install.sh | bash"
	updateOut := "⚠ /home/fabrik/.local/bin/claude was not created by the native installer\n" +
		"Run the installer to migrate: curl -fsSL https://claude.ai/install.sh | bash"
	runner := &stubVersionRunner{
		outputs: map[string]string{
			"claude --version": "2.1.63 (Claude Code)",
			"claude update":    updateOut,
			installCmd:         "installer: wrote claude 2.1.332",
		},
	}
	runner.lookPathFn = func(bin string) (string, error) {
		if bin != "claude" {
			return "", errors.New("not found")
		}
		if fs.hasFile("/home/fabrik/.local/bin/claude") {
			return "/home/fabrik/.local/bin/claude", nil
		}
		if _, ok := fs.hasSymlink("/home/fabrik/.local/bin/claude"); ok {
			return "/home/fabrik/.local/bin/claude", nil
		}
		return "", errors.New("not found")
	}
	launcherRemovedBeforeInstall := false
	runner.onRun = func(key string) {
		if key != installCmd {
			return
		}
		launcherRemovedBeforeInstall = !fs.hasFile("/home/fabrik/.local/bin/claude")
		fs.mu.Lock()
		fs.files["/home/fabrik/.claude/versions/2.1.332"] = true
		fs.symlinks["/home/fabrik/.local/bin/claude"] = "/home/fabrik/.claude/versions/2.1.332"
		fs.mu.Unlock()
		runner.mu.Lock()
		runner.outputs["claude --version"] = "2.1.332 (Claude Code)"
		runner.mu.Unlock()
	}

	res, err := installOrUpdateProviderWithDeps(t.Context(), "claude", sandboxTestDeps(srv, runner, fs))
	require.NoError(t, err)
	assert.True(t, launcherRemovedBeforeInstall)
	assert.True(t, res.Success)
	assert.Equal(t, "update", res.Action)
	assert.Equal(t, "2.1.63", res.PreviousVersion)
	assert.Equal(t, "2.1.332", res.CurrentVersion)
	assert.Equal(t, "up_to_date", res.Status.Status)
	assert.Contains(t, runner.calls, "claude update")
	assert.Contains(t, runner.calls, installCmd)
	assert.Contains(t, fs.removed, "/home/fabrik/.local/bin/claude")
	assert.Contains(t, res.Output, "was not created by the native installer")
	assert.Contains(t, res.Output, "installer: wrote claude 2.1.332")
	linkTarget, hasLink := fs.hasSymlink("/home/fabrik/.local/bin/claude")
	assert.True(t, hasLink)
	assert.Equal(t, "/home/fabrik/.claude/versions/2.1.332", linkTarget)
}
