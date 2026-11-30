package installer

import (
	"fmt"
	"io"
)

// reportf writes one formatted human line.
//
//nolint:errcheck // best-effort CLI output; write failures have no handler.
func reportf(out io.Writer, format string, args ...any) {
	fmt.Fprintf(out, format, args...)
}

// report writes one human string.
//
//nolint:errcheck // best-effort CLI output; write failures have no handler.
func report(out io.Writer, s string) {
	fmt.Fprint(out, s)
}
