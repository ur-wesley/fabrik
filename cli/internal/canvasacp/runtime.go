package canvasacp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
	"github.com/ur-wesley/fabrik/cli/internal/trimproxy"
)

const canvasRuntimeDirName = "canvas-runtime"

// FabrikMCPAgentEnv marks a `fabrik mcp` subprocess spawned by a canvas agent
// runtime. The MCP server refuses canvas_queue process when it is set, so agent
// builds run only through the desktop app's scheduler.
const FabrikMCPAgentEnv = "FABRIK_MCP_AGENT"

// FabrikMCPAutoDaemonEnv opts a Canvas session into spawning the shared MCP
// daemon when none is running. Without it an absent daemon simply keeps the
// stdio server, so no Canvas session silently starts a background process.
const FabrikMCPAutoDaemonEnv = "FABRIK_MCP_AUTO_DAEMON"

// CanvasPrimaryAgents lists the dedicated non-code primary agents available in Canvas Chat.
//
//nolint:gochecknoglobals // agent allow-list, intentionally package-level and read-only.
var CanvasPrimaryAgents = []string{
	"general",
	"canvas",
	"discuss",
	"architect",
	"dispatch",
	"build",
}

// CanvasSubagents lists the specialized non-code subagents available in Canvas Chat.
//
//nolint:gochecknoglobals // agent allow-list, intentionally package-level and read-only.
var CanvasSubagents = []string{
	"canvas-planner",
	"canvas-tasks",
	"canvas-fabrik",
	"canvas-writer",
	"canvas-context",
	"canvas-queue",
}

// RuntimeProfile isolates a per-build subagent allowlist, fast model tier, per-subagent models,
// and per-session skill/MCP enablement overrides plus parent-session context propagated to
// the Fabrik MCP server.
type RuntimeProfile struct {
	SubagentModels map[string]string
	SkillBodies    map[string]string
	MCPOverrides   map[string]bool
	RepoPath       string
	HostToken      string
	BoardID        string
	TurnID         string
	SessionID      string
	FastModel      string
	ParentProvider string
	ParentAgent    string
	AccessMode     string
	Agent          string
	// TurnPolicy is the per-turn restriction (TurnPolicyRead / TurnPolicyTools /
	// TurnPolicyAgent) or "" for a regular turn. It changes the materialized
	// runtime, never the stored session, so an ordinary turn cannot inherit an
	// earlier Full runtime.
	TurnPolicy          string
	Headless            bool
	MCPServers          []RuntimeMCPServer
	DisabledSkills      []string
	EnabledSkills       []string
	AllowedSubagents    []string
	SubagentDepth       int
	HasAllowedSubagents bool
	// NativeSubagentsBlocked denies the native task/subagent tool in generated
	// provider configs (OpenCode task permission) for sessions whose pool
	// routes every delegation through Fabrik MCP subagent_run.
	NativeSubagentsBlocked bool
	// DaemonTurnRebind marks a profile that keeps one materialized runtime and
	// one MCP daemon session for the whole thread: the shared daemon is moved
	// to each turn through UpdateSessionTurn before dispatch, so the profile
	// key and the warm OpenCode server stay constant across turns. It is only
	// set after the daemon proved the capability and accepted the rebind.
	DaemonTurnRebind bool
}

func runtimeProfileFromHandle(h SessionHandle) RuntimeProfile {
	var models map[string]string
	if len(h.SubagentModels) > 0 {
		models = make(map[string]string, len(h.SubagentModels))
		for k, v := range h.SubagentModels {
			cleanKey := strings.ToLower(strings.TrimSpace(k))
			cleanVal := strings.TrimSpace(v)
			if cleanKey != "" && cleanVal != "" && agentdef.IsBuildSubagent(cleanKey) {
				models[cleanKey] = cleanVal
			}
		}
	}
	var mcpOv map[string]bool
	if len(h.MCPOverrides) > 0 {
		mcpOv = make(map[string]bool, len(h.MCPOverrides))
		for k, v := range h.MCPOverrides {
			clean := strings.TrimSpace(k)
			if clean != "" {
				mcpOv[clean] = v
			}
		}
	}
	var skillBodies map[string]string
	if len(h.SkillBodies) > 0 {
		skillBodies = make(map[string]string, len(h.SkillBodies))
		for k, v := range h.SkillBodies {
			clean := strings.TrimSpace(k)
			if clean != "" {
				skillBodies[clean] = v
			}
		}
	}
	parentProvider := strings.TrimSpace(h.ParentProvider)
	if parentProvider == "" {
		parentProvider = string(h.Provider)
	}
	parentAgent := strings.TrimSpace(h.ParentAgent)
	if parentAgent == "" {
		parentAgent = strings.TrimSpace(h.Agent)
	}
	policy := h.turnPolicy()
	enabledSkills := append([]string(nil), h.EnabledSkills...)
	if policy != TurnPolicyRegular {
		// A restricted turn never loads skill instructions: they carry project
		// procedures that assume the right to act.
		enabledSkills = nil
		skillBodies = nil
	}
	return RuntimeProfile{
		Agent:                  strings.TrimSpace(h.Agent),
		Headless:               h.Headless,
		TurnPolicy:             policy,
		ParentProvider:         parentProvider,
		ParentAgent:            parentAgent,
		AccessMode:             strings.TrimSpace(h.AccessMode),
		RepoPath:               strings.TrimSpace(h.RepoPath),
		HostToken:              strings.TrimSpace(h.HostToken),
		SessionID:              strings.TrimSpace(h.HostSessionID),
		TurnID:                 strings.TrimSpace(h.HostTurnID),
		BoardID:                firstNonEmpty(strings.TrimSpace(h.HostBoardID), strings.TrimSpace(h.BoardID)),
		SubagentDepth:          h.SubagentDepth,
		AllowedSubagents:       append([]string(nil), h.AllowedSubagents...),
		HasAllowedSubagents:    h.HasAllowedSubagents,
		FastModel:              strings.TrimSpace(h.FastModel),
		SubagentModels:         models,
		EnabledSkills:          enabledSkills,
		DisabledSkills:         append([]string(nil), h.DisabledSkills...),
		SkillBodies:            skillBodies,
		MCPOverrides:           mcpOv,
		MCPServers:             append([]RuntimeMCPServer(nil), h.MCPServers...),
		NativeSubagentsBlocked: h.NativeSubagentsBlocked,
	}
}

func normalizeProfileSubagents(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, raw := range in {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s != "" && agentdef.IsBuildSubagent(s) && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func profileKey(p RuntimeProfile) string {
	fm := strings.TrimSpace(p.FastModel)
	if !p.HasAllowedSubagents && fm == "" && len(p.SubagentModels) == 0 &&
		len(p.EnabledSkills) == 0 && len(p.DisabledSkills) == 0 && len(p.MCPOverrides) == 0 &&
		!p.NativeSubagentsBlocked && p.SessionID == "" && p.turnPolicy() == TurnPolicyRegular {
		return ""
	}
	subs := append([]string(nil), normalizeProfileSubagents(p.AllowedSubagents)...)
	sort.Strings(subs)
	modelPairs := make([]string, 0, len(p.SubagentModels))
	for k, v := range p.SubagentModels {
		ck := strings.ToLower(strings.TrimSpace(k))
		cv := strings.TrimSpace(v)
		if ck != "" && cv != "" {
			modelPairs = append(modelPairs, ck+"="+cv)
		}
	}
	sort.Strings(modelPairs)
	enSkills := append([]string(nil), p.EnabledSkills...)
	sort.Strings(enSkills)
	disSkills := append([]string(nil), p.DisabledSkills...)
	sort.Strings(disSkills)
	mcpPairs := make([]string, 0, len(p.MCPOverrides))
	for k, v := range p.MCPOverrides {
		if clean := strings.TrimSpace(k); clean != "" {
			mcpPairs = append(mcpPairs, fmt.Sprintf("%s=%t", clean, v))
		}
	}
	sort.Strings(mcpPairs)
	blocked := "0"
	if p.NativeSubagentsBlocked {
		blocked = "1"
	}
	// Provider servers freeze their environment and MCP registration at launch.
	// Pin every interactive profile to the host turn, including consecutive
	// implementation turns. Native history is carried by ProviderSessionID.
	//
	// A daemon-backed profile that rebinds the live MCP session per turn keeps
	// one materialized runtime and one provider server instead: the daemon
	// session follows the turn, so neither cfgDir nor the provider server may
	// carry it.
	turnKey := ""
	if (p.restricted() || p.interactive()) && !p.DaemonTurnRebind {
		turnKey = p.TurnID
	}
	payload := strings.Join([]string{
		p.SessionID, p.AccessMode, p.Agent, p.RepoPath, p.toolSpec(), p.turnPolicy(), turnKey,
		strings.Join(subs, ","),
		fm,
		strings.Join(modelPairs, ","),
		strings.Join(enSkills, ","),
		strings.Join(disSkills, ","),
		strings.Join(mcpPairs, ","),
		blocked,
	}, "\x00")
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:6])
}

func resolveAllowedBuildSubagents(profile RuntimeProfile) []string {
	if profile.HasAllowedSubagents {
		return normalizeProfileSubagents(profile.AllowedSubagents)
	}
	return append([]string(nil), agentdef.DefaultBuildSubagents...)
}

// splitBuildSubagents partitions subagent names into native (same provider) and
// cross-provider targets for the given parent provider. Cross-provider subagents
// must be invoked via Fabrik MCP subagent_run instead of a native task call.
func splitBuildSubagents(profile RuntimeProfile, provider string, names []string) (native, cross []string) {
	for _, s := range names {
		defModel := ""
		if d, err := agentdef.Load(s); err == nil {
			defModel = d.Model
		}
		_, isCross := agentdef.ResolveSubagentTarget(
			defModel, profile.SubagentModels[s], profile.FastModel, provider,
		)
		if isCross {
			cross = append(cross, s)
			continue
		}
		native = append(native, s)
	}
	return native, cross
}

func isCrossProviderSubagent(profile RuntimeProfile, provider, name string) bool {
	defModel := ""
	if d, err := agentdef.Load(name); err == nil {
		defModel = d.Model
	}
	_, cross := agentdef.ResolveSubagentTarget(
		defModel, profile.SubagentModels[name], profile.FastModel, provider,
	)
	return cross
}

// nativeBuildSubagentModel returns the bare model ID safe for a native subagent
// config of provider (prefix stripped, foreign provider omitted).
func nativeBuildSubagentModel(profile RuntimeProfile, provider, name string) string {
	defModel := ""
	if d, err := agentdef.Load(name); err == nil {
		defModel = d.Model
	}
	target, cross := agentdef.ResolveSubagentTarget(
		defModel, profile.SubagentModels[name], profile.FastModel, provider,
	)
	if cross {
		return ""
	}
	return target.Model
}

func filterScoutSubagents(subagents []string) []string {
	var out []string
	for _, s := range subagents {
		if s == "explore" || s == "researcher" {
			out = append(out, s)
		}
	}
	if out == nil {
		return []string{}
	}
	return out
}

// MaterializeRuntime writes isolated canvas agent configs under
// ~/.fabrik/canvas-runtime (FABRIK_CANVAS_DIR honored). Returns the config
// root for the provider and a cleanup func (noop for the persistent layout).
func MaterializeRuntime(
	ctx context.Context, provider Provider, boardID, repoPath string,
) (dir string, cleanup func(), err error) {
	return MaterializeRuntimeWithProfile(ctx, provider, boardID, repoPath, RuntimeProfile{})
}

// MaterializeRuntimeWithProfile writes isolated canvas + build orchestration configs
// under ~/.fabrik/canvas-runtime (or a profile subdirectory when a custom
// subagent allowlist or fast model is active).
func MaterializeRuntimeWithProfile(
	ctx context.Context, provider Provider, boardID, repoPath string, profile RuntimeProfile,
) (dir string, cleanup func(), err error) {
	if cerr := ctx.Err(); cerr != nil {
		return "", nil, cerr
	}
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return "", nil, fmt.Errorf("fabrik: board id is required")
	}
	base, err := store.CanvasDir()
	if err != nil {
		return "", nil, err
	}
	root := filepath.Join(base, canvasRuntimeDirName)
	dir, err = materializeProviderRuntime(root, profileKey(profile), provider, boardID, repoPath, profile)
	if err != nil {
		return "", nil, err
	}
	return dir, func() {}, nil
}

// materializeProviderRuntime writes the provider-specific runtime layout and
// returns the config root for that provider.
func materializeProviderRuntime(
	root, key string, provider Provider, boardID, repoPath string, profile RuntimeProfile,
) (string, error) {
	dir, err := writeProviderRuntime(root, key, provider, boardID, repoPath, profile)
	if err != nil {
		return "", err
	}
	// Generic ACP returns the user's workspace itself, never a generated
	// profile. Only manage children of our OpenCode profile directory.
	if provider == ProviderOpenCode && key != "" && filepath.Dir(dir) == filepath.Join(root, "opencode-profiles") {
		// Per-turn (restricted) profiles create one directory per turn: keep the
		// newest few and touch this one so it is never mistaken for stale.
		finishProfileDir(dir)
	}
	return dir, nil
}

// writeProviderRuntime writes the provider-specific runtime layout.
func writeProviderRuntime(
	root, key string, provider Provider, boardID, repoPath string, profile RuntimeProfile,
) (string, error) {
	switch provider {
	case ProviderOpenCode:
		dir := profileDir(root, "opencode", "opencode-profiles", key)
		return dir, writeOpenCodeCanvasRuntime(dir, boardID, repoPath, profile)
	case ProviderCursor:
		dir := profileDir(root, "cursor-plugin", "cursor-profiles", key)
		if err := os.MkdirAll(filepath.Join(root, "cursor-workspace"), 0o750); err != nil {
			return "", err
		}
		return dir, writeCursorCanvasRuntime(dir, repoPath, profile)
	case ProviderAntigravity:
		dir := profileDir(root, "antigravity", "antigravity-profiles", key)
		if err := os.MkdirAll(filepath.Join(root, "antigravity-workspace"), 0o750); err != nil {
			return "", err
		}
		return dir, writeAntigravityCanvasRuntime(dir, repoPath, profile)
	case ProviderClaude:
		dir := profileDir(root, "claude", "claude-profiles", key)
		if err := os.MkdirAll(filepath.Join(root, "claude-workspace"), 0o750); err != nil {
			return "", err
		}
		return dir, writeClaudeCanvasRuntime(dir, repoPath, profile)
	case ProviderACP:
		// Generic ACP agents run in the caller's workspace; no isolated
		// runtime files to materialize. Reuse the repo path (or cwd).
		return acpRuntimeWorkspace(repoPath)
	default:
		return "", fmt.Errorf("fabrik: canvas runtime unsupported provider %q", provider)
	}
}

// profileDir resolves a provider runtime dir, namespaced by profile key.
func profileDir(root, baseName, profilesName, key string) string {
	if key == "" {
		return filepath.Join(root, baseName)
	}
	return filepath.Join(root, profilesName, key)
}

// Retain recent profiles for concurrent turns, plus a bounded older history.
const maxRuntimeProfiles = 16

// finishProfileDir marks a freshly materialized profile as the newest one and
// drops the oldest profiles beyond maxRuntimeProfiles. It is best-effort: a
// failed touch or prune costs disk space, never a turn.
func finishProfileDir(dir string) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	now := time.Now()
	//nolint:errcheck,gosec // best effort: the profile is already written.
	os.Chtimes(dir, now, now)
	pruneRuntimeProfiles(filepath.Dir(dir), dir)
}

// pruneRuntimeProfiles keeps the newest maxRuntimeProfiles sibling profile
// directories and removes the rest. current is never touched, so the profile a
// turn just materialized always survives.
func pruneRuntimeProfiles(parent, current string) {
	if filepath.Base(parent) != "opencode-profiles" || filepath.Dir(current) != parent {
		return
	}
	baseInfo, err := os.Lstat(parent)
	if err != nil || !baseInfo.IsDir() || baseInfo.Mode()&os.ModeSymlink != 0 {
		return
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	cleanCurrent := filepath.Clean(current)
	type profileDirEntry struct {
		name string
		mod  time.Time
	}
	dirs := make([]profileDirEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || len(entry.Name()) != 12 {
			continue
		}
		if _, decodeErr := hex.DecodeString(entry.Name()); decodeErr != nil {
			continue
		}
		full := filepath.Join(parent, entry.Name())
		if filepath.Clean(full) == cleanCurrent {
			continue
		}
		info, ierr := entry.Info()
		if ierr != nil {
			continue
		}
		if time.Since(info.ModTime()) < 24*time.Hour {
			continue
		}
		dirs = append(dirs, profileDirEntry{name: entry.Name(), mod: info.ModTime()})
	}
	if len(dirs)+1 <= maxRuntimeProfiles {
		return
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].mod.After(dirs[j].mod) })
	for i := maxRuntimeProfiles - 1; i < len(dirs); i++ {
		//nolint:errcheck,gosec // best effort: a failed prune only costs disk space.
		os.RemoveAll(filepath.Join(parent, dirs[i].name))
	}
}

// acpRuntimeWorkspace resolves the workspace used by the generic ACP provider.
func acpRuntimeWorkspace(repoPath string) (string, error) {
	dir := strings.TrimSpace(repoPath)
	if dir == "" {
		if wd, err := os.Getwd(); err == nil {
			dir = wd
		}
	}
	if dir == "" {
		return "", fmt.Errorf("fabrik: canvas runtime needs a workspace path")
	}
	return dir, nil
}

func fabrikBinBaseName() string {
	if runtime.GOOS == "windows" {
		return "fabrik.exe"
	}
	return "fabrik"
}

func customFabrikCLIConfigPath() string {
	cfgPath, err := store.CustomCLIConfigPath()
	if err != nil {
		return ""
	}
	//nolint:gosec // G304: path comes from our own CLI config file.
	raw, err := os.ReadFile(filepath.Clean(cfgPath))
	if err != nil {
		return ""
	}
	var cfg struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.Path)
}

func managedFabrikCLIBinPath(base string) string {
	p, err := store.ManagedCLIBinPath(base)
	if err != nil {
		return ""
	}
	return p
}

func orderedFabrikMCPCandidates(repoPath string) []string {
	base := fabrikBinBaseName()
	seen := map[string]bool{}
	var out []string
	add := func(p string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	if bin := os.Getenv("FABRIK_BIN"); bin != "" {
		add(bin)
	}
	if custom := customFabrikCLIConfigPath(); custom != "" {
		add(custom)
	}
	repoPath = strings.TrimSpace(repoPath)
	if repoPath != "" {
		add(filepath.Join(repoPath, "cli", base))
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		add(filepath.Join(exeDir, base))
		add(filepath.Join(exeDir, "..", "cli", base))
		// `wails3 dev` runs gui/bin/fabrik-gui.exe, two levels below the repo root.
		add(filepath.Join(exeDir, "..", "..", "cli", base))
	}
	if wd, err := os.Getwd(); err == nil {
		for i := 0; i < 5; i++ {
			add(filepath.Join(wd, "cli", base))
			add(filepath.Join(wd, "..", "cli", base))
			parent := filepath.Dir(wd)
			if parent == wd {
				break
			}
			wd = parent
		}
	}
	if managed := managedFabrikCLIBinPath(base); managed != "" {
		add(managed)
	}
	if p, err := (exec.OSRunner{}).LookPath("fabrik"); err == nil {
		add(p)
	}
	return out
}

// ResolveFabrikMCPBin picks the fabrik CLI used to spawn the Fabrik MCP server.
func ResolveFabrikMCPBin(repoPath string) string {
	return resolveFabrikMCPBin(repoPath)
}

// resolveFabrikMCPBin picks the fabrik CLI used to spawn the Fabrik MCP server.
func resolveFabrikMCPBin(repoPath string) string {
	for _, p := range orderedFabrikMCPCandidates(repoPath) {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "fabrik"
}

// toolSpec selects the Fabrik MCP surface for this runtime. Interactive chat
// uses deferred discovery (fabrik_search/fabrik_call); board-owning roles keep
// their direct board tools. A restricted turn always gets the narrow discovery
// surface, whatever role it runs as. The full contract stays for headless queue
// jobs, delegated children and standalone Canvas runtimes.
func (p RuntimeProfile) toolSpec() string {
	if p.restricted() {
		return "chat"
	}
	if p.interactive() && !p.boardOwnedRole() {
		return "chat"
	}
	return "all"
}

// turnPolicy reports the normalized per-turn restriction of the profile.
func (p RuntimeProfile) turnPolicy() string { return normalizeTurnPolicy(p.TurnPolicy) }

// restricted reports whether this profile belongs to a restricted turn.
func (p RuntimeProfile) restricted() bool { return p.turnPolicy() != TurnPolicyRegular }

// interactive reports whether this profile is a user-facing chat session
// rather than a headless queue job or a delegated child.
func (p RuntimeProfile) interactive() bool {
	return p.SessionID != "" && !p.Headless && p.SubagentDepth == 0
}

// boardOwnedRole reports whether the role's job is the Canvas board itself, so
// it keeps direct canvas tools instead of deferred discovery.
func (p RuntimeProfile) boardOwnedRole() bool {
	switch strings.ToLower(strings.TrimSpace(p.Agent)) {
	case "canvas", "dispatch":
		return true
	default:
		return false
	}
}

func fabrikMCPEntry(repoPath string) map[string]any {
	return fabrikMCPEntryWithEnabled(repoPath, true)
}

func fabrikMCPEntryWithEnabled(repoPath string, enabled bool) map[string]any {
	return fabrikMCPEntryWithProfile(repoPath, RuntimeProfile{}, enabled)
}

func fabrikMCPEntryWithProfile(repoPath string, profile RuntimeProfile, enabled bool) map[string]any {
	if session, ok := resolveCanvasMCPSession(repoPath, profile); ok {
		return map[string]any{
			"type":    "remote",
			"url":     session.MCPURL,
			"headers": map[string]string{"Authorization": "Bearer " + session.Token},
			"enabled": enabled,
		}
	}
	mcpEnv := map[string]string{"FABRIK_MCP_TOOLS": profile.toolSpec(), FabrikMCPAgentEnv: "1"}
	if canvasDir, err := store.CanvasDir(); err == nil && strings.TrimSpace(canvasDir) != "" {
		mcpEnv["FABRIK_CANVAS_DIR"] = canvasDir
	}
	if st := trimproxy.DefaultManager.Status(); st.InEnabled {
		mcpEnv["FABRIK_TRIM2_MODE"] = st.InMode
	}
	applyProfileMCPEnv(mcpEnv, repoPath, profile)
	return map[string]any{
		"type":        "local",
		"command":     append([]string{resolveFabrikMCPBin(repoPath)}, fabrikMCPCLIArgs()...),
		"enabled":     enabled,
		"environment": mcpEnv,
	}
}

// fabrikMCPCLIArgs is the argv of the stdio fallback Fabrik MCP server. The
// Canvas runtime already registers a scoped remote session whenever a
// compatible shared daemon is running, so a stdio fallback means the daemon is
// missing, isolated, or incompatible with this build. A bare `fabrik mcp` would
// then auto-proxy to that very daemon (for example an older build whose canvas
// schema is behind this checkout) and fail the turn with a schema error;
// --standalone pins the in-process server built from the same binary instead.
func fabrikMCPCLIArgs() []string {
	return []string{"mcp", "--standalone"}
}

// applyProfileMCPEnv propagates the parent build-session context to the Fabrik
// MCP server so cross-provider subagent_run calls inherit provider, allowlist,
// model map, and depth. It also carries the host IPC session token
// (FABRIK_HOST_TOKEN bound to FABRIK_SESSION_ID/FABRIK_TURN_ID/FABRIK_BOARD_ID)
// so every provider backend (opencode, claude, cursor, antigravity) can reach
// the live host through the same env contract.
func applyProfileMCPEnv(env map[string]string, repoPath string, profile RuntimeProfile) {
	if v := strings.TrimSpace(profile.ParentProvider); v != "" {
		env["FABRIK_PARENT_PROVIDER"] = v
	}
	if v := strings.TrimSpace(profile.ParentAgent); v != "" {
		env["FABRIK_PARENT_AGENT"] = v
	}
	if v := strings.TrimSpace(profile.AccessMode); v != "" {
		env["FABRIK_ACCESS_MODE"] = v
	}
	if v := strings.TrimSpace(repoPath); v != "" {
		env["FABRIK_REPO_PATH"] = v
	}
	if profile.HasAllowedSubagents {
		env["FABRIK_ALLOWED_SUBAGENTS"] = strings.Join(normalizeProfileSubagents(profile.AllowedSubagents), ",")
	}
	if len(profile.SubagentModels) > 0 {
		if raw, err := json.Marshal(profile.SubagentModels); err == nil {
			env["FABRIK_SUBAGENT_MODELS"] = string(raw)
		}
	}
	if v := strings.TrimSpace(profile.FastModel); v != "" {
		env["FABRIK_FAST_SUBAGENT_MODEL"] = v
	}
	if profile.SubagentDepth > 0 {
		env["FABRIK_SUBAGENT_DEPTH"] = strconv.Itoa(profile.SubagentDepth)
	}
	if v := strings.TrimSpace(profile.HostToken); v != "" {
		env["FABRIK_HOST_TOKEN"] = v
	}
	if v := strings.TrimSpace(profile.SessionID); v != "" {
		env["FABRIK_SESSION_ID"] = v
	}
	if v := strings.TrimSpace(profile.TurnID); v != "" {
		env["FABRIK_TURN_ID"] = v
	}
	if v := strings.TrimSpace(profile.BoardID); v != "" {
		env["FABRIK_BOARD_ID"] = v
	}
}

func isFabrikMCPEnabled(profile RuntimeProfile) bool {
	if enabled, ok := profile.MCPOverrides["fabrik"]; ok {
		return enabled
	}
	return true
}

func buildStandardMCPServersMap(repoPath string, profile RuntimeProfile) map[string]any {
	servers := map[string]any{}
	if isFabrikMCPEnabled(profile) {
		if session, ok := resolveCanvasMCPSession(repoPath, profile); ok {
			servers["fabrik"] = map[string]any{
				"url":     session.MCPURL,
				"headers": map[string]string{"Authorization": "Bearer " + session.Token},
			}
		} else {
			servers["fabrik"] = standardFabrikMCPServerEntry(repoPath, profile)
		}
	}
	for _, srv := range profile.MCPServers {
		if profile.toolSpec() == "chat" && isFabrikMCPEnabled(profile) {
			continue
		}
		if profile.restricted() {
			// Restricted turns keep no external MCP surface: the Fabrik
			// discovery pair is the only tool source for the turn.
			continue
		}
		name := strings.TrimSpace(srv.Name)
		if name == "" || strings.EqualFold(name, "fabrik") {
			continue
		}
		enabled := srv.Enabled
		if ov, ok := profile.MCPOverrides[name]; ok {
			enabled = ov
		}
		if !enabled {
			continue
		}
		if entry, ok := customMCPServerEntry(srv); ok {
			servers[name] = entry
		}
	}
	return servers
}

// displayMCPConfigFile is the single-server MCP config a restricted turn may
// load: the Fabrik server narrowed to the display tool, kept in its own file so
// the turn's mcp.json stays free of every other server and tool.
const displayMCPConfigFile = "mcp-display.json"

// displayMCPToolName is the only tool the display config exposes: the direct
// display tool the Fabrik MCP server registers in every mode.
const displayMCPToolName = "chat_render_html"

// writeDisplayMCPConfig writes <runtimeDir>/mcp-display.json holding only the
// Fabrik server with the display tool enabled, and returns its path. It returns
// "" when the Fabrik MCP is off for this profile, so the caller keeps its
// tool-free path, and when there is no runtime dir to write into.
//
// The entry is always the stdio server: resolveCanvasMCPSession has no
// per-session tool scoping, so a shared-daemon session would leak the rest of
// the chat surface into a restricted turn.
func writeDisplayMCPConfig(runtimeDir, repoPath string, profile RuntimeProfile) (string, error) {
	if !isFabrikMCPEnabled(profile) || strings.TrimSpace(runtimeDir) == "" {
		return "", nil
	}
	entry := standardFabrikMCPServerEntry(repoPath, profile)
	if env, ok := entry["env"].(map[string]string); ok {
		env["FABRIK_MCP_TOOLS"] = displayMCPToolName
	}
	raw, err := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{"fabrik": entry},
	}, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(runtimeDir, displayMCPConfigFile)
	if err := writeFileIfChanged(path, append(raw, '\n'), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// standardFabrikMCPServerEntry is the Cursor/Claude/Pi/Gemini/Antigravity stdio
// entry for the Fabrik server. It always runs standalone: the remote path above
// already serves a live compatible daemon, so this entry must never re-proxy to
// a daemon the runtime skipped as missing, isolated, or stale.
func standardFabrikMCPServerEntry(repoPath string, profile RuntimeProfile) map[string]any {
	bin := resolveFabrikMCPBin(repoPath)
	envMap := map[string]string{
		"FABRIK_MCP_TOOLS": profile.toolSpec(),
		FabrikMCPAgentEnv:  "1",
	}
	if canvasDir, err := store.CanvasDir(); err == nil && strings.TrimSpace(canvasDir) != "" {
		envMap["FABRIK_CANVAS_DIR"] = canvasDir
	}
	applyProfileMCPEnv(envMap, repoPath, profile)
	return map[string]any{
		"command": bin,
		"args":    fabrikMCPCLIArgs(),
		"env":     envMap,
	}
}

// customMCPServerEntry converts one profile MCP server to its config entry,
// reporting false when it has neither URL nor command.
func customMCPServerEntry(srv RuntimeMCPServer) (map[string]any, bool) {
	entry := map[string]any{}
	if strings.TrimSpace(srv.URL) != "" {
		entry["url"] = strings.TrimSpace(srv.URL)
		if len(srv.Headers) > 0 {
			entry["headers"] = srv.Headers
		}
		return entry, true
	}
	if len(srv.Command) == 0 {
		return nil, false
	}
	entry["command"] = srv.Command[0]
	if len(srv.Command) > 1 {
		entry["args"] = srv.Command[1:]
	}
	if len(srv.Env) > 0 {
		entry["env"] = srv.Env
	}
	return entry, true
}

func syncRuntimeSkills(skillsDir string, profile RuntimeProfile, bundleStyle bool) error {
	if len(profile.EnabledSkills) == 0 && len(profile.DisabledSkills) == 0 {
		return nil
	}
	if err := os.MkdirAll(skillsDir, 0o750); err != nil {
		return err
	}
	for _, id := range profile.DisabledSkills {
		clean := strings.TrimSpace(id)
		if clean == "" {
			continue
		}
		if bundleStyle {
			if err := os.RemoveAll(filepath.Join(skillsDir, clean)); err != nil {
				return err
			}
		} else if err := removeDisabledAgent(filepath.Join(skillsDir, clean+".md")); err != nil {
			return err
		}
	}
	for _, id := range profile.EnabledSkills {
		clean := strings.TrimSpace(id)
		if clean == "" {
			continue
		}
		body := strings.TrimSpace(profile.SkillBodies[clean])
		if body == "" {
			continue
		}
		if bundleStyle {
			dir := filepath.Join(skillsDir, clean)
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return err
			}
			if err := writeFileIfChanged(filepath.Join(dir, "SKILL.md"), []byte(body+"\n"), 0o644); err != nil {
				return err
			}
		} else {
			if err := writeFileIfChanged(filepath.Join(skillsDir, clean+".md"), []byte(body+"\n"), 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeFileIfChanged(path string, data []byte, perm os.FileMode) error {
	//nolint:gosec // G304: path is built from our own runtime/config dirs plus fixed file names.
	if existing, err := os.ReadFile(filepath.Clean(path)); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	return os.WriteFile(path, data, perm)
}

// runtimeEnvFor is runtimeEnv plus the resolved fabrik CLI pin for repoPath, so
// agent subprocesses and their MCP configs never fall back to a stale `fabrik`
// earlier on PATH (which may have an older canvas schema than this build).
func runtimeEnvFor(provider Provider, dir, repoPath string, profiles ...RuntimeProfile) []string {
	env := runtimeEnv(provider, dir)
	if len(profiles) > 0 && (profiles[0].SessionID != "" || profiles[0].restricted()) {
		// Host-bound turns carry their session, turn, board and access state in
		// the child environment so every provider backend and its Fabrik MCP
		// registration answer for this thread and this turn only.
		p := profiles[0]
		spec := p.toolSpec()
		if !isFabrikMCPEnabled(p) {
			spec = "none"
		}
		replaced := false
		for i, kv := range env {
			if strings.HasPrefix(kv, "FABRIK_MCP_TOOLS=") {
				env[i] = "FABRIK_MCP_TOOLS=" + spec
				replaced = true
			}
		}
		if !replaced {
			env = append([]string{"FABRIK_MCP_TOOLS=" + spec}, env...)
		}
		vars := map[string]string{}
		applyProfileMCPEnv(vars, repoPath, p)
		for k, v := range vars {
			env = append(env, k+"="+v)
		}
	}
	return append(env, fabrikBinEnvOverrides(repoPath)...)
}

// fabrikBinEnvOverrides returns FABRIK_BIN and a PATH prefix for the fabrik CLI
// resolved for repoPath, or nil when only a bare `fabrik` command is known.
func fabrikBinEnvOverrides(repoPath string) []string {
	bin := resolveFabrikMCPBin(repoPath)
	if bin == "" || bin == "fabrik" || bin == "fabrik.exe" {
		return nil
	}
	if !filepath.IsAbs(bin) && !strings.ContainsAny(bin, `/\`) {
		return nil
	}
	abs, err := filepath.Abs(bin)
	if err != nil {
		return nil
	}
	out := []string{"FABRIK_BIN=" + abs}
	binDir := filepath.Dir(abs)
	path := os.Getenv("PATH")
	first := path
	if idx := strings.IndexByte(first, os.PathListSeparator); idx >= 0 {
		first = first[:idx]
	}
	if strings.TrimSpace(first) != "" && filepath.Clean(first) == binDir {
		return out
	}
	if strings.TrimSpace(path) == "" {
		return append(out, "PATH="+binDir)
	}
	return append(out, "PATH="+binDir+string(os.PathListSeparator)+path)
}

func runtimeEnv(provider Provider, dir string) []string {
	env := []string{"FABRIK_MCP_TOOLS=all", FabrikMCPAgentEnv + "=1"}
	if canvasDir, err := store.CanvasDir(); err == nil {
		env = append(env, "FABRIK_CANVAS_DIR="+canvasDir)
	} else if canvasDir := strings.TrimSpace(os.Getenv("FABRIK_CANVAS_DIR")); canvasDir != "" {
		env = append(env, "FABRIK_CANVAS_DIR="+canvasDir)
	}
	if provider == ProviderOpenCode {
		cfg := filepath.Join(dir, "opencode.json")
		env = append(env, "OPENCODE_CONFIG="+cfg)
		if override, err := openCodeConfigOverrideContent(dir); err == nil && len(override) > 0 {
			env = append(env, "OPENCODE_CONFIG_CONTENT="+string(override))
		}
	}
	if st := trimproxy.DefaultManager.Status(); st.Running && st.BaseURL != "" {
		env = append(env,
			"ANTHROPIC_BASE_URL="+st.BaseURL,
			"OPENAI_BASE_URL="+st.BaseURL,
		)
		if st.InEnabled {
			env = append(env, "FABRIK_TRIM2_MODE="+st.InMode)
		}
	}
	return env
}

func writeCursorCanvasRuntime(dir, repoPath string, profile RuntimeProfile) error {
	agentsDir := filepath.Join(dir, "agents")
	if err := os.MkdirAll(agentsDir, 0o750); err != nil {
		return err
	}
	pluginDir := filepath.Join(dir, ".cursor-plugin")
	if err := os.MkdirAll(pluginDir, 0o750); err != nil {
		return err
	}
	if err := writeFileIfChanged(
		filepath.Join(pluginDir, "plugin.json"), []byte(cursorCanvasPluginJSON()), 0o644,
	); err != nil {
		return err
	}
	if err := writeFileIfChanged(
		filepath.Join(dir, "mcp.json"), []byte(cursorCanvasMCPJSON(repoPath, profile)), 0o644,
	); err != nil {
		return err
	}
	if err := syncRuntimeSkills(filepath.Join(dir, "skills"), profile, true); err != nil {
		return err
	}
	for _, spec := range openCodeCanvasAgentSpecs("default", ProviderCursor, profile) {
		body, err := tmpl.Read(spec.template)
		if err != nil {
			return err
		}
		readonly := spec.name != "general" && spec.name != "queue-build" && spec.name != "queue-verify"
		content := cursorCanvasAgentFile(spec.name, spec.desc, body, readonly)
		if err := writeFileIfChanged(filepath.Join(agentsDir, spec.name+".md"), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return writeCursorBuildAgents(agentsDir, profile)
}

func writeCursorBuildAgents(agentsDir string, profile RuntimeProfile) error {
	return writeBuildAgents(agentsDir, ProviderCursor, profile, agentRenderer{
		primary: func(d agentdef.Def) string { return d.Cursor() },
		sub: func(d agentdef.Def, model, fast, parentProvider string) string {
			return d.CursorWithModelForProvider(model, fast, parentProvider)
		},
	})
}

// agentRenderer renders one build agent definition to its markdown file body.
type agentRenderer struct {
	primary func(d agentdef.Def) string
	sub     func(d agentdef.Def, model, fast, parentProvider string) string
}

// writeBuildAgents writes the primary and enabled subagent definitions using
// render to produce each file body. Cross-provider subagents are removed from
// the native agent directory so the parent cannot invoke them with a foreign model.
func writeBuildAgents(agentsDir string, provider Provider, profile RuntimeProfile, render agentRenderer) error {
	for _, primary := range []string{agentdef.BuildOrchestratorOrchestrator, agentdef.BuildOrchestratorBuild} {
		d, err := agentdef.Load(primary)
		if err != nil {
			return err
		}
		if err := writeFileIfChanged(filepath.Join(agentsDir, primary+".md"), []byte(render.primary(d)), 0o644); err != nil {
			return err
		}
	}
	enabled := map[string]bool{}
	for _, name := range resolveAllowedBuildSubagents(profile) {
		enabled[name] = true
	}
	for _, name := range agentdef.BuildSubagents {
		target := filepath.Join(agentsDir, name+".md")
		if !enabled[name] || isCrossProviderSubagent(profile, string(provider), name) {
			if err := removeDisabledAgent(target); err != nil {
				return err
			}
			continue
		}
		d, err := agentdef.Load(name)
		if err != nil {
			return err
		}
		rendered := render.sub(d, profile.SubagentModels[name], profile.FastModel, string(provider))
		if err := writeFileIfChanged(target, []byte(rendered), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// removeDisabledAgent deletes a stale agent file. A missing file is not an error.
func removeDisabledAgent(target string) error {
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func cursorCanvasPluginJSON() string {
	return `{
  "name": "fabrik-canvas",
  "displayName": "Fabrik Canvas",
  "version": "0.0.1",
  "description": "Isolated thinking-canvas agents and Fabrik MCP."
}
`
}

func cursorCanvasMCPJSON(repoPath string, profile RuntimeProfile) string {
	doc := map[string]any{
		"mcpServers": buildStandardMCPServersMap(repoPath, profile),
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fallbackCanvasMCPJSON
	}
	return string(raw) + "\n"
}

// fallbackCanvasMCPJSON is returned when marshalling the MCP map fails,
// which cannot happen for these plain values.
const fallbackCanvasMCPJSON = `{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp"],` +
	`"env":{"FABRIK_MCP_TOOLS":"all","FABRIK_MCP_AGENT":"1"}}}}` + "\n"

func cursorCanvasAgentFile(name, desc, body string, readonly bool) string {
	if strings.TrimSpace(desc) == "" {
		desc = "Fabrik canvas agent " + name
	}
	ro := ""
	if readonly {
		ro = "readonly: true\n"
	}
	return fmt.Sprintf("---\nname: %s\ndescription: %s\nmodel: inherit\n%s---\n\n%s", name, desc, ro, body)
}
