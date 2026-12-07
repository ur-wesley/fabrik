package appupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultMaxDownloadBytes caps a single GUI asset download.
const DefaultMaxDownloadBytes int64 = 512 << 20

// Progress throttling: a callback fires at most every progressInterval, and only
// once the percentage has moved by at least one point. The final 100% call is
// always delivered.
const progressInterval = 250 * time.Millisecond

var (
	// ErrChecksumMismatch means the downloaded bytes do not match the signed sha256.
	ErrChecksumMismatch = errors.New("appupdate: downloaded file checksum mismatch")
	// ErrSizeMismatch means the downloaded byte count differs from the signed size.
	ErrSizeMismatch = errors.New("appupdate: downloaded file size mismatch")
	// ErrTooLarge means the asset exceeds the allowed maximum size.
	ErrTooLarge = errors.New("appupdate: download exceeds size limit")
)

// Download streams url into dest. Bytes go to dest+".part" while the sha256 is
// computed. Size and hash are checked against the signed manifest values before
// the file is fsynced and renamed to dest. On a mismatch the .part file is removed.
//
// onProgress (may be nil) receives throttled updates. It is called with
// done == total once the body has been fully read, before the hash check.
func Download(
	ctx context.Context,
	url, dest string,
	wantSHA256 string,
	wantSize int64,
	maxBytes int64,
	client *http.Client,
	onProgress func(done, total int64),
) error {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxDownloadBytes
	}
	if wantSize <= 0 {
		return fmt.Errorf("appupdate: download %s: expected size must be positive", url)
	}
	if wantSize > maxBytes {
		return fmt.Errorf("%w: %d bytes > %d", ErrTooLarge, wantSize, maxBytes)
	}
	want := strings.ToLower(strings.TrimSpace(wantSHA256))
	if len(want) != sha256.Size*2 {
		return fmt.Errorf("appupdate: download %s: expected sha256 must be 64 hex characters", url)
	}
	if client == nil {
		client = &http.Client{}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("appupdate: build download request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("appupdate: download %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("appupdate: download %s: HTTP %d", url, resp.StatusCode)
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("appupdate: create staging dir: %w", err)
	}
	part := dest + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("appupdate: create %s: %w", part, err)
	}
	fail := func(cause error) error {
		_ = f.Close()
		_ = os.Remove(part)
		return cause
	}

	hash := sha256.New()
	buf := make([]byte, 64<<10)
	var done int64
	var lastEmit time.Time
	var lastPct int
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > wantSize {
				return fail(fmt.Errorf("%w: more than the signed %d bytes", ErrSizeMismatch, wantSize))
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return fail(fmt.Errorf("appupdate: write %s: %w", part, err))
			}
			_, _ = hash.Write(buf[:n])
			pct := int(done * 100 / wantSize)
			if done < wantSize && onProgress != nil && pct-lastPct >= 1 && time.Since(lastEmit) >= progressInterval {
				onProgress(done, wantSize)
				lastEmit, lastPct = time.Now(), pct
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return fail(fmt.Errorf("appupdate: read download %s: %w", url, readErr))
		}
	}

	if onProgress != nil && done == wantSize {
		onProgress(done, wantSize)
	}
	if done != wantSize {
		return fail(fmt.Errorf("%w: got %d bytes, want %d", ErrSizeMismatch, done, wantSize))
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want {
		return fail(ErrChecksumMismatch)
	}
	if err := f.Sync(); err != nil {
		return fail(fmt.Errorf("appupdate: fsync %s: %w", part, err))
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("appupdate: close %s: %w", part, err)
	}
	if err := os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("appupdate: rename %s: %w", part, err)
	}
	return nil
}

// fileMatches reports whether path exists with exactly size bytes and the given sha256.
func fileMatches(path, wantSHA256 string, size int64) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() != size {
		return false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, err
	}
	return hex.EncodeToString(h.Sum(nil)) == strings.ToLower(strings.TrimSpace(wantSHA256)), nil
}

// stagingRoot returns Options.StagingRoot, or <UserCacheDir>/fabrik/updates.
func stagingRoot(opts Options) (string, error) {
	if opts.StagingRoot != "" {
		return opts.StagingRoot, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("appupdate: resolve user cache dir: %w", err)
	}
	return filepath.Join(base, "fabrik", "updates"), nil
}

// StagingDir returns the directory that holds downloads for version. The version
// becomes a path element, so anything that is not a plain name is rejected.
func StagingDir(version string, opts Options) (string, error) {
	v := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if v == "" || v == "." || v == ".." || filepath.Base(v) != v || strings.ContainsAny(v, `/\`) {
		return "", fmt.Errorf("appupdate: unsafe staging version %q", version)
	}
	root, err := stagingRoot(opts)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, v), nil
}

// CleanupStaging removes every staged version directory except keepVersion.
// A missing staging root is not an error.
func CleanupStaging(keepVersion string, opts Options) error {
	root, err := stagingRoot(opts)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("appupdate: read staging root: %w", err)
	}
	keep := strings.TrimPrefix(strings.TrimSpace(keepVersion), "v")
	var firstErr error
	for _, e := range entries {
		if !e.IsDir() || e.Name() == keep {
			continue
		}
		if err := os.RemoveAll(filepath.Join(root, e.Name())); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("appupdate: remove staged %s: %w", e.Name(), err)
		}
	}
	return firstErr
}
