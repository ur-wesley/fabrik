package hostplugin

import (
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/internal/plugin"
)

func readPluginEmbedded(rel string) ([]byte, error) {
	return plugin.ReadEmbedded(rel)
}

func seedPluginStatic(baseDir string, w writeSink) error {
	for _, f := range plugin.Files() {
		rel := f[len("fabrik/"):]
		if shouldSkipStaticSeed(rel) {
			continue
		}
		data, err := plugin.ReadEmbedded(rel)
		if err != nil {
			return err
		}
		dst := joinPath(baseDir, filepath.FromSlash(rel))
		if err := w.copyFile(dst, data); err != nil {
			return err
		}
	}
	return nil
}

func shouldSkipStaticSeed(rel string) bool {
	switch {
	case rel == "plugin.json":
		return false
	case rel == "hooks.json", rel == "mcp_config.json":
		return false
	case len(rel) >= 7 && rel[:7] == "skills/":
		return true
	case len(rel) >= 7 && rel[:7] == "agents/":
		return true
	default:
		return false
	}
}

