package graph

import (
	"context"
	"strings"
)

// rebuildSearchIndex refreshes the FTS5 + trigram seed tables from nodes
// (spec sections 3.1-3.2). Global scores stay cheap relative to parsing,
// so a full rebuild runs after every build phase (spec section 5).
func (d *DB) rebuildSearchIndex(ctx context.Context) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackTx(tx)
	if _, execErr := tx.ExecContext(ctx, `DELETE FROM fts_symbols`); execErr != nil {
		return execErr
	}
	if _, execErr := tx.ExecContext(ctx, `
		INSERT INTO fts_symbols (name, signature, doc, path, node_id)
		SELECT name, signature, doc, path, id FROM nodes WHERE kind != 'file'`); execErr != nil {
		return execErr
	}
	if _, execErr := tx.ExecContext(ctx, `DELETE FROM trigrams`); execErr != nil {
		return execErr
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM nodes WHERE kind != 'file'`)
	if err != nil {
		return err
	}
	type sym struct{ id, name string }
	var syms []sym
	for rows.Next() {
		var s sym
		if scanErr := rows.Scan(&s.id, &s.name); scanErr != nil {
			closeRows(rows)
			return scanErr
		}
		syms = append(syms, s)
	}
	closeRows(rows)
	if rowsErr := rows.Err(); rowsErr != nil {
		return rowsErr
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO trigrams (symbol_id, trigram) VALUES (?, ?)`)
	if err != nil {
		return err
	}
	defer closeStmt(stmt)
	for _, s := range syms {
		for _, tri := range trigramsOf(s.name) {
			if _, execErr := stmt.ExecContext(ctx, s.id, tri); execErr != nil {
				return execErr
			}
		}
	}
	return tx.Commit()
}

// trigramsOf returns the distinct char-3-gram set of the lowercased name
// (spec section 3.2 fuzzy fallback).
func trigramsOf(name string) []string {
	lower := []rune(strings.ToLower(name))
	if len(lower) < 3 {
		if len(lower) == 0 {
			return nil
		}
		return []string{string(lower)}
	}
	seen := map[string]bool{}
	var out []string
	for i := 0; i+3 <= len(lower); i++ {
		tri := string(lower[i : i+3])
		if !seen[tri] {
			seen[tri] = true
			out = append(out, tri)
		}
	}
	return out
}
