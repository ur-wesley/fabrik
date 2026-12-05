package exec

import (
	"context"
	"fmt"
	"os"
	osexec "os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFakeRoundTrip(t *testing.T) {
	f := &Fake{
		Path:    map[string]bool{"bd": true},
		Outputs: map[string]string{"bd version": "bd 1.3.0"},
	}
	p, err := f.LookPath("bd")
	require.NoError(t, err)
	assert.NotEmpty(t, p)
	_, err = f.LookPath("missing")
	require.Error(t, err)

	out, err := f.Run(context.Background(), "bd", "version")
	require.NoError(t, err)
	assert.Equal(t, "bd 1.3.0", out)
	assert.True(t, f.Called("bd version"))
	assert.False(t, f.Called("engram"))
}

func TestFakeUnscriptedErrors(t *testing.T) {
	f := &Fake{}
	_, err := f.Run(context.Background(), "bd", "version")
	require.Error(t, err)
}

func TestFakeErrorOverride(t *testing.T) {
	f := &Fake{Errors: map[string]error{"bd version": assert.AnError}}
	_, err := f.Run(context.Background(), "bd", "version")
	assert.ErrorIs(t, err, assert.AnError)
}

func TestExecErrorFormat(t *testing.T) {
	e := &Error{Name: "bd", Msg: "boom", Err: assert.AnError}
	assert.Equal(t, "bd: boom", e.Error())
	assert.ErrorIs(t, e.Unwrap(), assert.AnError)
}

func TestOSRunnerSuccessAndFailure(t *testing.T) {
	out, err := OSRunner{}.Run(context.Background(), "go", "version")
	require.NoError(t, err)
	assert.Contains(t, out, "go version")
	_, err = OSRunner{}.Run(context.Background(), "go", "nonexistent-subcommand-xyz")
	require.Error(t, err)
}

func TestFakeCalledPrefix(t *testing.T) {
	f := &Fake{Outputs: map[string]string{"engram setup cursor": ""}}
	_, err := f.Run(context.Background(), "engram", "setup", "cursor")
	require.NoError(t, err)
	assert.True(t, f.Called("engram setup"))
	assert.True(t, f.Called("engram"))
	assert.False(t, f.Called("bd"))
}

// TestOSRunnerRunStreamHelper serves as a cross-platform child process for testing
// large stream lines and grandchild pipe-holding cancellation.
func TestOSRunnerRunStreamHelper(t *testing.T) {
	mode := os.Getenv("FABRIK_EXEC_HELPER_MODE")
	switch mode {
	case "large-line":
		if _, err := fmt.Fprintln(os.Stdout, strings.Repeat("x", 2*1024*1024)); err != nil {
			os.Exit(4)
		}
		os.Exit(0)
	case "grandchild-pipe":
		if os.Getenv("FABRIK_EXEC_IS_GRANDCHILD") == "1" {
			time.Sleep(60 * time.Second)
			os.Exit(0)
		}
		exe, err := os.Executable()
		if err != nil {
			os.Exit(2)
		}
		cmd := osexec.CommandContext(context.Background(), exe, "-test.run=^TestOSRunnerRunStreamHelper$")
		cmd.Env = append(os.Environ(), "FABRIK_EXEC_IS_GRANDCHILD=1")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			os.Exit(3)
		}
		if _, err := fmt.Fprintln(os.Stdout, "started-grandchild"); err != nil {
			os.Exit(4)
		}
		time.Sleep(60 * time.Second)
		os.Exit(0)
	}
}

func TestOSRunnerRunStreamHandlesLargeLines(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var chunks []string
	out, err := OSRunner{}.RunStreamEnv(
		ctx, "", []string{"FABRIK_EXEC_HELPER_MODE=large-line"},
		exe,
		func(chunk string) error {
			chunks = append(chunks, chunk)
			return nil
		},
		"-test.run=^TestOSRunnerRunStreamHelper$",
	)
	require.NoError(t, err)
	assert.Len(t, out, 2*1024*1024)
	require.Len(t, chunks, 1)
	assert.Len(t, strings.TrimSpace(chunks[0]), 2*1024*1024)
}

func TestOSRunnerRunStreamCancelKillsGrandchildTree(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, runErr := OSRunner{}.RunStreamEnv(
		ctx, "", []string{"FABRIK_EXEC_HELPER_MODE=grandchild-pipe"},
		exe,
		nil,
		"-test.run=^TestOSRunnerRunStreamHelper$",
	)
	elapsed := time.Since(start)
	require.Error(t, runErr)
	limit := 5 * time.Second
	if runtime.GOOS == "windows" {
		limit = 6 * time.Second
	}
	assert.Less(t, elapsed, limit, "stream cancellation must not block on grandchild pipe")
}
