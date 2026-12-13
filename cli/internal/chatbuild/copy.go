package chatbuild

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const dirPerm = 0o755

// errCopyLimit reports that a copy stopped at its file or size budget.
var errCopyLimit = errors.New("copy limit exceeded")

// copyStats records what one tree copy did.
type copyStats struct {
	files   int
	bytes   int64
	skipped int
}

// copyLimits bounds one tree copy.
type copyLimits struct {
	// exclude holds lower-cased directory names that are never copied.
	exclude  map[string]struct{}
	maxBytes int64
	maxFiles int
}

// projectCopyLimits bounds the disposable project copy.
func projectCopyLimits() copyLimits {
	return copyLimits{
		maxFiles: maxProjectFiles,
		maxBytes: maxProjectBytes,
		exclude:  excludedDirNames(),
	}
}

// artifactCopyLimits bounds the published output copy.
func artifactCopyLimits() copyLimits {
	return copyLimits{maxFiles: maxArtifactFiles, maxBytes: maxArtifactBytes}
}

// excludedDirNames lists directories that never take part in an isolated
// build: version control metadata, installed dependencies, earlier build
// output, editor caches and Fabrik's local store.
func excludedDirNames() map[string]struct{} {
	names := []string{
		".git", ".hg", ".svn", ".bzr", ".fabrik",
		"node_modules", "bower_components", "jspm_packages",
		".dart_tool", ".pub-cache", ".gradle", ".idea", ".android",
		"pods", "carthage", "deriveddata",
		".venv", "venv", "__pycache__", ".pytest_cache", ".mypy_cache",
		"target", "build", "dist", "out", "coverage",
		".next", ".nuxt", ".svelte-kit", ".turbo", ".yarn", ".pnpm-store", ".cache",
	}
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	return set
}

// copyTree copies the tree at src into dst. Symlinks and special files are
// skipped rather than followed, excluded directory names are pruned and file
// contents plus permission bits are preserved. Nothing outside src is read.
func copyTree(ctx context.Context, src, dst string, lim copyLimits) (copyStats, error) {
	var stats copyStats
	cleanSrc := filepath.Clean(src)
	walkErr := filepath.WalkDir(cleanSrc, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		rel, relErr := filepath.Rel(cleanSrc, path)
		if relErr != nil {
			return relErr
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			if rel == "." {
				return os.MkdirAll(dst, dirPerm)
			}
			if _, skip := lim.exclude[strings.ToLower(entry.Name())]; skip {
				stats.skipped++
				return filepath.SkipDir
			}
			return os.MkdirAll(target, dirPerm)
		}
		if !entry.Type().IsRegular() {
			stats.skipped++
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		if lim.maxFiles > 0 && stats.files >= lim.maxFiles {
			return errCopyLimit
		}
		if lim.maxBytes > 0 && stats.bytes+info.Size() > lim.maxBytes {
			return errCopyLimit
		}
		if copyErr := copyFileContents(path, target, info.Mode().Perm()); copyErr != nil {
			return copyErr
		}
		stats.files++
		stats.bytes += info.Size()
		return nil
	})
	if walkErr != nil {
		return stats, walkErr
	}
	return stats, nil
}

// copyFileContents copies one regular file, keeping its permission bits and
// guaranteeing owner write access for the build.
func copyFileContents(src, dst string, perm os.FileMode) error {
	//nolint:gosec // G304: paths come from a walk of the checked project root.
	in, openErr := os.Open(filepath.Clean(src))
	if openErr != nil {
		return openErr
	}
	defer closeQuietly(in)
	//nolint:gosec // G304: destination is inside our fresh temporary copy.
	out, createErr := os.OpenFile(filepath.Clean(dst), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm|0o600)
	if createErr != nil {
		return createErr
	}
	if _, copyErr := io.Copy(out, in); copyErr != nil {
		closeQuietly(out)
		return copyErr
	}
	return out.Close()
}

// closeQuietly closes c, ignoring errors for best-effort cleanup.
func closeQuietly(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		return
	}
}

// removeAllQuietly deletes dir, ignoring errors for best-effort cleanup.
func removeAllQuietly(dir string) {
	if dir == "" {
		return
	}
	if err := os.RemoveAll(dir); err != nil {
		return
	}
}
