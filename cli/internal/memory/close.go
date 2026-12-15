package memory

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
)

// closeQuiet best-effort-closes c. Cleanup failures after a successful
// operation have no handler by design, so they are deliberately swallowed.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("memory: close: %v", err)
	}
}

// rollbackQuiet best-effort-rolls back tx. A rollback that follows an already
// failed statement has no handler by design, so it is deliberately swallowed.
func rollbackQuiet(tx *sql.Tx) {
	if tx == nil {
		return
	}
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		log.Printf("memory: rollback: %v", err)
	}
}

//nolint:errcheck // best-effort CLI output; write failures have no handler.
func writef(w io.Writer, format string, args ...any) {
	fmt.Fprintf(w, format, args...)
}

//nolint:errcheck // best-effort CLI output; write failures have no handler.
func writeln(w io.Writer, args ...any) {
	fmt.Fprintln(w, args...)
}
