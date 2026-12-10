package canvasacp

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecAdapterAppendsAccessArgsForSessionMode(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = "ok\n"
	cfg := execTestConfig("vibe", "--prompt", "{prompt}")
	cfg.AccessArgs = map[string][]string{
		"read-only": {"--enabled-tools", "read_file", "--enabled-tools", "grep"},
	}
	a := newExecTestAdapter(cfg, l)
	h, err := a.StartSession(context.Background(), "board-1", "", nil)
	require.NoError(t, err)
	h.AccessMode = "read-only"

	ch, err := a.Send(context.Background(), h, "hello")
	require.NoError(t, err)
	collectEvents(t, ch, 5*time.Second)
	assert.Equal(t,
		[]string{"--prompt", "hello", "--enabled-tools", "read_file", "--enabled-tools", "grep"},
		l.spec.Args, "read-only sessions get the instance's read-only args appended")
}

func TestExecAdapterWriteModeSkipsReadOnlyArgs(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = "ok\n"
	cfg := execTestConfig("vibe", "--prompt", "{prompt}")
	cfg.AccessArgs = map[string][]string{"read-only": {"--enabled-tools", "read_file"}}
	a := newExecTestAdapter(cfg, l)
	h, err := a.StartSession(context.Background(), "board-1", "", nil)
	require.NoError(t, err)
	h.AccessMode = "full"

	ch, err := a.Send(context.Background(), h, "hello")
	require.NoError(t, err)
	collectEvents(t, ch, 5*time.Second)
	assert.Equal(t, []string{"--prompt", "hello"}, l.spec.Args)
}

func TestExecAdapterRefusesReadOnlyWithoutMapping(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = "ok\n"
	a := newExecTestAdapter(execTestConfig("vibe", "--prompt", "{prompt}"), l)
	h, err := a.StartSession(context.Background(), "board-1", "", nil)
	require.NoError(t, err)
	h.AccessMode = "read-only"

	_, err = a.Send(context.Background(), h, "hello")
	require.Error(t, err, "a read-only session must not run an exec app with full tool access")
	assert.Contains(t, err.Error(), "access_args")
	assert.Empty(t, l.spec.Args, "the process must not start")
}
