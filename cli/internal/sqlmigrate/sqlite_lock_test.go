package sqlmigrate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestApplySQLiteWaitsForMigrationLock(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memory.db")
	unlock, err := acquireDBMigrationLock(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, applyErr := ApplySQLite(context.Background(), "memory", dbPath)
		done <- applyErr
	}()

	select {
	case applyErr := <-done:
		unlock()
		t.Fatalf("ApplySQLite did not wait for cross-process lock: %v", applyErr)
	case <-time.After(120 * time.Millisecond):
	}

	unlock()
	select {
	case applyErr := <-done:
		if applyErr != nil {
			t.Fatalf("ApplySQLite after unlock: %v", applyErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ApplySQLite did not finish after unlock")
	}
	unlockAfter, err := acquireDBMigrationLock(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("migration lock must be reusable after ApplySQLite: %v", err)
	}
	unlockAfter()
}

func TestApplySQLiteRespectsCanceledLockWait(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memory.db")
	unlock, err := acquireDBMigrationLock(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	_, err = ApplySQLite(ctx, "memory", dbPath)
	if err == nil {
		t.Fatal("expected lock wait timeout")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}

func TestRestoreSQLiteFilesPropagatesErrorWithoutDeletingLive(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memory.db")
	if err := os.WriteFile(dbPath, []byte("live-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	missingBackup := filepath.Join(dir, "missing.bak")
	if err := restoreSQLiteFiles(dbPath, missingBackup); err == nil {
		t.Fatal("expected restore error when backup is missing")
	}
	body, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "live-bytes" {
		t.Fatalf("live db was modified on failed restore: %q", string(body))
	}
}

func TestBackupSQLiteFilesPropagatesError(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.db")
	backup := filepath.Join(dir, "missing.db.bak")
	if err := backupSQLiteFiles(missing, backup); err == nil {
		t.Fatal("expected backup error for missing source")
	}
}

func TestRestoreSQLiteFilesMovesLiveAsideAndRestoresBackup(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memory.db")
	backupPath := filepath.Join(dir, "memory.db.bak")
	if err := os.WriteFile(dbPath, []byte("corrupt-live"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath+"-wal", []byte("bad-wal"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backupPath, []byte("good-backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := restoreSQLiteFiles(dbPath, backupPath); err != nil {
		t.Fatalf("restore: %v", err)
	}
	body, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "good-backup" {
		t.Fatalf("db body = %q, want good-backup", string(body))
	}
	if _, statErr := os.Stat(dbPath + "-wal"); !os.IsNotExist(statErr) {
		t.Fatalf("stale live sidecar should not remain after restore: %v", statErr)
	}
	if _, statErr := os.Stat(backupPath); !os.IsNotExist(statErr) {
		t.Fatalf("backup should be moved into place: %v", statErr)
	}
}
