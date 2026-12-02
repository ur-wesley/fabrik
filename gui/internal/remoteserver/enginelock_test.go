package remoteserver

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestEngineLockConflictReportsHolder(t *testing.T) {
	dir := t.TempDir()

	release, _, err := AcquireEngineLock(dir, "gui")
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	defer release()

	_, holder, err := AcquireEngineLock(dir, "server")
	if !errors.Is(err, ErrEngineLocked) {
		t.Fatalf("second acquire err = %v, want ErrEngineLocked", err)
	}
	if holder.Kind != "gui" {
		t.Errorf("holder.Kind = %q, want %q", holder.Kind, "gui")
	}
	if holder.PID != os.Getpid() {
		t.Errorf("holder.PID = %d, want %d", holder.PID, os.Getpid())
	}
	host, _ := os.Hostname()
	if holder.Host != host {
		t.Errorf("holder.Host = %q, want %q", holder.Host, host)
	}
	if holder.Since.IsZero() {
		t.Error("holder.Since is zero")
	}
}

func TestEngineLockReacquireAfterRelease(t *testing.T) {
	dir := t.TempDir()

	release, _, err := AcquireEngineLock(dir, "gui")
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	release()

	release2, _, err := AcquireEngineLock(dir, "server")
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	defer release2()

	_, holder, err := AcquireEngineLock(dir, "gui")
	if !errors.Is(err, ErrEngineLocked) {
		t.Fatalf("acquire while server holds: err = %v, want ErrEngineLocked", err)
	}
	if holder.Kind != "server" {
		t.Errorf("holder.Kind = %q, want %q (rewritten by new holder)", holder.Kind, "server")
	}
}

func TestEngineLockReleaseIsIdempotent(t *testing.T) {
	dir := t.TempDir()

	release, _, err := AcquireEngineLock(dir, "server")
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	release()
	release()

	release2, _, err := AcquireEngineLock(dir, "gui")
	if err != nil {
		t.Fatalf("acquire after double release: %v", err)
	}
	release2()
}

func TestEngineLockStaleFileIsAcquirable(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, "engine.lock")
	if err := os.WriteFile(stale, []byte(`{"pid":999999,"host":"gone","kind":"server","since":"2020-01-01T00:00:00Z"}`), 0o600); err != nil {
		t.Fatalf("write stale lock: %v", err)
	}

	release, _, err := AcquireEngineLock(dir, "gui")
	if err != nil {
		t.Fatalf("acquire over stale file: %v", err)
	}
	defer release()

	_, holder, err := AcquireEngineLock(dir, "server")
	if !errors.Is(err, ErrEngineLocked) {
		t.Fatalf("err = %v, want ErrEngineLocked", err)
	}
	if holder.PID != os.Getpid() {
		t.Errorf("holder.PID = %d, want %d (stale content replaced)", holder.PID, os.Getpid())
	}
}

func TestEngineLockCreatesDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "server")

	release, _, err := AcquireEngineLock(dir, "server")
	if err != nil {
		t.Fatalf("acquire in missing dir: %v", err)
	}
	defer release()

	if _, err := os.Stat(filepath.Join(dir, "engine.lock")); err != nil {
		t.Fatalf("engine.lock not created: %v", err)
	}
}

func TestEngineLockRejectsUnknownKind(t *testing.T) {
	dir := t.TempDir()

	for _, kind := range []string{"", "GUI", "headless", "server "} {
		release, _, err := AcquireEngineLock(dir, kind)
		if err == nil {
			release()
			t.Errorf("kind %q: expected error", kind)
			continue
		}
		if errors.Is(err, ErrEngineLocked) {
			t.Errorf("kind %q: error must not be ErrEngineLocked", kind)
		}
	}
}
