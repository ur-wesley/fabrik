package hostplugin

import (
	"fmt"
	"io"
	"os/exec"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/internal/plugin"
)

func afterPublishAntigravity(home, _, staging string, dryRun bool, out io.Writer, w writeSink) error {
	ideDest := plugin.Dir(home)
	if dryRun {
		fmt.Fprintf(out, "dry-run: agy plugin install %s\n", staging)
		fmt.Fprintf(out, "dry-run: write IDE plugin.json %s\n", filepath.Join(ideDest, "plugin.json"))
		return nil
	}
	if agy, err := exec.LookPath("agy"); err == nil {
		cmd := exec.Command(agy, "plugin", "install", staging)
		cmd.Stdout = out
		cmd.Stderr = out
		if err := cmd.Run(); err != nil {
			fmt.Fprintf(out, "warning: agy plugin install failed: %v (files copied to %s)\n", err, staging)
		}
	}
	if err := w.write(filepath.Join(ideDest, "plugin.json"), antigravityIDEPluginJSON()); err != nil {
		return err
	}
	return nil
}
