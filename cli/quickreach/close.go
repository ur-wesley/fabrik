package quickreach

import (
	"database/sql"
	"io"
)

// closeQuiet best-effort closes c. Query row/stmt/DB closes only report
// errors that callers cannot act on (the query or exec result is already
// known), so every site funnels through here instead of sprinkling
// unchecked Close calls.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	// Best-effort cleanup: nothing to report to the caller.
	if err := c.Close(); err != nil {
		return
	}
}

// rollbackQuiet best-effort rolls tx back. Callers use this on error paths
// where the transaction outcome is already decided.
func rollbackQuiet(tx *sql.Tx) {
	if tx == nil {
		return
	}
	// Best-effort cleanup: nothing to report to the caller.
	if err := tx.Rollback(); err != nil {
		return
	}
}
