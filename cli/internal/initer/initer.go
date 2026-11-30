// Package initer implements `fabrik init` (port of install/init.sh + init.ps1).
package initer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/apps"
	"github.com/ur-wesley/fabrik/cli/internal/deps"
	"github.com/ur-wesley/fabrik/cli/internal/dshpresets"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/hostplugin"
	"github.com/ur-wesley/fabrik/cli/internal/mcpconfig"
	"github.com/ur-wesley/fabrik/cli/internal/repo"
	"github.com/ur-wesley/fabrik/cli/internal/sqlmigrate"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
	"github.com/ur-wesley/fabrik/cli/internal/ui"
)

// Config mirrors the shell flags.
type Config struct {
	RepoPath   string
	SkipChecks bool
	Yes        bool
	DryRun     bool
	Full       bool
	Apps       []string
	JSON       bool
}

// Deps are injectable seams.
type Deps struct {
	Exec           exec.Runner
	Check          func(ctx context.Context) error
	Out            io.Writer
	SelectApps     func(defaults []string, yes bool) ([]string, error)
	InitStores     func(ctx context.Context, abs string, r exec.Runner) (StoreResult, error)
	RegisterMCP    func(apps []string, repo string) error
	EnsureMemory   func(ctx context.Context) (string, error)
	InstallPlugins func(ctx context.Context, apps []string, repoAbs string, dryRun bool, out io.Writer) error
}

func (d *Deps) defaults() {
	if d.Exec == nil {
		d.Exec = exec.OSRunner{}
	}
	if d.Out == nil {
		d.Out = os.Stdout
	}
	if d.SelectApps == nil {
		d.SelectApps = ui.SelectApps
	}
	if d.InitStores == nil {
		d.InitStores = InitRepoStores
	}
	if d.RegisterMCP == nil {
		d.RegisterMCP = mcpconfig.Register
	}
	if d.EnsureMemory == nil {
		d.EnsureMemory = ensureMemoryDB
	}
	if d.InstallPlugins == nil {
		d.InstallPlugins = hostplugin.Install
	}
}

type initJSON struct {
	Repo     string   `json:"repo"`
	Issues   string   `json:"issues"`
	Graph    string   `json:"graph"`
	Apps     []string `json:"apps"`
	Warnings []string `json:"warnings,omitempty"`
	Created  bool     `json:"created"`
}

// Init initializes repoPath.
func Init(ctx context.Context, cfg Config, d Deps) error {
	d.defaults()
	out := d.Out
	statusOut := out
	if cfg.JSON {
		statusOut = io.Discard
	}
	abs, err := resolveInitDir(cfg.RepoPath)
	if err != nil {
		return err
	}
	var warnings []string
	if !repo.IsGitRepo(abs) {
		msg := "Not a git repository (no .git found). Run `git init` first — Fabrik works best in git repos."
		warnings = append(warnings, msg)
		fmt.Fprintf(statusOut, "%s\n", ui.Warn.Render(msg))
	}
	if !cfg.SkipChecks && d.Check != nil {
		if err := d.Check(ctx); err != nil {
			msg := "(advisory: repo check reported issues — continuing)"
			warnings = append(warnings, msg)
			fmt.Fprintf(statusOut, "%s\n", ui.Warn.Render(msg))
		}
	}
	pins, err := deps.Load()
	if err != nil {
		return err
	}
	selectedApps, err := resolveApps(cfg, d, abs)
	if err != nil {
		return err
	}
	storeRes, err := prepareInitStores(ctx, cfg, d, abs, statusOut)
	if err != nil {
		return err
	}
	if err := d.InstallPlugins(ctx, selectedApps, abs, cfg.DryRun, statusOut); err != nil {
		return err
	}
	if apps.Contains(selectedApps, apps.DeepSeek) {
		if err := dshpresets.Install(cfg.DryRun, statusOut); err != nil {
			return err
		}
	}
	shimApps := filterShimApps(selectedApps)
	mcpApps := hostplugin.FilterRegisterMCP(selectedApps)
	if cfg.Full {
		err = initFull(statusOut, cfg.DryRun, abs, pins.Subagents, selectedApps, shimApps)
	} else {
		err = initThin(statusOut, cfg.DryRun, abs, pins.Subagents, selectedApps, shimApps)
	}
	if err != nil {
		return err
	}
	if hostplugin.NativeHosts(selectedApps)["opencode"] && apps.Contains(selectedApps, apps.OpenCode) {
		staging, err := hostplugin.OpenCodeStagingDir()
		if err != nil {
			return err
		}
		if err := hostplugin.MergeOpenCodePlugin(abs, staging, cfg.DryRun, statusOut); err != nil {
			return err
		}
	}
	if len(mcpApps) > 0 {
		if cfg.DryRun {
			fmt.Fprintf(statusOut, "dry-run: register fabrik mcp for %s\n", strings.Join(mcpApps, ","))
		} else if err := d.RegisterMCP(mcpApps, abs); err != nil {
			return err
		}
	}
	if err := ensureRootAgentsMD(statusOut, cfg.DryRun, cfg.Full, abs); err != nil {
		return err
	}
	if cfg.JSON {
		return json.NewEncoder(out).Encode(initJSON{
			Repo:     abs,
			Issues:   storeRes.IssuesPath,
			Graph:    storeRes.GraphPath,
			Apps:     selectedApps,
			Warnings: warnings,
			Created:  storeRes.Created,
		})
	}
	fmt.Fprintf(out, "issues %s\n", storeRes.IssuesPath)
	fmt.Fprintf(out, "graph %s\n", storeRes.GraphPath)
	return nil
}

func resolveInitDir(target string) (string, error) {
	if target == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		target = cwd
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fmt.Errorf("fabrik: not a directory: %s", abs)
	}
	return abs, nil
}

func prepareInitStores(ctx context.Context, cfg Config, d Deps, abs string, out io.Writer) (StoreResult, error) {
	var storeRes StoreResult
	if cfg.DryRun {
		fmt.Fprintf(out, "dry-run: open issues %s\n", filepath.Join(abs, ".fabrik", "issues.db"))
		fmt.Fprintf(out, "dry-run: open graph %s\n", filepath.Join(abs, ".fabrik", "graph.db"))
		storeRes = StoreResult{
			IssuesPath: filepath.Join(abs, ".fabrik", "issues.db"),
			GraphPath:  filepath.Join(abs, ".fabrik", "graph.db"),
			Created:    true,
		}
		p, err := store.MemoryDBPath()
		if err != nil {
			return StoreResult{}, err
		}
		fmt.Fprintf(out, "dry-run: memory %s\n", p)
		return storeRes, nil
	}
	var err error
	storeRes, err = d.InitStores(ctx, abs, d.Exec)
	if err != nil {
		return StoreResult{}, err
	}
	memPath, err := d.EnsureMemory(ctx)
	if err != nil {
		return StoreResult{}, err
	}
	fmt.Fprintf(out, "memory %s\n", memPath)
	return storeRes, nil
}

func ensureRootAgentsMD(out io.Writer, dry, full bool, abs string) error {
	agentsPath := filepath.Join(abs, "AGENTS.md")
	_, readErr := os.ReadFile(agentsPath)
	body, _ := os.ReadFile(agentsPath)
	if readErr == nil {
		if strings.Contains(string(body), "Fabrik workflow") {
			return nil
		}
		suffix := agentsPointerAppend()
		msg := "Appended Fabrik workflow pointer to AGENTS.md"
		if full {
			suffix = "\n## Fabrik workflow\n\n" + tmpl.WorkflowNote() + "\n"
			msg = "Appended Fabrik workflow to AGENTS.md"
		}
		if err := appendFile(out, dry, agentsPath, suffix); err != nil {
			return err
		}
		fmt.Fprintln(out, msg)
		return nil
	}
	initial := rootAgentsPointer()
	if full {
		initial = "# Agent instructions\n\n## Fabrik workflow\n\n" + tmpl.WorkflowNote() + "\n"
	}
	if err := write(out, dry, agentsPath, initial); err != nil {
		return err
	}
	fmt.Fprintln(out, "Created AGENTS.md")
	return nil
}

func ensureMemoryDB(ctx context.Context) (string, error) {
	path, err := store.MemoryDBPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), fileutil.DirPerm); err != nil {
		return "", err
	}
	if _, err := sqlmigrate.ApplySQLite(ctx, "memory", path); err != nil {
		return "", err
	}
	return path, nil
}
