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
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM fts_symbols`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO fts_symbols (name, signature, doc, path, node_id)
		SELECT name, signature, doc, path, id FROM nodes WHERE kind != 'file'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM trigrams`); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM nodes WHERE kind != 'file'`)
	if err != nil {
		return err
	}
	type sym struct{ id, name string }
	var syms []sym
	for rows.Next() {
		var s sym
		if err := rows.Scan(&s.id, &s.name); err != nil {
			rows.Close()
			return err
		}
		syms = append(syms, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO trigrams (symbol_id, trigram) VALUES (?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, s := range syms {
		for _, tri := range trigramsOf(s.name) {
			if _, err := stmt.ExecContext(ctx, s.id, tri); err != nil {
				return err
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
