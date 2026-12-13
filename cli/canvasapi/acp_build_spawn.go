package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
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
	cache := map[string]sessionDirStat{}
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

// sessionDiffStatFor reports one session's diff stat, reusing the cached stat of
// its directory. Archived sessions and directories without a repo report zeroes.
func sessionDiffStatFor(
	ctx context.Context,
	sess canvasstore.ACPSession,
	repoRoot string,
	cache map[string]sessionDirStat,
) SessionDiffStat {
	if strings.TrimSpace(sess.ArchivedAt) != "" {
		return SessionDiffStat{SessionID: sess.ID}
	}
	dir := strings.TrimSpace(sess.WorktreePath)
	if dir == "" {
		dir = repoRoot
	}
	if dir == "" {
		return SessionDiffStat{SessionID: sess.ID}
	}
	// Only report non-zero stats for sessions with their own worktree or
	// build/verify threads; other local-checkout sessions share the stat.
	st := cachedSessionDirStat(ctx, dir, cache)
	if !st.ok {
		return SessionDiffStat{SessionID: sess.ID}
	}
	return SessionDiffStat{
		SessionID: sess.ID, FilesChanged: st.files, Additions: st.adds, Deletions: st.dels, Dirty: st.dirty,
	}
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
	files, adds, dels := numstatTotals(ctx, dir)
	files += untrackedSessionFiles(ctx, dir)
	return sessionDirStat{files: files, adds: adds, dels: dels, dirty: files > 0, ok: true}
}

// numstatTotals sums the tracked line changes of a worktree.
func numstatTotals(ctx context.Context, dir string) (files, adds, dels int) {
	out, gerr := gitRun(ctx, dir, "diff", "--numstat", "HEAD")
	if gerr != nil {
		return 0, 0, 0
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}
		files++
		adds += atoiSafe(parts[0])
		dels += atoiSafe(parts[1])
	}
	return files, adds, dels
}

// untrackedSessionFiles counts the untracked paths of a worktree, ignoring the
// fabrik store, whose churn is not part of the session's work.
func untrackedSessionFiles(ctx context.Context, dir string) int {
	out, gerr := gitRun(ctx, dir, "status", "--porcelain")
	if gerr != nil {
		return 0
	}
	untracked := 0
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "??") {
			continue
		}
		path := strings.Trim(strings.TrimSpace(line[2:]), `"`)
		if path == ".fabrik" || strings.HasPrefix(path, ".fabrik/") {
			continue
		}
		untracked++
	}
	return untracked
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
