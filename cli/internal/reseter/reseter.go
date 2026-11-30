// Package reseter implements `fabrik reset` (un-init / deinit).
package reseter

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/ui"
)

// Config mirrors the CLI flags.
type Config struct {
	RepoPath string
	Yes      bool
	DryRun   bool
	Beads    bool
	NoBeads  bool
}

// Deps are injectable seams.
type Deps struct {
	Exec    exec.Runner
	Confirm func(prompt string, defaultYes bool) bool
	Out     io.Writer
}

func (d *Deps) defaults() {
	if d.Exec == nil {
		d.Exec = exec.OSRunner{}
	}
	if d.Confirm == nil {
		d.Confirm = ui.Confirm
	}
	if d.Out == nil {
		d.Out = os.Stdout
	}
}

type AgentsMdAction int

const (
	AgentsMdNone AgentsMdAction = iota
	AgentsMdDelete
	AgentsMdUpdate
)

type OpencodeAction int

const (
	OpencodeNone OpencodeAction = iota
	OpencodeDelete
	OpencodeUpdate
)

// PlanResult holds all planned filesystem modifications.
type PlanResult struct {
	RepoDir       string
	FilesToDelete []string
	DirsToDelete  []string

	OpencodeAction  OpencodeAction
	OpencodePath    string
	OpencodeContent string

	AgentsMdAction  AgentsMdAction
	AgentsMdPath    string
	AgentsMdContent string

	RemoveBeads   bool
	BeadsDirPath  string
	BeadsLockPath string
}

func isNonInteractive() bool {
	if flag.Lookup("test.v") != nil || os.Getenv("CI") != "" {
		return true
	}
	if f, err := os.Stdin.Stat(); err == nil && (f.Mode()&os.ModeCharDevice) == 0 {
		return true
	}
	return false
}

// Reset removes Fabrik configuration from repoPath.
func Reset(ctx context.Context, cfg Config, d Deps) error {
	useDefaultConfirm := d.Confirm == nil
	d.defaults()
	out := d.Out

	abs, err := resolveRepoDir(cfg.RepoPath)
	if err != nil {
		return err
	}
	if err := confirmReset(cfg, d, useDefaultConfirm, abs); err != nil {
		return err
	}
	cfg.Beads = resolveRemoveBeads(cfg, d, abs)
	plan, err := Plan(abs, cfg)
	if err != nil {
		return err
	}
	if cfg.DryRun {
		return executeDryRun(out, plan)
	}
	return executeReset(ctx, out, plan, d)
}

func resolveRepoDir(target string) (string, error) {
	if target == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		target = cwd
	}
	return filepath.Abs(target)
}

func confirmReset(cfg Config, d Deps, useDefaultConfirm bool, abs string) error {
	if cfg.DryRun || cfg.Yes {
		return nil
	}
	if useDefaultConfirm && isNonInteractive() {
		return fmt.Errorf("reset requires --yes in non-interactive mode (no TTY); re-run with --yes to confirm deletion in %s", abs)
	}
	if !d.Confirm(fmt.Sprintf("Reset Fabrik configuration in %s?", abs), cfg.Yes) {
		return fmt.Errorf("reset declined")
	}
	return nil
}

func resolveRemoveBeads(cfg Config, d Deps, abs string) bool {
	if cfg.Beads || cfg.NoBeads || cfg.Yes || cfg.DryRun {
		return cfg.Beads
	}
	hasBeadsDir := exists(filepath.Join(abs, ".beads"))
	hasBeadsRule := exists(filepath.Join(abs, ".cursor", "rules", "beads.mdc"))
	if (hasBeadsDir || hasBeadsRule) && d.Confirm("Remove Beads integration and .beads as well?", false) {
		return true
	}
	return false
}

type dryRunPrinter struct {
	out     io.Writer
	abs     string
	plan    *PlanResult
	actions bool
}

func executeDryRun(out io.Writer, plan *PlanResult) error {
	p := &dryRunPrinter{out: out, abs: plan.RepoDir, plan: plan}
	p.printOpencode()
	p.printFiles()
	p.printAgentsMd()
	p.printDirs()
	p.printBeads()

	if !p.actions {
		fmt.Fprintln(out, "reset: nothing to remove")
		return nil
	}
	fmt.Fprintln(out, "would prune empty directories (.cursor, .opencode, .pi)")
	return nil
}

func (p *dryRunPrinter) printOpencode() {
	if p.plan.OpencodeAction == OpencodeDelete {
		rel, _ := filepath.Rel(p.abs, p.plan.OpencodePath)
		fmt.Fprintf(p.out, "would delete %s\n", filepath.ToSlash(rel))
		p.actions = true
	} else if p.plan.OpencodeAction == OpencodeUpdate {
		rel, _ := filepath.Rel(p.abs, p.plan.OpencodePath)
		fmt.Fprintf(p.out, "would remove Fabrik agents from %s\n", filepath.ToSlash(rel))
		p.actions = true
	}
}

func (p *dryRunPrinter) printFiles() {
	for _, f := range p.plan.FilesToDelete {
		rel, _ := filepath.Rel(p.abs, f)
		fmt.Fprintf(p.out, "would delete %s\n", filepath.ToSlash(rel))
		p.actions = true
	}
}

func (p *dryRunPrinter) printAgentsMd() {
	if p.plan.AgentsMdAction == AgentsMdDelete {
		rel, _ := filepath.Rel(p.abs, p.plan.AgentsMdPath)
		fmt.Fprintf(p.out, "would delete %s\n", filepath.ToSlash(rel))
		p.actions = true
	} else if p.plan.AgentsMdAction == AgentsMdUpdate {
		rel, _ := filepath.Rel(p.abs, p.plan.AgentsMdPath)
		fmt.Fprintf(p.out, "would strip Fabrik workflow from %s\n", filepath.ToSlash(rel))
		p.actions = true
	}
}

func (p *dryRunPrinter) printDirs() {
	for _, dir := range p.plan.DirsToDelete {
		rel, _ := filepath.Rel(p.abs, dir)
		fmt.Fprintf(p.out, "would delete %s\n", filepath.ToSlash(rel))
		p.actions = true
	}
}

func (p *dryRunPrinter) printBeads() {
	if !p.plan.RemoveBeads {
		return
	}
	if exists(p.plan.BeadsDirPath) {
		fmt.Fprintln(p.out, "would delete .beads (entire directory)")
		p.actions = true
	}
	if exists(p.plan.BeadsLockPath) {
		fmt.Fprintln(p.out, "would delete .beads.gate.lock")
		p.actions = true
	}
	fmt.Fprintln(p.out, "would run bd setup cursor --remove and bd setup opencode --remove")
	p.actions = true
}

func executeReset(ctx context.Context, out io.Writer, plan *PlanResult, d Deps) error {
	a := &resetApplier{ctx: ctx, out: out, plan: plan, d: d}
	a.applyOpencode()
	a.deletePlannedFiles()
	a.applyAgentsMd()
	a.removeFabrikState()
	a.removeBeadsWiring()
	a.pruneEmptyDirs()

	if len(a.errs) > 0 {
		return errors.Join(a.errs...)
	}
	if a.deleted == 0 && plan.OpencodeAction == OpencodeNone && plan.AgentsMdAction == AgentsMdNone {
		fmt.Fprintln(out, "reset: nothing to remove")
		return nil
	}
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "Done. Fabrik configuration removed. Client apps reverted to default behaviour.")
	return nil
}
