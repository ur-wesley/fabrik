package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// SpawnBuildChatInput carries create-time fields for an inline build/verify thread.
type SpawnBuildChatInput struct {
	Provider        string   `json:"provider,omitempty"`
	ParentSessionID string   `json:"parent_session_id,omitempty"`
	Title           string   `json:"title,omitempty"`
	Prompt          string   `json:"prompt,omitempty"`
	PlanMarkdown    string   `json:"plan_markdown,omitempty"`
	BoardID         string   `json:"board_id"`
	Model           string   `json:"model,omitempty"`
	ThinkingLevel   string   `json:"thinking_level,omitempty"`
	AccessMode      string   `json:"access_mode,omitempty"`
	Isolation       string   `json:"isolation,omitempty"`
	ThreadKind      string   `json:"thread_kind,omitempty"`
	ScopeThoughtIDs []string `json:"scope_thought_ids,omitempty"`
	AutoStart       bool     `json:"auto_start,omitempty"`
}

// SpawnBuildChatResult is the spawned session plus its initial brief.
type SpawnBuildChatResult struct {
	InitialPrompt   string     `json:"initial_prompt"`
	Session         ACPSession `json:"session"`
	WorktreeCreated bool       `json:"worktree_created"`
}

// SessionDiffStat is one session's git diff summary.
type SessionDiffStat struct {
	SessionID    string `json:"session_id"`
	FilesChanged int    `json:"files_changed"`
	Additions    int    `json:"additions"`
	Deletions    int    `json:"deletions"`
	Dirty        bool   `json:"dirty"`
}

func normalizeBuildThreadKind(kind string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "verify" {
		return "verify"
	}
	if k == "" || k == "build" {
		return "build"
	}
	return k
}

func normalizeBuildIsolation(isolation string) string {
	k := strings.ToLower(strings.TrimSpace(isolation))
	if k == "" {
		return "auto"
	}
	return k
}

// SpawnBuildChat creates a build/verify thread scoped to canvas cards with a
// token-budgeted initial brief and smart-auto worktree isolation.
func SpawnBuildChat(ctx context.Context, in SpawnBuildChatInput) (SpawnBuildChatResult, error) {
	boardID := strings.TrimSpace(in.BoardID)
	if boardID == "" {
		return SpawnBuildChatResult{}, fmt.Errorf("fabrik: board id is required")
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return SpawnBuildChatResult{}, err
	}
	threadKind, isolation, err := normalizeBuildSpawnInput(in)
	if err != nil {
		return SpawnBuildChatResult{}, err
	}
	provider, model, err := resolveBuildProviderModel(ctx, in.Provider, in.Model)
	if err != nil {
		return SpawnBuildChatResult{}, err
	}
	thinkingLevel, accessMode, err := resolveBuildSpawnModes(in)
	if err != nil {
		return SpawnBuildChatResult{}, err
	}
	parent, err := loadBuildParent(ctx, in.ParentSessionID, board)
	if err != nil {
		return SpawnBuildChatResult{}, err
	}
	thinkingLevel, accessMode, toolsConfigJSON := inheritBuildParentSettings(parent, thinkingLevel, accessMode)
	brief, err := newBuildBrief(ctx, boardID, threadKind, in)
	if err != nil {
		return SpawnBuildChatResult{}, err
	}
	sess, err := createBuildSession(ctx, boardID, provider, model, brief,
		canvasstore.CreateACPSessionOptions{
			Agent:           buildThreadAgent(threadKind),
			ThinkingLevel:   thinkingLevel,
			AccessMode:      accessMode,
			ToolsConfigJSON: toolsConfigJSON,
			ThreadKind:      threadKind,
			ParentSessionID: strings.TrimSpace(in.ParentSessionID),
			BuildStatus:     buildStatusOnSpawn(in.AutoStart),
		})
	if err != nil {
		return SpawnBuildChatResult{}, err
	}
	worktreeCreated, err := isolateBuildSession(ctx, boardID, sess, isolation, boardRepoRoot(ctx, board), brief.title)
	if err != nil {
		discardOrphanSession(ctx, sess.ID)
		return SpawnBuildChatResult{}, err
	}
	if worktreeCreated {
		if updated, gerr := canvasstore.GetACPSession(ctx, sess.ID); gerr == nil {
			sess = updated
		}
	}
	return SpawnBuildChatResult{Session: sess, WorktreeCreated: worktreeCreated, InitialPrompt: brief.prompt}, nil
}

// normalizeBuildSpawnInput validates the requested thread kind and isolation,
// returning their normalized forms.
func normalizeBuildSpawnInput(in SpawnBuildChatInput) (threadKind, isolation string, err error) {
	threadKind = normalizeBuildThreadKind(in.ThreadKind)
	if threadKind != "build" && threadKind != "verify" {
		return "", "", fmt.Errorf("fabrik: invalid thread_kind %q (want build|verify)", in.ThreadKind)
	}
	isolation = normalizeBuildIsolation(in.Isolation)
	if isolation != "auto" && isolation != "local" && isolation != "worktree" {
		return "", "", fmt.Errorf("fabrik: invalid isolation %q (want auto|local|worktree)", in.Isolation)
	}
	return threadKind, isolation, nil
}

// resolveBuildSpawnModes validates the optional thinking level and access mode.
func resolveBuildSpawnModes(in SpawnBuildChatInput) (thinkingLevel, accessMode string, err error) {
	thinkingLevel = strings.TrimSpace(in.ThinkingLevel)
	if thinkingLevel != "" {
		if _, err = canvasstore.NormalizeOptionalThinkingLevel(thinkingLevel); err != nil {
			return "", "", err
		}
	}
	accessMode = strings.TrimSpace(in.AccessMode)
	if accessMode != "" {
		if _, err = canvasstore.NormalizeOptionalAccessMode(accessMode); err != nil {
			return "", "", err
		}
	}
	return thinkingLevel, accessMode, nil
}

// loadBuildParent reads the session a build/verify thread is spawned from. An
// empty parent id is allowed; a named but missing parent or one from another
// project fails the spawn instead of silently dropping its links and settings.
func loadBuildParent(ctx context.Context, parentSessionID string, target canvasstore.Board) (canvasstore.ACPSession, error) {
	parentSessionID = strings.TrimSpace(parentSessionID)
	if parentSessionID == "" {
		return canvasstore.ACPSession{}, nil
	}
	sess, err := canvasstore.GetACPSession(ctx, parentSessionID)
	if err != nil {
		return canvasstore.ACPSession{}, fmt.Errorf("fabrik: parent chat %s not found: %w", parentSessionID, err)
	}
	parentBoard, err := canvasstore.GetBoard(ctx, sess.BoardID)
	if err != nil {
		return canvasstore.ACPSession{}, err
	}
	if strings.TrimSpace(parentBoard.ProjectID) != strings.TrimSpace(target.ProjectID) {
		return canvasstore.ACPSession{}, fmt.Errorf("fabrik: parent chat belongs to another project")
	}
	return sess, nil
}

// inheritBuildParentSettings fills unset modes and the tool/link document from
// the plan's chat. Explicit spawn inputs win, so the UI keeps control of mode
// while linked issues, skills and tool overrides survive the handoff.
func inheritBuildParentSettings(
	parent canvasstore.ACPSession,
	thinkingLevel, accessMode string,
) (string, string, string) {
	if parent.ID == "" {
		return thinkingLevel, accessMode, ""
	}
	if accessMode == "" {
		accessMode = strings.TrimSpace(parent.AccessMode)
	}
	if thinkingLevel == "" {
		thinkingLevel = strings.TrimSpace(parent.ThinkingLevel)
	}
	return thinkingLevel, accessMode, strings.TrimSpace(parent.ToolsConfigJSON)
}

// boardRepoRoot resolves the linked repository of the board's project. It is
// empty when the board has no project, the project has no repo path, or the
// lookup fails: a board without a repo simply stays local.
func boardRepoRoot(ctx context.Context, board canvasstore.Board) string {
	if strings.TrimSpace(board.ProjectID) == "" {
		return ""
	}
	proj, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil || proj.RepoPath == nil {
		return ""
	}
	return strings.TrimSpace(*proj.RepoPath)
}

// buildBrief is the scoped initial prompt of a build/verify thread plus the
// thread title and the session scope JSON it was derived from.
type buildBrief struct {
	prompt    string
	title     string
	scopeJSON string
}

// newBuildBrief assembles the scoped brief from the board's canvas cards.
func newBuildBrief(ctx context.Context, boardID, threadKind string, in SpawnBuildChatInput) (buildBrief, error) {
	scopedIDs := dedupeIDs(in.ScopeThoughtIDs)
	var thoughts []canvasstore.Thought
	var edges []canvasstore.Edge
	var outcomes []canvasstore.Outcome
	if len(scopedIDs) > 0 {
		var err error
		thoughts, edges, outcomes, err = loadBuildBriefInputs(ctx, boardID)
		if err != nil {
			return buildBrief{}, err
		}
	}
	subtreeIDs := expandBuildSubtree(thoughts, edges, scopedIDs)
	planMarkdown := strings.TrimSpace(in.PlanMarkdown)
	prompt := buildBuildBrief(threadKind, thoughts, edges, outcomes, scopedIDs, subtreeIDs,
		planMarkdown, strings.TrimSpace(in.Prompt))
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = defaultBuildTitle(threadKind, thoughts, scopedIDs, planMarkdown)
	}
	return buildBrief{prompt: prompt, title: title, scopeJSON: buildScopeJSON(subtreeIDs, scopedIDs)}, nil
}

// loadBuildBriefInputs reads the canvas cards a build brief is built from.
func loadBuildBriefInputs(
	ctx context.Context, boardID string,
) ([]canvasstore.Thought, []canvasstore.Edge, []canvasstore.Outcome, error) {
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, nil, nil, err
	}
	edges, err := canvasstore.ListEdges(ctx, boardID)
	if err != nil {
		return nil, nil, nil, err
	}
	outcomes, err := canvasstore.ListOutcomes(ctx, boardID)
	if err != nil {
		return nil, nil, nil, err
	}
	return thoughts, edges, outcomes, nil
}

// buildThreadAgent is the canvas agent a thread kind runs as.
func buildThreadAgent(threadKind string) string {
	if threadKind == "verify" {
		return canvasstore.CanvasAgentGeneral
	}
	return canvasstore.CanvasAgentBuild
}

// buildStatusOnSpawn is the initial build status: running only when the caller
// asked for an auto-start.
func buildStatusOnSpawn(autoStart bool) string {
	if autoStart {
		return "running"
	}
	return ""
}

// createBuildSession creates the thread session and applies its title.
func createBuildSession(
	ctx context.Context,
	boardID, provider, model string,
	brief buildBrief,
	opts canvasstore.CreateACPSessionOptions,
) (canvasstore.ACPSession, error) {
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, boardID, provider, model, brief.scopeJSON, opts)
	if err != nil {
		return canvasstore.ACPSession{}, err
	}
	if brief.title == "" {
		return sess, nil
	}
	if renamed, rerr := canvasstore.RenameACPSession(ctx, sess.ID, brief.title); rerr == nil {
		return renamed, nil
	}
	return sess, nil
}

// isolateBuildSession creates the session worktree for the isolation mode. Auto
// never fails the spawn: a thread that cannot be isolated stays local.
func isolateBuildSession(
	ctx context.Context,
	boardID string,
	sess canvasstore.ACPSession,
	isolation, repoRoot, title string,
) (bool, error) {
	if isolation == "local" {
		return false, nil
	}
	if isolation == "auto" && !shouldAutoIsolate(ctx, boardID, sess.ID, repoRoot) {
		return false, nil
	}
	if repoRoot == "" {
		return false, fmt.Errorf("fabrik: Link a repository to this project first")
	}
	if _, err := CreateThreadWorktree(ctx, boardID, sess.ID, buildBranchSlug(title, sess.ID)); err != nil {
		if isolation == "auto" {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// discardOrphanSession drops a session whose setup failed, so a failed spawn or
// delegation never leaves an orphaned thread behind.
func discardOrphanSession(ctx context.Context, sessionID string) {
	if err := canvasstore.DeleteACPSession(ctx, sessionID); err != nil {
		log.Printf("canvasapi: discard orphaned session %s: %v", sessionID, err)
	}
}

func resolveBuildProviderModel(ctx context.Context, provider, model string) (string, string, error) {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return "", "", err
	}
	if provider == "" {
		provider = strings.TrimSpace(cfg.ACP.DefaultProvider)
	}
	if provider == "" {
		provider = canvasstore.ACPProviderOpenCode
	}
	pNorm, isInstance, err := resolveProviderOrInstanceIn(cfg, provider)
	if err != nil {
		return "", "", err
	}
	provider = pNorm
	if isInstance {
		model, err = resolveBuildInstanceModel(ctx, cfg, provider, model)
		if err != nil {
			return "", "", err
		}
		return provider, model, nil
	}
	pc, ok := cfg.ACP.Providers[provider]
	if !ok {
		return "", "", fmt.Errorf("fabrik: unknown ACP provider %q", provider)
	}
	if !pc.Enabled {
		return "", "", fmt.Errorf("fabrik: ACP provider %q is disabled in Canvas config", provider)
	}
	if model == "" {
		model = strings.TrimSpace(pc.DefaultModel)
	}
	if model == "" {
		if enabled, lerr := ListModels(ctx, provider); lerr == nil && len(enabled) > 0 {
			model = enabled[0].ID
		}
	}
	if model == "" {
		return "", "", fmt.Errorf("fabrik: model is required")
	}
	return provider, model, nil
}

// resolveBuildInstanceModel resolves the model a build run on an agent instance
// uses: the requested model, else the instance default, else its first enabled
// model.
func resolveBuildInstanceModel(
	ctx context.Context, cfg canvasstore.CanvasConfig, provider, model string,
) (string, error) {
	inst, _ := AgentInstance(cfg, provider)
	if model == "" {
		model = strings.TrimSpace(inst.DefaultModel)
	}
	if model == "" {
		if enabled, lerr := listAgentInstanceModels(ctx, provider, inst, cfg); lerr == nil && len(enabled) > 0 {
			model = enabled[0].ID
		}
	}
	if model == "" {
		return "", fmt.Errorf("fabrik: model is required")
	}
	return model, nil
}

func dedupeIDs(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		clean := strings.TrimSpace(id)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out
}

func expandBuildSubtree(thoughts []canvasstore.Thought, edges []canvasstore.Edge, scopedIDs []string) []string {
	if len(scopedIDs) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, id := range scopedIDs {
		for _, tid := range canvasstore.CollectPlanSubtreeIDs(thoughts, edges, id) {
			if tid == "" || seen[tid] {
				continue
			}
			seen[tid] = true
			out = append(out, tid)
		}
	}
	return out
}

func buildScopeJSON(subtreeIDs, scopedIDs []string) string {
	ids := subtreeIDs
	if len(ids) == 0 {
		ids = scopedIDs
	}
	if len(ids) == 0 {
		return "{}"
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

const (
	maxBuildBriefRunes  = 6000
	maxBuildTasks       = 20
	maxBuildBodyRunes   = 500
	maxBuildFileRefs    = 10
	maxBuildOutcomes    = 10
	maxBuildConstraints = 10
	maxBuildPlanRunes   = 1500
	maxBuildPromptRunes = 1500
)

func buildBuildBrief(
	kind string,
	thoughts []canvasstore.Thought,
	edges []canvasstore.Edge,
	outcomes []canvasstore.Outcome,
	scopedIDs, subtreeIDs []string,
	planMarkdown, promptOverride string,
) string {
	if kind == "verify" {
		return buildVerifyBrief(thoughts, scopedIDs, subtreeIDs, planMarkdown, promptOverride)
	}
	byID := make(map[string]canvasstore.Thought, len(thoughts))
	for _, t := range thoughts {
		byID[t.ID] = t
	}
	ids := subtreeIDs
	if len(ids) == 0 {
		ids = scopedIDs
	}
	var sb strings.Builder
	if len(ids) > 0 {
		sb.WriteString("Build Brief — implement the scoped work below. Keep the diff minimal and run the " +
			"repo's tests/lint/build gates before finishing.\n")
	} else {
		sb.WriteString("Build Brief — implement the requested work. Keep the diff minimal and run the " +
			"repo's tests/lint/build gates before finishing.\n")
	}
	if len(ids) > 0 {
		sb.WriteString("\nScoped tasks:\n")
		n := 0
		for _, id := range ids {
			if n >= maxBuildTasks {
				fmt.Fprintf(&sb, "… and %d more scoped cards (see canvas for full list).\n", len(ids)-n)
				break
			}
			t, ok := byID[id]
			if !ok {
				continue
			}
			n++
			title := strings.TrimSpace(t.Title)
			if title == "" {
				title = t.ID
			}
			fmt.Fprintf(&sb, "- [%s] %s (%s)\n", t.Kind, truncateRunes(title, 120), t.ID)
			if body := strings.TrimSpace(t.Body); body != "" {
				fmt.Fprintf(&sb, "  Acceptance: %s\n", truncateRunes(singleLine(body), maxBuildBodyRunes))
			}
		}
	}
	writeBuildFileRefs(&sb, byID, ids)
	writeBuildConstraints(&sb, byID, edges, scopedIDs)
	writeBuildOutcomes(&sb, outcomes, scopedIDs)
	if plan := strings.TrimSpace(planMarkdown); plan != "" {
		sb.WriteString("\nPlan:\n")
		sb.WriteString(truncateRunes(plan, maxBuildPlanRunes))
		sb.WriteByte('\n')
	}
	if prompt := strings.TrimSpace(promptOverride); prompt != "" {
		sb.WriteString("\nOperator override:\n")
		sb.WriteString(truncateRunes(prompt, maxBuildPromptRunes))
		sb.WriteByte('\n')
	}
	sb.WriteString("\nRules: stdlib first, smallest diff that meets acceptance, never delete/skip tests, " +
		"report Done/Next when finished.\n")
	out := strings.TrimSpace(sb.String())
	if utf8.RuneCountInString(out) > maxBuildBriefRunes {
		runes := []rune(out)
		return strings.TrimSpace(string(runes[:maxBuildBriefRunes])) + "…"
	}
	return out
}

// isConstraintOrContext reports whether a card is a constraint or a context note,
// the two kinds the brief surfaces even when they are only in scope.
func isConstraintOrContext(t canvasstore.Thought) bool {
	return t.Kind == canvasstore.ThoughtKindConstraint || t.Kind == canvasstore.ThoughtKindContext
}

func buildVerifyBrief(
	thoughts []canvasstore.Thought,
	scopedIDs, subtreeIDs []string,
	planMarkdown, promptOverride string,
) string {
	byID := make(map[string]canvasstore.Thought, len(thoughts))
	for _, t := range thoughts {
		byID[t.ID] = t
	}
	ids := subtreeIDs
	if len(ids) == 0 {
		ids = scopedIDs
	}
	var sb strings.Builder
	if len(ids) > 0 {
		sb.WriteString("Verify Brief — confirm the scoped work is green. Run tests, lint and build gates, " +
			"report findings, fix only what the brief covers.\n")
	} else {
		sb.WriteString("Verify Brief — confirm the requested work is green. Run tests, lint and build gates, " +
			"report findings, fix only what the brief covers.\n")
	}
	if len(ids) > 0 {
		sb.WriteString("\nScoped checks:\n")
		n := 0
		for _, id := range ids {
			if n >= maxBuildTasks {
				break
			}
			t, ok := byID[id]
			if !ok {
				continue
			}
			n++
			title := strings.TrimSpace(t.Title)
			if title == "" {
				title = t.ID
			}
			fmt.Fprintf(&sb, "- [%s] %s (%s)\n", t.Kind, truncateRunes(title, 120), t.ID)
			if body := strings.TrimSpace(t.Body); body != "" {
				fmt.Fprintf(&sb, "  Acceptance: %s\n", truncateRunes(singleLine(body), maxBuildBodyRunes))
			}
		}
	}
	writeBuildFileRefs(&sb, byID, ids)
	if plan := strings.TrimSpace(planMarkdown); plan != "" {
		sb.WriteString("\nPlan:\n")
		sb.WriteString(truncateRunes(plan, maxBuildPlanRunes))
		sb.WriteByte('\n')
	}
	if prompt := strings.TrimSpace(promptOverride); prompt != "" {
		sb.WriteString("\nOperator override:\n")
		sb.WriteString(truncateRunes(prompt, maxBuildPromptRunes))
		sb.WriteByte('\n')
	}
	sb.WriteString("\nGates: run the repo test, lint and build commands from AGENTS.md. " +
		"Report pass/fail per gate with evidence.\n")
	out := strings.TrimSpace(sb.String())
	if utf8.RuneCountInString(out) > maxBuildBriefRunes {
		runes := []rune(out)
		return strings.TrimSpace(string(runes[:maxBuildBriefRunes])) + "…"
	}
	return out
}

func writeBuildFileRefs(sb *strings.Builder, byID map[string]canvasstore.Thought, ids []string) {
	seen := map[string]bool{}
	var refs []string
	for _, id := range ids {
		t, ok := byID[id]
		if !ok {
			continue
		}
		for _, r := range parseFileRefs(t.FileRefsJSON) {
			if r == "" || seen[r] {
				continue
			}
			seen[r] = true
			refs = append(refs, r)
			if len(refs) >= maxBuildFileRefs {
				break
			}
		}
		if len(refs) >= maxBuildFileRefs {
			break
		}
	}
	if len(refs) == 0 {
		return
	}
	sb.WriteString("\nFile refs:\n")
	for _, r := range refs {
		fmt.Fprintf(sb, "- %s\n", r)
	}
}

func parseFileRefs(raw string) []string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "[]" || s == "null" {
		return nil
	}
	var list []string
	if err := json.Unmarshal([]byte(s), &list); err == nil {
		return list
	}
	var single string
	if err := json.Unmarshal([]byte(s), &single); err == nil && strings.TrimSpace(single) != "" {
		return []string{single}
	}
	return nil
}

func writeBuildConstraints(
	sb *strings.Builder,
	byID map[string]canvasstore.Thought,
	edges []canvasstore.Edge,
	scopedIDs []string,
) {
	if len(scopedIDs) == 0 {
		return
	}
	scopedSet := map[string]bool{}
	for _, id := range scopedIDs {
		scopedSet[id] = true
	}
	lines := append(constraintNeighborLines(byID, edges, scopedSet), scopedConstraintLines(byID, scopedIDs, nil)...)
	if len(lines) == 0 {
		return
	}
	sb.WriteString("\nConstraints & context:\n")
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
}

// constraintNeighborLines renders the constraint/context cards attached to a
// scoped card by a context edge, up to the brief's line budget.
func constraintNeighborLines(
	byID map[string]canvasstore.Thought,
	edges []canvasstore.Edge,
	scopedSet map[string]bool,
) []string {
	var lines []string
	for _, e := range edges {
		peer, ok := constraintPeer(e, byID, scopedSet)
		if !ok {
			continue
		}
		lines = append(lines, formatConstraintLine(peer))
		if len(lines) >= maxBuildConstraints {
			break
		}
	}
	return lines
}

// constraintPeer is the card on the far side of a context edge when the near
// side is scoped and the far side is a constraint or context note.
func constraintPeer(
	e canvasstore.Edge,
	byID map[string]canvasstore.Thought,
	scopedSet map[string]bool,
) (canvasstore.Thought, bool) {
	if !edgeCarriesConstraint(e) {
		return canvasstore.Thought{}, false
	}
	var (
		peer canvasstore.Thought
		ok   bool
	)
	switch {
	case scopedSet[e.FromID]:
		peer, ok = byID[e.ToID]
	case scopedSet[e.ToID]:
		peer, ok = byID[e.FromID]
	default:
		return canvasstore.Thought{}, false
	}
	if !ok || !isConstraintOrContext(peer) {
		return canvasstore.Thought{}, false
	}
	return peer, true
}

// edgeCarriesConstraint reports whether an edge kind is worth following for
// constraint and context notes. Relates edges are low-signal for builds.
func edgeCarriesConstraint(e canvasstore.Edge) bool {
	if e.Kind == canvasstore.EdgeKindContext || e.Kind == "relates" {
		return true
	}
	if e.Kind == canvasstore.ThoughtKindConstraint || e.Kind == canvasstore.ThoughtKindContext {
		return true
	}
	return false
}

// scopedConstraintLines renders the constraint/context cards that are themselves
// in scope and not already rendered in previous lines.
func scopedConstraintLines(
	byID map[string]canvasstore.Thought,
	scopedIDs, previous []string,
) []string {
	var out []string
	for _, id := range scopedIDs {
		t, ok := byID[id]
		if !ok || !isConstraintOrContext(t) || len(out)+len(previous) >= maxBuildConstraints {
			continue
		}
		if containsConstraintLine(previous, t.ID) {
			continue
		}
		out = append(out, formatConstraintLine(t))
	}
	return out
}

// containsConstraintLine reports whether a rendered line already names id.
func containsConstraintLine(lines []string, id string) bool {
	for _, l := range lines {
		if strings.Contains(l, id) {
			return true
		}
	}
	return false
}

// formatConstraintLine renders one constraint/context card as a brief bullet.
func formatConstraintLine(t canvasstore.Thought) string {
	title := strings.TrimSpace(t.Title)
	if title == "" {
		title = t.ID
	}
	line := fmt.Sprintf("- [%s] %s", t.Kind, truncateRunes(title, 120))
	if body := strings.TrimSpace(t.Body); body != "" {
		line += ": " + truncateRunes(singleLine(body), 200)
	}
	return line
}

func writeBuildOutcomes(sb *strings.Builder, outcomes []canvasstore.Outcome, scopedIDs []string) {
	if len(scopedIDs) == 0 || len(outcomes) == 0 {
		return
	}
	scopedSet := map[string]bool{}
	for _, id := range scopedIDs {
		scopedSet[id] = true
	}
	var lines []string
	for _, o := range outcomes {
		tid := ""
		if o.ThoughtID != nil {
			tid = *o.ThoughtID
		}
		target := ""
		if o.TargetThoughtID != nil {
			target = *o.TargetThoughtID
		}
		if (tid != "" && scopedSet[tid]) || (target != "" && scopedSet[target]) {
			lines = append(lines, fmt.Sprintf("  - [%s] %s", strings.TrimSpace(o.Status),
				truncateRunes(singleLine(strings.TrimSpace(o.Summary)), 200)))
			if len(lines) >= maxBuildOutcomes {
				break
			}
		}
	}
	if len(lines) == 0 {
		return
	}
	sb.WriteString("Outcomes:\n")
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
}

func defaultBuildTitle(kind string, thoughts []canvasstore.Thought, scopedIDs []string, planMarkdown string) string {
	prefix := "Build: "
	if kind == "verify" {
		prefix = "Verify: "
	}
	for _, id := range scopedIDs {
		for _, t := range thoughts {
			if t.ID == id && strings.TrimSpace(t.Title) != "" {
				return prefix + truncateRunes(strings.TrimSpace(t.Title), 80)
			}
		}
	}
	if plan := strings.TrimSpace(planMarkdown); plan != "" {
		first := singleLine(plan)
		return prefix + truncateRunes(first, 80)
	}
	return strings.TrimSuffix(strings.TrimSpace(prefix), ":")
}

func buildBranchSlug(title, sessionID string) string {
	slug := sanitizeBranchSlug(title)
	if slug == "" || slug == "chat" {
		slug = "build"
	}
	// CreateThreadWorktree prefixes fabrik/chat-; for build threads use
	// fabrik/build-<slug>-<short> via branchSlug passthrough. Reuse the same
	// helper by embedding the build prefix in the slug.
	short := shortSessionID(sessionID)
	return "build-" + slug + "-" + short
}

func shouldAutoIsolate(ctx context.Context, boardID, newSessionID, repoRoot string) bool {
	repoRoot = strings.TrimSpace(repoRoot)
	if repoRoot == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(repoRoot, ".git")); err != nil {
		return false
	}
	if out, err := gitRun(ctx, repoRoot, "rev-parse", "--verify", "HEAD"); err != nil || strings.TrimSpace(out) == "" {
		return false
	}
	for sid := range defaultActiveTurns.startedSessions() {
		if sid == newSessionID {
			continue
		}
		sess, err := canvasstore.GetACPSession(ctx, sid)
		if err != nil {
			continue
		}
		eff := strings.TrimSpace(sess.WorktreePath)
		if eff == "" {
			// Only compare sessions on a board whose repo root matches.
			// Sessions without a board repo (Home) never trigger isolation.
			sBoard := strings.TrimSpace(sess.BoardID)
			if sBoard == "" {
				continue
			}
			sRepo, rerr := boardRepoPath(ctx, sBoard)
			if rerr != nil {
				continue
			}
			eff = strings.TrimSpace(sRepo)
		}
		if eff != "" && samePath(eff, repoRoot) {
			return true
		}
	}
	// Also check sessions bound to this board that already run on repoRoot:
	// ListACPSessions is cheap and covers turns that started between checks.
	return false
}

func samePath(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == b {
		return true
	}
	if filepath.IsAbs(a) && filepath.IsAbs(b) {
		ca, errA := filepath.Abs(a)
		cb, errB := filepath.Abs(b)
		if errA == nil && errB == nil && ca == cb {
			return true
		}
	}
	return false
}

func singleLine(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.Index(s, "\n"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}

// sessionDirStat is one directory's cumulative git diff stat.
type sessionDirStat struct {
	files, adds, dels int
	dirty             bool
	ok                bool
}

// lineCount is one path's added and deleted line counts.
type lineCount struct {
	adds, dels int
}

// sessionDiffCache memoizes per-worktree stats and per-repo shared-checkout
// state for one ListSessionDiffStats call.
type sessionDiffCache struct {
	dirs  map[string]sessionDirStat
	repos map[string]*repoDiffCache
}

// repoDiffCache memoizes the dirty path set and checkpoint tree lookups of a
// shared repository root.
type repoDiffCache struct {
	dirtyLoaded bool
	dirty       map[string]bool
	trees       map[string]string
}

func newSessionDiffCache() *sessionDiffCache {
	return &sessionDiffCache{
		dirs:  make(map[string]sessionDirStat),
		repos: make(map[string]*repoDiffCache),
	}
}

func (c *sessionDiffCache) repo(dir string) *repoDiffCache {
	if r, ok := c.repos[dir]; ok {
		return r
	}
	r := &repoDiffCache{trees: make(map[string]string)}
	c.repos[dir] = r
	return r
}

// ListSessionDiffStats reports git diff stats per session workdir, deduplicating
// git invocations per unique directory.
func ListSessionDiffStats(ctx context.Context, boardID string) ([]SessionDiffStat, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, fmt.Errorf("fabrik: board id is required")
	}
	sessions, err := canvasstore.ListACPSessions(ctx, boardID)
	if err != nil {
		return nil, err
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return nil, err
	}
	repoRoot := boardRepoRoot(ctx, board)
	cache := newSessionDiffCache()
	out := make([]SessionDiffStat, 0, len(sessions))
	for _, sess := range sessions {
		out = append(out, sessionDiffStatFor(ctx, sess, repoRoot, cache))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SessionID < out[j].SessionID })
	if out == nil {
		out = []SessionDiffStat{}
	}
	return out, nil
}

// sessionDiffStatFor reports one session's diff stat: its own worktree's
// working-tree diff for isolated sessions, or only its checkpoint turns' still
// dirty paths for shared-checkout sessions.
func sessionDiffStatFor(
	ctx context.Context,
	sess canvasstore.ACPSession,
	repoRoot string,
	cache *sessionDiffCache,
) SessionDiffStat {
	if strings.TrimSpace(sess.ArchivedAt) != "" {
		return SessionDiffStat{SessionID: sess.ID}
	}
	if dir := strings.TrimSpace(sess.WorktreePath); dir != "" {
		st := cachedSessionDirStat(ctx, dir, cache.dirs)
		if !st.ok {
			return SessionDiffStat{SessionID: sess.ID}
		}
		return SessionDiffStat{
			SessionID: sess.ID, FilesChanged: st.files, Additions: st.adds, Deletions: st.dels, Dirty: st.dirty,
		}
	}
	repoRoot = strings.TrimSpace(repoRoot)
	if repoRoot == "" {
		return SessionDiffStat{SessionID: sess.ID}
	}
	return sharedCheckoutDiffStat(ctx, sess, repoRoot, cache)
}

// sharedCheckoutDiffStat attributes only the changes a session's own completed
// checkpoint turns made to a shared checkout. Pre-existing repo changes that no
// checkpoint touched stay out of the session's stat.
func sharedCheckoutDiffStat(
	ctx context.Context,
	sess canvasstore.ACPSession,
	repoRoot string,
	cache *sessionDiffCache,
) SessionDiffStat {
	zero := SessionDiffStat{SessionID: sess.ID}
	repo := cache.repo(repoRoot)
	dirty := repo.dirtyPaths(ctx, repoRoot)
	if len(dirty) == 0 {
		return zero
	}
	checkpoints, err := canvasstore.ListChatCheckpoints(ctx, sess.ID)
	if err != nil || len(checkpoints) == 0 {
		return zero
	}
	turns := checkpointDiffTurns(ctx, repoRoot, checkpoints, repo)
	if len(turns) == 0 {
		return zero
	}
	type pathStats struct {
		turns                  int
		adds, dels             int
		firstBefore, lastAfter string
	}
	stats := make(map[string]*pathStats)
	for _, turn := range turns {
		for path, counts := range numstatBetween(ctx, repoRoot, turn.before, turn.after, nil) {
			if !dirty[path] {
				continue
			}
			ps := stats[path]
			if ps == nil {
				ps = &pathStats{firstBefore: turn.before}
				stats[path] = ps
			}
			ps.turns++
			ps.adds, ps.dels = counts.adds, counts.dels
			ps.lastAfter = turn.after
		}
	}
	if len(stats) == 0 {
		return zero
	}
	// Paths edited across multiple turns use the net diff over their whole
	// span, so iterative edits are not double-counted.
	type diffSpan struct{ before, after string }
	spans := make(map[diffSpan][]string)
	for path, ps := range stats {
		if ps.turns < 2 {
			continue
		}
		key := diffSpan{ps.firstBefore, ps.lastAfter}
		spans[key] = append(spans[key], path)
	}
	for span, paths := range spans {
		sort.Strings(paths)
		net := numstatBetween(ctx, repoRoot, span.before, span.after, paths)
		for _, path := range paths {
			ps := stats[path]
			if counts, ok := net[path]; ok {
				ps.adds, ps.dels = counts.adds, counts.dels
			} else {
				delete(stats, path)
			}
		}
	}
	if len(stats) == 0 {
		return zero
	}
	adds, dels := 0, 0
	for _, ps := range stats {
		adds += ps.adds
		dels += ps.dels
	}
	return SessionDiffStat{
		SessionID: sess.ID, FilesChanged: len(stats), Additions: adds, Deletions: dels, Dirty: true,
	}
}

// checkpointTurn is one completed checkpoint's non-empty tree-to-tree change.
type checkpointTurn struct {
	before, after string
}

// checkpointDiffTurns resolves the completed checkpoints' tree OIDs and returns
// only turns whose before and after trees differ. Read-only turns are dropped
// before any diff is run.
func checkpointDiffTurns(
	ctx context.Context,
	repoRoot string,
	checkpoints []canvasstore.ChatCheckpoint,
	repo *repoDiffCache,
) []checkpointTurn {
	resolveCheckpointTrees(ctx, repoRoot, checkpoints, repo)
	var turns []checkpointTurn
	for _, cp := range checkpoints {
		before := strings.TrimSpace(cp.BeforeSHA)
		after := strings.TrimSpace(cp.AfterSHA)
		if before == "" || after == "" {
			continue
		}
		beforeTree, okBefore := repo.trees[before]
		afterTree, okAfter := repo.trees[after]
		if !okBefore || !okAfter || beforeTree == "" || afterTree == "" || beforeTree == afterTree {
			continue
		}
		turns = append(turns, checkpointTurn{before: beforeTree, after: afterTree})
	}
	return turns
}

// resolveCheckpointTrees resolves and caches every completed checkpoint's
// before/after commit SHAs to tree OIDs, batching the missing lookups per
// session. Unresolvable SHAs cache as empty and drop only their own turn.
func resolveCheckpointTrees(
	ctx context.Context,
	repoRoot string,
	checkpoints []canvasstore.ChatCheckpoint,
	repo *repoDiffCache,
) {
	for _, cp := range checkpoints {
		before := strings.TrimSpace(cp.BeforeSHA)
		after := strings.TrimSpace(cp.AfterSHA)
		if before == "" || after == "" {
			continue
		}
		for _, sha := range []string{before, after} {
			if _, seen := repo.trees[sha]; seen {
				continue
			}
			out, err := gitRaw(ctx, repoRoot, "rev-parse", "--verify", sha+"^{tree}")
			tree := ""
			if err == nil {
				tree = strings.TrimSpace(out)
			}
			repo.trees[sha] = tree
		}
	}
}

// dirtyPaths loads the currently changed tracked and untracked paths of
// repoRoot, cached once per repo. A missing or non-git directory yields nil.
func (r *repoDiffCache) dirtyPaths(ctx context.Context, repoRoot string) map[string]bool {
	if r.dirtyLoaded {
		return r.dirty
	}
	r.dirtyLoaded = true
	if info, err := os.Stat(repoRoot); err != nil || !info.IsDir() {
		return nil
	}
	if out, err := gitRun(ctx, repoRoot, "rev-parse", "--show-toplevel"); err != nil || strings.TrimSpace(out) == "" {
		return nil
	}
	dirty := make(map[string]bool)
	for path := range numstatHead(ctx, repoRoot) {
		dirty[path] = true
	}
	for _, path := range untrackedPaths(ctx, repoRoot) {
		dirty[path] = true
	}
	if len(dirty) > 0 {
		r.dirty = dirty
	}
	return r.dirty
}

// gitRaw runs git and returns stdout verbatim, without mixing stderr or trimming
// whitespace, so NUL-separated plumbing output stays parseable.
func gitRaw(ctx context.Context, dir string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	//nolint:gosec // git binary with fixed plumbing args; dir comes from session records.
	cmd := exec.CommandContext(cctx, "git", args...)
	//nolint:contextcheck // cmd.Cancel runs after parent ctx cancellation; cleanup requires an uncancelled timeout.
	iexec.ConfigureProcessTree(cmd)
	cmd.Env = iexec.MergeEnv(os.Environ(), []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never"})
	cmd.Dir = dir
	var stdout strings.Builder
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return stdout.String(), nil
}

// numstatHead maps the tracked working-tree changes against HEAD to line counts.
func numstatHead(ctx context.Context, dir string) map[string]lineCount {
	out, err := gitRaw(ctx, dir,
		"--literal-pathspecs", "diff", "--no-ext-diff", "--no-color", "--no-renames",
		"--numstat", "-z", "HEAD")
	if err != nil {
		return nil
	}
	return parseNumstatZ(out)
}

// numstatBetween maps the changes between two commits or trees to line counts,
// optionally limited to paths.
func numstatBetween(ctx context.Context, dir, from, to string, paths []string) map[string]lineCount {
	if from == "" || to == "" {
		return nil
	}
	args := []string{
		"--literal-pathspecs", "diff", "--no-ext-diff", "--no-color", "--no-renames",
		"--numstat", "-z", from, to,
	}
	if len(paths) > 0 {
		args = append(args, "--")
		args = append(args, paths...)
	}
	out, err := gitRaw(ctx, dir, args...)
	if err != nil {
		return nil
	}
	return parseNumstatZ(out)
}

// untrackedPaths lists the untracked paths of dir from NUL-separated porcelain
// output, ignoring the fabrik store.
func untrackedPaths(ctx context.Context, dir string) []string {
	out, err := gitRaw(ctx, dir, "status", "--porcelain", "-z")
	if err != nil {
		return nil
	}
	fields := strings.Split(out, "\x00")
	var paths []string
	for i := 0; i < len(fields); i++ {
		rec := fields[i]
		if len(rec) < 4 {
			continue
		}
		code := rec[:2]
		path := rec[3:]
		if code[0] == 'R' || code[0] == 'C' || code[1] == 'R' || code[1] == 'C' {
			// Rename/copy records carry the source path as the next field.
			i++
		}
		if code != "??" || isFabrikStorePath(path) {
			continue
		}
		paths = append(paths, path)
	}
	return paths
}

// parseNumstatZ maps NUL-separated `git diff --numstat -z` output to per-path
// line counts; binary entries count as zero lines and fabrik paths are dropped.
func parseNumstatZ(raw string) map[string]lineCount {
	out := make(map[string]lineCount)
	fields := strings.Split(raw, "\x00")
	for i := 0; i < len(fields); i++ {
		field := fields[i]
		if field == "" {
			continue
		}
		parts := strings.SplitN(field, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		count := lineCount{
			adds: atoiSafe(strings.TrimSpace(parts[0])),
			dels: atoiSafe(strings.TrimSpace(parts[1])),
		}
		if path := parts[2]; path != "" {
			recordNumstatPath(out, path, count)
			continue
		}
		if i+2 >= len(fields) {
			break
		}
		for _, moved := range fields[i+1 : i+3] {
			if moved != "" {
				recordNumstatPath(out, moved, count)
			}
		}
		i += 2
	}
	return out
}

func recordNumstatPath(out map[string]lineCount, path string, count lineCount) {
	if isFabrikStorePath(path) {
		return
	}
	out[path] = count
}

func isFabrikStorePath(path string) bool {
	return path == ".fabrik" || strings.HasPrefix(path, ".fabrik/")
}

// cachedSessionDirStat returns the diff stat of dir, computing it at most once.
func cachedSessionDirStat(
	ctx context.Context,
	dir string,
	cache map[string]sessionDirStat,
) sessionDirStat {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return sessionDirStat{}
	}
	if st, ok := cache[dir]; ok {
		return st
	}
	st := computeSessionDirStat(ctx, dir)
	cache[dir] = st
	return st
}

// computeSessionDirStat sums the tracked and untracked changes of a worktree.
// A directory that is missing or not the top of a git worktree reports ok=false.
func computeSessionDirStat(ctx context.Context, dir string) sessionDirStat {
	if info, serr := os.Stat(dir); serr != nil || !info.IsDir() {
		return sessionDirStat{}
	}
	if out, gerr := gitRun(ctx, dir, "rev-parse", "--show-toplevel"); gerr != nil || strings.TrimSpace(out) == "" {
		return sessionDirStat{}
	}
	files, adds, dels := 0, 0, 0
	for _, counts := range numstatHead(ctx, dir) {
		files++
		adds += counts.adds
		dels += counts.dels
	}
	files += len(untrackedPaths(ctx, dir))
	return sessionDirStat{files: files, adds: adds, dels: dels, dirty: files > 0, ok: true}
}

func atoiSafe(s string) int {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" {
		return 0
	}
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return n
		}
		n = n*10 + int(r-'0')
	}
	return n
}
