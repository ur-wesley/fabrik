package main

import (
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

// useTempCanvasDir points canvas state at an isolated temp dir for the duration of a test.
func useTempCanvasDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FABRIK_CANVAS_DIR", dir)
	// Isolate the global data dir too: NewApp reads environments.json from it, and a
	// machine with an active remote environment would route canvas-chat-* events away
	// from the test emitter.
	t.Setenv("FABRIK_MEMORY_DIR", dir)
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	canvasapi.ResetForTest()
	t.Cleanup(canvasapi.ResetForTest)
	return dir
}
