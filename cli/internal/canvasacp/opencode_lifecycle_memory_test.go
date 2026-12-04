package canvasacp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	execpkg "github.com/ur-wesley/fabrik/cli/internal/exec"
)

func TestOpenCodeServerCappedStderr(t *testing.T) {
	b := lockedBuffer{max: maxOpenCodeStderrBytes}
	chunk := bytes.Repeat([]byte("a"), 40<<10)
	_, err := b.Write(chunk)
	require.NoError(t, err)
	tail := bytes.Repeat([]byte("b"), 40<<10)
	_, err = b.Write(tail)
	require.NoError(t, err)

	got := b.String()
	assert.LessOrEqual(t, len(got), maxOpenCodeStderrBytes)
	assert.True(t, bytes.HasSuffix([]byte(got), tail))
}

func TestOpenCodeAdapterCloseWorkDirAndLRUEviction(t *testing.T) {
	adapter := NewOpenCodeAdapter(nil)
	defer adapter.Close()

	srv1 := httptest.NewServer(http.NotFoundHandler())
	defer srv1.Close()

	c1 := newOpenCodeServerClient(srv1.URL, "")
	c1.workDir = "/repo/wt-1"
	c1.lastUsed = time.Now().Add(-5 * time.Minute)

	c2 := newOpenCodeServerClient(srv1.URL, "")
	c2.workDir = "/repo/wt-2"
	c2.lastUsed = time.Now().Add(-3 * time.Minute)
	c2.beginTurn() // active turn must not be evicted

	c3 := newOpenCodeServerClient(srv1.URL, "")
	c3.workDir = "/repo/wt-3"
	c3.lastUsed = time.Now().Add(-1 * time.Minute)

	adapter.mu.Lock()
	adapter.servers[openCodeServerKey(c1.workDir, "cfg1")] = c1
	adapter.servers[openCodeServerKey(c2.workDir, "cfg2")] = c2
	adapter.servers[openCodeServerKey(c3.workDir, "cfg3")] = c3
	evicted := adapter.collectLRUEvictionsLocked(maxOpenCodeServers)
	adapter.mu.Unlock()

	require.Len(t, evicted, 1)
	assert.Equal(t, c1, evicted[0], "oldest idle server should be evicted while active c2 is spared")
	for _, s := range evicted {
		s.Close()
	}

	c2.endTurn()
	adapter.CloseWorkDir("/repo/wt-2")

	adapter.mu.Lock()
	_, hasWT2 := adapter.servers[openCodeServerKey(c2.workDir, "cfg2")]
	_, hasWT3 := adapter.servers[openCodeServerKey(c3.workDir, "cfg3")]
	adapter.mu.Unlock()
	assert.False(t, hasWT2)
	assert.True(t, hasWT3)
}

var errWarmupBinaryMissing = errors.New("warmup binary missing on PATH")

// warmupLookPathRunner records LookPath calls and always reports the binary as
// missing, so Warmup exits before touching the filesystem or spawning servers.
type warmupLookPathRunner struct {
	execpkg.Fake
	mu      sync.Mutex
	lookups []string
}

func (r *warmupLookPathRunner) LookPath(name string) (string, error) {
	r.mu.Lock()
	r.lookups = append(r.lookups, name)
	r.mu.Unlock()
	return "", errWarmupBinaryMissing
}

func (r *warmupLookPathRunner) lookupNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.lookups...)
}

// awaitCall runs fn in a goroutine and fails the test instead of hanging when
// fn never returns (the self-deadlocked mutex case).
func awaitCall(t *testing.T, timeout time.Duration, label string, fn func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fn() }()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		t.Fatalf("%s did not return within %s (self-deadlock)", label, timeout)
		return nil
	}
}

func TestOpenCodeAdapterWarmupDoesNotDeadlockStartSession(t *testing.T) {
	const timeout = 2 * time.Second

	startAndVerify := func(t *testing.T, adapter *OpenCodeAdapter) {
		t.Helper()
		var handle SessionHandle
		err := awaitCall(t, timeout, "StartSession", func() error {
			var startErr error
			handle, startErr = adapter.StartSession(context.Background(), "cb-1", "test-model", nil)
			return startErr
		})
		require.NoError(t, err)
		assert.Equal(t, "opencode-sess-1", handle.ID)
		assert.Equal(t, ProviderOpenCode, handle.Provider)
	}

	t.Run("serve mode with default binary", func(t *testing.T) {
		runner := &warmupLookPathRunner{}
		adapter := NewOpenCodeAdapter(runner)
		adapter.useServe = true

		err := awaitCall(t, timeout, "Warmup", func() error {
			return adapter.Warmup(context.Background(), "cb-1", "")
		})
		require.ErrorIs(t, err, errWarmupBinaryMissing)
		assert.Equal(t, []string{"opencode"}, runner.lookupNames(),
			"Warmup must resolve the default binary while holding the adapter lock")
		startAndVerify(t, adapter)
	})

	t.Run("serve mode with custom binary", func(t *testing.T) {
		runner := &warmupLookPathRunner{}
		adapter := NewOpenCodeAdapterWithOptions(runner, AdapterOptions{Binary: "custom-opencode"})
		adapter.useServe = true

		err := awaitCall(t, timeout, "Warmup", func() error {
			return adapter.Warmup(context.Background(), "cb-1", "")
		})
		require.ErrorIs(t, err, errWarmupBinaryMissing)
		assert.Equal(t, []string{"custom-opencode"}, runner.lookupNames(),
			"Warmup must pass AdapterOptions.Binary to LookPath")
		startAndVerify(t, adapter)
	})

	t.Run("non-serve mode skips lookup", func(t *testing.T) {
		runner := &warmupLookPathRunner{}
		adapter := NewOpenCodeAdapter(runner)
		require.False(t, adapter.useServe)

		err := awaitCall(t, timeout, "Warmup", func() error {
			return adapter.Warmup(context.Background(), "cb-1", "")
		})
		require.NoError(t, err)
		assert.Empty(t, runner.lookupNames(),
			"non-serve mode must not probe the binary")
		startAndVerify(t, adapter)
	})
}
