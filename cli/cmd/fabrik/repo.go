package main

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// repoDirFlag is the persistent --repo override shared by all commands.
//
//nolint:gochecknoglobals // cobra persistent flag storage: single process-wide CLI flag.
var repoDirFlag string

func repoStartDir() string {
	if repoDirFlag != "" {
		return repoDirFlag
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

// repoRootIfAny returns the owning repo root, or "" outside a Fabrik repo.
func repoRootIfAny() string {
	root, err := store.RequireRepo(repoStartDir())
	if err != nil {
		return ""
	}
	return root
}

// autoSyncEnvAllowed keeps explicit memory-dir overrides isolated. Tests and
// custom data dirs must not silently mix the repo snapshots into their stores.
func autoSyncEnvAllowed() bool {
	return os.Getenv("FABRIK_MEMORY_DIR") == ""
}

// autoImportRepo merges changed .fabrik/export snapshots before a store read.
// Failures are reported on stderr but never block the command.
func autoImportRepo(cmd *cobra.Command) {
	if !autoSyncEnvAllowed() {
		return
	}
	root := repoRootIfAny()
	if root == "" {
		return
	}
	if _, err := export.ImportRepoIfChanged(cmd.Context(), root); err != nil {
		writeErr(cmd, "fabrik: auto-import: %v\n", err)
	}
}

// publishMemoryRepo debounces a repo memory snapshot export after a mutation.
func publishMemoryRepo() {
	if !autoSyncEnvAllowed() {
		return
	}
	root := repoRootIfAny()
	if root == "" {
		return
	}
	if err := export.PublishMemoryAfterSave(root); err != nil {
		return
	}
}
