package wiki

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
)

// sourcesDirName is the content-addressed snapshot store under a wiki output directory.
const sourcesDirName = ".sources"

// sourcesGitignore keeps snapshot blobs out of git. The wiki directory is only ever a cache.
const sourcesGitignore = "*\n"

// SaveSnapshots stores the content of each cited source file under <outDir>/.sources/<sha256>.
// hashes maps repo-relative paths to their sha256. Blobs that already exist are left untouched,
// so identical content is stored once. Paths that escape repoRoot are skipped. A file whose
// content no longer matches its recorded hash (edited since it was hashed) is also skipped, so
// the next update sees the snapshot as missing instead of diffing against the wrong bytes.
func SaveSnapshots(outDir, repoRoot string, hashes map[string]string) error {
	dir := filepath.Join(outDir, sourcesDirName)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Join(dir, ".gitignore"), []byte(sourcesGitignore)); err != nil {
		return err
	}
	for rel, sha := range hashes {
		clean, ok := safeRelPagePath(rel)
		if !ok {
			continue
		}
		blob := filepath.Join(dir, sha)
		if _, err := os.Stat(blob); err == nil {
			continue
		}
		//nolint:gosec // G304: clean passed safeRelPagePath validation above.
		data, err := os.ReadFile(filepath.Join(repoRoot, clean))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if snapshotSHA(data) != sha {
			continue
		}
		if err := writeAtomic(blob, data); err != nil {
			return err
		}
	}
	return nil
}

// SnapshotPath returns the blob path for sha under outDir and whether it exists.
func SnapshotPath(outDir, sha string) (string, bool) {
	p := filepath.Join(outDir, sourcesDirName, sha)
	st, err := os.Stat(p)
	return p, err == nil && !st.IsDir()
}

// GCSnapshots removes snapshot blobs whose names are not in keep and returns how many it removed.
// The .gitignore file and subdirectories are never touched.
func GCSnapshots(outDir string, keep map[string]bool) (removed int, err error) {
	dir := filepath.Join(outDir, sourcesDirName)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		if e.IsDir() || e.Name() == ".gitignore" || keep[e.Name()] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

func snapshotSHA(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
