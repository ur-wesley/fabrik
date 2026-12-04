package memory

import (
	"context"
	"database/sql"
	"fmt"
)

// ftsIndexed reports whether rowid currently has an FTS index entry. The
// observations_fts_docsize shadow table is the only reliable source: querying
// the virtual table itself falls back to the external content table, and
// removing an unindexed rowid corrupts the modernc FTS state.
func ftsIndexed(ctx context.Context, tx *sql.Tx, rowid int64) (bool, error) {
	var n int
	if err := tx.QueryRowContext(
		ctx, `SELECT COUNT(*) FROM observations_fts_docsize WHERE id = ?`, rowid,
	).Scan(&n); err != nil {
		return false, fmt.Errorf("fts docsize: %w", err)
	}
	return n > 0, nil
}

// insertFTS indexes one live observation row.
func insertFTS(ctx context.Context, tx *sql.Tx, obsID, title, body string) error {
	var rowid int64
	if err := tx.QueryRowContext(ctx, `SELECT rowid FROM observations WHERE id = ?`, obsID).Scan(&rowid); err != nil {
		return fmt.Errorf("fts rowid: %w", err)
	}
	if _, err := tx.ExecContext(
		ctx, `INSERT INTO observations_fts (rowid, title, body) VALUES (?, ?, ?)`, rowid, title, body,
	); err != nil {
		return fmt.Errorf("fts insert: %w", err)
	}
	return nil
}

// removeFTS drops the index entry for obsID. Call it while the content row
// still holds the indexed title/body: an external-content FTS5 delete reads the
// content row, so removing after changing it corrupts the index state.
func removeFTS(ctx context.Context, tx *sql.Tx, obsID string) error {
	var rowid int64
	if err := tx.QueryRowContext(ctx, `SELECT rowid FROM observations WHERE id = ?`, obsID).Scan(&rowid); err != nil {
		return fmt.Errorf("fts rowid: %w", err)
	}
	indexed, err := ftsIndexed(ctx, tx, rowid)
	if err != nil {
		return err
	}
	if !indexed {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM observations_fts WHERE rowid = ?`, rowid); err != nil {
		return fmt.Errorf("fts delete: %w", err)
	}
	return nil
}
