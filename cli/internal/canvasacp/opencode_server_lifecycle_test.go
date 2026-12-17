package canvasacp

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// Env gates for the re-exec'd test binary that stands in for `opencode serve`.
const (
	helperProcessEnv     = "FABRIK_TEST_OC_SERVER_HELPER"
	grandchildProcessEnv = "FABRIK_TEST_OC_SERVER_GRANDCHILD"
	helperPortEnv        = "FABRIK_TEST_OC_SERVER_PORT"
	helperExitNowEnv     = "FABRIK_TEST_OC_SERVER_EXIT_NOW"
)

// TestOpenCodeServerHelperProcess is not a real test: it is the entry point for
// the subprocess that plays the managed provider server. The helper spawns a
// grandchild holding a listening socket, which is exactly what a single-PID
// kill would leave behind.
func TestOpenCodeServerHelperProcess(t *testing.T) {
	switch {
	case os.Getenv(helperExitNowEnv) == "1":
		// Mimic a server that died on its own before Close ran.
		return
	case os.Getenv(grandchildProcessEnv) == "1":
		holdHelperListener(t)
	case os.Getenv(helperProcessEnv) == "1":
		spawnHelperGrandchild(t)
		// Stay alive until the test tears the tree down.
		time.Sleep(3 * time.Minute)
	default:
		t.Skip("helper entry point for re-exec'd subprocesses")
	}
}

// spawnHelperGrandchild starts a descendant that the managed tree must take
// down with it. The child is intentionally never waited on: only the tree kill
// can end it.
func spawnHelperGrandchild(t *testing.T) {
	//nolint:gosec // G204: re-exec of this test binary with a fixed flag set.
	gc := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestOpenCodeServerHelperProcess$")
	gc.Env = append(os.Environ(), grandchildProcessEnv+"=1")
	gc.Stdout = io.Discard
	gc.Stderr = io.Discard
	iexec.HideWindow(gc)
	require.NoError(t, gc.Start())
}

// holdHelperListener keeps a TCP listener open for as long as the process
// lives. The listener disappearing is the portable proof that the process was
// terminated.
func holdHelperListener(t *testing.T) {
	port := os.Getenv(helperPortEnv)
	require.NotEmpty(t, port, "helper port env missing")
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:"+port)
	require.NoError(t, err)
	defer func() {
		//nolint:errcheck,gosec // process is about to be killed; nothing to report.
		ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		//nolint:errcheck,gosec // liveness probe only.
		conn.Close()
	}
}

func testFreePort(t *testing.T) int {
	t.Helper()
	port, err := freeLocalPort(context.Background())
	require.NoError(t, err)
	return port
}

func testDialOK(addr string) bool {
	conn, err := (&net.Dialer{Timeout: 200 * time.Millisecond}).DialContext(context.Background(), "tcp", addr)
	if err != nil {
		return false
	}
	//nolint:errcheck,gosec // liveness probe only.
	conn.Close()
	return true
}

func waitForDial(t *testing.T, addr string, want bool, timeout time.Duration) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if testDialOK(addr) == want {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// startTestManagedServer starts the helper subprocess through the same seam
// startOpenCodeServer uses, so the test exercises production lifecycle wiring.
func startTestManagedServer(t *testing.T, extraEnv ...string) *openCodeServerClient {
	t.Helper()
	cmd, cancelProc, reaped, _, err := startManagedCommand(
		os.Args[0],
		[]string{"-test.run=^TestOpenCodeServerHelperProcess$"},
		t.TempDir(),
		iexec.MergeEnv(os.Environ(), extraEnv),
		io.Discard,
	)
	require.NoError(t, err)

	client := newOpenCodeServerClient("http://127.0.0.1:1", "")
	client.cmd = cmd
	client.cancelProc = cancelProc
	client.reaped = reaped
	t.Cleanup(client.Close)
	return client
}

// TestOpenCodeServerCloseKillsProcessTree is the regression for a managed
// shutdown that killed only the direct child: the grandchild kept its socket
// open, kept cmd.Wait blocked and left the temp checkout undeletable.
func TestOpenCodeServerCloseKillsProcessTree(t *testing.T) {
	port := testFreePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	client := startTestManagedServer(t,
		helperProcessEnv+"=1",
		helperPortEnv+"="+strconv.Itoa(port),
	)

	require.True(t, waitForDial(t, addr, true, 15*time.Second),
		"helper grandchild never started listening on %s", addr)

	start := time.Now()
	client.Close()
	shutdownBudget := managedProcessShutdownTimeout + managedProcessReapTimeout + 3*time.Second
	require.Less(t, time.Since(start), shutdownBudget, "Close did not return within its bounded shutdown window")

	select {
	case <-client.reaped:
	default:
		t.Fatal("Close returned before the managed server was reaped")
	}

	require.True(t, waitForDial(t, addr, false, 5*time.Second),
		"grandchild of the managed server still listens on %s after Close: the process tree was not terminated", addr)
	assert.False(t, client.alive())
}

// TestOpenCodeServerCloseIsIdempotentAndConcurrent covers repeated and racing
// Close calls: every caller must return only after the one shutdown finished.
func TestOpenCodeServerCloseIsIdempotentAndConcurrent(t *testing.T) {
	port := testFreePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	client := startTestManagedServer(t,
		helperProcessEnv+"=1",
		helperPortEnv+"="+strconv.Itoa(port),
	)

	require.True(t, waitForDial(t, addr, true, 15*time.Second),
		"helper grandchild never started listening on %s", addr)

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client.Close()
		}()
	}
	closed := make(chan struct{})
	go func() {
		wg.Wait()
		close(closed)
	}()

	shutdownBudget := managedProcessShutdownTimeout + managedProcessReapTimeout + 3*time.Second
	select {
	case <-closed:
	case <-time.After(shutdownBudget):
		t.Fatal("concurrent Close calls did not finish within the shutdown window")
	}

	// A later Close is a no-op and must return at once.
	again := time.Now()
	client.Close()
	require.Less(t, time.Since(again), time.Second, "second Close blocked after shutdown completed")

	require.True(t, waitForDial(t, addr, false, 5*time.Second),
		"grandchild of the managed server still listens on %s after Close", addr)
}

// TestOpenCodeServerCloseAfterSelfExit covers a server that already exited:
// Close must not wait, kill a recycled PID, or panic.
func TestOpenCodeServerCloseAfterSelfExit(t *testing.T) {
	client := startTestManagedServer(t, helperExitNowEnv+"=1")

	select {
	case <-client.reaped:
	case <-time.After(15 * time.Second):
		t.Fatal("helper process never exited")
	}
	assert.False(t, client.alive())

	start := time.Now()
	client.Close()
	require.Less(t, time.Since(start), time.Second, "Close must not wait for an already reaped process")
}

// TestOpenCodeServerCloseWithoutProcess covers a client that never started a
// process (httptest-backed clients, failed starts).
func TestOpenCodeServerCloseWithoutProcess(t *testing.T) {
	client := newOpenCodeServerClient("http://127.0.0.1:1", "")
	client.Close()
	client.Close()
	assert.False(t, client.alive())
}
