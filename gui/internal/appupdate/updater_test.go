package appupdate

import (
	"archive/tar"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

type fixtureOpts struct {
	tag          string
	version      string
	platformKey  string
	asset        string
	kind         string
	omitManifest bool
	signWith     ed25519.PrivateKey // nil signs with the trusted key
	gate         chan struct{}      // when set, the asset response blocks until closed
}

// fixture is an httptest GitHub-like release feed with a signed manifest.
type fixture struct {
	srv     *httptest.Server
	pub     ed25519.PublicKey
	priv    ed25519.PrivateKey
	payload []byte
	// releaseGate unblocks a gated asset response. Nil when the fixture is not gated.
	releaseGate func()
}

func newFixture(t *testing.T, o fixtureOpts) *fixture {
	t.Helper()
	if o.tag == "" {
		o.tag = "v3.2.0"
	}
	if o.version == "" {
		o.version = "3.2.0"
	}
	if o.platformKey == "" {
		o.platformKey = "windows-amd64"
	}
	if o.asset == "" {
		o.asset = "fabrik-gui-windows-amd64-installer.exe"
	}
	if o.kind == "" {
		o.kind = "nsis"
	}

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	payload := []byte(strings.Repeat("fabrik-gui-installer-bytes-", 12000))
	sum := sha256.Sum256(payload)

	m := Manifest{
		Version:  o.version,
		PubDate:  "2026-12-10T12:00:00Z",
		NotesURL: "https://github.com/ur-wesley/fabrik/releases/tag/" + o.tag,
		Platforms: map[string]PlatformAsset{
			o.platformKey: {Asset: o.asset, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(payload)), Kind: o.kind},
		},
		CLI: map[string]CLIAsset{},
	}
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	signer := priv
	if o.signWith != nil {
		signer = o.signWith
	}

	files := map[string][]byte{o.asset: payload}
	if !o.omitManifest {
		files[manifestAssetName] = raw
		files[manifestSigAssetName] = signBase64(signer, raw)
	}

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/ur-wesley/fabrik/releases/latest":
			var assets []string
			for name := range files {
				assets = append(assets, fmt.Sprintf(`{"name":%q,"browser_download_url":%q}`, name, srv.URL+"/dl/"+name))
			}
			_, _ = fmt.Fprintf(w, `{"tag_name":%q,"html_url":%q,"published_at":"2026-12-01T00:00:00Z","assets":[%s]}`,
				o.tag, "https://github.com/ur-wesley/fabrik/releases/tag/"+o.tag, strings.Join(assets, ","))
		case strings.HasPrefix(r.URL.Path, "/dl/"):
			name := strings.TrimPrefix(r.URL.Path, "/dl/")
			if name == o.asset && o.gate != nil {
				<-o.gate
			}
			body, ok := files[name]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	fx := &fixture{srv: srv, pub: pub, priv: priv, payload: payload}
	if o.gate != nil {
		// Shared by the test and cleanup. Cleanup runs first (LIFO), unblocking handlers before srv.Close.
		var once sync.Once
		fx.releaseGate = func() { once.Do(func() { close(o.gate) }) }
		t.Cleanup(fx.releaseGate)
	}
	return fx
}

// options builds updater Options for goos/goarch with a fixed environment.
func (f *fixture) options(t *testing.T, goos, goarch string, env map[string]string) Options {
	t.Helper()
	return Options{
		APIBase:     f.srv.URL,
		HTTPClient:  f.srv.Client(),
		GOOS:        goos,
		GOARCH:      goarch,
		Now:         nowFixed,
		BypassCache: true,
		TrustedKeys: []ed25519.PublicKey{f.pub},
		StagingRoot: t.TempDir(),
		Getenv:      func(k string) string { return env[k] },
	}
}

type stateLog struct {
	mu     sync.Mutex
	states []State
}

func (l *stateLog) add(s State) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.states = append(l.states, s)
}

func (l *stateLog) snapshot() []State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.states)
}

func waitPhase(t *testing.T, u *Updater, phases ...Phase) State {
	t.Helper()
	var st State
	require.Eventually(t, func() bool {
		st = u.State()
		return slices.Contains(phases, st.Phase)
	}, 10*time.Second, 5*time.Millisecond, "timed out waiting for %v", phases)
	return st
}

func TestUpdaterAvailableThenReady(t *testing.T) {
	fx := newFixture(t, fixtureOpts{})
	log := &stateLog{}
	u := NewUpdater("3.1.0", fx.options(t, "windows", "amd64", nil), log.add)

	st := u.Check(context.Background(), true)
	assert.Equal(t, "update_available", st.Status)
	assert.True(t, st.UpdateAvailable)
	assert.True(t, st.CanSelfUpdate)
	assert.Empty(t, st.UnsupportedReason)
	assert.Equal(t, PhaseAvailable, u.State().Phase)
	assert.Equal(t, "3.2.0", u.State().Version)

	require.NoError(t, u.StartDownload(context.Background()))
	ready := waitPhase(t, u, PhaseReady, PhaseError)
	require.Equal(t, PhaseReady, ready.Phase, "error: %s", ready.Error)
	assert.Equal(t, 100, ready.Percent)
	assert.Equal(t, int64(len(fx.payload)), ready.BytesDone)

	got, err := os.ReadFile(ready.StagedPath)
	require.NoError(t, err)
	assert.Equal(t, fx.payload, got)
	assert.Contains(t, ready.StagedPath, filepath.Join("3.2.0", "fabrik-gui-windows-amd64-installer.exe"))

	var sawProgress, sawVerifying bool
	var lastPercent int
	for _, s := range log.snapshot() {
		if s.Phase == PhaseDownloading && s.BytesDone > 0 && s.BytesDone < s.BytesTotal {
			sawProgress = true
		}
		if s.Phase == PhaseVerifying {
			sawVerifying = true
		}
		lastPercent = s.Percent
	}
	assert.True(t, sawProgress, "expected intermediate download progress events")
	assert.True(t, sawVerifying, "expected a verifying phase event")
	assert.Equal(t, 100, lastPercent)
}

func TestUpdaterStagedFileSkipsDownload(t *testing.T) {
	fx := newFixture(t, fixtureOpts{})
	opts := fx.options(t, "windows", "amd64", nil)
	u := NewUpdater("3.1.0", opts, nil)
	u.Check(context.Background(), true)

	dir, err := StagingDir("3.2.0", opts)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	staged := filepath.Join(dir, "fabrik-gui-windows-amd64-installer.exe")
	require.NoError(t, os.WriteFile(staged, fx.payload, 0o644))

	require.NoError(t, u.StartDownload(context.Background()))
	ready := waitPhase(t, u, PhaseReady, PhaseError)
	require.Equal(t, PhaseReady, ready.Phase, "error: %s", ready.Error)
	assert.Equal(t, staged, ready.StagedPath)
}

func TestUpdaterStartDownloadGuards(t *testing.T) {
	fx := newFixture(t, fixtureOpts{gate: make(chan struct{})})
	u := NewUpdater("3.1.0", fx.options(t, "windows", "amd64", nil), nil)

	assert.ErrorIs(t, u.StartDownload(context.Background()), ErrInvalidState, "idle must not download")

	u.Check(context.Background(), true)
	require.NoError(t, u.StartDownload(context.Background()))
	assert.ErrorIs(t, u.StartDownload(context.Background()), ErrInvalidState, "second download must be rejected")
	assert.Equal(t, PhaseDownloading, u.State().Phase)

	// Checks must not disturb an in-flight download.
	u.Check(context.Background(), true)
	assert.Equal(t, PhaseDownloading, u.State().Phase)

	fx.releaseGate()
	ready := waitPhase(t, u, PhaseReady, PhaseError)
	require.Equal(t, PhaseReady, ready.Phase, "error: %s", ready.Error)
}

func TestUpdaterDownloadRetryAfterError(t *testing.T) {
	fx := newFixture(t, fixtureOpts{})
	opts := fx.options(t, "windows", "amd64", nil)
	u := NewUpdater("3.1.0", opts, nil)
	u.Check(context.Background(), true)

	// Force a failure: a directory at the destination makes the final rename fail.
	dir, err := StagingDir("3.2.0", opts)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "fabrik-gui-windows-amd64-installer.exe"), 0o755))
	require.NoError(t, u.StartDownload(context.Background()))
	failed := waitPhase(t, u, PhaseError, PhaseReady)
	require.Equal(t, PhaseError, failed.Phase)

	// The pending asset is kept, so a retry is allowed from error.
	require.NoError(t, os.RemoveAll(filepath.Join(dir, "fabrik-gui-windows-amd64-installer.exe")))
	require.NoError(t, u.StartDownload(context.Background()))
	ready := waitPhase(t, u, PhaseReady, PhaseError)
	require.Equal(t, PhaseReady, ready.Phase, "error: %s", ready.Error)
}

func TestUpdaterUnsupportedAndErrors(t *testing.T) {
	embedded, err := embeddedKeys()
	require.NoError(t, err)

	cases := []struct {
		name       string
		fixture    fixtureOpts
		goos       string
		goarch     string
		env        map[string]string
		current    string
		wantPhase  Phase
		wantReason string
		wantErr    string
	}{
		{
			name:       "no_manifest_asset",
			fixture:    fixtureOpts{omitManifest: true},
			goos:       "windows",
			goarch:     "amd64",
			wantPhase:  PhaseUnsupported,
			wantReason: reasonNoManifest,
		},
		{
			name:       "linux_deb_without_appimage_env",
			fixture:    fixtureOpts{platformKey: "linux-amd64", asset: "fabrik-gui-linux-amd64.AppImage", kind: "appimage"},
			goos:       "linux",
			goarch:     "amd64",
			env:        map[string]string{},
			wantPhase:  PhaseUnsupported,
			wantReason: reasonPackageManaged,
		},
		{
			name:      "linux_appimage_is_supported",
			fixture:   fixtureOpts{platformKey: "linux-amd64", asset: "fabrik-gui-linux-amd64.AppImage", kind: "appimage"},
			goos:      "linux",
			goarch:    "amd64",
			env:       map[string]string{"APPIMAGE": "/opt/Fabrik.AppImage"},
			wantPhase: PhaseAvailable,
		},
		{
			name:       "platform_missing",
			fixture:    fixtureOpts{platformKey: "darwin-arm64", asset: "fabrik-gui-darwin-arm64.app.tar.gz", kind: "app-tar"},
			goos:       "windows",
			goarch:     "amd64",
			wantPhase:  PhaseUnsupported,
			wantReason: "no self-update package for windows-amd64",
		},
		{
			name:       "unknown_kind",
			fixture:    fixtureOpts{kind: "msi"},
			goos:       "windows",
			goarch:     "amd64",
			wantPhase:  PhaseUnsupported,
			wantReason: `unknown install kind "msi"`,
		},
		{
			name:       "dev_build",
			fixture:    fixtureOpts{},
			goos:       "windows",
			goarch:     "amd64",
			current:    "dev",
			wantPhase:  PhaseUnsupported,
			wantReason: reasonDevBuild,
		},
		{
			name:      "bad_signature_is_error_not_unsupported",
			fixture:   fixtureOpts{signWith: mustOtherKey(t)},
			goos:      "windows",
			goarch:    "amd64",
			wantPhase: PhaseError,
			wantErr:   "signature",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := newFixture(t, tc.fixture)
			opts := fx.options(t, tc.goos, tc.goarch, tc.env)
			current := tc.current
			if current == "" {
				current = "3.1.0"
			}
			u := NewUpdater(current, opts, nil)
			st := u.Check(context.Background(), true)

			s := u.State()
			assert.Equal(t, tc.wantPhase, s.Phase)
			assert.Equal(t, tc.wantReason, s.UnsupportedReason)
			assert.Equal(t, tc.wantPhase != PhaseUnsupported, st.CanSelfUpdate)
			assert.Equal(t, tc.wantReason, st.UnsupportedReason)
			if tc.wantErr != "" {
				assert.Contains(t, s.Error, tc.wantErr)
			}
		})
	}

	t.Run("no_embedded_keys_is_unsupported", func(t *testing.T) {
		if len(embedded) > 0 {
			t.Skip("update-pubkeys.txt now embeds keys; the no-key path is covered by TestVerifyManifest")
		}
		fx := newFixture(t, fixtureOpts{})
		opts := fx.options(t, "windows", "amd64", nil)
		opts.TrustedKeys = nil
		u := NewUpdater("3.1.0", opts, nil)
		st := u.Check(context.Background(), true)
		assert.Equal(t, PhaseUnsupported, u.State().Phase)
		assert.Equal(t, reasonNoSigningKey, st.UnsupportedReason)
		assert.False(t, st.CanSelfUpdate)
	})
}

func TestUpdaterNetworkFailureKeepsStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	base := srv.URL
	srv.Close()

	u := NewUpdater("3.1.0", Options{
		APIBase:     base,
		HTTPClient:  &http.Client{Timeout: 2 * time.Second},
		GOOS:        "windows",
		GOARCH:      "amd64",
		Now:         nowFixed,
		BypassCache: true,
		TrustedKeys: []ed25519.PublicKey{make(ed25519.PublicKey, ed25519.PublicKeySize)},
		Getenv:      func(string) string { return "" },
	}, nil)
	st := u.Check(context.Background(), true)
	assert.Equal(t, "unknown", st.Status)
	assert.Equal(t, "3.1.0", st.CurrentVersion)
	assert.NotEmpty(t, st.Error)
	assert.Equal(t, PhaseError, u.State().Phase)
	assert.NotEmpty(t, u.State().Error)
}

func TestUpdaterFakeModeCanSelfUpdate(t *testing.T) {
	// Seam-only env: no network, and never touches the real process environment.
	u := NewUpdater("3.1.0", Options{GOOS: "linux", GOARCH: "amd64", Now: nowFixed, BypassCache: true,
		Getenv: func(k string) string {
			if k == "FABRIK_CANVAS_FAKE" {
				return "1"
			}
			return ""
		}}, nil)
	st := u.Check(context.Background(), true)
	assert.True(t, st.UpdateAvailable)
	assert.True(t, st.CanSelfUpdate, "fake mode must report self-update support")
	assert.Equal(t, PhaseAvailable, u.State().Phase)
}

func TestFetchManifestFeedOverride(t *testing.T) {
	fx := newFixture(t, fixtureOpts{})
	// The feed serves the signed manifest directly, with no release assets listed.
	manifest := sampleManifest("3.2.0")
	raw := mustMarshal(t, manifest)
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gui-update.json":
			_, _ = w.Write(raw)
		case "/gui-update.json.sig":
			_, _ = w.Write(signBase64(fx.priv, raw))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(feed.Close)

	opts := fx.options(t, "windows", "amd64", map[string]string{feedEnv: feed.URL + "/"})
	m, err := FetchManifest(context.Background(), releaseWithoutAssets(), opts)
	require.NoError(t, err)
	assert.Equal(t, "3.2.0", m.Version)
}

func TestFetchManifestWithoutAssetsIsNoManifest(t *testing.T) {
	fx := newFixture(t, fixtureOpts{})
	opts := fx.options(t, "windows", "amd64", nil)
	_, err := FetchManifest(context.Background(), releaseWithoutAssets(), opts)
	assert.ErrorIs(t, err, ErrNoManifest)
}

func TestFetchLimitedRejectsOversizedBody(t *testing.T) {
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(make([]byte, maxManifestBytes+1))
	}))
	t.Cleanup(big.Close)
	_, err := fetchLimited(context.Background(), big.Client(), big.URL, maxManifestBytes)
	assert.Error(t, err)
}

// mustOtherKey returns a private key that does not match the fixture's trusted key.
func mustOtherKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return priv
}

func releaseWithoutAssets() canvasapi.FabrikRelease {
	return canvasapi.FabrikRelease{Tag: "v3.2.0"}
}

// spawnRecorder replaces Options.Spawn so tests never start real processes.
type spawnRecorder struct {
	calls []spawnCall
}

type spawnCall struct {
	name string
	args []string
	raw  string
}

func (r *spawnRecorder) spawn(name string, args []string, raw string) error {
	r.calls = append(r.calls, spawnCall{name: name, args: args, raw: raw})
	return nil
}

// cliRecorder replaces Options.UpdateCLI and records the requested pin.
type cliRecorder struct {
	result  CLIUpdate
	err     error
	calls   int
	version string
	sha     string
}

func (c *cliRecorder) update(_ context.Context, version, sha string) (CLIUpdate, error) {
	c.calls++
	c.version = version
	c.sha = sha
	return c.result, c.err
}

// readyUpdater returns an Updater already in PhaseReady whose staged file holds staged.
func readyUpdater(t *testing.T, opts Options, kind, version, asset string, staged []byte) *Updater {
	t.Helper()
	stagedPath := filepath.Join(t.TempDir(), "staged", asset)
	require.NoError(t, os.MkdirAll(filepath.Dir(stagedPath), 0o755))
	require.NoError(t, os.WriteFile(stagedPath, staged, 0o600))
	sum := sha256.Sum256(staged)
	u := NewUpdater("3.2.0", opts, nil)
	u.pending = &pendingUpdate{
		version:   version,
		asset:     asset,
		sha256:    hex.EncodeToString(sum[:]),
		size:      int64(len(staged)),
		kind:      kind,
		cliSHA256: "cafe" + strings.Repeat("0", 60),
	}
	u.state = State{Phase: PhaseReady, Version: version, StagedPath: stagedPath}
	return u
}

func writeTestFile(t *testing.T, p, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
}

func readTestFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	require.NoError(t, err)
	return string(b)
}

func TestApplyRequiresReadyState(t *testing.T) {
	u := NewUpdater("3.2.0", Options{StagingRoot: t.TempDir()}, nil)
	relaunch, err := u.Apply(context.Background())
	assert.ErrorIs(t, err, ErrInvalidState)
	assert.Nil(t, relaunch)
	assert.Equal(t, PhaseIdle, u.State().Phase)
}

func TestApplyCLIFailureLeavesGUIUntouched(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Fabrik.AppImage")
	writeTestFile(t, target, "old-image")
	spawns := &spawnRecorder{}
	cli := &cliRecorder{err: errors.New("download blocked")}
	opts := Options{
		StagingRoot: filepath.Join(dir, "staging"),
		GOOS:        "linux",
		Getenv:      func(k string) string { return map[string]string{"APPIMAGE": target}[k] },
		Spawn:       spawns.spawn,
		UpdateCLI:   cli.update,
	}
	u := readyUpdater(t, opts, "appimage", "3.3.0", "fabrik-gui-linux-amd64.AppImage", []byte("new-image"))

	relaunch, err := u.Apply(context.Background())
	require.Error(t, err)
	assert.Nil(t, relaunch)
	st := u.State()
	assert.Equal(t, PhaseError, st.Phase)
	assert.Contains(t, st.Error, "CLI update to 3.3.0 failed")
	assert.Equal(t, "old-image", readTestFile(t, target))
	assert.Empty(t, spawns.calls)
	_, statErr := os.Stat(target + ".old")
	assert.True(t, os.IsNotExist(statErr))
}

func TestApplyUnmanagedCLISetsNoticeAndContinues(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Fabrik.AppImage")
	writeTestFile(t, target, "old-image")
	spawns := &spawnRecorder{}
	cli := &cliRecorder{result: CLIUpdate{Managed: false, Path: `C:\npm\fabrik.cmd`}}
	opts := Options{
		StagingRoot: filepath.Join(dir, "staging"),
		GOOS:        "linux",
		Getenv:      func(k string) string { return map[string]string{"APPIMAGE": target}[k] },
		Spawn:       spawns.spawn,
		UpdateCLI:   cli.update,
	}
	u := readyUpdater(t, opts, "appimage", "3.3.0", "fabrik-gui-linux-amd64.AppImage", []byte("new-image"))

	relaunch, err := u.Apply(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "3.3.0", cli.version)
	assert.Equal(t, "cafe"+strings.Repeat("0", 60), cli.sha)
	assert.Equal(t, "CLI at "+`C:\npm\fabrik.cmd`+" is not managed by Fabrik; update it with `fabrik self-update`.",
		u.State().CLINotice)
	assert.Equal(t, "new-image", readTestFile(t, target))
	assert.Equal(t, "old-image", readTestFile(t, target+".old"))

	require.NoError(t, relaunch())
	require.Len(t, spawns.calls, 1)
	assert.Equal(t, target, spawns.calls[0].name)
	assert.Empty(t, spawns.calls[0].args)
}

func TestApplyAppImageUnsetIsUnsupportedBeforeCLI(t *testing.T) {
	cli := &cliRecorder{}
	opts := Options{
		StagingRoot: t.TempDir(),
		GOOS:        "linux",
		Getenv:      func(string) string { return "" },
		UpdateCLI:   cli.update,
	}
	u := readyUpdater(t, opts, "appimage", "3.3.0", "fabrik-gui-linux-amd64.AppImage", []byte("new"))

	_, err := u.Apply(context.Background())
	require.Error(t, err)
	st := u.State()
	assert.Equal(t, PhaseUnsupported, st.Phase)
	assert.Contains(t, st.UnsupportedReason, "AppImage")
	assert.Equal(t, 0, cli.calls, "CLI must not be touched when the GUI cannot be updated")
}

func TestApplyStagedFileMustMatchManifest(t *testing.T) {
	cli := &cliRecorder{}
	opts := Options{StagingRoot: t.TempDir(), GOOS: "windows", UpdateCLI: cli.update}
	u := readyUpdater(t, opts, "nsis", "3.3.0", "fabrik-gui-windows-amd64-installer.exe", []byte("good"))
	writeTestFile(t, u.State().StagedPath, "tampered")

	_, err := u.Apply(context.Background())
	require.Error(t, err)
	assert.Equal(t, PhaseError, u.State().Phase)
	assert.Equal(t, 0, cli.calls)
}

func TestApplyNSISSpawnsInstallerWithRawCmdLine(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "Fabrik GUI", "fabrik-gui.exe")
	spawns := &spawnRecorder{}
	cli := &cliRecorder{result: CLIUpdate{Managed: true, Path: `C:\bin\fabrik.exe`}}
	opts := Options{
		StagingRoot: filepath.Join(root, "staging"),
		GOOS:        "windows",
		Executable:  func() (string, error) { return exe, nil },
		Spawn:       spawns.spawn,
		UpdateCLI:   cli.update,
	}
	u := readyUpdater(t, opts, "nsis", "3.3.0", "fabrik-gui-windows-amd64-installer.exe", []byte("installer"))

	installer := filepath.Join(os.TempDir(), "fabrik-gui-update-3.3.0.exe")
	t.Cleanup(func() { _ = os.Remove(installer) })

	relaunch, err := u.Apply(context.Background())
	require.NoError(t, err)
	assert.Empty(t, u.State().CLINotice, "managed CLI must not produce a notice")
	assert.Equal(t, "installer", readTestFile(t, installer))
	assert.Empty(t, spawns.calls, "spawn happens on relaunch, not during Apply")

	require.NoError(t, relaunch())
	require.Len(t, spawns.calls, 1)
	want := `"` + installer + `" /S /UPDATE /D=` + filepath.Dir(exe)
	assert.Equal(t, want, spawns.calls[0].raw)
	assert.Equal(t, installer, spawns.calls[0].name)
	assert.Empty(t, spawns.calls[0].args)

	pending, err := readMarker(opts, pendingFile)
	require.NoError(t, err)
	assert.Equal(t, "3.3.0", pending.Version)
	assert.Equal(t, "3.2.0", pending.FromVersion)
}

func TestApplyAppTarSwapsBundleAndOpensIt(t *testing.T) {
	root := t.TempDir()
	bundle := filepath.Join(root, "Applications", "Fabrik GUI.app")
	bin := filepath.Join(bundle, "Contents", "MacOS", "bin")
	writeTestFile(t, bin, "old-bundle")
	archive := buildTarGz(t, []tarEntry{
		{name: "Fabrik GUI.app/Contents/MacOS/bin", typeflag: tar.TypeReg, mode: 0o755, body: "new-bundle"},
	})
	staged, err := os.ReadFile(archive)
	require.NoError(t, err)

	spawns := &spawnRecorder{}
	cli := &cliRecorder{result: CLIUpdate{Managed: true}}
	opts := Options{
		StagingRoot: filepath.Join(root, "staging"),
		GOOS:        "darwin",
		Executable:  func() (string, error) { return bin, nil },
		Spawn:       spawns.spawn,
		UpdateCLI:   cli.update,
	}
	u := readyUpdater(t, opts, "app-tar", "3.3.0", "fabrik-gui-darwin-arm64.app.tar.gz", staged)

	relaunch, err := u.Apply(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "new-bundle", readTestFile(t, bin))
	assert.Equal(t, "old-bundle", readTestFile(t, filepath.Join(bundle+".old", "Contents", "MacOS", "bin")))
	_, statErr := os.Stat(filepath.Join(root, "Applications", stageDirPrefix+"3.3.0"))
	assert.True(t, os.IsNotExist(statErr), "extraction dir must be removed")

	require.NoError(t, relaunch())
	require.Len(t, spawns.calls, 1)
	assert.Equal(t, "open", spawns.calls[0].name)
	assert.Equal(t, []string{"-n", bundle}, spawns.calls[0].args)
}

func TestConfirmStartupPromotesPendingToPrevious(t *testing.T) {
	root := t.TempDir()
	stagingRoot := filepath.Join(root, "staging")
	target := filepath.Join(root, "Fabrik.AppImage")
	backup := target + ".old"
	writeTestFile(t, backup, "old-image")
	writeTestFile(t, target, "new-image")
	writeTestFile(t, filepath.Join(stagingRoot, "3.2.0", "fabrik-gui.AppImage"), "x")
	writeTestFile(t, filepath.Join(stagingRoot, "3.3.0", "fabrik-gui.AppImage"), "x")
	writeTestFile(t, filepath.Join(root, stageDirPrefix+"3.3.0", "junk"), "x")

	opts := Options{
		StagingRoot: stagingRoot,
		GOOS:        "linux",
		Getenv:      func(k string) string { return map[string]string{"APPIMAGE": target}[k] },
	}
	require.NoError(t, writeMarker(opts, pendingFile, installMarker{
		Version: "3.3.0", FromVersion: "3.2.0", Path: target, Backup: backup, Time: time.Now(),
	}))

	require.NoError(t, ConfirmStartup("v3.3.0", opts))

	_, err := os.Stat(filepath.Join(stagingRoot, pendingFile))
	assert.True(t, os.IsNotExist(err), "pending marker must be consumed")
	prev, err := readMarker(opts, previousFile)
	require.NoError(t, err)
	assert.Equal(t, "3.2.0", prev.Version)
	assert.Equal(t, backup, prev.Backup)
	assert.Equal(t, "old-image", readTestFile(t, backup), "backup is kept for restore")
	_, err = os.Stat(filepath.Join(stagingRoot, "3.2.0"))
	assert.True(t, os.IsNotExist(err), "old staging dir must be cleaned")
	_, err = os.Stat(filepath.Join(stagingRoot, "3.3.0"))
	assert.NoError(t, err, "current staging dir is kept")
	_, err = os.Stat(filepath.Join(root, stageDirPrefix+"3.3.0"))
	assert.True(t, os.IsNotExist(err), "stale extraction dir must be removed")

	u := NewUpdater("3.3.0", opts, nil)
	assert.True(t, u.PreviousVersionAvailable())

	spawns := &spawnRecorder{}
	opts.Spawn = spawns.spawn
	u = NewUpdater("3.3.0", opts, nil)
	relaunch, err := u.RestorePreviousVersion()
	require.NoError(t, err)
	assert.Equal(t, "old-image", readTestFile(t, target))
	assert.False(t, u.PreviousVersionAvailable(), "previous marker is consumed by the restore")
	require.NoError(t, relaunch())
	require.Len(t, spawns.calls, 1)
	assert.Equal(t, target, spawns.calls[0].name)
}

func TestConfirmStartupDropsStalePending(t *testing.T) {
	opts := Options{StagingRoot: t.TempDir(), GOOS: "linux", Getenv: func(string) string { return "" }}
	require.NoError(t, writeMarker(opts, pendingFile, installMarker{Version: "3.4.0", Backup: "/nowhere.old"}))

	require.NoError(t, ConfirmStartup("3.3.0", opts))

	_, err := readMarker(opts, pendingFile)
	assert.ErrorIs(t, err, os.ErrNotExist)
	_, err = readMarker(opts, previousFile)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestRestorePreviousUnsupportedOnWindows(t *testing.T) {
	opts := Options{StagingRoot: t.TempDir(), GOOS: "windows"}
	require.NoError(t, writeMarker(opts, previousFile, installMarker{Version: "3.2.0", Path: "x", Backup: "y"}))
	u := NewUpdater("3.3.0", opts, nil)
	assert.False(t, u.PreviousVersionAvailable())
	_, err := u.RestorePreviousVersion()
	assert.ErrorContains(t, err, "release page")
}
