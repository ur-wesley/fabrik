package initer

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func mkdir(out io.Writer, dry bool, dir string) error {
	if dry {
		fmt.Fprintf(out, "dry-run: mkdir %s\n", dir)
		return nil
	}
	return os.MkdirAll(dir, fileutil.DirPerm)
}

func copyMissing(out io.Writer, dry bool, template, dst string) error {
	body, err := tmpl.Read(template)
	if err != nil {
		return fmt.Errorf("template %s: %w", template, err)
	}
	return writeMissing(out, dry, dst, body)
}

// writeMissing writes body to dst unless dst already exists (idempotent).
func writeMissing(out io.Writer, dry bool, dst, body string) error {
	if exists(dst) {
		return nil
	}
	return write(out, dry, dst, body)
}

// writeManaged writes body to dst if missing or Fabrik-managed.
func writeManaged(out io.Writer, dry bool, dst, body string) error {
	if raw, err := os.ReadFile(dst); err == nil {
		if !agentdef.IsManaged(string(raw)) {
			return nil
		}
	}
	return write(out, dry, dst, body)
}

func write(out io.Writer, dry bool, dst, body string) error {
	if dry {
		fmt.Fprintf(out, "dry-run: write %s\n", dst)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), fileutil.DirPerm); err != nil {
		return err
	}
	return os.WriteFile(dst, []byte(body), fileutil.ConfigPerm)
}

func appendFile(out io.Writer, dry bool, dst, body string) error {
	if dry {
		fmt.Fprintf(out, "dry-run: append %s\n", dst)
		return nil
	}
	f, err := os.OpenFile(dst, os.O_APPEND|os.O_WRONLY, fileutil.ConfigPerm)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.WriteString(f, body)
	return err
}
