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
	DownloadBase string
	HTTPClient   *http.Client
	PlatformKey  func() (string, error)
	ManagedPath  string
	CustomPath   string
}

// InstallOrUpdate downloads the pinned rtk release asset, verifies its SHA-256
// against checksums.txt (fail-closed), and swaps it into ~/.fabrik/bin/rtk[.exe].
func InstallOrUpdate(ctx context.Context, opts InstallOptions) (Status, error) {
	d, err := deps.Load()
	if err != nil {
		return Status{}, err
	}
	key, asset, target, err := resolveInstallTarget(opts, d)
	if err != nil {
		return Status{}, err
	}

	base, checksumFile, client, restore := installClient(opts, d)
	defer restore()

	wantHash, err := fetchWantHash(ctx, client, base, checksumFile, asset)
	if err != nil {
		return Status{}, err
	}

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

func installClient(opts InstallOptions, d deps.Deps) (string, string, *http.Client, func()) {
	base := strings.TrimRight(opts.DownloadBase, "/")
	if base == "" {
		base = fmt.Sprintf("https://github.com/%s/releases/download/%s", d.RTK.Repo, d.RTK.Tag)
	}
	checksumFile := d.RTK.ChecksumFile
	if checksumFile == "" {
		checksumFile = "checksums.txt"
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	prevClient := download.Client
	download.Client = client
	return base, checksumFile, client, func() { download.Client = prevClient }
}

func fetchWantHash(
	ctx context.Context,
	client *http.Client,
	base, checksumFile, asset string,
) (string, error) {
	checksumsText, err := fetchText(ctx, client, base+"/"+checksumFile)
	if err != nil {
		return "", fmt.Errorf("fetch rtk checksums: %w", err)
	}
	wantHash, ok := parseChecksumForAsset(checksumsText, asset)
	if !ok {
		return "", fmt.Errorf("checksum missing for %s in %s", asset, checksumFile)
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
		return "", err
	}
	if !strings.EqualFold(gotHash, wantHash) {
		return "", fmt.Errorf("rtk checksum mismatch for %s: got %s want %s", asset, gotHash, wantHash)
	}
	return archiveWithExt, nil
}

func fetchText(ctx context.Context, client *http.Client, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort response cleanup; read result carries any failure.
		resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: status %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func parseChecksumForAsset(body, asset string) (string, bool) {
	for _, line := range strings.Split(body, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = filepath.Base(name)
		if name == asset && len(fields[0]) == 64 {
			return strings.ToLower(fields[0]), true
		}
	}
	return "", false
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
