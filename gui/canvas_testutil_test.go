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
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	canvasapi.ResetForTest()
	t.Cleanup(canvasapi.ResetForTest)
	return dir
}
