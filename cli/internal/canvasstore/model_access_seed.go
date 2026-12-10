package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// modelAccessSeededKey holds a JSON object {"<provider>": true} recording which
// ACP providers already had their one-time model allowlist seed applied. The
// frontend never writes this key, so Settings saves cannot erase the marker.
const modelAccessSeededKey = "acp_model_access_seeded"

// rowQuerier is satisfied by both *sql.DB and *sql.Tx.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func normalizeSeedProvider(provider string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(provider))
	if key == "" {
		return "", fmt.Errorf("fabrik: model access seed requires a provider")
	}
	return key, nil
}

func readModelAccessSeeded(ctx context.Context, q rowQuerier) (map[string]bool, error) {
	var raw string
	err := q.QueryRowContext(ctx, `SELECT value_json FROM canvas_config WHERE key = ?`, modelAccessSeededKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}
	seeded := map[string]bool{}
	if err := json.Unmarshal([]byte(raw), &seeded); err != nil {
		return nil, fmt.Errorf("fabrik: model access seed marker corrupt: %w", err)
	}
	return seeded, nil
}

// ModelAccessSeeded reports whether provider already had its one-time model
// allowlist seed applied.
func ModelAccessSeeded(ctx context.Context, provider string) (bool, error) {
	key, err := normalizeSeedProvider(provider)
	if err != nil {
		return false, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return false, err
	}
	defer releaseDB(db)
	seeded, err := readModelAccessSeeded(ctx, db)
	if err != nil {
		return false, err
	}
	return seeded[key], nil
}

// MarkModelAccessSeeded records that provider's one-time model allowlist seed
// has run, so it never runs again until the config is reset.
func MarkModelAccessSeeded(ctx context.Context, provider string) error {
	key, err := normalizeSeedProvider(provider)
	if err != nil {
		return err
	}
	return MarkAllModelAccessSeeded(ctx, []string{key})
}

// MarkAllModelAccessSeeded records the seed marker for every provider in one
// transaction. A config write from the GUI marks all providers at once, so a
// later ListModels call can never rewrite the user's model access choices.
// Unknown and blank provider keys are ignored.
func MarkAllModelAccessSeeded(ctx context.Context, providers []string) error {
	keys := make([]string, 0, len(providers))
	for _, provider := range providers {
		if key, err := normalizeSeedProvider(provider); err == nil {
			keys = append(keys, key)
		}
	}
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
	seeded, err := readModelAccessSeeded(ctx, tx)
	if err != nil {
		return err
	}
	for _, key := range keys {
		seeded[key] = true
	}
	raw, err := json.Marshal(seeded)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, `
INSERT INTO canvas_config (key, value_json, updated_at) VALUES (?, ?, ?)
ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		modelAccessSeededKey, string(raw), now); err != nil {
		return err
	}
	return commitWriteTx(tx, cleanup)
}
