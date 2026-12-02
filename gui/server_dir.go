package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// serverDir is <canvasapi.GlobalDir()>/server, which holds all server state.
// It is shared by the headless server CLI and the GUI host mode.
func serverDir() (string, error) {
	global, err := canvasapi.GlobalDir()
	if err != nil {
		return "", fmt.Errorf("locate data dir: %w", err)
	}
	return filepath.Join(global, "server"), nil
}

// errSharedRootsInvalid marks a shared-folder list that can never start a server as configured.
// Retrying the same list cannot succeed, so the share service stops retrying on it.
var errSharedRootsInvalid = errors.New("invalid shared folders")

// validateSharedRoots refuses shared folders that would expose Fabrik's own state (the data dir
// and the server dir with its TLS key and device store) or the user's home folder.
func validateSharedRoots(roots []string) error {
	global, err := canvasapi.GlobalDir()
	if err != nil {
		return fmt.Errorf("locate data dir: %w", err)
	}
	server, err := serverDir()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("locate home folder: %w", err)
	}
	if err := remoteserver.ValidateRoots(roots, []string{global, server, home}); err != nil {
		return fmt.Errorf("%w: %w", errSharedRootsInvalid, err)
	}
	return nil
}
