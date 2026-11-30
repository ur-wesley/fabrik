package dshpresets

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
