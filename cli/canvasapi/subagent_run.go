// Cross-provider subagent execution bridge for the `subagent_run` MCP tool.
//
// A canvas agent (opencode, claude, cursor, antigravity, or acp) can delegate
// one task to a Fabrik subagent. The runner resolves the target provider+model
// from explicit args, env overrides, or Canvas build config, enforces the
// recursion/allowlist/permission boundaries, and executes the subagent on the
// resolved provider so `sub=provider:model` works on ANY host.
package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

// maxSubagentDepth caps nested subagent spawning. A run at depth >= max is
// rejected so nested runs cannot infinite-loop.
const maxSubagentDepth = 2

// subagentHeartbeatInterval is how often a running child sends a session
// heartbeat straight to the parent's OnEvent so the parent adapter's idle
// timer survives a quiet child. Session events are ephemeral: they are
// emitted live but never persisted.
//
//nolint:gochecknoglobals // test seam: silent-child keepalive tests shorten it.
var subagentHeartbeatInterval = 60 * time.Second

// SubagentRunInput is one delegated subagent task from a host agent.
type SubagentRunInput struct {
	// Env optionally overrides the FABRIK_* subagent policy for this one run,
	// so concurrent sessions in one process stay isolated.
	Env *SubagentEnvOverride `json:"env,omitempty"`
	// OnEvent, when set, receives the child run's progress events (startup
	// activity, tool start/end, thinking, step activities, errors) so a host
	// can stream nested subagent steps into the parent turn while it runs.
	OnEvent     func(canvasacp.PatchEvent) `json:"-"`
	Agent       string                     `json:"agent"`
	Prompt      string                     `json:"prompt"`
	Description string                     `json:"description,omitempty"`
	Provider    string                     `json:"provider,omitempty"`
	Model       string                     `json:"model,omitempty"`
	// Target addresses the run as "<instance-or-provider>[:<model>]", for
	// example "vibe", "vibe:devstral-2" or
	// "opencode:opencode-go/deepseek-v4-flash". When set it wins over Provider
	// and Model.
	Target   string `json:"target,omitempty"`
	RepoPath string `json:"repo_path,omitempty"`
	BoardID  string `json:"board_id,omitempty"`
}

// subagentRunSeq numbers subagent runs in this process so each run's forwarded
// child events carry a unique task-id namespace.
//
//nolint:gochecknoglobals // process-wide monotonic counter, atomic and read-only outside Add.
var subagentRunSeq atomic.Uint64

// SubagentEnvOverride carries the per-session subagent policy that would
// otherwise be read from the process environment. A zero field means "not
// specified here"; callers holding a complete session config also set the Has*
// flags so an empty value still overrides the environment.
type SubagentEnvOverride struct {
	SubagentModels      map[string]string
	AccessMode          string
	ParentProvider      string
	ParentAgent         string
	FastModel           string
	AllowedSubagents    []string
	SubagentDepth       int
	HasSubagentDepth    bool
	HasAllowedSubagents bool
	// HostToken, SessionID, TurnID and BoardID pin the live-host callback
	// context of the calling MCP session so a child run's parent-chat
	// question reaches the host even when the daemon process env carries no
	// per-session token (shared MCP daemon case).
	HostToken string
	SessionID string
	TurnID    string
	BoardID   string
}

// subagentEnvKey is the unexported context key holding a SubagentEnvOverride.
type subagentEnvKey struct{}

// WithSubagentEnv returns a ctx whose subagent runs use env instead of the
// process FABRIK_* variables. Without it a run reads the environment, which
// keeps single-session callers unchanged.
func WithSubagentEnv(ctx context.Context, env SubagentEnvOverride) context.Context {
	return context.WithValue(ctx, subagentEnvKey{}, env)
}

// subagentEnvFromContext returns the SubagentEnvOverride carried by ctx.
func subagentEnvFromContext(ctx context.Context) (SubagentEnvOverride, bool) {
	if ctx == nil {
		return SubagentEnvOverride{}, false
	}
	env, ok := ctx.Value(subagentEnvKey{}).(SubagentEnvOverride)
	return env, ok
}

// subagentEnv resolves the effective policy override for a run: an explicit
// per-input override wins over the one carried by ctx.
func subagentEnv(ctx context.Context, in *SubagentEnvOverride) (SubagentEnvOverride, bool) {
	if in != nil {
		return *in, true
	}
	return subagentEnvFromContext(ctx)
}

// SubagentRunOut is the execution outcome of one delegated subagent task.
type SubagentRunOut struct {
	Agent    string `json:"agent"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Status   string `json:"status"`
	// Routed is "pool" when the cross-provider pool picked the target; empty
	// when the run used an explicit target or the parent provider.
	Routed   string `json:"routed,omitempty"`
	Output   string `json:"output,omitempty"`
	DiffStat string `json:"diff_stat,omitempty"`
	Error    string `json:"error,omitempty"`
	// ErrorCode is the typed failure code (not_found, unhealthy,
	// denied_by_role, denied_by_access, depth_limit) when the run was rejected.
	ErrorCode   string   `json:"error_code,omitempty"`
	Suggestions []string `json:"suggestions,omitempty"`
	TokensIn    int      `json:"tokens_in,omitempty"`
	TokensOut   int      `json:"tokens_out,omitempty"`
	DurationMS  int64    `json:"duration_ms"`
}

// subagentRepoLocks serializes write-capable subagent runs per workspace so
// concurrent `subagent_run(agent="builder")` calls cannot trash files.
type subagentRepoLocks struct {
	locks map[string]*sync.Mutex
	mu    sync.Mutex
}

//nolint:gochecknoglobals // process-wide writer lock registry, mutex-guarded.
var subagentRepoLockRegistry = &subagentRepoLocks{locks: map[string]*sync.Mutex{}}

// acquireSubagentRepoLock blocks until the per-repo writer lock is free,
// returning the release function.
func acquireSubagentRepoLock(repoPath string) func() {
	key := filepath.Clean(strings.TrimSpace(repoPath))
	if key == "." || key == "" {
		key = ""
	}
	subagentRepoLockRegistry.mu.Lock()
	mu := subagentRepoLockRegistry.locks[key]
	if mu == nil {
		mu = &sync.Mutex{}
		subagentRepoLockRegistry.locks[key] = mu
	}
	subagentRepoLockRegistry.mu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// isCanvasSubagent reports whether agent is a Canvas-chat subagent.
func isCanvasSubagent(agent string) bool {
	clean := strings.ToLower(strings.TrimSpace(agent))
	for _, s := range canvasacp.CanvasSubagents {
		if s == clean {
			return true
		}
	}
	return false
}

// subagentAgentAliases maps lenient chat-facing agent names to their canonical
// subagent. Chat callers say "general", "research", "review", "test" or
// "implement"; the caller passes "builder" explicitly for edits.
//
//nolint:gochecknoglobals // read-only alias table, intentionally package-level.
var subagentAgentAliases = map[string]string{
	"general":         "explore",
	"general-purpose": "explore",
	"agent":           "explore",
	"default":         "explore",
	"research":        "researcher",
	"review":          "reviewer",
	"code-review":     "reviewer",
	"test":            "tester",
	"tests":           "tester",
	"build":           "builder",
	"implement":       "builder",
	"coder":           "builder",
	"explorer":        "explore",
	"search":          "explore",
	"plan":            "planner",
	"sec":             "security",
}

// subagentCanonicalAgents lists every canonical subagent name this bridge runs:
// the build subagents and the Canvas chat subagents. Aliases ("build" is an
// alias of "builder", see subagentAgentAliases) are never listed: suggestions
// must only name inputs that survive verbatim.
func subagentCanonicalAgents() []string {
	out := make([]string, 0,
		len(agentdef.BuildSubagents)+len(canvasacp.CanvasSubagents))
	out = append(out, agentdef.BuildSubagents...)
	out = append(out, canvasacp.CanvasSubagents...)
	return out
}

// normalizeSubagentAgent resolves a chat-provided agent name to its canonical
// subagent (case/whitespace-insensitive): a known alias maps to its target,
// any other recognized name passes through unchanged. An unknown name returns
// a typed SubagentErrorNotFound with up to three close suggestions, reusing
// the target "did you mean" ranking. Note "build" intentionally resolves to
// "builder": in chat it names the edit run, not the orchestrator prompt.
func normalizeSubagentAgent(name string) (string, *SubagentError) {
	clean := strings.ToLower(strings.TrimSpace(name))
	if canonical, ok := subagentAgentAliases[clean]; ok {
		return canonical, nil
	}
	if agentdef.IsBuildSubagent(clean) || isCanvasSubagent(clean) {
		return clean, nil
	}
	suggestions := closestModelIDs(clean, subagentCanonicalAgents(), maxSubagentSuggestions)
	msg := fmt.Sprintf("fabrik: unknown subagent %q", strings.TrimSpace(name))
	if len(suggestions) > 0 {
		msg += "; did you mean " + strings.Join(suggestions, ", ") + "?"
	}
	return "", &SubagentError{
		Code: SubagentErrorNotFound, Message: msg, Suggestions: suggestions,
	}
}

// subagentRequiresWrite reports whether the subagent is treated as write-capable
// for the read-only permission boundary.
func subagentRequiresWrite(agent string) bool {
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "builder", "build", "tester":
		return true
	default:
		return false
	}
}

// subagentNeedsRepoLock reports whether the subagent must hold the single-writer
// per-repo lock.
func subagentNeedsRepoLock(agent string) bool {
	switch strings.ToLower(strings.TrimSpace(agent)) {
	case "builder", "build":
		return true
	default:
		return false
	}
}

// subagentDepthFor resolves the recursion depth: the session override when it
// sets one, otherwise FABRIK_SUBAGENT_DEPTH (default 0).
func subagentDepthFor(env SubagentEnvOverride, hasEnv bool) int {
	if hasEnv && env.HasSubagentDepth {
		return env.SubagentDepth
	}
	raw := strings.TrimSpace(os.Getenv("FABRIK_SUBAGENT_DEPTH"))
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// subagentAllowlisted reports whether agent appears in a comma-separated
// FABRIK_ALLOWED_SUBAGENTS allowlist.
func subagentAllowlisted(agent, raw string) bool {
	clean := strings.ToLower(strings.TrimSpace(agent))
	for _, part := range strings.Split(raw, ",") {
		if strings.ToLower(strings.TrimSpace(part)) == clean {
			return true
		}
	}
	return false
}

// subagentAllowlistFor resolves the effective allowlist: the session override
// when it carries one, otherwise FABRIK_ALLOWED_SUBAGENTS. enforced is false
// when no allowlist applies.
func subagentAllowlistFor(env SubagentEnvOverride, hasEnv bool) ([]string, bool) {
	if hasEnv {
		return env.AllowedSubagents, env.HasAllowedSubagents
	}
	raw := strings.TrimSpace(os.Getenv("FABRIK_ALLOWED_SUBAGENTS"))
	if raw == "" {
		return nil, false
	}
	var allowed []string
	for _, part := range strings.Split(raw, ",") {
		if name := strings.ToLower(strings.TrimSpace(part)); name != "" {
			allowed = append(allowed, name)
		}
	}
	return allowed, true
}

// subagentAccessModeFor resolves the parent access mode: the session override
// when present, otherwise FABRIK_ACCESS_MODE.
func subagentAccessModeFor(env SubagentEnvOverride, hasEnv bool) string {
	if hasEnv {
		return strings.ToLower(strings.TrimSpace(env.AccessMode))
	}
	return strings.ToLower(strings.TrimSpace(os.Getenv("FABRIK_ACCESS_MODE")))
}

// subagentHandleAccessMode resolves the access mode for the subagent session,
// rejecting write-capable agents when the parent is read-only.
func subagentHandleAccessMode(agent string) (string, error) {
	env, hasEnv := subagentEnvFromContext(context.Background())
	return subagentHandleAccessModeFor(agent, subagentAccessModeFor(env, hasEnv))
}

// subagentHandleAccessModeFor enforces the write boundary for one access mode.
func subagentHandleAccessModeFor(agent, mode string) (string, error) {
	if subagentRequiresWrite(agent) && (mode == "read-only" || mode == "readonly") {
		return "", fmt.Errorf(
			"fabrik: subagent %q requires write access but FABRIK_ACCESS_MODE=%q",
			strings.TrimSpace(agent), mode,
		)
	}
	return subagentAccessMode(nil, strings.ToLower(strings.TrimSpace(agent))), nil
}

// subagentRolePrompt loads the subagent's real role/system prompt.
func subagentRolePrompt(agent string) string {
	clean := strings.ToLower(strings.TrimSpace(agent))
	if clean == agentdef.BuildOrchestratorBuild || agentdef.IsBuildSubagent(clean) {
		if def, err := agentdef.Load(clean); err == nil {
			return strings.TrimSpace(def.Prompt())
		}
		return ""
	}
	if isCanvasSubagent(clean) {
		if src, err := tmpl.Read("agents/" + clean + ".md"); err == nil {
			return strings.TrimSpace(src)
		}
	}
	return ""
}

// withSubagentRolePrompt prepends the subagent role prompt to a delegated task
// so the envelope works identically on every provider.
func withSubagentRolePrompt(agent, prompt string) string {
	task := strings.TrimSpace(prompt)
	role := subagentRolePrompt(agent)
	switch {
	case role == "":
		return task
	case task == "":
		return role
	default:
		return role + "\n\n## Delegated Task\n\n" + task
	}
}

// subagentConfig loads the canvas config, falling back to defaults.
func subagentConfig(ctx context.Context) canvasstore.CanvasConfig {
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return canvasstore.DefaultCanvasConfig()
	}
	return cfg
}

// subagentModelsFor resolves the per-subagent model map: the session override
// when present, otherwise FABRIK_SUBAGENT_MODELS.
func subagentModelsFor(env SubagentEnvOverride, hasEnv bool) map[string]string {
	if hasEnv {
		return env.SubagentModels
	}
	return envSubagentModels()
}

// subagentParentProviderFor resolves the parent provider hint: the session
// override when present, otherwise FABRIK_PARENT_PROVIDER.
func subagentParentProviderFor(env SubagentEnvOverride, hasEnv bool) string {
	if hasEnv {
		return strings.ToLower(strings.TrimSpace(env.ParentProvider))
	}
	return strings.ToLower(strings.TrimSpace(os.Getenv("FABRIK_PARENT_PROVIDER")))
}

// subagentFastModelFor resolves the fast-subagent model: the session override
// when present, otherwise FABRIK_FAST_SUBAGENT_MODEL.
func subagentFastModelFor(env SubagentEnvOverride, hasEnv bool) string {
	if hasEnv {
		return strings.TrimSpace(env.FastModel)
	}
	return strings.TrimSpace(os.Getenv("FABRIK_FAST_SUBAGENT_MODEL"))
}

// envSubagentModels parses FABRIK_SUBAGENT_MODELS JSON (nil when unset/invalid).
func envSubagentModels() map[string]string {
	raw := strings.TrimSpace(os.Getenv("FABRIK_SUBAGENT_MODELS"))
	if raw == "" {
		return nil
	}
	var models map[string]string
	if err := json.Unmarshal([]byte(raw), &models); err != nil {
		return nil
	}
	return models
}

// resolveSubagentProviderModel resolves the target provider and model for a
// subagent, honoring explicit args, env overrides, Canvas build config, the
// parent provider, and finally the queue defaults.
func resolveSubagentProviderModel(
	ctx context.Context,
	agent, explicitProvider, explicitModel string,
) (provider, model string) {
	env, hasEnv := subagentEnvFromContext(ctx)
	return resolveSubagentProviderModelFor(ctx, env, hasEnv, agent, explicitProvider, explicitModel)
}

// resolveSubagentProviderModelFor resolves the target provider and model for a
// subagent given an explicit policy override.
func resolveSubagentProviderModelFor(
	ctx context.Context,
	env SubagentEnvOverride, hasEnv bool,
	agent, explicitProvider, explicitModel string,
) (provider, model string) {
	parentProvider := subagentParentProviderFor(env, hasEnv)
	provider = strings.TrimSpace(explicitProvider)
	model = strings.TrimSpace(explicitModel)

	// An explicit model may itself be a `<provider>:<model>` spec; the provider
	// prefix is more specific than a sibling provider argument.
	if model != "" {
		if target := agentdef.ParseSubagentModelSpec(model); target.Provider != "" {
			provider = target.Provider
			model = target.Model
		}
	}

	if provider == "" || model == "" {
		provider, model = applySubagentTargetPolicy(ctx, subagentTargetQuery{
			agent: agent, env: env, hasEnv: hasEnv, parentProvider: parentProvider,
		}, provider, model)
	}
	if provider == "" && parentProvider != "" {
		provider = parentProvider
	}
	return resolveQueueProviderAndModel(ctx, provider, model)
}

// subagentTargetQuery carries the inputs of the subagent target policy lookup.
type subagentTargetQuery struct {
	agent          string
	parentProvider string
	env            SubagentEnvOverride
	hasEnv         bool
}

// applySubagentTargetPolicy fills the provider and model from the configured
// subagent target policy: an env override wins over the canvas config, then the
// agent definition, then the fast-model fallback.
func applySubagentTargetPolicy(
	ctx context.Context,
	q subagentTargetQuery,
	provider, model string,
) (string, string) {
	cfg := subagentConfig(ctx)
	name := strings.ToLower(strings.TrimSpace(q.agent))
	override := ""
	if envModels := subagentModelsFor(q.env, q.hasEnv); envModels != nil {
		override = strings.TrimSpace(envModels[name])
	}
	if override == "" {
		override = strings.TrimSpace(cfg.Build.SubagentModels[name])
	}
	fastModel := subagentFastModelFor(q.env, q.hasEnv)
	if fastModel == "" {
		fastModel = strings.TrimSpace(cfg.Build.FastSubagentModel)
	}
	defModel := ""
	if def, err := agentdef.Load(name); err == nil {
		defModel = def.Model
	}
	target, _ := agentdef.ResolveSubagentTarget(defModel, override, fastModel, q.parentProvider)
	if provider == "" && target.Provider != "" {
		provider = target.Provider
	}
	// Never copy a model belonging to a different provider when the caller
	// explicitly chose `provider`.
	explicitNorm := strings.ToLower(strings.TrimSpace(provider))
	if model == "" && target.Model != "" &&
		(target.Provider == "" || explicitNorm == "" || target.Provider == explicitNorm) {
		model = target.Model
	}
	return provider, model
}

// resolveSubagentRepoPath resolves the execution workspace for a subagent run.
func resolveSubagentRepoPath(ctx context.Context, in SubagentRunInput) string {
	repo := strings.TrimSpace(in.RepoPath)
	if repo == "" {
		repo = strings.TrimSpace(os.Getenv("FABRIK_REPO_PATH"))
	}
	if repo == "" {
		repo = subagentBoardRepoPath(ctx, strings.TrimSpace(in.BoardID))
	}
	if repo == "" {
		if dir, err := homeapi.ScratchDir(); err == nil {
			repo = dir
		}
	}
	return repo
}

// subagentBoardRepoPath is the linked repo of a board's project, or "" when the
// board has none.
func subagentBoardRepoPath(ctx context.Context, boardID string) string {
	if boardID == "" {
		return ""
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return ""
	}
	proj, perr := canvasstore.GetProject(ctx, board.ProjectID)
	if perr != nil || proj.RepoPath == nil {
		return ""
	}
	return strings.TrimSpace(*proj.RepoPath)
}

// subagentSessionBoard scopes a subagent session to the board (or an agent tag).
func subagentSessionBoard(boardID, agent string) string {
	if id := strings.TrimSpace(boardID); id != "" {
		return id
	}
	return "subagent:" + strings.ToLower(strings.TrimSpace(agent))
}

// captureGitDiffStat returns a short `git diff --stat` for write runs on a git
// repo; empty when the workspace has no .git.
func captureGitDiffStat(ctx context.Context, repoPath string) string {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return ""
	}
	if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
		return ""
	}
	dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	runner := exec.OSRunner{}
	out, err := runner.RunIn(dctx, repo, "git", "diff", "--stat", "HEAD")
	if err != nil {
		out, err = runner.RunIn(dctx, repo, "git", "diff", "--stat")
	}
	if err != nil {
		return ""
	}
	return truncateSubagentDiffStat(strings.TrimSpace(out))
}

// truncateSubagentDiffStat caps the captured stat block to a short preview.
func truncateSubagentDiffStat(stat string) string {
	const (
		maxLines = 40
		maxRunes = 4000
	)
	if stat == "" {
		return ""
	}
	lines := strings.Split(stat, "\n")
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], "…")
	}
	out := strings.Join(lines, "\n")
	if runes := []rune(out); len(runes) > maxRunes {
		out = strings.TrimSpace(string(runes[:maxRunes])) + "…"
	}
	return out
}

// subagentFailure builds a failed outcome plus its error.
func subagentFailure(out SubagentRunOut, msg string) (SubagentRunOut, error) {
	out.Status = "failed"
	out.Error = msg
	return out, errors.New(msg)
}

// subagentFailureTyped builds a failed outcome plus a typed error, so the caller
// receives the machine code and the suggestions instead of a plain message.
func subagentFailureTyped(out SubagentRunOut, serr *SubagentError) (SubagentRunOut, error) {
	out.Status = "failed"
	out.Error = serr.Message
	out.ErrorCode = serr.Code
	out.Suggestions = append([]string(nil), serr.Suggestions...)
	return out, serr
}

// subagentChildEventForwarder normalizes one child run's stream events into
// the parent turn's shape: the child's agent name, a run-scoped task id, and a
// tool name on bare errors. Text and patch events are dropped — only progress
// (tool start/end, thinking, step activity) and errors reach the parent.
// Session lifecycle noise and child step-finish summaries are dropped too: a
// finish would be counted as the parent turn's own token summary.
func subagentChildEventForwarder(
	runID, agent string, forward func(canvasacp.PatchEvent),
) func(canvasacp.PatchEvent) {
	if forward == nil {
		return nil
	}
	return func(ev canvasacp.PatchEvent) {
		switch ev.Kind {
		case canvasacp.EventKindToolStart,
			canvasacp.EventKindToolEnd,
			canvasacp.EventKindThinking,
			canvasacp.EventKindActivity,
			canvasacp.EventKindError:
		default:
			return
		}
		if subagentChildEventNoise(ev) {
			return
		}
		out := ev
		out.Agent = agent
		// The parent step is the running subagent_run tool call; an empty
		// ParentTaskID lets the frontend match it by agent.
		out.ParentTaskID = ""
		if taskID := strings.TrimSpace(ev.TaskID); taskID != "" {
			out.TaskID = "sub:" + runID + ":" + taskID
		}
		if out.Kind == canvasacp.EventKindError && strings.TrimSpace(out.Tool) == "" {
			out.Tool = "subagent_run"
		}
		forward(out)
	}
}

// subagentChildEventNoise reports child events that only describe the child
// session's own lifecycle and would clutter the parent turn.
func subagentChildEventNoise(ev canvasacp.PatchEvent) bool {
	if ev.Kind == canvasacp.EventKindSession {
		return true
	}
	if ev.Kind != canvasacp.EventKindActivity {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(ev.Status), "finish") {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(ev.Title), "Starting agent")
}

// RunSubagent executes one delegated subagent task on the resolved provider.
func RunSubagent(ctx context.Context, in SubagentRunInput) (out SubagentRunOut, err error) {
	started := time.Now()
	out.Agent = strings.TrimSpace(in.Agent)
	defer func() {
		out.DurationMS = time.Since(started).Milliseconds()
	}()

	// Lenient names ("general", "research", "build", ...) resolve to their
	// canonical subagent; everything downstream uses the canonical name.
	agent, serr := normalizeSubagentAgent(in.Agent)
	if serr != nil {
		return subagentFailureTyped(out, serr)
	}
	out.Agent = agent
	env, hasEnv := subagentEnv(ctx, in.Env)
	depth := subagentDepthFor(env, hasEnv)
	if serr := checkSubagentPolicy(agent, depth, env, hasEnv); serr != nil {
		return subagentFailureTyped(out, serr)
	}
	accessMode, accessErr := subagentHandleAccessModeFor(agent, subagentAccessModeFor(env, hasEnv))
	if accessErr != nil {
		return subagentFailureTyped(out, &SubagentError{
			Code: SubagentErrorDeniedByAccess, Message: accessErr.Error(),
		})
	}

	provider, model, routed, poolDetail, serr := resolveSubagentRunTarget(ctx, env, hasEnv, agent, in)
	if serr != nil {
		return subagentFailureTyped(out, serr)
	}
	out.Provider, out.Model = provider, model
	if routed {
		out.Routed = "pool"
	}
	repoPath := resolveSubagentRepoPath(ctx, in)
	runID := strconv.FormatUint(subagentRunSeq.Add(1), 10)

	if subagentNeedsRepoLock(agent) {
		release := acquireSubagentRepoLock(repoPath)
		defer release()
	}

	emitSubagentStart(in.OnEvent, agent, runID, provider, model, routed, poolDetail)
	stopHeartbeat := startSubagentHeartbeat(in.OnEvent, agent)
	defer stopHeartbeat()
	onChild := subagentChildEventForwarder(runID, agent, in.OnEvent)
	forward := hostSubagentPromptForwarderWithEnv(runID, env, hasEnv)

	explicit := strings.TrimSpace(in.Target) != "" ||
		strings.TrimSpace(in.Provider) != "" ||
		strings.TrimSpace(in.Model) != ""

	// A pool-routed run retries on the next healthy pool target when one
	// provider is rate-limited, not logged in or missing. The cap is the
	// effective pool size, so every target gets at most one attempt.
	maxAttempts := 1
	exclude := map[string]bool{}
	var poolCfg canvasstore.CanvasConfig
	poolParent := ""
	if routed {
		poolCfg = subagentConfig(ctx)
		poolParent = subagentParentProviderFor(env, hasEnv)
		maxAttempts = len(effectiveSubagentPool(ctx, poolCfg, poolParent))
		if maxAttempts < 1 {
			maxAttempts = 1
		}
		exclude[strings.ToLower(strings.TrimSpace(out.Provider))] = true
	}

	var lastReply string
	var lastTokensIn, lastTokensOut int
	var lastErr error
	succeeded := false
	for attempt := 1; ; attempt++ {
		reply, tokensIn, tokensOut, runErr, started := runSubagentAttempt(ctx, subagentAttemptInput{
			agent: agent, provider: out.Provider, model: out.Model,
			boardID: in.BoardID, repoPath: repoPath, accessMode: accessMode,
			depth: depth, prompt: in.Prompt, onChild: onChild, forward: forward,
		})
		lastReply, lastTokensIn, lastTokensOut = reply, tokensIn, tokensOut
		if runErr == nil {
			succeeded = true
			break
		}
		lastErr = runErr
		class := classifyTurnError(runErr)
		// A session that never started (or never sent) never ran, so it is
		// always retryable on a pool target. A stream error only retries
		// before any reply text was produced.
		retryable := !started || (class.Failoverable() && strings.TrimSpace(reply) == "")
		if !routed || !retryable || attempt >= maxAttempts {
			break
		}
		prev := out.Provider
		if m := strings.TrimSpace(out.Model); m != "" {
			prev += ":" + m
		}
		if !advanceSubagentToNextPoolTarget(ctx, &out, poolCfg, poolParent, exclude, in.OnEvent, agent, prev, class, &lastErr) {
			break
		}
	}
	out.Output = lastReply
	out.TokensIn, out.TokensOut = lastTokensIn, lastTokensOut
	if subagentNeedsRepoLock(agent) {
		out.DiffStat = captureGitDiffStat(ctx, repoPath)
	}
	if succeeded {
		out.Status = "done"
		return out, nil
	}
	if routed {
		return subagentFailure(out, lastErr.Error())
	}
	if explicit {
		cfg := subagentConfig(ctx)
		parent := subagentParentProviderFor(env, hasEnv)
		suggestions := subagentHealthyPoolSuggestions(ctx, cfg, parent, out.Provider, in.Target)
		hint := "; no healthy pool target to retry on"
		if len(suggestions) > 0 {
			hint = "; retry on a healthy target: " + strings.Join(suggestions, ", ")
		}
		return subagentFailureTyped(out, &SubagentError{
			Code: SubagentErrorUnhealthy,
			Message: fmt.Sprintf("fabrik: subagent target %q failed: %s%s",
				out.Provider, lastErr.Error(), hint),
			Suggestions: suggestions,
		})
	}
	return subagentFailure(out, lastErr.Error())
}

// subagentAttemptInput carries one child-session attempt of a subagent run.
type subagentAttemptInput struct {
	agent      string
	provider   string
	model      string
	boardID    string
	repoPath   string
	accessMode string
	depth      int
	prompt     string
	onChild    func(canvasacp.PatchEvent)
	forward    subagentPromptForwarder
}

// subagentStartSession starts the child provider session and stamps the policy
// the child run inherits. It is a seam so pool-retry tests can fail one
// target's start without a real CLI.
//
//nolint:gochecknoglobals // test seam: runs start one session per attempt through it.
var subagentStartSession = startSubagentSession

// subagentStreamReply drains one child turn. It is a seam so pool-retry tests
// can fail one target's stream (e.g. a 429) without a real CLI.
//
//nolint:gochecknoglobals // test seam: runs drain one child turn per attempt through it.
var subagentStreamReply = streamSubagentChildReply

// runSubagentAttempt starts one child session and drains its reply. started
// reports whether the session ran: false means the provider never produced
// anything (start or send failure, always retryable on a pool target), true
// means the error came from the stream itself.
func runSubagentAttempt(
	ctx context.Context,
	in subagentAttemptInput,
) (reply string, tokensIn, tokensOut int, runErr error, started bool) {
	handle, prov, herr := subagentStartSession(ctx, subagentSessionStart{
		agent: in.agent, provider: in.provider, model: in.model, boardID: in.boardID,
		repoPath: in.repoPath, accessMode: in.accessMode, depth: in.depth,
	})
	if herr != nil {
		return "", 0, 0, herr, false
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort cleanup after the delegated subagent turn.
		prov.Cancel(handle)
	}()
	ch, sendErr := prov.Send(ctx, handle, withSubagentRolePrompt(in.agent, in.prompt))
	if sendErr != nil {
		return "", 0, 0, sendErr, false
	}
	//nolint:errcheck // optional interface: nil interactive simply skips headless control replies.
	interactive, _ := prov.(canvasacp.InteractiveProvider)
	reply, tokensIn, tokensOut, streamErr := subagentStreamReply(
		ctx, interactive, handle, ch, in.onChild, in.forward)
	if streamErr != nil {
		return reply, tokensIn, tokensOut, streamErr, true
	}
	return reply, tokensIn, tokensOut, nil, true
}

// emitSubagentRetry tells the parent turn a pool-routed run moves to the next
// healthy target, naming the failed target, its error class and the new one so
// the retry shows in chat.
func emitSubagentRetry(
	onEvent func(canvasacp.PatchEvent),
	agent, prev string,
	class TurnErrClass,
	next string,
) {
	if onEvent == nil {
		return
	}
	onEvent(canvasacp.PatchEvent{
		Kind:   canvasacp.EventKindActivity,
		Agent:  agent,
		Title:  fmt.Sprintf("Subagent retrying on %s", next),
		Detail: fmt.Sprintf("%s failed (%s); retrying on %s", prev, class, next),
		Status: "running",
		TS:     time.Now().UnixMilli(),
	})
}

// advanceSubagentToNextPoolTarget moves a failed pool-routed run to the next
// pool target that resolves: it picks, excludes and resolves until one entry
// resolves, then emits the retry activity and switches the outcome to it. A
// resolve failure records its error and tries the next entry; false means the
// pool is exhausted.
func advanceSubagentToNextPoolTarget(
	ctx context.Context,
	out *SubagentRunOut,
	poolCfg canvasstore.CanvasConfig,
	poolParent string,
	exclude map[string]bool,
	onEvent func(canvasacp.PatchEvent),
	agent, prev string,
	class TurnErrClass,
	lastErr *error,
) bool {
	for {
		next, ok := pickPoolTarget(ctx, poolCfg, poolParent, exclude)
		if !ok {
			return false
		}
		exclude[strings.ToLower(strings.TrimSpace(next))] = true
		provider, model, rserr := resolveSubagentPoolTarget(ctx, poolCfg, next)
		if rserr != nil {
			*lastErr = rserr
			continue
		}
		emitSubagentRetry(onEvent, agent, prev, class, next)
		out.Provider, out.Model = provider, model
		return true
	}
}

// subagentHealthyPoolSuggestions returns up to three healthy pool targets a
// failed explicit run can name, excluding the target that just failed.
func subagentHealthyPoolSuggestions(
	ctx context.Context,
	cfg canvasstore.CanvasConfig,
	parentProvider, failedProvider, failedRaw string,
) []string {
	failed := strings.ToLower(strings.TrimSpace(failedProvider))
	failedTarget := strings.ToLower(strings.TrimSpace(failedRaw))
	specs := subagentTargetSpecs(cfg)
	index := subagentSpecIndex(specs)
	reg := subagentTargetRegistry(specs)
	var out []string
	for _, raw := range effectiveSubagentPool(ctx, cfg, parentProvider) {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		lower := strings.ToLower(entry)
		if lower == failed || (failedTarget != "" && lower == failedTarget) {
			continue
		}
		spec, _, _, serr := parseSubagentTarget(reg, index, entry)
		if serr != nil {
			continue
		}
		if id := strings.ToLower(strings.TrimSpace(spec.ID)); id == "" || id == failed {
			continue
		}
		if healthy, _, _ := subagentTargetHealth(ctx, spec); !healthy {
			continue
		}
		out = append(out, entry)
		if len(out) >= maxSubagentSuggestions {
			break
		}
	}
	return out
}

// checkSubagentPolicy enforces the recursion depth limit and the
// FABRIK_ALLOWED_SUBAGENTS allowlist for build subagents.
func checkSubagentPolicy(agent string, depth int, env SubagentEnvOverride, hasEnv bool) *SubagentError {
	if depth >= maxSubagentDepth {
		return &SubagentError{
			Code:    SubagentErrorDepthLimit,
			Message: "fabrik: subagent recursion depth limit reached",
		}
	}
	allowed, enforced := subagentAllowlistFor(env, hasEnv)
	if !enforced || !agentdef.IsBuildSubagent(agent) {
		return nil
	}
	if subagentAllowlisted(agent, strings.Join(allowed, ",")) {
		return nil
	}
	return &SubagentError{
		Code:    SubagentErrorDeniedByRole,
		Message: fmt.Sprintf("fabrik: subagent %q is not allowed by FABRIK_ALLOWED_SUBAGENTS", agent),
	}
}

// resolveSubagentRunTarget resolves the provider and model of one run. An
// explicit Target wins over Provider/Model; an explicitly chosen provider or
// model is validated against the target's health and known model list before a
// session starts and is never replaced by a different one. Without any
// explicit addressing the cross-provider pool picks the target when the
// per-agent policy resolved no provider; otherwise the parent provider serves
// the run as before. routed reports a pool pick for the outcome and the start
// activity, and poolDetail names the reroute ("routed from <parent> to
// <target> (pool: <reason>)") for the chat event. A pool entry that fails to
// resolve is excluded and the next entry is tried; only when no pool entry
// resolves does the run fall back to the parent, with a "Subagent pool
// unavailable" activity event naming every entry's reason.
func resolveSubagentRunTarget(
	ctx context.Context,
	env SubagentEnvOverride,
	hasEnv bool,
	agent string,
	in SubagentRunInput,
) (string, string, bool, string, *SubagentError) {
	if target := strings.TrimSpace(in.Target); target != "" {
		provider, model, serr := resolveSubagentTargetTarget(ctx, target)
		return provider, model, false, "", serr
	}
	if strings.TrimSpace(in.Provider) == "" && strings.TrimSpace(in.Model) == "" &&
		!subagentPolicyResolvedProvider(ctx, env, hasEnv, agent) {
		cfg := subagentConfig(ctx)
		parent := subagentParentProviderFor(env, hasEnv)
		exclude := make(map[string]bool)
		var failures []string
		for {
			target, ok := pickPoolTarget(ctx, cfg, parent, exclude)
			if !ok {
				break
			}
			if provider, model, serr := resolveSubagentPoolTarget(ctx, cfg, target); serr == nil {
				reason := "pool"
				if cfg.Build.PreferCrossProvider && strings.TrimSpace(parent) != "" {
					reason = "cross-provider"
				}
				return provider, model, true,
					fmt.Sprintf("routed from %s to %s (pool: %s)", parent, target, reason), nil
			} else {
				exclude[strings.ToLower(strings.TrimSpace(target))] = true
				failures = append(failures, fmt.Sprintf("%s: %s", target, serr.Message))
			}
		}
		if len(failures) > 0 {
			fallback, _ := resolveSubagentProviderModelFor(ctx, env, hasEnv, agent, "", "")
			if in.OnEvent != nil {
				in.OnEvent(canvasacp.PatchEvent{
					Kind:   canvasacp.EventKindActivity,
					Agent:  agent,
					Title:  "Subagent pool unavailable",
					Detail: fmt.Sprintf("%s; running on %s", strings.Join(failures, "; "), fallback),
					Status: "running",
					TS:     time.Now().UnixMilli(),
				})
			}
		}
	}
	provider, model := resolveSubagentProviderModelFor(ctx, env, hasEnv, agent, in.Provider, in.Model)
	explicitProvider := strings.TrimSpace(in.Provider) != ""
	explicitModel := strings.TrimSpace(in.Model) != ""
	if !explicitProvider && !explicitModel {
		return provider, model, false, "", nil
	}
	cfg := subagentConfig(ctx)
	spec, ok := subagentSpecForProvider(cfg, provider)
	if !ok {
		specs := subagentTargetSpecs(cfg)
		return "", "", false, "", subagentTargetNotFound(subagentTargetRegistry(specs), provider)
	}
	if explicitProvider {
		if serr := subagentTargetUsable(ctx, spec); serr != nil {
			return "", "", false, "", serr
		}
	}
	if explicitModel {
		if serr := validateSubagentModel(ctx, cfg, spec, model); serr != nil {
			return "", "", false, "", serr
		}
	}
	return provider, model, false, "", nil
}

// subagentPolicyResolvedProvider reports whether the per-agent target policy
// (env override, canvas config, agent definition, fast model) resolves a
// provider for agent. Only then does the cross-provider pool stay out of the
// way; an explicit target/provider/model is handled before this is consulted.
func subagentPolicyResolvedProvider(
	ctx context.Context,
	env SubagentEnvOverride,
	hasEnv bool,
	agent string,
) bool {
	provider, _ := applySubagentTargetPolicy(ctx, subagentTargetQuery{
		agent: agent, env: env, hasEnv: hasEnv,
		parentProvider: subagentParentProviderFor(env, hasEnv),
	}, "", "")
	return strings.TrimSpace(provider) != ""
}

// subagentSessionStart carries the resolved inputs of one child session start.
type subagentSessionStart struct {
	agent      string
	provider   string
	model      string
	boardID    string
	repoPath   string
	accessMode string
	depth      int
}

// startSubagentSession starts the child provider session and stamps the policy
// the child run inherits.
func startSubagentSession(
	ctx context.Context,
	in subagentSessionStart,
) (canvasacp.SessionHandle, canvasacp.ACPProvider, error) {
	prov, perr := providerFor(ctx, in.provider, in.model)
	if perr != nil {
		return canvasacp.SessionHandle{}, nil, perr
	}
	handle, herr := prov.StartSession(ctx, subagentSessionBoard(in.boardID, in.agent), in.model, nil)
	if herr != nil {
		return canvasacp.SessionHandle{}, nil, herr
	}
	handle.Agent = in.agent
	handle.RepoPath = in.repoPath
	handle.AccessMode = in.accessMode
	handle.HasAllowedSubagents = true
	handle.AllowedSubagents = []string{}
	handle.ParentProvider = in.provider
	handle.ParentAgent = in.agent
	handle.SubagentDepth = in.depth + 1
	// Every driver gets the built-in Fabrik MCP server, scoped to the child.
	handle.MCPServers = subagentChildFabrikMCPServers(ctx, in)
	return handle, prov, nil
}

// emitSubagentStart tells the parent turn which provider/model runs the child,
// before the first provider event arrives. A pool pick carries a " (pool)"
// suffix on the title and names the reroute (old target, new target, reason)
// in the detail so the routing shows in chat.
func emitSubagentStart(onEvent func(canvasacp.PatchEvent), agent, runID, provider, model string, pooled bool, detail string) {
	if onEvent == nil {
		return
	}
	title := fmt.Sprintf("%s · %s", provider, model)
	if pooled {
		title += " (pool)"
	}
	ev := canvasacp.PatchEvent{
		Kind:   canvasacp.EventKindActivity,
		Agent:  agent,
		TaskID: "sub:" + runID + ":start",
		Title:  title,
		Status: "running",
		TS:     time.Now().UnixMilli(),
	}
	if pooled {
		ev.Detail = detail
	}
	onEvent(ev)
}

// startSubagentHeartbeat sends a session heartbeat to onEvent on every tick so
// a quiet child keeps the parent turn's idle timer alive. It bypasses the
// forwarder's noise filter (session events never reach the parent otherwise)
// and stops before RunSubagent returns, so no heartbeat races the final events
// or a closed sink.
func startSubagentHeartbeat(onEvent func(canvasacp.PatchEvent), agent string) func() {
	if onEvent == nil {
		return func() {}
	}
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(subagentHeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				onEvent(canvasacp.PatchEvent{
					Kind:   canvasacp.EventKindSession,
					Status: "heartbeat",
					Agent:  agent,
					TS:     time.Now().UnixMilli(),
				})
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(done)
			<-stopped
		})
	}
}
