package main

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed frontend/package.json
var frontendPkgJSON []byte

// AppVersion may be stamped via -ldflags "-X main.AppVersion=..." at release time.
//
//nolint:gochecknoglobals // ldflags-injected version string; empty means dev build.
var AppVersion = ""

// GetAppVersion returns the stamped GUI version, else frontend/package.json version, else "dev".
func GetAppVersion() string {
	if v := strings.TrimPrefix(strings.TrimSpace(AppVersion), "v"); v != "" {
		return v
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(frontendPkgJSON, &pkg); err == nil {
		if v := strings.TrimPrefix(strings.TrimSpace(pkg.Version), "v"); v != "" {
			return v
		}
	}
	return "dev"
}
