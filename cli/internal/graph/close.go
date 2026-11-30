package graph

import (
	"database/sql"
	"errors"
	"log"
	"os"
)

// Resource-cleanup helpers: errcheck runs with check-blank: true, so every
// Close/Rollback/Remove error must be observed, never assigned to blank.
// Defer these (defer closeRows(rows)) instead of defer rows.Close().

func closeRows(rows *sql.Rows) {
	if err := rows.Close(); err != nil {
		log.Printf("graph: rows close: %v", err)
	}
}

func closeStmt(stmt *sql.Stmt) {
	if err := stmt.Close(); err != nil {
		log.Printf("graph: stmt close: %v", err)
	}
}

func rollbackTx(tx *sql.Tx) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		log.Printf("graph: tx rollback: %v", err)
	}
}

func closeSQLDB(db *sql.DB) {
	if err := db.Close(); err != nil {
		log.Printf("graph: db close: %v", err)
	}
}

func closeGraphDB(db *DB) {
	if err := db.Close(); err != nil {
		log.Printf("graph: db close: %v", err)
	}
}

func removeFileQuietly(path string) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		log.Printf("graph: remove %s: %v", path, err)
	}
}
