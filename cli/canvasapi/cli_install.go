package canvasapi

import (
	"context"

	"github.com/ur-wesley/fabrik/cli/internal/platform"
	"github.com/ur-wesley/fabrik/cli/internal/selfupdate"
)

// CLIUpdateConfig mirrors selfupdate.Config for GUI-managed CLI installation and updates.
type CLIUpdateConfig = selfupdate.Config

// CLIUpdateDeps mirrors selfupdate.Deps for GUI-managed CLI installation and testing.
type CLIUpdateDeps = selfupdate.Deps

// Typed CLI release errors for GUI callers (gui cannot import cli/internal/*).
// They alias the selfupdate sentinels, so errors.Is matches either name.
var (
	// ErrCLIReleaseNotFound: the requested CLI release (or its binary download) does not exist.
	ErrCLIReleaseNotFound = selfupdate.ErrReleaseNotFound
	// ErrCLIAssetMissing: the CLI release exists but has no binary for this platform.
	ErrCLIAssetMissing = selfupdate.ErrAssetMissing
)

// UpdateCLI downloads, checksum-verifies, and installs or updates the Fabrik CLI binary.
func UpdateCLI(ctx context.Context, cfg CLIUpdateConfig, deps CLIUpdateDeps) error {
	return selfupdate.Update(ctx, cfg, deps)
}

// CurrentPlatformKey returns the normalized OS/arch release key for the running process.
func CurrentPlatformKey() (string, error) {
	return platform.Current()
}

// IsReleaseTarget reports whether key has an official prebuilt Fabrik CLI release binary.
func IsReleaseTarget(key string) bool {
	return platform.IsReleaseTarget(key)
}

// SelfUpdateAssetName returns the GitHub Release binary filename for key.
func SelfUpdateAssetName(key string) (string, error) {
	return platform.SelfUpdateAssetName(key)
}
