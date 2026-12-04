package updatedeps

import (
	"fmt"
	"io"
	"log"
)

// closeQuiet best-effort-closes c. Cleanup body closes after a version lookup
// have no caller to report to, and errcheck with check-blank flags even
// `_ = c.Close()`, so every cleanup path funnels through this helper instead.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("updatedeps: close: %v", err)
	}
}

// reportf writes one formatted human line.
//
//nolint:errcheck // best-effort CLI output; write failures have no handler.
func reportf(out io.Writer, format string, args ...any) {
	fmt.Fprintf(out, format, args...)
}

// reportln writes one human line.
//
//nolint:errcheck // best-effort CLI output; write failures have no handler.
func reportln(out io.Writer, s string) {
	fmt.Fprintln(out, s)
}
