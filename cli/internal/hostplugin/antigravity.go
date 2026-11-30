package hostplugin

import (
	"context"
	"io"
	"os/exec"
	"path/filepath"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/plugin"
)

func afterPublishAntigravity(
	ctx context.Context, home, _, staging string, dryRun bool, out io.Writer, w writeSink,
) error {
	ideDest := plugin.Dir(home)
	if dryRun {
		reportf(out, "dry-run: agy plugin install %s\n", staging)
		reportf(out, "dry-run: write IDE plugin.json %s\n", filepath.Join(ideDest, "plugin.json"))
		return nil
	}
	if agy, err := exec.LookPath("agy"); err == nil {
		//nolint:gosec // agy resolved via LookPath; staging is under the plugins dir
		cmd := exec.CommandContext(ctx, agy, "plugin", "install", staging)
		iexec.HideWindow(cmd)
		cmd.Stdout = out
		cmd.Stderr = out
		if err := cmd.Run(); err != nil {
			reportf(out, "warning: agy plugin install failed: %v (files copied to %s)\n", err, staging)
		}
	}
	if err := w.write(filepath.Join(ideDest, "plugin.json"), antigravityIDEPluginJSON()); err != nil {
		return err
	}
	return nil
}
