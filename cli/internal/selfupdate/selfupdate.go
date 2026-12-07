// Package selfupdate implements `fabrik self-update`.
//
// Fail-closed: the release must ship a <asset>.sha256 file or the update
// is refused. Swap is platform-specific (see swap_unix.go / swap_windows.go):
// Unix renames the running binary aside, Windows stages the new binary and
// uses a detached helper when the running .exe is locked (reboot-scheduled
// replace only as a last resort). After a direct swap the installed binary is
// run with `version`; on mismatch or failure the previous binary is restored.
package selfupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/platform"
	"github.com/ur-wesley/fabrik/cli/internal/ui"
	"github.com/ur-wesley/fabrik/cli/internal/version"
)

// Repo hosting the CLI releases.
const (
	Owner = "ur-wesley"
	Repo  = "fabrik"
)

const (
	userAgent     = "fabrik-selfupdate"
	defaultAPI    = "https://api.github.com"
	defaultDL     = "https://github.com"
	verifyTimeout = 10 * time.Second
)

// maxDownloadBytes caps release asset downloads. A var so tests can shrink it.
//
//nolint:gochecknoglobals // test seam for download cap
var maxDownloadBytes int64 = 256 << 20

var (
	// ErrReleaseNotFound means the requested release (or its asset download) does not exist (HTTP 404).
	ErrReleaseNotFound = errors.New("release not found")
	// ErrAssetMissing means the release exists but has no asset for this platform.
	ErrAssetMissing = errors.New("release asset missing")
)

// swapFn is the platform swap (swap_unix.go / swap_windows.go); a var so tests can stub it.
//
//nolint:gochecknoglobals // test seam for platform swap
var swapFn = swap

// Config mirrors the CLI flags.
type Config struct {
	WantVersion       string // --version: pin tag; set means direct download (no API call). Default: latest
	CheckOnly         bool   // --check: report only
	ExactVersion      bool   // with WantVersion: install whenever current != wanted (allows downgrade)
	Yes               bool
	DryRun            bool
	AllowFreshInstall bool // allow installing when Deps.ExecPath does not exist yet
	// ExpectedSHA256 optionally pins the binary's sha256 (hex, case-insensitive) on top of
	// the release .sha256 file. Callers that hold a signed manifest pass its hash here.
	ExpectedSHA256 string
}

// Deps are injectable seams.
//
//nolint:govet // fieldalignment: injectable test seams, layout churn not worth it
type Deps struct {
	Out io.Writer
	// APIBase overrides the GitHub API (tests). Default https://api.github.com.
	APIBase string
	// DownloadBase overrides https://github.com for direct asset downloads (tests).
	DownloadBase string
	// Client for API + download. Defaults to a 5-minute client.
	Client *http.Client
	// ExecPath is the running binary. Defaults to os.Executable.
	ExecPath string
	// PlatformKey resolves the asset suffix. Defaults to platform.Current.
	PlatformKey func() (string, error)
	// Current version. Defaults to version.Get().
	Current string
	// VerifyRun runs `<exe> version` on the installed binary and returns its
	// combined output. Defaults to a 10s-timeout exec.
	VerifyRun func(ctx context.Context, exe string) (string, error)
	// OnPending is called with the note when the swap was staged for a
	// deferred replace (Windows helper). Optional.
	OnPending func(note string)
}

func (d *Deps) defaults() error {
	if d.Out == nil {
		d.Out = os.Stdout
	}
	if d.APIBase == "" {
		d.APIBase = defaultAPI
	}
	if d.DownloadBase == "" {
		d.DownloadBase = defaultDL
	}
	if d.Client == nil {
		d.Client = &http.Client{Timeout: 5 * time.Minute}
	}
	if d.ExecPath == "" {
		p, err := os.Executable()
		if err != nil {
			return fmt.Errorf("locate executable: %w", err)
		}
		d.ExecPath = p
	}
	if d.PlatformKey == nil {
		d.PlatformKey = platform.Current
	}
	if d.Current == "" {
		d.Current = version.Get()
	}
	if d.VerifyRun == nil {
		d.VerifyRun = defaultVerifyRun
	}
	return nil
}

// Release is a GitHub release with asset download URLs by name.
type Release struct {
	Assets      map[string]string
	Tag         string
	HTMLURL     string
	PublishedAt string
}

// githubToken returns GITHUB_TOKEN or GH_TOKEN (first non-empty), if set.
func githubToken() string {
	for _, k := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// get issues a GET. Only API requests carry the GitHub token and Accept header;
// downloads (which may be on other hosts) never do.
func (d *Deps) get(ctx context.Context, url string, api bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if api {
		req.Header.Set("Accept", "application/vnd.github+json")
		if tok := githubToken(); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	resp, err := d.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	return resp, nil
}

func (d *Deps) latest(ctx context.Context) (Release, error) {
	url := strings.TrimSuffix(d.APIBase, "/") + "/repos/" + Owner + "/" + Repo + "/releases/latest"
	resp, err := d.get(ctx, url, true)
	if err != nil {
		return Release{}, err
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			return
		}
	}()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Release{}, fmt.Errorf("GET %s: %w", url, ErrReleaseNotFound)
	case resp.StatusCode != http.StatusOK:
		return Release{}, fmt.Errorf("GET %s: status %s", url, resp.Status)
	}
	var v struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return Release{}, err
	}
	if v.TagName == "" {
		return Release{}, fmt.Errorf("release has empty tag_name")
	}
	r := Release{Tag: v.TagName, Assets: map[string]string{}, HTMLURL: v.HTMLURL, PublishedAt: v.PublishedAt}
	for _, a := range v.Assets {
		r.Assets[a.Name] = a.URL
	}
	return r, nil
}

// assetName is the canonical fabrik release asset name for key (platform
// package): the single impl for self-update binaries, so naming cannot drift
// from the release workflow matrix.
func assetName(key string) (string, error) {
	return platform.SelfUpdateAssetName(key)
}

// newer reports whether want is newer than cur. Non-semver cur (dev builds)
// counts as outdated so dev binaries can self-update.
func newer(cur, want string) bool {
	cur, want = norm(cur), norm(want)
	if !semver.IsValid(cur) {
		return true
	}
	if !semver.IsValid(want) {
		return false
	}
	return semver.Compare(cur, want) < 0
}

// LatestRelease fetches the latest GitHub release for the CLI repo.
func LatestRelease(ctx context.Context, d Deps) (Release, error) {
	if err := d.defaults(); err != nil {
		return Release{}, err
	}
	return d.latest(ctx)
}

// IsNewerSemver reports whether want is strictly newer than cur using semver.
// Unlike newer, a non-semver cur (dev builds, empty) returns false so dev
// builds never nag as outdated.
func IsNewerSemver(cur, want string) bool {
	cur, want = norm(cur), norm(want)
	if !semver.IsValid(cur) {
		return false
	}
	if !semver.IsValid(want) {
		return false
	}
	return semver.Compare(cur, want) < 0
}

func norm(v string) string {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return v
}

// needsInstall decides whether tag should be installed over d.Current.
// Exact pinning installs on any difference (downgrade included); otherwise
// only a newer tag is installed.
func (d *Deps) needsInstall(cfg Config, tag string) bool {
	if cfg.ExactVersion && cfg.WantVersion != "" {
		return norm(d.Current) != norm(tag)
	}
	return newer(d.Current, tag)
}

// isPackageManagerInstall reports whether path lives in a node_modules tree
// (npm/bun global install), whose files a package manager owns.
func isPackageManagerInstall(path string) bool {
	hasNodeModules := func(candidate string) bool {
		p := strings.ToLower(strings.ReplaceAll(candidate, `\`, "/"))
		return strings.Contains(p, "/node_modules/")
	}
	if hasNodeModules(path) {
		return true
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return hasNodeModules(resolved)
	}
	return false
}

// CheckNotPackageManaged returns an actionable error when exe was installed by
// npm/bun, where self-update would overwrite a package-manager-owned binary.
func CheckNotPackageManaged(exe string) error {
	if isPackageManagerInstall(exe) {
		return errors.New(
			"fabrik was installed via npm/bun; update with: " +
				"npm i -g @ur-wesley/fabrik@latest (or bun add -g @ur-wesley/fabrik@latest)",
		)
	}
	return nil
}

// isNonInteractive mirrors the conditions under which ui.Confirm auto-answers
// yes without prompting (CI, go test, piped stdin). Self-update swaps the
// running binary, so it requires explicit --yes in that case (like reset)
// instead of auto-confirming.
func isNonInteractive() bool {
	if flag.Lookup("test.v") != nil || os.Getenv("CI") != "" {
		return true
	}
	if f, err := os.Stdin.Stat(); err == nil && (f.Mode()&os.ModeCharDevice) == 0 {
		return true
	}
	return false
}

// assetURLs returns the binary and checksum download URLs for name. Direct
// mode builds them from DownloadBase; otherwise they come from the API release.
func (d *Deps) assetURLs(rel Release, name string, direct bool) (string, string, error) {
	if direct {
		base := strings.TrimSuffix(d.DownloadBase, "/") + "/" + Owner + "/" + Repo + "/releases/download/" + rel.Tag + "/"
		return base + name, base + name + ".sha256", nil
	}
	assetURL, ok := rel.Assets[name]
	if !ok {
		return "", "", fmt.Errorf("release %s has no asset %s: %w", rel.Tag, name, ErrAssetMissing)
	}
	sumURL, ok := rel.Assets[name+".sha256"]
	if !ok {
		return "", "", fmt.Errorf("release %s has no checksum %s — refusing to update", rel.Tag, name+".sha256")
	}
	return assetURL, sumURL, nil
}

// Update resolves, verifies, and installs the update.
func Update(ctx context.Context, cfg Config, d Deps) error {
	if err := d.defaults(); err != nil {
		return err
	}
	out := d.Out
	direct := cfg.WantVersion != ""

	var rel Release
	if direct {
		rel = Release{Tag: cfg.WantVersion}
	} else {
		var err error
		rel, err = d.latest(ctx)
		if err != nil {
			return err
		}
	}
	if !d.needsInstall(cfg, rel.Tag) {
		if _, err := fmt.Fprintf(out, "fabrik %s is up to date (%s)\n", d.Current, rel.Tag); err != nil {
			return err
		}
		return nil
	}
	if _, err := fmt.Fprintf(out, "Update available: %s -> %s\n", d.Current, rel.Tag); err != nil {
		return err
	}
	if cfg.CheckOnly {
		return nil
	}

	key, err := d.PlatformKey()
	if err != nil {
		return err
	}
	name, err := assetName(key)
	if err != nil {
		return err
	}
	assetURL, sumURL, err := d.assetURLs(rel, name, direct)
	if err != nil {
		return err
	}

	// Destructive swap: never rely on ui.Confirm's non-interactive auto-yes
	// (CI, go test, piped stdin). Require explicit --yes instead, like reset.
	if !cfg.Yes && isNonInteractive() {
		return fmt.Errorf(
			"self-update requires --yes in non-interactive mode (no TTY); "+
				"re-run with --yes to install %s",
			rel.Tag,
		)
	}
	if !ui.Confirm(fmt.Sprintf("Install %s?", rel.Tag), cfg.Yes) {
		return fmt.Errorf("declined")
	}
	if cfg.DryRun {
		if _, fprintfErr := fmt.Fprintf(out, "dry-run: download %s -> swap %s\n", assetURL, d.ExecPath); fprintfErr != nil {
			return fprintfErr
		}
		return nil
	}

	bin, err := d.fetch(ctx, assetURL)
	if err != nil {
		return err
	}
	defer func() {
		if rmErr := os.Remove(bin); rmErr != nil && !os.IsNotExist(rmErr) {
			return
		}
	}()
	sum, err := d.fetch(ctx, sumURL)
	if err != nil {
		if errors.Is(err, ErrReleaseNotFound) {
			return fmt.Errorf("release %s has no checksum %s: %w", rel.Tag, name+".sha256", ErrAssetMissing)
		}
		return err
	}
	defer func() {
		if rmErr := os.Remove(sum); rmErr != nil && !os.IsNotExist(rmErr) {
			return
		}
	}()
	if verifyErr := verify(bin, sum); verifyErr != nil {
		return verifyErr
	}
	if cfg.ExpectedSHA256 != "" {
		if pinErr := verifyPinnedSHA256(bin, cfg.ExpectedSHA256); pinErr != nil {
			return pinErr
		}
	}
	if cfg.AllowFreshInstall {
		if _, statErr := os.Stat(d.ExecPath); errors.Is(statErr, os.ErrNotExist) {
			if freshErr := installFresh(d.ExecPath, bin); freshErr != nil {
				return freshErr
			}
			if verifyErr := d.verifyInstalled(ctx, d.ExecPath, rel.Tag); verifyErr != nil {
				if rmErr := os.Remove(d.ExecPath); rmErr != nil && !os.IsNotExist(rmErr) {
					return rmErr
				}
				return fmt.Errorf("new binary failed verification; rolled back: %w", verifyErr)
			}
			if _, fprintfErr := fmt.Fprintf(out, "Installed %s at %s\n", rel.Tag, d.ExecPath); fprintfErr != nil {
				return fprintfErr
			}
			return nil
		}
	}
	note, err := swapFn(d.ExecPath, bin)
	if err != nil {
		return err
	}
	if note != "" {
		// Deferred replace (Windows helper): the new binary is not in place yet, so it cannot be verified now.
		if _, err := fmt.Fprintf(out, "Update to %s pending: %s\n", rel.Tag, note); err != nil {
			return err
		}
		if d.OnPending != nil {
			d.OnPending(note)
		}
		return nil
	} else if verifyErr := d.verifyInstalled(ctx, d.ExecPath, rel.Tag); verifyErr != nil {
		if rbErr := rollbackSwap(d.ExecPath); rbErr != nil {
			return fmt.Errorf("new binary failed verification (%w); rollback also failed: %w", verifyErr, rbErr)
		}
		return fmt.Errorf("new binary failed verification; rolled back: %w", verifyErr)
	}
	if _, err := fmt.Fprintf(out, "Updated to %s (previous binary kept at %s.old)\n", rel.Tag, d.ExecPath); err != nil {
		return err
	}
	return nil
}

// verifyInstalled runs `<exe> version` and checks that it reports tag.
func (d *Deps) verifyInstalled(ctx context.Context, exe, tag string) error {
	out, err := d.VerifyRun(ctx, exe)
	if err != nil {
		return fmt.Errorf("run %s version: %w", exe, err)
	}
	want := strings.TrimPrefix(tag, "v")
	for _, f := range strings.Fields(out) {
		if strings.TrimPrefix(f, "v") == want {
			return nil
		}
	}
	return fmt.Errorf("version output %q does not report %s", strings.TrimSpace(out), want)
}

func defaultVerifyRun(ctx context.Context, exe string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()
	//nolint:gosec // G204: runs the installed binary for verification
	cmd := exec.CommandContext(cctx, exe, "version")
	iexec.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// rollbackSwap restores the previous binary (exe.old) over exe.
func rollbackSwap(exe string) error {
	return os.Rename(exe+".old", exe)
}

// installFresh atomically places bin at dst when dst does not yet exist.
func installFresh(dst, bin string) error {
	if err := os.MkdirAll(filepath.Dir(dst), fileutil.DirPerm); err != nil {
		return fmt.Errorf("create install dir: %w", err)
	}
	staged := dst + ".new"
	if rmErr := os.Remove(staged); rmErr != nil && !os.IsNotExist(rmErr) {
		return rmErr
	}
	if err := fileutil.CopyFile(bin, staged, fileutil.ExePerm); err != nil {
		return fmt.Errorf("stage binary: %w", err)
	}
	if err := os.Rename(staged, dst); err != nil {
		if rmErr := os.Remove(staged); rmErr != nil && !os.IsNotExist(rmErr) {
			return rmErr
		}
		return fmt.Errorf("install binary: %w", err)
	}
	return nil
}

// fetch downloads url into a temp file (capped at maxDownloadBytes) and returns its path.
func (d *Deps) fetch(ctx context.Context, url string) (string, error) {
	resp, err := d.get(ctx, url, false)
	if err != nil {
		return "", err
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			return
		}
	}()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", fmt.Errorf("GET %s: %w", url, ErrReleaseNotFound)
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("GET %s: status %s", url, resp.Status)
	}
	f, err := os.CreateTemp("", "fabrik-update-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err == nil && n > maxDownloadBytes {
		err = fmt.Errorf("GET %s: download too large (limit %d bytes)", url, maxDownloadBytes)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		if rmErr := os.Remove(name); rmErr != nil && !os.IsNotExist(rmErr) {
			return "", rmErr
		}
		return "", err
	}
	return name, nil
}

// verifyPinnedSHA256 checks bin against an explicitly expected hex digest.
func verifyPinnedSHA256(bin, expectedHex string) error {
	want, err := hex.DecodeString(strings.TrimSpace(expectedHex))
	if err != nil || len(want) != sha256.Size {
		return fmt.Errorf("malformed pinned sha256 %q", expectedHex)
	}
	//nolint:gosec // G304: binary file from our own temp download
	raw, err := os.ReadFile(filepath.Clean(bin))
	if err != nil {
		return err
	}
	got := sha256.Sum256(raw)
	if !bytes.Equal(got[:], want) {
		return fmt.Errorf("pinned sha256 mismatch, refusing to update")
	}
	return nil
}

// verify checks the sha256sum file ("<hex>  <filename>") against bin.
func verify(bin, sumFile string) error {
	cleanSum := filepath.Clean(sumFile)
	//nolint:gosec // G304: checksum file from our own temp download
	raw, err := os.ReadFile(cleanSum)
	if err != nil {
		return err
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return fmt.Errorf("empty checksum file")
	}
	want, err := hex.DecodeString(fields[0])
	if err != nil || len(want) != sha256.Size {
		return fmt.Errorf("malformed checksum file")
	}
	cleanBin := filepath.Clean(bin)
	//nolint:gosec // G304: binary file from our own temp download
	f, err := os.Open(cleanBin)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); cerr != nil {
			return
		}
	}()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if string(h.Sum(nil)) != string(want) {
		return fmt.Errorf("checksum mismatch — refusing to update")
	}
	return nil
}
