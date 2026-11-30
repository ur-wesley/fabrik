// Package updatedeps implements `fabrik update-deps`
// (port of install/update-deps.sh + update-deps.ps1).
package updatedeps

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/ui"
)

// Fetcher resolves latest versions. Production uses HTTP; tests stub it.
type Fetcher struct {
	// Client for API calls.
	Client *http.Client
	// PypiVersion overrides PyPI lookup (tests).
	PypiVersion map[string]string
}

func (f *Fetcher) client() *http.Client {
	if f.Client != nil {
		return f.Client
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func (f *Fetcher) pypiVersion(ctx context.Context, pkg string) (string, error) {
	if v, ok := f.PypiVersion[pkg]; ok {
		return v, nil
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, "https://pypi.org/pypi/"+pkg+"/json", nil)
	if err != nil {
		return "", err
	}
	resp, err := f.client().Do(req)
	if err != nil {
		return "", err
	}
	defer closeQuiet(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("pypi %s: %s", pkg, resp.Status)
	}
	var v struct {
		Info struct {
			Version string `json:"version"`
		} `json:"info"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		return "", err
	}
	if v.Info.Version == "" {
		return "", fmt.Errorf("pypi %s: empty version", pkg)
	}
	return v.Info.Version, nil
}

// Pins is the mutable subset of deps.json. Fabrik-only: only graphify
// (PyPI) is refreshed. Legacy beads/engram blocks may still exist in older
// deps.json files — they are preserved untouched by the generic rewrite
// below and consumed only by the migrater one-time import path
// (cli/internal/migrater importBeads/importEngram), never refreshed here.
type Pins struct {
	Graphify struct {
		Pypi     string `json:"pypi"`
		Version  string `json:"version"`
		SkillRef string `json:"skillRef"`
		SkillURL string `json:"skillUrl"`
	} `json:"graphify"`
	Pi struct {
		McpAdapter string `json:"mcpAdapter"`
	} `json:"pi"`
	Agents    []string `json:"agents"`
	Skills    []string `json:"skills"`
	Subagents []string `json:"subagents"`
}

// Refresh resolves the latest graphify pin and rewrites depsPath (JSON shape
// preserved generically). Legacy beads/engram blocks are left as-is when
// present — see Pins.
func Refresh(ctx context.Context, out io.Writer, f *Fetcher, depsPath string, yes, dryRun bool) error {
	raw, err := os.ReadFile(filepath.Clean(depsPath)) //nolint:gosec // depsPath is an explicit CLI arg
	if err != nil {
		return fmt.Errorf("read %s: %w", depsPath, err)
	}
	var pins Pins
	if perr := json.Unmarshal(raw, &pins); perr != nil {
		return fmt.Errorf("parse %s: %w", depsPath, perr)
	}

	graphifyVer, err := f.pypiVersion(ctx, pins.Graphify.Pypi)
	if err != nil {
		return err
	}

	reportf(out, "Latest pins:\n  graphify %s\n", graphifyVer)
	if !ui.Confirm(fmt.Sprintf("Write pins to %s?", depsPath), yes) {
		return fmt.Errorf("declined")
	}
	if dryRun {
		reportf(out, "dry-run: no write to %s\n", depsPath)
		return nil
	}

	// Rewrite generically to preserve unknown fields and key order as much as
	// encoding/json allows (shell used python json.dump indent=2).
	// Legacy beads/engram blocks fall through untouched here.
	var doc map[string]any
	if derr := json.Unmarshal(raw, &doc); derr != nil {
		return derr
	}
	if g, ok := doc["graphify"].(map[string]any); ok {
		g["version"] = graphifyVer
	}
	out2, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	out2 = append(out2, '\n')
	if err := os.WriteFile(depsPath, out2, fileutil.ConfigPerm); err != nil {
		return err
	}
	reportf(out, "Updated deps.json:\n  graphify %s\n", graphifyVer)
	reportln(out, "")
	reportln(out, "Run fabrik setup to install the new pins.")
	return nil
}
