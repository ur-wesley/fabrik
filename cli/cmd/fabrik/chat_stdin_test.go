package main

import (
	"errors"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

func TestAutoReadPipedStdinPropagatesReadError(t *testing.T) {
	want := errors.New("boom")
	data, err := autoReadPipedStdin(failingReader{err: want})
	assert.Nil(t, data)
	require.ErrorIs(t, err, want)
}

func TestBuildPromptPropagatesStdinReadError(t *testing.T) {
	cmd := &cobra.Command{}
	want := errors.New("broken pipe")
	cmd.SetIn(failingReader{err: want})
	_, err := buildPrompt(cmd, &chatPromptOptions{}, []string{"hello"})
	require.Error(t, err)
	assert.ErrorIs(t, err, want)
}
