package mcpdaemon

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/selfupdate"
)

// SchemaVersion reports the issue-schema capability this binary carries, so a
// long-lived daemon built from an older binary can be replaced even when both
// builds report the same semver string (dev rebuilds).
func SchemaVersion() int {
	return issuestore.SupportedSchemaVersion()
}

// NeedsUpgrade reports whether a running daemon (info) is older than this
// binary: a strictly newer semver, or a lower issue-schema capability.
func NeedsUpgrade(info DaemonInfo, curVersion string, curSchema int) bool {
	if selfupdate.IsNewerSemver(info.Version, curVersion) {
		return true
	}
	return info.SchemaVersion > 0 && curSchema > 0 && info.SchemaVersion < curSchema
}

// ClaimLock atomically claims the discovery path for this process through an
// O_EXCL-created sidecar lock holding our PID, kept open for the server's
// lifetime. A lock owned by a live daemon yields ErrAlreadyRunning; a stale
// lock (dead owner, nothing serving) is removed and claimed once.
func ClaimLock(infoPath string) (*os.File, error) {
	lockPath := LockPathFor(infoPath)
	if err := os.MkdirAll(DirOf(lockPath), fileutil.DirPerm); err != nil {
		return nil, err
	}
	if f, err := OpenLockFile(lockPath); err == nil {
		if werr := WriteLockPID(f, lockPath); werr != nil {
			return nil, werr
		}
		return f, nil
	} else if !os.IsExist(err) {
		return nil, err
	}
	if !TryReclaimStaleLock(lockPath, infoPath) {
		return nil, ErrAlreadyRunning
	}
	f, err := OpenLockFile(lockPath)
	if err != nil {
		return nil, ErrAlreadyRunning
	}
	if werr := WriteLockPID(f, lockPath); werr != nil {
		return nil, werr
	}
	return f, nil
}

func OpenLockFile(lockPath string) (*os.File, error) {
	flags := os.O_CREATE | os.O_EXCL | os.O_WRONLY
	//nolint:gosec // G304: own lock path next to the discovery file
	f, err := os.OpenFile(lockPath, flags, fileutil.SecretPerm)
	return f, err
}

func WriteLockPID(f *os.File, lockPath string) error {
	if _, werr := fmt.Fprintf(f, "%d", os.Getpid()); werr != nil {
		CloseFile(f)
		RemoveQuietly(lockPath)
		return werr
	}
	return nil
}

// staleLockGrace is how long a lock whose PID still looks alive is trusted
// without a health answer: a daemon that just claimed the lock has not written
// its discovery record yet. Anything older is a leftover from a previous boot,
// where the kernel hands the recorded PID to an unrelated process.
const staleLockGrace = 3 * time.Second

// lockClaimAge reports how long ago the lock file was created.
func lockClaimAge(lockPath string) (time.Duration, bool) {
	//nolint:gosec // G304: own lock path
	fi, err := os.Stat(filepath.Clean(lockPath))
	if err != nil {
		return 0, false
	}
	return time.Since(fi.ModTime()), true
}

// TryReclaimStaleLock removes the lock when nothing answers on the recorded URL:
// after a container restart PIDs reset from 1, so a recycled PID matching a stale
// lock must not keep a dead daemon's claim alive. The health probe is therefore
// authoritative, and only a lock claimed moments ago (its owner has not published
// a discovery record yet) is left alone.
func TryReclaimStaleLock(lockPath, infoPath string) bool {
	pid := ReadLockPID(lockPath)
	if pid <= 0 {
		// A lock without a written PID is a claim in progress.
		return false
	}
	if DaemonBusy(infoPath) {
		return false
	}
	if processAlive(pid) {
		if age, ok := lockClaimAge(lockPath); ok && age < staleLockGrace {
			return false
		}
	}
	return RemoveQuietly(lockPath)
}

// ReleaseLock drops our claim. The PID check keeps a stale Close from deleting
// a successor's lock after a stale-lock takeover.
func ReleaseLock(f *os.File, lockPath string) {
	if f == nil {
		return
	}
	CloseFile(f)
	if lockPath == "" {
		return
	}
	if pid := ReadLockPID(lockPath); pid == os.Getpid() {
		RemoveQuietly(lockPath)
	}
}

func ReadLockPID(lockPath string) int {
	//nolint:gosec // G304: own lock path
	raw, err := os.ReadFile(filepath.Clean(lockPath))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

// LockPathFor returns the sidecar claim file identifying the live owner of
// infoPath.
func LockPathFor(infoPath string) string {
	return infoPath + ".lock"
}

// WriteInfo publishes the discovery record atomically (temp file + rename, 0600)
// so readers always see a complete record.
func WriteInfo(path string, info DaemonInfo) error {
	if err := os.MkdirAll(DirOf(path), fileutil.DirPerm); err != nil {
		return err
	}
	raw, err := json.Marshal(info)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(DirOf(path), ".mcp-daemon-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { RemoveQuietly(tmpName) }()
	if _, err := tmp.Write(raw); err != nil {
		CloseFile(tmp)
		return err
	}
	if err := tmp.Chmod(fileutil.SecretPerm); err != nil {
		CloseFile(tmp)
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// ReadInfoFile parses the discovery record without probing it.
func ReadInfoFile(path string) (DaemonInfo, bool) {
	//nolint:gosec // G304: discovery path from our own store
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return DaemonInfo{}, false
	}
	var info DaemonInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return DaemonInfo{}, false
	}
	if info.BaseURL == "" || info.Token == "" {
		return DaemonInfo{}, false
	}
	return info, true
}

// RemoveOwnInfo deletes the discovery file only when it still belongs to this
// daemon (token match). A stale Close must not delete a successor's record.
func RemoveOwnInfo(path, token string) {
	info, ok := ReadInfoFile(path)
	if !ok {
		// Unreadable/corrupt record: nothing provably ours.
		return
	}
	if token == "" || info.Token != token {
		return
	}
	RemoveQuietly(path)
}

// WaitLockReleased polls until the sidecar lock disappears or timeout elapses.
// A hand-over must not spawn a successor while the predecessor still holds it.
func WaitLockReleased(infoPath string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(filepath.Clean(LockPathFor(infoPath))); err != nil {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func RandomToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func DirOf(path string) string {
	// filepath.Clean first so mixed separators resolve to the real parent.
	return filepath.Dir(filepath.Clean(path))
}

func IsLoopbackHost(host string) bool {
	if host == "" || host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// CloseFile closes best-effort (errcheck clean).
func CloseFile(f io.Closer) {
	if f == nil {
		return
	}
	if err := f.Close(); err != nil {
		return
	}
}

// CloseBody closes a response body best-effort.
func CloseBody(c io.Closer) {
	CloseFile(c)
}

// RemoveQuietly removes a file best-effort and reports whether it is gone.
func RemoveQuietly(path string) bool {
	if path == "" {
		return true
	}
	err := os.Remove(path)
	return err == nil || errors.Is(err, os.ErrNotExist)
}
