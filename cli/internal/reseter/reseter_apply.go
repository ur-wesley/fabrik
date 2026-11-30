package reseter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
)

type resetApplier struct {
	d       Deps
	ctx     context.Context
	out     io.Writer
	plan    *PlanResult
	errs    []error
	deleted int
}

func (a *resetApplier) applyOpencode() {
	plan := a.plan
	switch plan.OpencodeAction {
	case OpencodeNone:
		// nothing to remove
	case OpencodeDelete:
		if err := os.Remove(plan.OpencodePath); err == nil || os.IsNotExist(err) {
			outln(a.out, "deleted opencode.json")
			a.deleted++
		} else {
			a.errs = append(a.errs, fmt.Errorf("remove opencode.json: %w", err))
		}
	case OpencodeUpdate:
		if err := os.WriteFile(plan.OpencodePath, []byte(plan.OpencodeContent), fileutil.ConfigPerm); err == nil {
			outln(a.out, "updated opencode.json (removed Fabrik agents)")
		} else {
			a.errs = append(a.errs, fmt.Errorf("write opencode.json: %w", err))
		}
	}
	if err := stripOpencodeFabrikMCP(plan.OpencodePath); err != nil {
		a.errs = append(a.errs, err)
	}
}

func (a *resetApplier) deletePlannedFiles() {
	abs := a.plan.RepoDir
	for _, f := range a.plan.FilesToDelete {
		rel := relQuiet(abs, f)
		if err := os.Remove(f); err == nil || os.IsNotExist(err) {
			outf(a.out, "deleted %s\n", rel)
			a.deleted++
		} else {
			a.errs = append(a.errs, fmt.Errorf("remove %s: %w", filepath.ToSlash(rel), err))
		}
	}
}

func (a *resetApplier) applyAgentsMd() {
	plan := a.plan
	switch plan.AgentsMdAction {
	case AgentsMdNone:
		// nothing to remove
	case AgentsMdDelete:
		if err := os.Remove(plan.AgentsMdPath); err == nil || os.IsNotExist(err) {
			outln(a.out, "deleted AGENTS.md")
			a.deleted++
		} else {
			a.errs = append(a.errs, fmt.Errorf("remove AGENTS.md: %w", err))
		}
	case AgentsMdUpdate:
		if err := os.WriteFile(plan.AgentsMdPath, []byte(plan.AgentsMdContent), fileutil.ConfigPerm); err == nil {
			outln(a.out, "updated AGENTS.md (removed Fabrik workflow)")
		} else {
			a.errs = append(a.errs, fmt.Errorf("write AGENTS.md: %w", err))
		}
	}
}

func (a *resetApplier) removeFabrikState() {
	abs := a.plan.RepoDir
	for _, dir := range a.plan.DirsToDelete {
		rel := relQuiet(abs, dir)
		if err := os.RemoveAll(dir); err == nil || os.IsNotExist(err) {
			outf(a.out, "deleted %s\n", rel)
			a.deleted++
		} else {
			a.errs = append(a.errs, fmt.Errorf("remove %s: %w", filepath.ToSlash(rel), err))
		}
	}
	if err := stripFabrikGitignore(abs, a.out); err != nil {
		a.errs = append(a.errs, err)
	}
}

func (a *resetApplier) removeBeadsWiring() {
	plan := a.plan
	if !plan.RemoveBeads {
		return
	}
	if _, err := a.d.Exec.LookPath("bd"); err == nil {
		if _, err := a.d.Exec.RunIn(a.ctx, plan.RepoDir, "bd", "setup", "cursor", "--remove"); err != nil {
			a.errs = append(a.errs, fmt.Errorf("bd setup cursor --remove: %w", err))
		}
		if _, err := a.d.Exec.RunIn(a.ctx, plan.RepoDir, "bd", "setup", "opencode", "--remove"); err != nil {
			a.errs = append(a.errs, fmt.Errorf("bd setup opencode --remove: %w", err))
		}
	}
	if exists(plan.BeadsDirPath) {
		if err := os.RemoveAll(plan.BeadsDirPath); err == nil {
			outln(a.out, "deleted .beads/")
			a.deleted++
		} else {
			a.errs = append(a.errs, fmt.Errorf("remove .beads: %w", err))
		}
	}
	if exists(plan.BeadsLockPath) {
		if err := os.Remove(plan.BeadsLockPath); err == nil || os.IsNotExist(err) {
			a.deleted++
		} else {
			a.errs = append(a.errs, fmt.Errorf("remove .beads.gate.lock: %w", err))
		}
	}
}

func (a *resetApplier) pruneEmptyDirs() {
	abs := a.plan.RepoDir
	for _, root := range []string{filepath.Join(abs, ".dsh", "skills")} {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				removeIfEmpty(filepath.Join(root, e.Name()))
			}
		}
	}
	pruneDirs := []string{
		filepath.Join(abs, ".cursor", "agents"),
		filepath.Join(abs, ".cursor", "rules", "agents"),
		filepath.Join(abs, ".cursor", "rules"),
		filepath.Join(abs, ".cursor"),
		filepath.Join(abs, ".opencode", "skills"),
		filepath.Join(abs, ".opencode", "agents"),
		filepath.Join(abs, ".opencode"),
		filepath.Join(abs, ".pi", "agent", "agents"),
		filepath.Join(abs, ".pi", "agent"),
		filepath.Join(abs, ".pi", "skills"),
		filepath.Join(abs, ".pi"),
		filepath.Join(abs, ".dsh", "skills"),
		filepath.Join(abs, ".dsh"),
		filepath.Join(abs, ".fabrik"),
	}
	for _, dir := range pruneDirs {
		removeIfEmpty(dir)
	}
}

func removeIfEmpty(dir string) {
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) == 0 {
		removeQuiet(dir)
	}
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// fabrikGitignoreLines lists tracked Fabrik state stripped from .gitignore on reset. Read-only after init.
//
//nolint:gochecknoglobals // read-only gitignore template, intentionally package-level.
var fabrikGitignoreLines = []string{
	".fabrik/graph.db",
	".fabrik/export/",
	".fabrik/issues.db",
	".fabrik/issues.db-wal",
	".fabrik/issues.db-shm",
}

func stripOpencodeFabrikMCP(path string) error {
	if path == "" {
		return nil
	}
	//nolint:gosec // G304: path is the in-plan opencode.json path, never user input.
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read opencode.json: %w", err)
	}
	var root map[string]interface{}
	if uerr := json.Unmarshal(raw, &root); uerr != nil {
		return nil //nolint:nilerr // unparseable opencode.json carries no Fabrik MCP entry to strip; not a reset failure.
	}
	mcp, ok := root["mcp"].(map[string]interface{})
	if !ok {
		return nil
	}
	delete(mcp, "fabrik")
	if len(mcp) == 0 {
		delete(root, "mcp")
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("encode opencode.json: %w", err)
	}
	if err := os.WriteFile(path, append(out, '\n'), fileutil.ConfigPerm); err != nil {
		return fmt.Errorf("write opencode.json: %w", err)
	}
	return nil
}

func stripFabrikGitignore(abs string, out io.Writer) error {
	path := filepath.Join(abs, ".gitignore")
	//nolint:gosec // G304: path is always <abs>/.gitignore, a fixed filename.
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read .gitignore: %w", err)
	}
	lines, nl := splitLines(string(data))
	var keep []string
	removed := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if slices.Contains(fabrikGitignoreLines, trim) {
			removed = true
			continue
		}
		keep = append(keep, line)
	}
	if !removed {
		return nil
	}
	body := strings.TrimRight(strings.Join(keep, nl), "\r\n")
	if body != "" {
		body += nl
	}
	//nolint:gosec // G703: path is always <abs>/.gitignore, a fixed filename.
	if err := os.WriteFile(path, []byte(body), fileutil.ConfigPerm); err != nil {
		return fmt.Errorf("write .gitignore: %w", err)
	}
	outln(out, "updated .gitignore")
	return nil
}
