package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// GetAllGUIState returns every persisted key -> raw JSON value from gui_state.
func GetAllGUIState(ctx context.Context) (map[string]string, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `SELECT key, value_json FROM gui_state ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// GetGUIState returns one raw value from gui_state, and whether it existed.
func GetGUIState(ctx context.Context, key string) (string, bool, error) {
	clean := strings.TrimSpace(key)
	if clean == "" {
		return "", false, nil
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return "", false, err
	}
	defer releaseDB(db)
	var raw string
	err = db.QueryRowContext(ctx, `SELECT value_json FROM gui_state WHERE key = ?`, clean).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return raw, true, nil
}

// SetGUIStateBatch upserts multiple keys in a single serialized SQLite transaction.
func SetGUIStateBatch(ctx context.Context, entries map[string]string) error {
	if len(entries) == 0 {
		return nil
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO gui_state (key, value_json, updated_at) VALUES (?, ?, ?)
ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`)
	if err != nil {
		return err
	}
	defer closeQuiet(stmt)

	now := time.Now().UTC().Format(time.RFC3339Nano)
	for k, v := range entries {
		clean := strings.TrimSpace(k)
		if clean == "" {
			continue
		}
		if _, err := stmt.ExecContext(ctx, clean, v, now); err != nil {
			return err
		}
	}
	return commitWriteTx(tx, cleanup)
}

// SetGUIState upserts a single gui_state key.
func SetGUIState(ctx context.Context, key, value string) error {
	clean := strings.TrimSpace(key)
	if clean == "" {
		return nil
	}
	return SetGUIStateBatch(ctx, map[string]string{clean: value})
}

// DeleteGUIStateKeys removes the given keys from gui_state in one transaction.
func DeleteGUIStateKeys(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()

	stmt, err := tx.PrepareContext(ctx, `DELETE FROM gui_state WHERE key = ?`)
	if err != nil {
		return err
	}
	defer closeQuiet(stmt)

	for _, k := range keys {
		clean := strings.TrimSpace(k)
		if clean == "" {
			continue
		}
		if _, err := stmt.ExecContext(ctx, clean); err != nil {
			return err
		}
	}
	return commitWriteTx(tx, cleanup)
}
