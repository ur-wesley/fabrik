package reseter

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// removeQuiet best-effort deletes path. Pruning empty dirs has no handler
// by design, so failures are deliberately dropped.
func removeQuiet(path string) {
	// Best-effort cleanup: nothing to report to the caller.
	if err := os.Remove(path); err != nil {
		return
	}
}

//nolint:errcheck // best-effort CLI progress output; write failures have no handler.
func outf(out io.Writer, format string, args ...any) {
	fmt.Fprintf(out, format, args...)
}

//nolint:errcheck // best-effort CLI progress output; write failures have no handler.
func outln(out io.Writer, args ...any) {
	fmt.Fprintln(out, args...)
}

// relQuiet returns the slash-separated path of target relative to abs,
// falling back to target when it cannot be made relative.
func relQuiet(abs, target string) string {
	rel, err := filepath.Rel(abs, target)
	if err != nil {
		return target
	}
	return filepath.ToSlash(rel)
}
