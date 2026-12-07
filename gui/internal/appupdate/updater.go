package appupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// Phase is the GUI self-update state exposed to the frontend.
type Phase string

const (
	PhaseIdle        Phase = "idle"
	PhaseChecking    Phase = "checking"
	PhaseAvailable   Phase = "available"
	PhaseDownloading Phase = "downloading"
	PhaseVerifying   Phase = "verifying"
	PhaseReady       Phase = "ready"
	PhaseApplying    Phase = "applying"
	PhaseError       Phase = "error"
	PhaseUnsupported Phase = "unsupported"
)

// Unsupported reasons. The frontend shows these verbatim.
const (
	reasonDevBuild       = "development build"
	reasonNoSigningKey   = "no update signing key embedded"
	reasonNoManifest     = "release has no update manifest"
	reasonPackageManaged = "installed via package manager"
)

// ErrInvalidState is returned when an operation is not allowed in the current phase.
var ErrInvalidState = errors.New("appupdate: operation not allowed in the current update state")

// State is the payload of the "app-update:progress" event and of GetAppUpdateState.
type State struct {
	Phase             Phase  `json:"phase"`
	Version           string `json:"version,omitempty"`
	Percent           int    `json:"percent"`
	BytesDone         int64  `json:"bytes_done"`
	BytesTotal        int64  `json:"bytes_total"`
	Error             string `json:"error,omitempty"`
	UnsupportedReason string `json:"unsupported_reason,omitempty"`
	// CLINotice explains why the CLI was not updated alongside the app.
	CLINotice  string `json:"cli_notice,omitempty"`
	StagedPath string `json:"-"`
}

// pendingUpdate is the verified, signed description of the asset to download.
type pendingUpdate struct {
	version string
	asset   string
	url     string
	sha256  string
	size    int64
	kind    string
	// cliSHA256 is the manifest hash of the CLI binary for this platform.
	cliSHA256 string
}

// Updater runs the check → download → verify state machine. It is safe for
// concurrent use. Every state change is passed to emit, outside the lock.
type Updater struct {
	currentVersion string
	opts           Options
	emit           func(State)

	mu          sync.Mutex
	state       State
	pending     *pendingUpdate
	downloading bool
}

// NewUpdater builds an Updater for currentVersion. emit may be nil.
func NewUpdater(currentVersion string, opts Options, emit func(State)) *Updater {
	return &Updater{
		currentVersion: currentVersion,
		opts:           opts,
		emit:           emit,
		state:          State{Phase: PhaseIdle},
	}
}

// State returns a snapshot of the current state.
func (u *Updater) State() State {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}

// Check probes the release feed, and when an update is available fetches and
// verifies the signed manifest. Network failures set PhaseError but still return
// a status. A staged, ready update is kept while it remains the latest version.
func (u *Updater) Check(ctx context.Context, force bool) AppUpdateStatus {
	st, rel := checkWithRelease(ctx, u.currentVersion, force, u.opts)
	if u.busy() || u.keepsReady(st) {
		return u.decorate(st)
	}
	if fakeMode(u.opts) {
		// Frontend mock mode: no manifest or keys exist, but the UI must still see
		// a self-updatable install.
		u.update(func(s *State) {
			u.pending = nil
			*s = State{Phase: PhaseIdle}
			if st.UpdateAvailable {
				s.Phase = PhaseAvailable
				s.Version = st.LatestVersion
			}
		})
		return u.decorate(st)
	}
	if reason := u.staticUnsupportedReason(st.Status); reason != "" {
		u.setUnsupported(reason)
	} else if st.Status == "unknown" {
		u.update(func(s *State) {
			u.pending = nil
			*s = State{Phase: PhaseError, Error: st.Error}
		})
	} else if !st.UpdateAvailable {
		u.update(func(s *State) {
			u.pending = nil
			*s = State{Phase: PhaseIdle}
		})
	} else {
		u.prepareAvailable(ctx, st, rel)
	}
	return u.decorate(st)
}

// StartDownload begins the background download of the available update. It is
// allowed from PhaseAvailable, or from PhaseError after a failed download. It
// returns immediately; progress arrives through emit. A second call while a
// download is running returns ErrInvalidState.
func (u *Updater) StartDownload(ctx context.Context) error {
	u.mu.Lock()
	allowed := !u.downloading && u.pending != nil &&
		(u.state.Phase == PhaseAvailable || u.state.Phase == PhaseError)
	if !allowed {
		u.mu.Unlock()
		return ErrInvalidState
	}
	p := *u.pending
	u.downloading = true
	u.state = State{Phase: PhaseDownloading, Version: p.version, BytesTotal: p.size}
	st := u.state
	u.mu.Unlock()

	u.notify(st)
	// The download must outlive the RPC call that started it.
	go u.runDownload(context.WithoutCancel(ctx), p)
	return nil
}

func (u *Updater) runDownload(ctx context.Context, p pendingUpdate) {
	path, err := u.fetchAsset(ctx, p)
	if err != nil {
		u.update(func(s *State) {
			u.downloading = false
			*s = State{Phase: PhaseError, Version: p.version, Error: err.Error()}
		})
		return
	}
	u.update(func(s *State) {
		u.downloading = false
		*s = State{
			Phase:      PhaseReady,
			Version:    p.version,
			Percent:    100,
			BytesDone:  p.size,
			BytesTotal: p.size,
			StagedPath: path,
		}
	})
}

// fetchAsset returns the staged path for p, reusing an existing verified file.
func (u *Updater) fetchAsset(ctx context.Context, p pendingUpdate) (string, error) {
	dir, err := StagingDir(p.version, u.opts)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(dir, p.asset)
	if ok, err := fileMatches(dest, p.sha256, p.size); err == nil && ok {
		return dest, nil
	}
	err = Download(ctx, p.url, dest, p.sha256, p.size, 0, u.opts.HTTPClient,
		func(done, total int64) {
			u.update(func(s *State) {
				s.Phase = PhaseDownloading
				if done >= total {
					// Body fully read: the remaining work is the hash check and rename.
					s.Phase = PhaseVerifying
				}
				s.BytesDone = done
				s.BytesTotal = total
				s.Percent = percent(done, total)
			})
		})
	if err != nil {
		return "", err
	}
	return dest, nil
}

// prepareAvailable fetches and verifies the manifest for the newer release and
// records the pending asset, or sets the phase to unsupported/error.
func (u *Updater) prepareAvailable(ctx context.Context, st AppUpdateStatus, rel *canvasapi.FabrikRelease) {
	if rel == nil {
		u.setError("release metadata unavailable")
		return
	}
	m, err := FetchManifest(ctx, *rel, u.opts)
	switch {
	case errors.Is(err, ErrNoManifest):
		u.setUnsupported(reasonNoManifest)
		return
	case errors.Is(err, ErrNoTrustedKeys):
		u.setUnsupported(reasonNoSigningKey)
		return
	case err != nil:
		u.setError(err.Error())
		return
	}

	goos, goarch := u.opts.platform()
	key := goos + "-" + goarch
	pa, err := m.PlatformFor(key)
	if err != nil {
		u.setUnsupported(fmt.Sprintf("no self-update package for %s", key))
		return
	}
	if !knownKind(pa.Kind) {
		u.setUnsupported(fmt.Sprintf("unknown install kind %q", pa.Kind))
		return
	}
	url, ok := assetURL(*rel, pa.Asset, u.opts)
	if !ok {
		u.setError(fmt.Sprintf("%v: %s", ErrAssetMissing, pa.Asset))
		return
	}

	u.update(func(s *State) {
		u.pending = &pendingUpdate{
			version:   m.Version,
			asset:     pa.Asset,
			url:       url,
			sha256:    pa.SHA256,
			size:      pa.Size,
			kind:      pa.Kind,
			cliSHA256: m.CLI[key].SHA256,
		}
		*s = State{Phase: PhaseAvailable, Version: m.Version}
	})
}

// staticUnsupportedReason reports install-level blockers that do not depend on
// the network. It returns "" when self-update is possible.
func (u *Updater) staticUnsupportedReason(status string) string {
	if status == "dev" {
		return reasonDevBuild
	}
	keys, err := u.opts.trustedKeys()
	if err != nil {
		return fmt.Sprintf("invalid embedded update keys: %v", err)
	}
	if len(keys) == 0 {
		return reasonNoSigningKey
	}
	goos, _ := u.opts.platform()
	if goos == "linux" && u.opts.getenv("APPIMAGE") == "" {
		return reasonPackageManaged
	}
	return ""
}

func (u *Updater) setUnsupported(reason string) {
	u.update(func(s *State) {
		u.pending = nil
		*s = State{Phase: PhaseUnsupported, UnsupportedReason: reason}
	})
}

func (u *Updater) setError(msg string) {
	u.update(func(s *State) {
		u.pending = nil
		*s = State{Phase: PhaseError, Error: msg}
	})
}

// busy reports whether a download or apply owns the state machine.
func (u *Updater) busy() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.downloading || u.state.Phase == PhaseApplying
}

// keepsReady reports whether a staged update should survive this check.
func (u *Updater) keepsReady(st AppUpdateStatus) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state.Phase != PhaseReady {
		return false
	}
	return st.Status == "unknown" || (st.UpdateAvailable && st.LatestVersion == u.state.Version)
}

// decorate fills the install-capability fields from the current state.
func (u *Updater) decorate(st AppUpdateStatus) AppUpdateStatus {
	s := u.State()
	st.CanSelfUpdate = s.Phase != PhaseUnsupported
	st.UnsupportedReason = s.UnsupportedReason
	return st
}

// update applies mutate under the lock, then emits the resulting state.
func (u *Updater) update(mutate func(s *State)) {
	u.mu.Lock()
	mutate(&u.state)
	st := u.state
	u.mu.Unlock()
	u.notify(st)
}

func (u *Updater) notify(st State) {
	if u.emit != nil {
		u.emit(st)
	}
}

func fakeMode(opts Options) bool {
	return opts.getenv("FABRIK_CANVAS_FAKE") == "1"
}

func knownKind(kind string) bool {
	switch kind {
	case "nsis", "app-tar", "appimage":
		return true
	default:
		return false
	}
}

func percent(done, total int64) int {
	if total <= 0 {
		return 0
	}
	return int(done * 100 / total)
}

// Marker files kept in the staging root.
const (
	// pendingFile is written just before an update is applied. ConfirmStartup
	// promotes it when the new version starts.
	pendingFile = "pending.json"
	// previousFile records the kept previous copy that RestorePreviousVersion uses.
	previousFile = "previous.json"
	// stageDirPrefix names the scratch directory extracted next to the installed bundle.
	stageDirPrefix = ".fabrik-gui-update-"
)

// installMarker is the JSON payload of pendingFile and previousFile.
type installMarker struct {
	Version     string    `json:"version"`
	FromVersion string    `json:"from_version,omitempty"`
	Path        string    `json:"path,omitempty"`
	Backup      string    `json:"backup,omitempty"`
	Time        time.Time `json:"time"`
}

// Apply installs the staged update. It returns the function that starts the new
// build; the caller quits this process after relaunch returns nil.
//
// Apply is allowed only from PhaseReady. The order is: re-verify the staged file,
// check that the install location is writable, update the GUI-managed CLI to the
// manifest version (aborting the GUI update on failure), then swap the app.
// Install-level blockers are reported as PhaseUnsupported before the CLI is touched.
func (u *Updater) Apply(ctx context.Context) (func() error, error) {
	u.mu.Lock()
	ready := u.state.Phase == PhaseReady && !u.downloading && u.pending != nil
	if !ready {
		u.mu.Unlock()
		return nil, ErrInvalidState
	}
	pend := *u.pending
	staged := u.state.StagedPath
	u.state = State{Phase: PhaseApplying, Version: pend.version}
	st := u.state
	u.mu.Unlock()
	u.notify(st)

	goos, _ := u.opts.platform()
	exe, err := u.executable()
	if err != nil {
		return u.failApply(pend.version, fmt.Errorf("locate running app: %w", err))
	}
	target, reason := installTarget(pend.kind, goos, exe, u.opts)
	if reason != "" {
		return u.unsupportedApply(reason)
	}
	if target != "" && !dirWritable(filepath.Dir(target)) {
		return u.unsupportedApply("app folder is not writable; download the update manually")
	}
	if ok, verr := fileMatches(staged, pend.sha256, pend.size); verr != nil || !ok {
		return u.failApply(pend.version, fmt.Errorf("staged update failed verification; check for updates again"))
	}

	if u.opts.UpdateCLI == nil {
		return u.failApply(pend.version, errors.New("CLI updater is not configured"))
	}
	cli, err := u.opts.UpdateCLI(ctx, pend.version, pend.cliSHA256)
	if err != nil {
		return u.failApply(pend.version, fmt.Errorf("CLI update to %s failed; the app was not updated: %w", pend.version, err))
	}
	notice := ""
	if !cli.Managed {
		notice = cliNotice(cli.Path)
	}
	u.update(func(s *State) { s.CLINotice = notice })

	var launch func() error
	switch pend.kind {
	case "nsis":
		launch, err = u.applyNSIS(pend, staged, exe)
	case "app-tar":
		launch, err = u.applyAppTar(pend, staged, target)
	case "appimage":
		launch, err = u.applyAppImage(pend, staged, target)
	}
	if err != nil {
		return u.failApply(pend.version, fmt.Errorf("app update to %s failed after the CLI was updated: %w", pend.version, err))
	}
	return func() error {
		if lerr := launch(); lerr != nil {
			u.update(func(s *State) {
				*s = State{
					Phase:     PhaseError,
					Version:   pend.version,
					CLINotice: s.CLINotice,
					Error:     fmt.Sprintf("update installed but the new build could not start: %v", lerr),
				}
			})
			return lerr
		}
		return nil
	}, nil
}

// installTarget returns the path that the swap replaces ("" for nsis) or a
// blocker reason when this install cannot be self-updated.
func installTarget(kind, goos, exe string, opts Options) (string, string) {
	switch {
	case kind == "nsis" && goos == "windows":
		return "", ""
	case kind == "app-tar" && goos == "darwin":
		bundle, err := macBundleRoot(exe)
		if err != nil {
			return "", "not running from an app bundle; download the update manually"
		}
		return bundle, ""
	case kind == "appimage" && goos == "linux":
		p := opts.getenv("APPIMAGE")
		if p == "" {
			return "", "not running from an AppImage; download the update manually"
		}
		return p, ""
	default:
		return "", fmt.Sprintf("install kind %q is not supported on %s", kind, goos)
	}
}

// applyNSIS copies the verified installer to the temp dir. The installer runs
// after this process exits, waits for the old GUI, and relaunches it.
func (u *Updater) applyNSIS(pend pendingUpdate, staged, exe string) (func() error, error) {
	installer := filepath.Join(os.TempDir(), "fabrik-gui-update-"+pend.version+".exe")
	if err := copyFile(staged, installer, 0o755); err != nil {
		return nil, fmt.Errorf("copy installer: %w", err)
	}
	if err := u.writeMarker(pendingFile, installMarker{Version: pend.version, FromVersion: u.currentVersion}); err != nil {
		return nil, err
	}
	cmdline := windowsInstallerCmdLine(installer, filepath.Dir(exe))
	return func() error { return u.spawn(installer, nil, cmdline) }, nil
}

// applyAppTar extracts the bundle next to the installed one and swaps it in.
func (u *Updater) applyAppTar(pend pendingUpdate, staged, bundle string) (func() error, error) {
	stageDir := filepath.Join(filepath.Dir(bundle), stageDirPrefix+pend.version)
	_ = os.RemoveAll(stageDir)
	defer func() { _ = os.RemoveAll(stageDir) }()
	if err := extractTarGz(staged, stageDir); err != nil {
		return nil, err
	}
	newBundle, err := findAppBundle(stageDir)
	if err != nil {
		return nil, err
	}
	if err := u.writeMarker(pendingFile, installMarker{
		Version: pend.version, FromVersion: u.currentVersion, Path: bundle, Backup: bundle + ".old",
	}); err != nil {
		return nil, err
	}
	// The swap replaces the old backup, so any previous.json that points at it is stale now.
	u.removeMarker(previousFile)
	if _, err := swapBundle(bundle, newBundle); err != nil {
		u.removeMarker(pendingFile)
		return nil, err
	}
	return func() error { return u.spawn("open", []string{"-n", bundle}, "") }, nil
}

// applyAppImage swaps the AppImage file at $APPIMAGE and starts the new one.
func (u *Updater) applyAppImage(pend pendingUpdate, staged, target string) (func() error, error) {
	if err := u.writeMarker(pendingFile, installMarker{
		Version: pend.version, FromVersion: u.currentVersion, Path: target, Backup: target + ".old",
	}); err != nil {
		return nil, err
	}
	// The swap replaces the old backup, so any previous.json that points at it is stale now.
	u.removeMarker(previousFile)
	if _, err := swapFile(target, staged); err != nil {
		u.removeMarker(pendingFile)
		return nil, err
	}
	return func() error { return u.spawn(target, nil, "") }, nil
}

func (u *Updater) failApply(version string, err error) (func() error, error) {
	u.update(func(s *State) {
		*s = State{Phase: PhaseError, Version: version, Error: err.Error(), CLINotice: s.CLINotice}
	})
	return nil, err
}

func (u *Updater) unsupportedApply(reason string) (func() error, error) {
	u.setUnsupported(reason)
	return nil, errors.New(reason)
}

func (u *Updater) executable() (string, error) {
	if u.opts.Executable != nil {
		return u.opts.Executable()
	}
	return os.Executable()
}

func (u *Updater) spawn(name string, args []string, rawCmdLine string) error {
	if u.opts.Spawn != nil {
		return u.opts.Spawn(name, args, rawCmdLine)
	}
	return spawnDetached(name, args, rawCmdLine)
}

func (u *Updater) writeMarker(name string, m installMarker) error {
	m.Time = time.Now().UTC()
	return writeMarker(u.opts, name, m)
}

func (u *Updater) removeMarker(name string) {
	_ = removeMarker(u.opts, name)
}

func cliNotice(path string) string {
	if path == "" {
		return "CLI is not managed by Fabrik; update it with `fabrik self-update`."
	}
	return fmt.Sprintf("CLI at %s is not managed by Fabrik; update it with `fabrik self-update`.", path)
}

// ConfirmStartup runs once at GUI startup. It is non-fatal: the caller logs the error.
//
// When pending.json names currentVersion, the update succeeded. The marker is
// promoted to previous.json (the kept backup enables RestorePreviousVersion).
// Any other pending marker is stale and removed. Then stale staging directories
// are removed, both in the staging root and next to the installed bundle.
func ConfirmStartup(currentVersion string, opts Options) error {
	cur := normVersion(currentVersion)
	var errs []error

	pending, err := readMarker(opts, pendingFile)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		removeMarker(opts, pendingFile)
		errs = append(errs, fmt.Errorf("discard unreadable pending update: %w", err))
	case normVersion(pending.Version) == cur:
		if pending.Backup != "" {
			prev := installMarker{
				Version: pending.FromVersion, Path: pending.Path, Backup: pending.Backup, Time: pending.Time,
			}
			if werr := writeMarker(opts, previousFile, prev); werr != nil {
				errs = append(errs, werr)
			}
		}
		if rerr := removeMarker(opts, pendingFile); rerr != nil {
			errs = append(errs, rerr)
		}
	default:
		if rerr := removeMarker(opts, pendingFile); rerr != nil {
			errs = append(errs, rerr)
		}
	}

	if dir := updateLocation(opts); dir != "" {
		if rerr := removeStageDirs(dir); rerr != nil {
			errs = append(errs, rerr)
		}
	}
	if cerr := CleanupStaging(cur, opts); cerr != nil {
		errs = append(errs, cerr)
	}
	return errors.Join(errs...)
}

// updateLocation returns the directory that holds the installed bundle or
// AppImage on macOS and Linux, or "" elsewhere.
func updateLocation(opts Options) string {
	goos, _ := opts.platform()
	switch goos {
	case "darwin":
		exe, err := (&Updater{opts: opts}).executable()
		if err != nil {
			return ""
		}
		bundle, err := macBundleRoot(exe)
		if err != nil {
			return ""
		}
		return filepath.Dir(bundle)
	case "linux":
		if p := opts.getenv("APPIMAGE"); p != "" {
			return filepath.Dir(p)
		}
	}
	return ""
}

// removeStageDirs deletes leftover extraction directories in dir.
func removeStageDirs(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("appupdate: read %s: %w", dir, err)
	}
	var errs []error
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), stageDirPrefix) {
			continue
		}
		if rerr := os.RemoveAll(filepath.Join(dir, e.Name())); rerr != nil {
			errs = append(errs, fmt.Errorf("appupdate: remove stale %s: %w", e.Name(), rerr))
		}
	}
	return errors.Join(errs...)
}

// PreviousVersionAvailable reports whether a kept previous copy can be restored.
// It is always false on Windows, where the installer replaces the app in place.
func (u *Updater) PreviousVersionAvailable() bool {
	goos, _ := u.opts.platform()
	if goos == "windows" {
		return false
	}
	m, err := readMarker(u.opts, previousFile)
	if err != nil || m.Backup == "" {
		return false
	}
	_, err = os.Stat(m.Backup)
	return err == nil
}

// RestorePreviousVersion swaps the kept previous copy back into place and returns
// the function that starts it. The caller quits this process after relaunch
// returns nil. The copy that is replaced is deleted, so only one restore is possible.
func (u *Updater) RestorePreviousVersion() (func() error, error) {
	u.mu.Lock()
	busy := u.downloading || u.state.Phase == PhaseApplying
	u.mu.Unlock()
	if busy {
		return nil, ErrInvalidState
	}
	goos, _ := u.opts.platform()
	if goos == "windows" {
		return nil, errors.New("reinstall the previous installer from the release page")
	}
	m, err := readMarker(u.opts, previousFile)
	if err != nil || m.Backup == "" || m.Path == "" {
		return nil, errors.New("no previous version is available to restore")
	}
	if _, err := os.Stat(m.Backup); err != nil {
		return nil, errors.New("the previous copy is no longer on disk")
	}

	tmp := m.Path + ".restore-tmp"
	_ = os.RemoveAll(tmp)
	if err := os.Rename(m.Path, tmp); err != nil {
		return nil, fmt.Errorf("appupdate: move current copy aside: %w", err)
	}
	if err := os.Rename(m.Backup, m.Path); err != nil {
		if rbErr := os.Rename(tmp, m.Path); rbErr != nil {
			return nil, fmt.Errorf("appupdate: restore previous copy: %w; putting the current copy back also failed: %w",
				err, rbErr)
		}
		return nil, fmt.Errorf("appupdate: restore previous copy: %w", err)
	}
	_ = os.RemoveAll(tmp)
	u.removeMarker(previousFile)

	if goos == "darwin" {
		return func() error { return u.spawn("open", []string{"-n", m.Path}, "") }, nil
	}
	return func() error { return u.spawn(m.Path, nil, "") }, nil
}

func normVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func writeMarker(opts Options, name string, m installMarker) error {
	root, err := stagingRoot(opts)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("appupdate: create staging root: %w", err)
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("appupdate: encode %s: %w", name, err)
	}
	dest := filepath.Join(root, name)
	tmp := dest + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("appupdate: write %s: %w", name, err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("appupdate: commit %s: %w", name, err)
	}
	return nil
}

func readMarker(opts Options, name string) (installMarker, error) {
	root, err := stagingRoot(opts)
	if err != nil {
		return installMarker{}, err
	}
	raw, err := os.ReadFile(filepath.Join(root, name)) //nolint:gosec // G304: fixed marker name in the staging root
	if err != nil {
		return installMarker{}, err
	}
	var m installMarker
	if err := json.Unmarshal(raw, &m); err != nil {
		return installMarker{}, fmt.Errorf("appupdate: parse %s: %w", name, err)
	}
	return m, nil
}

func removeMarker(opts Options, name string) error {
	root, err := stagingRoot(opts)
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(root, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("appupdate: remove %s: %w", name, err)
	}
	return nil
}
