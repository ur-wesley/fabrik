// Package flow ports .fabrik/fabrik.sh + loop.sh to Go.
//
// Run mirrors fabrik.sh (setup gate, then PRD-or-TUI, then plan + build).
// Loop mirrors loop.sh (poll ready issues, opencode run with the embedded
// PROMPT, opt-in git push via --push). Output goes to stdout only; no state.md.
package flow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

// prdPromptPrefix is the fixed PRD-generation prompt from fabrik.sh.
const prdPromptPrefix = "You are an expert product manager. " +
	"Generate a detailed PRD in .fabrik/docs/PRD.md based on these requirements: "

// Deps are injectable seams (mirrors initer/installer).
type Deps struct {
	Exec      exec.Runner
	Out       io.Writer
	Sleep     func(time.Duration)
	OpenStore func(ctx context.Context, repo string) (LoopStore, error)
	// ACPRun executes a prompt through canvasacp (provider, model, prompt).
	// When nil, flow falls back to the legacy `opencode run` exec path so
	// existing scripts and tests keep working.
	ACPRun func(ctx context.Context, provider, model, prompt string) (string, error)
}

// ResolveFlowProvider picks the ACP provider for a run: explicit flag first,
// then the canvas default provider, falling back to "opencode".
func ResolveFlowProvider(ctx context.Context, explicit string) string {
	if p, err := canvasacp.NormalizeProvider(explicit); err == nil {
		return string(p)
	}
	if cfg, err := canvasstore.GetCanvasConfig(ctx); err == nil {
		if p, perr := canvasacp.NormalizeProvider(cfg.ACP.DefaultProvider); perr == nil {
			return string(p)
		}
	}
	return string(canvasacp.ProviderOpenCode)
}

// ResolveFlowAgent normalizes an explicit agent/squad handle ("agent:<slug>",
// "squad:<slug>", builtin, or "" for default).
func ResolveFlowAgent(handle string) string {
	if strings.TrimSpace(handle) == "" {
		return ""
	}
	if v, err := canvasstore.NormalizeBuildAgent(handle); err == nil {
		return v
	}
	if v, err := canvasstore.NormalizeCanvasAgent(handle); err == nil {
		return v
	}
	return strings.ToLower(strings.TrimSpace(handle))
}

func (d *Deps) defaults() {
	if d.Exec == nil {
		d.Exec = exec.OSRunner{}
	}
	if d.Out == nil {
		d.Out = os.Stdout
	}
	if d.Sleep == nil {
		d.Sleep = time.Sleep
	}
}

// RunConfig mirrors the fabrik.sh flags.
type RunConfig struct {
	RepoPath string
	Prompt   string
	Auto     bool
	// Agent selects an AgentProfile ("agent:<slug>") or builtin agent.
	Agent string
	// Squad selects a squad ("squad:<slug>").
	Squad string
	// Provider overrides the canvas default ACP provider.
	Provider string
	// Model overrides the provider default model.
	Model string
}

// LoopConfig mirrors the loop.sh args.
type LoopConfig struct {
	RepoPath string
	Mode     string // plan|build
	Max      int    // 0 = until no open/ready issues
	// AutoPush enables `git push` after each iteration. Default false:
	// never push without explicit user approval (--push).
	AutoPush bool
	// Agent selects an AgentProfile ("agent:<slug>") or builtin agent.
	Agent string
	// Squad selects a squad ("squad:<slug>").
	Squad string
	// Provider overrides the canvas default ACP provider.
	Provider string
	// Model overrides the provider default model.
	Model string
}

func resolveRepo(repo string) (string, error) {
	if repo == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		repo = cwd
	}
	return filepath.Abs(repo)
}

// CheckSetup gates on Fabrik v2 repo layout (.fabrik/issues.db + config).
func CheckSetup(repo string) error {
	//nolint:contextcheck // store.RepoRoot shells out to git internally; no context API exists upstream.
	if _, ok := store.RepoRoot(repo); !ok {
		return fmt.Errorf("fabrik setup incomplete: no store (run fabrik init first)")
	}
	if !store.ProjectConfigExists(repo) {
		return fmt.Errorf("fabrik setup incomplete: missing .fabrik/config.toml or " +
			".fabrik/config.yaml (run fabrik init first)")
	}
	return nil
}

// Run executes the Fabrik workflow: setup gate, PRD-or-TUI, then plan + build.
func Run(ctx context.Context, cfg RunConfig, d Deps) error {
	d.defaults()
	repo, err := resolveRepo(cfg.RepoPath)
	if err != nil {
		return err
	}
	//nolint:contextcheck // CheckSetup gates on store.RepoRoot, which shells out to git without a context API.
	if err := CheckSetup(repo); err != nil {
		return err
	}
	if err := writeLine(d.Out, "Starting Fabrik workflow..."); err != nil {
		return err
	}
	if err := runSetupPhase(ctx, cfg, d, repo); err != nil {
		return err
	}
	if err := writeLine(d.Out, "Step 2: Planning..."); err != nil {
		return err
	}
	if err := Loop(ctx, LoopConfig{RepoPath: repo, Mode: "plan",
		Agent: cfg.Agent, Squad: cfg.Squad, Provider: cfg.Provider, Model: cfg.Model}, d); err != nil {
		return err
	}
	// Planner -> builder pause (shared CTA agents/cta.md): never auto-start
	// the build wave. The user replies APPROVE to land + build, REVIEW
	// <note> to amend, STOP to pause.
	if err := writeLine(d.Out, "Step 3: Build wave paused for APPROVE (shared CTA agents/cta.md)."); err != nil {
		return err
	}
	return writeLine(d.Out,
		"Reply APPROVE to land + start the build wave: fabrik loop build (no commit). REVIEW <note> amends. STOP pauses.")
}

// runSetupPhase runs the PRD generation (auto) or interactive TUI gate.
func runSetupPhase(ctx context.Context, cfg RunConfig, d Deps, repo string) error {
	if !cfg.Auto {
		return runTUIPhase(ctx, d, repo)
	}
	if strings.TrimSpace(cfg.Prompt) == "" {
		return fmt.Errorf("--auto requires -p/--prompt with the initial requirements")
	}
	if wantsACP(cfg.Agent, cfg.Squad, cfg.Provider, cfg.Model, d) {
		provider := ResolveFlowProvider(ctx, cfg.Provider)
		if _, err := d.ACPRun(ctx, provider, cfg.Model, prdPromptPrefix+cfg.Prompt); err != nil {
			return fmt.Errorf("fabrik %s run PRD: %w", provider, err)
		}
		return nil
	}
	if _, err := d.Exec.RunIn(ctx, repo, "opencode", "run", prdPromptPrefix+cfg.Prompt); err != nil {
		return fmt.Errorf("opencode run PRD: %w", err)
	}
	return nil
}

// wantsACP reports whether the run should go through canvasacp instead of the
// legacy hardcoded "opencode" exec path.
func wantsACP(agent, squad, provider, model string, d Deps) bool {
	if d.ACPRun == nil {
		return false
	}
	if strings.TrimSpace(agent) != "" || strings.TrimSpace(squad) != "" ||
		strings.TrimSpace(provider) != "" || strings.TrimSpace(model) != "" {
		return true
	}
	return false
}

// runPrompt executes one prompt through canvasacp when the caller opted in
// (explicit agent/squad/provider/model or ACPRun hook), else via legacy exec.
func runPrompt(ctx context.Context, kind string, cfg LoopConfig, d Deps, repo, prompt string) error {
	if wantsACP(cfg.Agent, cfg.Squad, cfg.Provider, cfg.Model, d) {
		provider := ResolveFlowProvider(ctx, cfg.Provider)
		if _, err := d.ACPRun(ctx, provider, cfg.Model, prompt); err != nil {
			return fmt.Errorf("fabrik %s run %s: %w", provider, kind, err)
		}
		return nil
	}
	if _, err := d.Exec.RunIn(ctx, repo, "opencode", "run", prompt); err != nil {
		return fmt.Errorf("opencode run %s: %w", kind, err)
	}
	return nil
}

// runTUIPhase renders the interactive opencode TUI for manual PRD work.
func runTUIPhase(ctx context.Context, d Deps, repo string) error {
	if err := writeLine(d.Out, "Step 1: /grill-with-docs, /to-prd, /exit"); err != nil {
		return err
	}
	// TUI needs the real stdio: OSRunner.Run nulls stdin, so a
	// prompting child would fail fast instead of rendering.
	if _, err := d.Exec.RunInteractive(ctx, repo, "opencode"); err != nil {
		return fmt.Errorf("opencode TUI: %w", err)
	}
	return nil
}

// validBranch reports whether name is a safe git branch for push.
func validBranch(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.HasPrefix(name, ".") {
		return false
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, " \t\n\r~^:?*[]\\") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func currentBranch(ctx context.Context, r exec.Runner, repo string) string {
	out, err := r.RunIn(ctx, repo, "git", "branch", "--show-current")
	branch := strings.TrimSpace(out)
	if err != nil || branch == "" || !validBranch(branch) {
		return ""
	}
	return branch
}

// Loop polls ready issues and drives opencode runs until no unfinished
// issues remain (build) or one pass completes (plan), capped by Max.
// All commands run in the repo dir (RepoPath, default cwd).
func Loop(ctx context.Context, cfg LoopConfig, d Deps) error {
	d.defaults()
	if cfg.Mode != "plan" && cfg.Mode != "build" {
		return fmt.Errorf("unknown mode %q: want plan|build", cfg.Mode)
	}
	repo, err := resolveRepo(cfg.RepoPath)
	if err != nil {
		return err
	}
	prompt, err := tmpl.Read("hub/PROMPT_" + cfg.Mode + ".md")
	if err != nil {
		return fmt.Errorf("prompt file hub/PROMPT_%s.md: %w", cfg.Mode, err)
	}
	if d.OpenStore == nil {
		return fmt.Errorf("fabrik: loop store not configured")
	}
	branch := currentBranch(ctx, d.Exec, repo)
	iter := 0
	for {
		if cfg.Max > 0 && iter >= cfg.Max {
			if err := writeFmt(d.Out, "Reached max iterations: %d\n", cfg.Max); err != nil {
				return err
			}
			break
		}
		cont, err := runLoopIteration(ctx, cfg, d, repo, prompt, branch, iter)
		if err != nil {
			return err
		}
		if !cont {
			break
		}
		iter++
		if cfg.Mode == "plan" {
			msg := "Planning complete. Reply APPROVE to land + start the build wave: " +
				"fabrik loop build (no commit). REVIEW <note> amends. STOP pauses."
			if err := writeLine(d.Out, msg); err != nil {
				return err
			}
			break
		}
		d.Sleep(3 * time.Second)
	}
	return nil
}

// runLoopIteration runs one poll-claim-execute-push cycle.
// It reports whether the loop should continue.
func runLoopIteration(ctx context.Context, cfg LoopConfig, d Deps, repo, prompt, branch string,
	iter int) (bool, error) {
	target, readyIssues, unfinished, done, err := claimLoopTarget(ctx, d, repo, cfg.Mode)
	if err != nil {
		return false, err
	}
	if target == nil {
		return false, nil
	}
	if err := printLoopHeader(d.Out, cfg.Mode, iter, unfinished, done,
		len(readyIssues), target.id, target.desc); err != nil {
		return false, err
	}
	if err := runPrompt(ctx, cfg.Mode, cfg, d, repo, prompt); err != nil {
		return false, err
	}
	if err := maybePush(ctx, d, repo, cfg.AutoPush, branch); err != nil {
		return false, err
	}
	return true, nil
}

// loopTarget is the claimed issue (build) or plan pass descriptor.
type loopTarget struct {
	id   string
	desc string
}

// claimLoopTarget opens the store, snapshots issues, claims the next ready
// build issue when needed, and closes the store. A nil target means stop.
func claimLoopTarget(ctx context.Context, d Deps, repo, mode string) (*loopTarget, []LoopIssue, int, int, error) {
	issueStore, err := d.OpenStore(ctx, repo)
	if err != nil {
		if errors.Is(err, store.ErrNoStore) {
			return nil, nil, 0, 0, err
		}
		return nil, nil, 0, 0, fmt.Errorf("fabrik: store: %w", err)
	}
	unfinished, done, readyIssues, serr := issueStore.Snapshot(ctx)
	if serr != nil {
		if cerr := issueStore.Close(); cerr != nil {
			return nil, nil, 0, 0, fmt.Errorf("fabrik: store: %w (close: %w)", serr, cerr)
		}
		return nil, nil, 0, 0, fmt.Errorf("fabrik: store: %w", serr)
	}
	target := &loopTarget{id: "plan", desc: "PRD gap analysis and issue create"}
	if mode == "build" {
		buildTarget, berr := claimBuildTarget(ctx, d, issueStore, unfinished, readyIssues)
		if berr != nil {
			return nil, nil, 0, 0, berr
		}
		if buildTarget == nil {
			return nil, nil, 0, 0, nil
		}
		target = buildTarget
	}
	if cerr := issueStore.Close(); cerr != nil {
		return nil, nil, 0, 0, fmt.Errorf("fabrik: store: %w", cerr)
	}
	return target, readyIssues, unfinished, done, nil
}

// claimBuildTarget claims the next ready build issue, printing stop reasons.
// A nil target means the loop should stop.
func claimBuildTarget(ctx context.Context, d Deps, issueStore LoopStore,
	unfinished int, readyIssues []LoopIssue) (*loopTarget, error) {
	if unfinished == 0 {
		if cerr := issueStore.Close(); cerr != nil {
			return nil, fmt.Errorf("fabrik: store close: %w", cerr)
		}
		if err := writeLine(d.Out, "No open issues."); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if len(readyIssues) == 0 {
		if cerr := issueStore.Close(); cerr != nil {
			return nil, fmt.Errorf("fabrik: store close: %w", cerr)
		}
		if err := writeLine(d.Out, "Open issues exist but none are ready."); err != nil {
			return nil, err
		}
		return nil, nil
	}
	claimed, cerr := issueStore.ClaimNext(ctx, "fabrik")
	if cerr != nil {
		if ccerr := issueStore.Close(); ccerr != nil {
			return nil, fmt.Errorf("fabrik: claim: %w (close: %w)", cerr, ccerr)
		}
		return nil, fmt.Errorf("fabrik: claim: %w", cerr)
	}
	if err := writeFmt(d.Out, "claim %s  %s\n", claimed.ID, claimed.Title); err != nil {
		if ccerr := issueStore.Close(); ccerr != nil {
			return nil, fmt.Errorf("fabrik: claim output: %w (close: %w)", err, ccerr)
		}
		return nil, err
	}
	return &loopTarget{id: claimed.ID, desc: claimed.Title}, nil
}

// printLoopHeader prints the iteration banner between store close and execute.
func printLoopHeader(out io.Writer, mode string, iter, unfinished, done, ready int, id, desc string) error {
	lines := []string{
		"====================================================",
		fmt.Sprintf("FABRIK %s (iteration %d)", mode, iter+1),
		fmt.Sprintf("Open: %d | Closed: %d | Ready: %d", unfinished, done, ready),
		fmt.Sprintf("Target: %s — %s", id, desc),
		"====================================================",
	}
	for _, line := range lines {
		if err := writeLine(out, line); err != nil {
			return err
		}
	}
	return nil
}

// maybePush pushes the branch when AutoPush is set, skipping unknown branches.
func maybePush(ctx context.Context, d Deps, repo string, autoPush bool, branch string) error {
	if !autoPush {
		return writeLine(d.Out, "Push skipped (re-run with --push to push explicitly).")
	}
	if branch == "" {
		return writeLine(d.Out, "Push skipped (unknown branch).")
	}
	// `--` guards against branch names parsed as flags; the
	// branch passed validation in currentBranch.
	if _, err := d.Exec.RunIn(ctx, repo, "git", "push", "origin", "--", branch); err != nil {
		return writeFmt(d.Out, "Push failed: %v\n", err)
	}
	return nil
}

// writeLine writes s plus a newline, surfacing write errors to errcheck.
func writeLine(out io.Writer, s string) error {
	if _, err := fmt.Fprintln(out, s); err != nil {
		return err
	}
	return nil
}

// writeFmt writes formatted output, surfacing write errors to errcheck.
func writeFmt(out io.Writer, format string, args ...any) error {
	if _, err := fmt.Fprintf(out, format, args...); err != nil {
		return err
	}
	return nil
}
