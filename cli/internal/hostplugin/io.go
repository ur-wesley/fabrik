package hostplugin

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

type writeSink struct {
	out io.Writer
	dry bool
}

func (w writeSink) write(dst, body string) error {
	if w.dry {
		reportf(w.out, "dry-run: write %s\n", dst)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), fileutil.DirPerm); err != nil {
		return err
	}
	return os.WriteFile(dst, []byte(body), fileutil.ConfigPerm)
}

func (w writeSink) removeDir(path string) error {
	if w.dry {
		reportf(w.out, "dry-run: remove %s\n", path)
		return nil
	}
	return os.RemoveAll(path)
}

func (w writeSink) copyFile(dst string, data []byte) error {
	if w.dry {
		reportf(w.out, "dry-run: write %s\n", dst)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), fileutil.DirPerm); err != nil {
		return err
	}
	//nolint:gosec // G703: dst is staging-joined; copyTree rejects escapes
	return os.WriteFile(filepath.Clean(dst), data, fileutil.ConfigPerm)
}

func copyTree(src, dst string, dry bool, out io.Writer) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == ".." || len(rel) > 3 && rel[:3] == ".."+string(filepath.Separator) {
			return fmt.Errorf("fabrik: refusing to copy outside source: %q", rel)
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			if dry {
				reportf(out, "dry-run: mkdir %s\n", target)
				return nil
			}
			return os.MkdirAll(target, fileutil.DirPerm)
		}
		data, err := os.ReadFile(filepath.Clean(p)) //nolint:gosec // p comes from WalkDir under src
		if err != nil {
			return err
		}
		s := writeSink{dry: dry, out: out}
		return s.copyFile(target, data)
	})
}

func publishTree(staging, dest string, dry bool, out io.Writer) error {
	if dry {
		reportf(out, "dry-run: publish %s -> %s\n", staging, dest)
		return nil
	}
	if err := os.RemoveAll(dest); err != nil && !os.IsNotExist(err) {
		return err
	}
	return copyTree(staging, dest, false, out)
}
