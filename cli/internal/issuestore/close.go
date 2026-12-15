package issuestore

import (
	"database/sql"
	"errors"
	"io"
	"log"
)

// closeQuiet closes c best-effort. Deferred cleanup closes (sql.Rows,
// sql.Stmt, sql.DB, os.File) have no caller to report to, and errcheck with
// check-blank still flags `_ = c.Close()`, so every cleanup path funnels
// through this helper instead.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("issuestore: close: %v", err)
	}
}

// rollbackQuiet rolls back tx unless it already committed or rolled back.
func rollbackQuiet(tx *sql.Tx) {
	if tx == nil {
		return
	}
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		log.Printf("issuestore: rollback: %v", err)
	}
}
