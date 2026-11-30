package terminal

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

func TestRingBufferBounds(t *testing.T) {
	ring := newRingBuffer(10)
	ring.Write([]byte("123456"))
	ring.Write([]byte("7890abcd"))
	if got := ring.String(); got != "567890abcd" {
		t.Fatalf("ring buffer = %q, want %q", got, "567890abcd")
	}
	ring.Write([]byte("0123456789XYZ"))
	if got := ring.String(); got != "456789XYZ" && len(got) != 10 {
		t.Fatalf("ring buffer overflow = %q (len=%d), want len 10", got, len(got))
	}
}

func TestOSCSequencesAndTaskState(t *testing.T) {
	sess := &session{
		info: SessionInfo{
			ID:     "term-test",
			Title:  "Shell",
			Status: "running",
		},
		ring: newRingBuffer(1024),
	}

	if changed := applyOSCSequences(sess, []byte("\x1b]0;fabrik")); changed {
		t.Fatalf("partial OSC sequence should not report change")
	}
	if changed := applyOSCSequences(sess, []byte(" build\x07")); !changed {
		t.Fatalf("completed OSC 0 sequence should update title")
	}
	if got := sess.snapshot().Title; got != "fabrik build" {
		t.Fatalf("title = %q, want %q", got, "fabrik build")
	}

	if changed := applyOSCSequences(sess, []byte("\x1b]133;C\x1b\\")); !changed {
		t.Fatalf("OSC 133;C should mark task running")
	}
	snap := sess.snapshot()
	if !snap.RunningTask || snap.TaskStartedAt == "" {
		t.Fatalf("expected running task with start timestamp, got %+v", snap)
	}

	if changed := applyOSCSequences(sess, []byte("\x1b]133;D;0\x07")); !changed {
		t.Fatalf("OSC 133;D;0 should clear running task")
	}
	snap = sess.snapshot()
	if snap.RunningTask || snap.ExitCode == nil || *snap.ExitCode != 0 {
		t.Fatalf("expected completed task exit=0, got %+v", snap)
	}
}

func TestDetectShells(t *testing.T) {
	shells := DetectShells()
	if len(shells) == 0 {
		t.Fatalf("expected at least one shell profile on %s", runtime.GOOS)
	}
	defaults := 0
	for _, sh := range shells {
		if !sh.Available || sh.Command == "" {
			t.Fatalf("invalid shell profile: %+v", sh)
		}
		if sh.Default {
			defaults++
		}
	}
	if defaults != 1 {
		t.Fatalf("expected exactly 1 default shell, got %d", defaults)
	}
}

func TestDecodeWSLListOutput(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows WSL output helper")
	}
	sample := "Ubuntu-24.04\r\ndocker-desktop\r\nDebian\r\n"
	utf16Bytes := make([]byte, 0, len(sample)*2+2)
	utf16Bytes = append(utf16Bytes, 0xff, 0xfe)
	for _, r := range sample {
		utf16Bytes = append(utf16Bytes, byte(r), byte(r>>8))
	}
	got := decodeWSLListOutput(utf16Bytes)
	if len(got) != 2 || got[0] != "Ubuntu-24.04" || got[1] != "Debian" {
		t.Fatalf("decodeWSLListOutput = %+v, want [Ubuntu-24.04 Debian]", got)
	}
}

func TestLifecycleAndActiveChildTask(t *testing.T) {
	mgr := NewManager(events.Nop())
	defer mgr.Shutdown()

	tmpDir := t.TempDir()
	sess, opErr := mgr.Create(CreateRequest{
		RepoPath: tmpDir,
		Title:    "Test Shell",
		Cols:     90,
		Rows:     30,
	})
	if opErr != nil {
		t.Fatalf("Create failed: %v", opErr)
	}
	if sess.ID == "" || sess.Status != "running" || sess.PID <= 0 {
		t.Fatalf("unexpected session info: %+v", sess)
	}

	list, opErr := mgr.List(tmpDir)
	if opErr != nil || len(list) != 1 {
		t.Fatalf("List = %+v, err=%v", list, opErr)
	}

	if err := mgr.Resize(sess.ID, 120, 40); err != nil {
		t.Fatalf("Resize failed: %v", err)
	}

	marker := "FABRIK_TERM_OK_123"
	if err := mgr.Write(sess.ID, "echo "+marker+"\r"); err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) {
		buf, berr := mgr.Buffer(sess.ID)
		if berr == nil && strings.Contains(buf, marker) {
			found = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !found {
		buf, berr := mgr.Buffer(sess.ID)
		if berr != nil {
			t.Fatalf("Buffer after failure: %v", berr)
		}
		t.Fatalf("did not observe marker %q in terminal buffer: %q", marker, buf)
	}

	if err := mgr.CloseRepo(tmpDir); err != nil {
		t.Fatalf("CloseRepo failed: %v", err)
	}
	after, opErr := mgr.List(tmpDir)
	if opErr != nil || len(after) != 0 {
		t.Fatalf("expected 0 sessions after CloseRepo, got %+v (err=%v)", after, opErr)
	}

	absDir, opErr := filepath.Abs(tmpDir)
	if opErr != nil {
		t.Fatalf("Abs: %v", opErr)
	}
	if repopath.NormalizeKey(tmpDir+string(os.PathSeparator)) != repopath.NormalizeKey(absDir) {
		t.Fatalf("NormalizeKey mismatch")
	}
}

func TestMergeTerminalEnvWithExtraRTKEnv(t *testing.T) {
	extra := []string{
		"PATH=/custom/rtk/dir" + string(os.PathListSeparator) + os.Getenv("PATH"),
		"RTK_BIN=/custom/rtk/dir/rtk",
	}
	env := mergeTerminalEnv(t.TempDir(), extra)

	var pathCount, rtkCount int
	var gotPath, gotRTK string
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(k, "PATH") {
			pathCount++
			gotPath = v
		}
		if k == "RTK_BIN" {
			rtkCount++
			gotRTK = v
		}
	}
	if pathCount != 1 {
		t.Fatalf("expected single PATH entry, got %d", pathCount)
	}
	if !strings.HasPrefix(gotPath, "/custom/rtk/dir") {
		t.Fatalf("expected prepended PATH, got %q", gotPath)
	}
	if rtkCount != 1 || gotRTK != "/custom/rtk/dir/rtk" {
		t.Fatalf("expected RTK_BIN=/custom/rtk/dir/rtk, got count=%d val=%q", rtkCount, gotRTK)
	}
}

func TestPruneExitedSessionsLocked(t *testing.T) {
	mgr := NewManager(events.Nop())
	repoKey := repopath.NormalizeKey(t.TempDir())
	for i := 0; i < 10; i++ {
		id := string(rune('a'+i)) + "-term"
		mgr.sessions[id] = &session{
			info: SessionInfo{ID: id, RepoPath: repoKey, Status: "exited"},
			ring: newRingBuffer(64),
			done: make(chan struct{}),
		}
		mgr.order = append(mgr.order, id)
	}
	mgr.mu.Lock()
	mgr.pruneExitedLocked(repoKey, maxExitedSessionsPerRepo)
	mgr.mu.Unlock()
	if got := len(mgr.order); got != maxExitedSessionsPerRepo {
		t.Fatalf("expected %d retained exited sessions, got %d", maxExitedSessionsPerRepo, got)
	}
	if mgr.order[0] != "c-term" {
		t.Fatalf("expected oldest exited sessions evicted first, got order %+v", mgr.order)
	}
}

func TestCreateSupportsSubdirWorkingDirPreservingRepoKey(t *testing.T) {
	repoDir := t.TempDir()
	subDir := filepath.Join(repoDir, "gui", "frontend")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cwd, err := resolveSessionWorkingDir(repoDir, "gui/frontend")
	if err != nil {
		t.Fatalf("resolveSessionWorkingDir relative failed: %v", err)
	}
	if repopath.NormalizeKey(cwd) != repopath.NormalizeKey(subDir) {
		t.Fatalf("cwd = %q, want %q", cwd, subDir)
	}

	mgr := NewManager(events.Nop())
	defer mgr.Shutdown()

	sess, err := mgr.Create(CreateRequest{
		RepoPath:   repoDir,
		WorkingDir: subDir,
		Title:      "Frontend Task",
		Cols:       80,
		Rows:       24,
	})
	if err != nil {
		t.Fatalf("Create with WorkingDir failed: %v", err)
	}
	if sess.RepoPath != repopath.NormalizeKey(repoDir) {
		t.Fatalf("RepoPath = %q, want %q", sess.RepoPath, repopath.NormalizeKey(repoDir))
	}
}
