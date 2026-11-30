package check

import (
	"fmt"
	"io"
	"log"
)

// closeQuiet best-effort-closes c. Cleanup closes after a successful check
// have no caller to report to, and errcheck with check-blank flags even
// `_ = c.Close()`, so every cleanup path funnels through this helper.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("check: close: %v", err)
	}
}

//nolint:errcheck // best-effort CLI output; write failures have no handler.
//reportf writes one formatted human line.
func reportf(out io.Writer, format string, args ...any) {
	fmt.Fprintf(out, format, args...)
}

//nolint:errcheck // best-effort CLI output; write failures have no handler.
//reportln writes one human line.
func reportln(out io.Writer, s string) {
	fmt.Fprintln(out, s)
}
