package issuestore

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// GetSyncHash returns the recorded SHA-256 for sourceKey, or "" when absent.
// sourceKey identifies one imported snapshot (for example "repo:issues").
func (s *Store) GetSyncHash(ctx context.Context, sourceKey string) (string, error) {
	var sum string
	scanErr := s.DB.QueryRowContext(ctx,
		`SELECT sha256 FROM sync_state WHERE source_key = ?`, strings.TrimSpace(sourceKey),
	).Scan(&sum)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return "", nil
	}
	if scanErr != nil {
		return "", scanErr
	}
	return sum, nil
}

// SetSyncHash records the SHA-256 of the last imported sourceKey snapshot.
func (s *Store) SetSyncHash(ctx context.Context, sourceKey, sha256Hex string) error {
	_, err := s.DB.ExecContext(ctx, `
		INSERT INTO sync_state (source_key, sha256, imported_at) VALUES (?, ?, ?)
		ON CONFLICT(source_key) DO UPDATE SET
		  sha256 = excluded.sha256, imported_at = excluded.imported_at`,
		strings.TrimSpace(sourceKey), strings.TrimSpace(sha256Hex),
		time.Now().UTC().Format(time.RFC3339),
	)
	return err
}
