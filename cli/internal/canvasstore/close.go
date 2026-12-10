package canvasstore

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
)

// closeQuiet best-effort closes c, dropping the result. Query row/stmt/DB
// closes only report errors that callers cannot act on (the query or exec
// result is already known), so every site funnels through here instead of
// sprinkling unchecked Close calls.
func closeQuiet(c io.Closer) {
	if c == nil {
		return
	}
	if err := c.Close(); err != nil {
		log.Printf("canvasstore: close: %v", err)
	}
}

// rollbackQuiet best-effort rolls tx back, dropping the result. Callers use
// this on error paths where the transaction outcome is already decided.
func rollbackQuiet(tx *sql.Tx) {
	if tx == nil {
		return
	}
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		log.Printf("canvasstore: rollback: %v", err)
	}
}

// unmarshalQuiet decodes a JSON column, leaving dst at its zero value when the
// payload is absent or legacy. A decode failure means "nothing stored", which is
// the same answer these columns gave before, so the result is dropped on purpose.
func unmarshalQuiet(raw string, dst any) {
	if raw == "" {
		return
	}
	_ = json.Unmarshal([]byte(raw), dst) //nolint:errcheck // absent/legacy payload keeps the zero value.
}
