package rtk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/deps"
	"github.com/ur-wesley/fabrik/cli/internal/download"
	"github.com/ur-wesley/fabrik/cli/internal/platform"
)

// InstallOptions configures checksum-verified rtk installation into ~/.fabrik/bin.
type InstallOptions struct {
	// PinnedSHA256 overrides the embedded deps.json digests (tests only).
	PinnedSHA256 map[string]string
	HTTPClient   *http.Client
	PlatformKey  func() (string, error)
	DownloadBase string
	ManagedPath  string
	CustomPath   string
}

// InstallOrUpdate downloads the pinned rtk release asset, verifies its SHA-256
// against the repo-pinned digest in deps.json (fail-closed), and swaps it into
// ~/.fabrik/bin/rtk[.exe]. Upstream checksums.txt is never trusted.
func InstallOrUpdate(ctx context.Context, opts InstallOptions) (Status, error) {
	d, err := deps.Load()
	if err != nil {
		return Status{}, err
	}
	key, asset, target, err := resolveInstallTarget(opts, d)
	if err != nil {
		return Status{}, err
	}
	wantHash, err := pinnedSHA256(d, opts, key)
	if err != nil {
		return Status{}, err
	}

	base, restore := installClient(opts, d)
	defer restore()

	archiveWithExt, err := stageVerifiedArchive(ctx, base, asset, wantHash)
	if err != nil {
		return Status{}, err
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort temp cleanup; install result carries any failure.
		os.Remove(archiveWithExt)
	}()

	binName := platform.BinaryName(strings.SplitN(key, "_", 2)[0], d.RTK.Binary)
	extracted, err := download.ExtractBinary(archiveWithExt, binName)
	if err != nil {
		return Status{}, fmt.Errorf("extract %s: %w", asset, err)
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort temp cleanup; install result carries any failure.
		os.RemoveAll(filepath.Dir(extracted))
	}()

	if err := copyBinaryAtomic(extracted, target); err != nil {
		return Status{}, fmt.Errorf("install rtk to %s: %w", target, err)
	}
	return CheckWithOptions(ctx, true, false, false, ResolveOptions{
		CustomPath:  opts.CustomPath,
		ManagedPath: target,
	}), nil
}

func resolveInstallTarget(opts InstallOptions, d deps.Deps) (string, string, string, error) {
	keyFn := opts.PlatformKey
	if keyFn == nil {
		keyFn = platform.Current
	}
	key, err := keyFn()
	if err != nil {
		return "", "", "", err
	}
	asset, ok := d.RTK.Assets[key]
	if !ok || asset == "" {
		return "", "", "", fmt.Errorf("no prebuilt rtk release asset for %s (install via cargo install rtk)", key)
	}
	target := opts.ManagedPath
	if target == "" {
		target, err = ManagedBinPath()
		if err != nil {
			return "", "", "", err
		}
	}
	return key, asset, target, nil
}

func installClient(opts InstallOptions, d deps.Deps) (string, func()) {
	base := strings.TrimRight(opts.DownloadBase, "/")
	if base == "" {
		base = fmt.Sprintf("https://github.com/%s/releases/download/%s", d.RTK.Repo, d.RTK.Tag)
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	prevClient := download.Client
	download.Client = client
	return base, func() { download.Client = prevClient }
}

// pinnedSHA256 returns the repo-pinned digest for key, failing closed when the
// pin is missing or malformed.
func pinnedSHA256(d deps.Deps, opts InstallOptions, key string) (string, error) {
	pins := d.RTK.SHA256
	if opts.PinnedSHA256 != nil {
		pins = opts.PinnedSHA256
	}
	wantHash := strings.ToLower(strings.TrimSpace(pins[key]))
	if wantHash == "" {
		return "", fmt.Errorf("no pinned sha256 for rtk %s (%s); refusing to install", d.RTK.Version, key)
	}
	decoded, err := hex.DecodeString(wantHash)
	if err != nil || len(decoded) != sha256.Size {
		return "", fmt.Errorf("invalid pinned sha256 for rtk %s (%s): %q", d.RTK.Version, key, pins[key])
	}
	return wantHash, nil
}

func stageVerifiedArchive(ctx context.Context, base, asset, wantHash string) (string, error) {
	archivePath, err := download.Get(ctx, base+"/"+asset)
	if err != nil {
		return "", fmt.Errorf("download %s: %w", asset, err)
	}
	ext := ".tar.gz"
	if strings.HasSuffix(strings.ToLower(asset), ".zip") {
		ext = ".zip"
	}
	archiveWithExt := archivePath + ext
	if renameErr := os.Rename(archivePath, archiveWithExt); renameErr != nil {
		//nolint:errcheck,gosec // best-effort cleanup; rename error carries the failure.
		os.Remove(archivePath)
		return "", renameErr
	}

	gotHash, err := fileSHA256(archiveWithExt)
	if err != nil {
		//nolint:errcheck,gosec // best-effort cleanup; hash error carries the failure.
		os.Remove(archiveWithExt)
		return "", err
	}
	if !strings.EqualFold(gotHash, wantHash) {
		//nolint:errcheck,gosec // best-effort cleanup; checksum mismatch carries the failure.
		os.Remove(archiveWithExt)
		return "", fmt.Errorf("rtk checksum mismatch for %s: got %s want %s", asset, gotHash, wantHash)
	}
	return archiveWithExt, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path) // #nosec G304 -- path is a verified download staging file, not user input.
	if err != nil {
		return "", err
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort file cleanup; hash result carries any failure.
		f.Close()
	}()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
