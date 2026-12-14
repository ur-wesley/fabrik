package homeapi

import (
	"os"
	"path/filepath"
	"strings"
)

// ScratchDir returns <HomeDir>/scratch, the working folder for chats that have
// no repo. It is kept apart from <HomeDir>/changesets. It creates the folder.
func ScratchDir() (string, error) {
	home, err := HomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "scratch")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	return dir, nil
}

// Primer is the context prepended to ACP chats that have no repo. It orients
// the agent to the Home scratch folder and the fabrik.* operations.
func Primer() string {
	return strings.Join([]string{
		"You are working in a Fabrik chat with no repo. " +
			"Your working folder is the Home scratch folder, not a project.",
		"Use the fabrik_api tool to list the typed signatures of fabrik.* operations, " +
			"and fabrik_exec to run a short JS script against them.",
		"Namespaces: docs, system, projects, quickreach, settings, issues, memory.",
		"Home/Scratch tasks run without a .fabrik/issues.db store — never call issue_create against unrelated " +
			"project repos. Answer and plan in chat. Publish or track work only on explicit request.",
		"Read and additive operations run immediately. Change and destructive operations are staged; " +
			"tell the user they must click Apply in Fabrik before they take effect.",
		"Keep scripts small and prefer read operations to inspect state before changing it.",
		"To create a new project from this Home chat and move the chat into it, use fabrik_search " +
			"for project_create; use session_move_project to move this chat into an existing project.",
	}, "\n")
}
