package desktop

import (
	"os"

	"github.com/ur-wesley/fabrik/gui/internal/launcher"
	"github.com/ur-wesley/fabrik/gui/internal/repopath"
)

// EditorInfo describes a launchable editor preset for the settings UI.
type EditorInfo = launcher.EditorInfo

// DetectEditors reports known editor presets and whether their CLI is on PATH.
func DetectEditors() []EditorInfo {
	return launcher.DetectEditors()
}

// OpenFileInEditor launches the configured editor for a repo-relative file ref.
func OpenFileInEditor(repoPath, fileRef, editorPreset, customCmd string) error {
	filePart, line, col := repopath.SplitFileRef(fileRef)
	abs, _, err := repopath.ResolveWithRel(repoPath, filePart)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(abs); statErr != nil {
		return statErr
	}
	return launcher.OpenInEditor(abs, line, col, editorPreset, customCmd)
}

func expandCustomArgs(tpl, absPath string, line, col int) (string, []string, error) {
	return launcher.ExpandCustomArgs(tpl, absPath, line, col)
}
