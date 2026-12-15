package sqlmigrate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/store"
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

func TestApplySQLiteUpToDateSkipsLockMetadataWrite(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memory.db")
	changed, err := ApplySQLite(context.Background(), "memory", dbPath)
	if err != nil {
		t.Fatalf("initial ApplySQLite: %v", err)
	}
	if !changed {
		t.Fatal("expected initial ApplySQLite to create the database")
	}

	lockPath := store.LockFilePath(dbPath)
	before, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatalf("read lock metadata: %v", err)
	}

	changed, err = ApplySQLite(context.Background(), "memory", dbPath)
	if err != nil {
		t.Fatalf("up-to-date ApplySQLite: %v", err)
	}
	if changed {
		t.Fatal("expected up-to-date ApplySQLite to report no changes")
	}
	after, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatalf("read lock metadata after: %v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("up-to-date ApplySQLite rewrote lock metadata:\nbefore=%q\nafter=%q", before, after)
	}
}

func TestApplySQLiteUpToDateWaitsForMigrationLock(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "memory.db")
	if _, err := ApplySQLite(context.Background(), "memory", dbPath); err != nil {
		t.Fatalf("initial ApplySQLite: %v", err)
	}
	beforeInfo, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("stat db: %v", err)
	}

	unlock, err := acquireDBMigrationLock(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	lockPath := store.LockFilePath(dbPath)
	beforeLock, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatalf("read lock metadata: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	changed, applyErr := ApplySQLite(ctx, "memory", dbPath)
	if applyErr == nil {
		t.Fatal("expected ApplySQLite to wait for the held migration lock, not take the up-to-date fast path")
	}
	if !errors.Is(applyErr, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", applyErr)
	}
	if changed {
		t.Fatal("expected no schema change while waiting on the held lock")
	}

	afterInfo, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("stat db after: %v", err)
	}
	if !afterInfo.ModTime().Equal(beforeInfo.ModTime()) || afterInfo.Size() != beforeInfo.Size() {
		t.Fatalf("db file changed while migration lock was held: before=%v/%d after=%v/%d",
			beforeInfo.ModTime(), beforeInfo.Size(), afterInfo.ModTime(), afterInfo.Size())
	}
	afterLock, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatalf("read lock metadata after: %v", err)
	}
	if string(beforeLock) != string(afterLock) {
		t.Fatalf("held lock metadata was rewritten:\nbefore=%q\nafter=%q", beforeLock, afterLock)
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
