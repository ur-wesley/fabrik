package appupdate

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// maxExtractBytes caps the total regular-file bytes written by extractTarGz.
// A var so tests can shrink it.
//
//nolint:gochecknoglobals // test seam for the extraction cap
var maxExtractBytes int64 = 2 << 30

// windowsInstallerCmdLine returns the raw command line for the NSIS installer in
// updater mode. NSIS reads /D= as the rest of the line, so it must come last and
// must not be quoted, even when installDir contains spaces.
func windowsInstallerCmdLine(installerPath, installDir string) string {
	return `"` + installerPath + `" /S /UPDATE /D=` + installDir
}

// macBundleRoot maps <X.app>/Contents/MacOS/<exe> to <X.app>.
func macBundleRoot(execPath string) (string, error) {
	macOSDir := filepath.Dir(filepath.Clean(execPath))
	contentsDir := filepath.Dir(macOSDir)
	bundle := filepath.Dir(contentsDir)
	if filepath.Base(macOSDir) != "MacOS" || filepath.Base(contentsDir) != "Contents" ||
		!strings.EqualFold(filepath.Ext(bundle), ".app") {
		return "", fmt.Errorf("appupdate: %s is not inside an .app bundle", execPath)
	}
	return bundle, nil
}

// extractTarGz unpacks the gzip-compressed tar at src into destDir. It accepts
// regular files, directories and symlinks whose resolved target stays inside
// destDir. Absolute names, ".." segments, hard links, devices and writes through
// existing symlinks are rejected. Total file bytes are capped at maxExtractBytes.
func extractTarGz(src, destDir string) error {
	f, err := os.Open(src) //nolint:gosec // G304: staged download path chosen by the updater
	if err != nil {
		return fmt.Errorf("appupdate: open archive: %w", err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("appupdate: read archive: %w", err)
	}
	defer func() { _ = gz.Close() }()

	root, err := filepath.Abs(destDir)
	if err != nil {
		return fmt.Errorf("appupdate: resolve extract dir: %w", err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return fmt.Errorf("appupdate: create extract dir: %w", err)
	}

	tr := tar.NewReader(gz)
	var total int64
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("appupdate: read archive entry: %w", err)
		}
		target, err := safeJoin(root, hdr.Name)
		if err != nil {
			return err
		}
		if err := ensureNoSymlinkParents(root, target); err != nil {
			return err
		}
		mode := hdr.FileInfo().Mode().Perm()

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("appupdate: create %s: %w", hdr.Name, err)
			}
			if err := os.Chmod(target, mode|0o700); err != nil {
				return fmt.Errorf("appupdate: chmod %s: %w", hdr.Name, err)
			}
		case tar.TypeReg:
			if hdr.Size < 0 || hdr.Size > maxExtractBytes-total {
				return fmt.Errorf("appupdate: archive exceeds %d bytes", maxExtractBytes)
			}
			if err := writeArchiveFile(target, hdr.Name, mode, tr); err != nil {
				return err
			}
			total += hdr.Size
		case tar.TypeSymlink:
			if err := checkSymlinkTarget(root, target, hdr.Linkname); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return fmt.Errorf("appupdate: create parent of %s: %w", hdr.Name, err)
			}
			if err := os.Symlink(filepath.FromSlash(hdr.Linkname), target); err != nil {
				return fmt.Errorf("appupdate: create symlink %s: %w", hdr.Name, err)
			}
		default:
			return fmt.Errorf("appupdate: unsupported archive entry %q (type %q)", hdr.Name, hdr.Typeflag)
		}
	}
}

func writeArchiveFile(target, name string, mode os.FileMode, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("appupdate: create parent of %s: %w", name, err)
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // G304: path checked by safeJoin
	if err != nil {
		return fmt.Errorf("appupdate: create %s: %w", name, err)
	}
	if _, err := io.Copy(out, r); err != nil {
		_ = out.Close()
		return fmt.Errorf("appupdate: write %s: %w", name, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("appupdate: close %s: %w", name, err)
	}
	// Chmod after create so the archive's mode wins over the process umask.
	if err := os.Chmod(target, mode|0o600); err != nil {
		return fmt.Errorf("appupdate: chmod %s: %w", name, err)
	}
	return nil
}

// safeJoin resolves an archive entry name under root, rejecting absolute paths and traversal.
func safeJoin(root, name string) (string, error) {
	slashed := strings.ReplaceAll(name, `\`, "/")
	if slashed == "" || strings.HasPrefix(slashed, "/") || filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return "", fmt.Errorf("appupdate: archive entry %q is absolute", name)
	}
	for _, seg := range strings.Split(slashed, "/") {
		if seg == ".." {
			return "", fmt.Errorf("appupdate: archive entry %q escapes the extract dir", name)
		}
	}
	target := filepath.Join(root, filepath.FromSlash(slashed))
	if !within(root, target) {
		return "", fmt.Errorf("appupdate: archive entry %q escapes the extract dir", name)
	}
	return target, nil
}

// checkSymlinkTarget requires a relative link whose lexical target stays inside root.
func checkSymlinkTarget(root, linkPath, linkname string) error {
	slashed := strings.ReplaceAll(linkname, `\`, "/")
	if slashed == "" || strings.HasPrefix(slashed, "/") || filepath.IsAbs(linkname) || filepath.VolumeName(linkname) != "" {
		return fmt.Errorf("appupdate: symlink %q has an absolute target", linkname)
	}
	resolved := filepath.Join(filepath.Dir(linkPath), filepath.FromSlash(slashed))
	if !within(root, resolved) {
		return fmt.Errorf("appupdate: symlink target %q escapes the extract dir", linkname)
	}
	return nil
}

// ensureNoSymlinkParents refuses to write through a symlink that already exists
// between root and target, which could redirect a later entry outside root.
func ensureNoSymlinkParents(root, target string) error {
	rel, err := filepath.Rel(root, filepath.Dir(target))
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	cur := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("appupdate: inspect %s: %w", cur, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("appupdate: refusing to write through symlink %s", cur)
		}
	}
	return nil
}

// within reports whether p is root or lies beneath it.
func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// swapBundle replaces the directory current with staged on the same volume.
// current is first renamed to current+".old" (replacing an older .old), then
// staged is renamed into place. If the second rename fails, the backup is
// renamed back. It returns the backup path.
func swapBundle(current, staged string) (string, error) {
	return renameSwap(current, staged)
}

// swapFile replaces the single file current with staged (an AppImage). The
// staged bytes are copied to current+".new" in the same directory with mode
// 0755 first, then swapped in with the same rename rules as swapBundle.
func swapFile(current, staged string) (string, error) {
	next := current + ".new"
	if err := os.RemoveAll(next); err != nil {
		return "", fmt.Errorf("appupdate: clear %s: %w", next, err)
	}
	if err := copyFile(staged, next, 0o755); err != nil {
		_ = os.Remove(next)
		return "", fmt.Errorf("appupdate: stage new file: %w", err)
	}
	backup, err := renameSwap(current, next)
	if err != nil {
		_ = os.Remove(next)
		return "", err
	}
	return backup, nil
}

// renameSwap moves current to current+".old" and next to current, restoring the
// backup when the second rename fails.
func renameSwap(current, next string) (string, error) {
	backup := current + ".old"
	if err := os.RemoveAll(backup); err != nil {
		return "", fmt.Errorf("appupdate: remove old copy %s: %w", backup, err)
	}
	if err := os.Rename(current, backup); err != nil {
		return "", fmt.Errorf("appupdate: move current copy aside: %w", err)
	}
	if err := os.Rename(next, current); err != nil {
		if rbErr := os.Rename(backup, current); rbErr != nil {
			return "", fmt.Errorf("appupdate: install new copy: %w; restoring previous copy also failed (it is at %s): %w",
				err, backup, rbErr)
		}
		return "", fmt.Errorf("appupdate: install new copy: %w", err)
	}
	return backup, nil
}

// dirWritable reports whether a file can be created and removed in dir.
func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".fabrik-write-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name) == nil
}

// copyFile copies src to dst, truncating dst, and sets mode on the result.
func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src) //nolint:gosec // G304: staged download path
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // G304: staging path
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}

// findAppBundle returns the single top-level *.app directory inside dir.
func findAppBundle(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("appupdate: read extracted update: %w", err)
	}
	var found []string
	for _, e := range entries {
		if e.IsDir() && strings.EqualFold(path.Ext(e.Name()), ".app") {
			found = append(found, filepath.Join(dir, e.Name()))
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("appupdate: update archive must contain exactly one .app bundle, found %d", len(found))
	}
	return found[0], nil
}
