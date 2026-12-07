//go:build !windows

package appupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestWaitThenExecArgsShape(t *testing.T) {
	got := waitThenExecArgs(42, "open", []string{"-n", "/Applications/fabrik-gui.app"})
	want := []string{"-c", waitThenExecScript, "42", "open", "-n", "/Applications/fabrik-gui.app"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arg %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// The relaunch must not start until the waited-on process has exited.
func TestWaitThenExecWaitsForPID(t *testing.T) {
	sleeper := exec.Command("sleep", "1")
	if err := sleeper.Start(); err != nil {
		t.Skipf("sleep unavailable: %v", err)
	}
	marker := filepath.Join(t.TempDir(), "relaunched")
	start := time.Now()
	sh := exec.Command("/bin/sh", waitThenExecArgs(sleeper.Process.Pid, "touch", []string{marker})...)
	if err := sh.Start(); err != nil {
		t.Fatal(err)
	}
	_ = sleeper.Wait() // reap so kill -0 sees the PID as gone
	if err := sh.Wait(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 900*time.Millisecond {
		t.Fatalf("relaunch ran after %v, before the waited process exited", time.Since(start))
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("relaunch did not run: %v", err)
	}
}
