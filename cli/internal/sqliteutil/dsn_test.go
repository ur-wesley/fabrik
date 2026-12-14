package sqliteutil

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// TestDSNCarriesPoolWidePragmas pins that the pragmas travel in the DSN so
// every pooled connection gets them, not just the first connection that
// setPragmas happens to hit.
func TestDSNCarriesPoolWidePragmas(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "pool.db")
	db, err := sql.Open("sqlite", DSN(dbPath))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Fatalf("close: %v", closeErr)
		}
	}()
	db.SetMaxOpenConns(4)
	ctx := context.Background()

	// Hold four connections open at once so each PRAGMA read lands on a
	// distinct pooled connection.
	conns := make([]*sql.Conn, 0, 4)
	defer func() {
		for _, c := range conns {
			if closeErr := c.Close(); closeErr != nil {
				t.Fatalf("conn close: %v", closeErr)
			}
		}
	}()
	for i := 0; i < 4; i++ {
		conn, connErr := db.Conn(ctx)
		if connErr != nil {
			t.Fatalf("conn %d: %v", i, connErr)
		}
		conns = append(conns, conn)
	}

	for i, conn := range conns {
		var synchronous, cacheSize int
		if scanErr := conn.QueryRowContext(ctx, `PRAGMA synchronous`).Scan(&synchronous); scanErr != nil {
			t.Fatalf("conn %d synchronous: %v", i, scanErr)
		}
		if synchronous != 1 {
			t.Errorf("conn %d synchronous = %d, want 1 (NORMAL)", i, synchronous)
		}
		if scanErr := conn.QueryRowContext(ctx, `PRAGMA cache_size`).Scan(&cacheSize); scanErr != nil {
			t.Fatalf("conn %d cache_size: %v", i, scanErr)
		}
		if cacheSize != -16000 {
			t.Errorf("conn %d cache_size = %d, want -16000 (16 MiB)", i, cacheSize)
		}
		var journal string
		if scanErr := conn.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journal); scanErr != nil {
			t.Fatalf("conn %d journal_mode: %v", i, scanErr)
		}
		if journal != "wal" {
			t.Errorf("conn %d journal_mode = %q, want wal", i, journal)
		}
	}
}
