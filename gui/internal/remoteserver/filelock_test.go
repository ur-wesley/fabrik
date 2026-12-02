package remoteserver

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAcquireFileLockExcludes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	release, err := acquireFileLock(path, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acquireFileLock(path, 100*time.Millisecond); err == nil {
		t.Fatal("second acquire succeeded while the lock was held")
	}
	release()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("lock file still present after release: %v", err)
	}
	release2, err := acquireFileLock(path, time.Second)
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	release2()
}

func TestAcquireFileLockRemovesStale(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	release, err := acquireFileLock(path, time.Second)
	if err != nil {
		t.Fatalf("stale lock was not broken: %v", err)
	}
	release()
}

func TestRemoveLockFileMissingIsQuiet(t *testing.T) {
	removeLockFile(filepath.Join(t.TempDir(), "absent.lock"))
}
