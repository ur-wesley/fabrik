package mcpdaemon

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

// deadURL returns a loopback URL nothing listens on, standing in for a daemon
// record left behind by a previous boot.
func deadURL(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	return "http://" + addr
}

// writeLock writes a lock file owned by pid. backdate makes it look like a claim
// from an earlier boot instead of a start still in progress.
func writeLock(t *testing.T, lockPath string, pid int, backdate bool) {
	t.Helper()
	require.NoError(t, os.WriteFile(lockPath, []byte(strconv.Itoa(pid)), fileutil.SecretPerm))
	if !backdate {
		return
	}
	old := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(lockPath, old, old))
}

// healthyDaemon starts a server that answers /health and returns its record.
func healthyDaemon(t *testing.T) DaemonInfo {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != HealthPath {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return DaemonInfo{PID: os.Getpid(), BaseURL: srv.URL, Token: "live-daemon-token"}
}

// TestTryReclaimStaleLockLiveUnrelatedPID covers a container restart: PIDs reset
// and the kernel hands the recorded PID to an unrelated process, so the lock
// must be reclaimable when nothing answers on the recorded URL.
func TestTryReclaimStaleLockLiveUnrelatedPID(t *testing.T) {
	infoPath := filepath.Join(t.TempDir(), InfoFileName)
	lockPath := LockPathFor(infoPath)

	require.NoError(t, WriteInfo(infoPath, DaemonInfo{
		PID: os.Getpid(), BaseURL: deadURL(t), Token: "previous-boot-token",
	}))
	writeLock(t, lockPath, os.Getpid(), true)
	require.False(t, DaemonBusy(infoPath), "no daemon answers the stale record")

	assert.True(t, TryReclaimStaleLock(lockPath, infoPath), "a dead owner must not keep the lock")
	assert.NoFileExists(t, lockPath)
}

// TestTryReclaimStaleLockKeepsLiveDaemon proves the health probe stays
// authoritative: a daemon answering /health keeps its lock.
func TestTryReclaimStaleLockKeepsLiveDaemon(t *testing.T) {
	infoPath := filepath.Join(t.TempDir(), InfoFileName)
	lockPath := LockPathFor(infoPath)

	require.NoError(t, WriteInfo(infoPath, healthyDaemon(t)))
	writeLock(t, lockPath, os.Getpid(), true)
	require.True(t, DaemonBusy(infoPath), "the live daemon answers /health")

	assert.False(t, TryReclaimStaleLock(lockPath, infoPath))
	assert.FileExists(t, lockPath)
}

// TestTryReclaimStaleLockKeepsFreshClaim covers the startup race: a lock claimed
// moments ago has no discovery record yet, so a live PID still owns it.
func TestTryReclaimStaleLockKeepsFreshClaim(t *testing.T) {
	infoPath := filepath.Join(t.TempDir(), InfoFileName)
	lockPath := LockPathFor(infoPath)

	writeLock(t, lockPath, os.Getpid(), false)

	assert.False(t, TryReclaimStaleLock(lockPath, infoPath), "a claim in progress must not be stolen")
	assert.FileExists(t, lockPath)
}

// TestTryReclaimStaleLockWithoutPID refuses an empty lock: a claim is in flight.
func TestTryReclaimStaleLockWithoutPID(t *testing.T) {
	infoPath := filepath.Join(t.TempDir(), InfoFileName)
	lockPath := LockPathFor(infoPath)

	require.NoError(t, os.WriteFile(lockPath, nil, fileutil.SecretPerm))

	assert.False(t, TryReclaimStaleLock(lockPath, infoPath))
	assert.FileExists(t, lockPath)
}
