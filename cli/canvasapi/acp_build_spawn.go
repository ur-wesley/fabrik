package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// SpawnBuildChatInput carries create-time fields for an inline build/verify thread.
type SpawnBuildChatInput struct {
	BoardID         string   `json:"board_id"`
	ScopeThoughtIDs []string `json:"scope_thought_ids,omitempty"`
	ParentSessionID string   `json:"parent_session_id,omitempty"`
	Title           string   `json:"title,omitempty"`
	Prompt          string   `json:"prompt,omitempty"`
	PlanMarkdown    string   `json:"plan_markdown,omitempty"`
	Provider        string   `json:"provider,omitempty"`
	Model           string   `json:"model,omitempty"`
	ThinkingLevel   string   `json:"thinking_level,omitempty"`
	AccessMode      string   `json:"access_mode,omitempty"`
	Isolation       string   `json:"isolation,omitempty"`
	AutoStart       bool     `json:"auto_start,omitempty"`
	ThreadKind      string   `json:"thread_kind,omitempty"`
}

// SpawnBuildChatResult is the spawned session plus its initial brief.
type SpawnBuildChatResult struct {
	Session         ACPSession `json:"session"`
	WorktreeCreated bool       `json:"worktree_created"`
	InitialPrompt   string     `json:"initial_prompt"`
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
	// Resolve repo root (may be empty for Home boards).
	repoRoot := ""
	if strings.TrimSpace(board.ProjectID) != "" {
		if proj, perr := canvasstore.GetProject(ctx, board.ProjectID); perr == nil && proj.RepoPath != nil {
			repoRoot = strings.TrimSpace(*proj.RepoPath)
		}
	}
	threadKind := normalizeBuildThreadKind(in.ThreadKind)
	if threadKind != "build" && threadKind != "verify" {
		return SpawnBuildChatResult{}, fmt.Errorf("fabrik: invalid thread_kind %q (want build|verify)", in.ThreadKind)
	}
	isolation := normalizeBuildIsolation(in.Isolation)
	if isolation != "auto" && isolation != "local" && isolation != "worktree" {
		return SpawnBuildChatResult{}, fmt.Errorf("fabrik: invalid isolation %q (want auto|local|worktree)", in.Isolation)
	}

	provider, model, err := resolveBuildProviderModel(ctx, in.Provider, in.Model)
	if err != nil {
		return SpawnBuildChatResult{}, err
	}
	thinkingLevel := strings.TrimSpace(in.ThinkingLevel)
	if thinkingLevel != "" {
		if _, err := canvasstore.NormalizeOptionalThinkingLevel(thinkingLevel); err != nil {
			return SpawnBuildChatResult{}, err
		}
	}
	accessMode := strings.TrimSpace(in.AccessMode)
	if accessMode != "" {
		if _, err := canvasstore.NormalizeOptionalAccessMode(accessMode); err != nil {
			return SpawnBuildChatResult{}, err
		}
	}

	thoughts, _ := canvasstore.ListThoughts(ctx, boardID)
	edges, _ := canvasstore.ListEdges(ctx, boardID)
	outcomes, _ := canvasstore.ListOutcomes(ctx, boardID)
	scopedIDs := dedupeIDs(in.ScopeThoughtIDs)
	subtreeIDs := expandBuildSubtree(thoughts, edges, scopedIDs)
	initialPrompt := buildBuildBrief(threadKind, thoughts, edges, outcomes, scopedIDs, subtreeIDs, strings.TrimSpace(in.PlanMarkdown), strings.TrimSpace(in.Prompt))
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = defaultBuildTitle(threadKind, thoughts, scopedIDs, strings.TrimSpace(in.PlanMarkdown))
	}
	scopeJSON := buildScopeJSON(subtreeIDs, scopedIDs)
	agent := canvasstore.CanvasAgentBuild
	if threadKind == "verify" {
		agent = canvasstore.CanvasAgentGeneral
	}
	buildStatus := ""
	if in.AutoStart {
		buildStatus = "running"
	}
	sess, err := canvasstore.CreateACPSessionWithOptions(ctx, boardID, provider, model, scopeJSON,
		canvasstore.CreateACPSessionOptions{
			Agent: agent, ThinkingLevel: thinkingLevel, AccessMode: accessMode,
			ThreadKind: threadKind, ParentSessionID: strings.TrimSpace(in.ParentSessionID), BuildStatus: buildStatus,
		})
	if err != nil {
		return SpawnBuildChatResult{}, err
	}
	if strings.TrimSpace(title) != "" {
		if renamed, rerr := canvasstore.RenameACPSession(ctx, sess.ID, title); rerr == nil {
			sess = renamed
		}
	}
	worktreeCreated := false
	switch isolation {
	case "local":
		// No worktree.
	case "worktree":
		if repoRoot == "" {
			_ = canvasstore.DeleteACPSession(ctx, sess.ID)
			return SpawnBuildChatResult{}, fmt.Errorf("fabrik: Link a repository to this project first")
		}
		info, werr := CreateThreadWorktree(ctx, boardID, sess.ID, buildBranchSlug(title, sess.ID))
		if werr != nil {
			_ = canvasstore.DeleteACPSession(ctx, sess.ID)
			return SpawnBuildChatResult{}, werr
		}
		_ = info
		if updated, gerr := canvasstore.GetACPSession(ctx, sess.ID); gerr == nil {
			sess = updated
		}
		worktreeCreated = true
	case "auto":
		if shouldAutoIsolate(ctx, boardID, sess.ID, repoRoot) {
			if info, werr := CreateThreadWorktree(ctx, boardID, sess.ID, buildBranchSlug(title, sess.ID)); werr == nil {
				_ = info
				if updated, gerr := canvasstore.GetACPSession(ctx, sess.ID); gerr == nil {
					sess = updated
				}
				worktreeCreated = true
			}
			// Auto mode never fails the spawn when worktree creation is
			// impossible: stay local cleanly.
		}
	}
	return SpawnBuildChatResult{Session: sess, WorktreeCreated: worktreeCreated, InitialPrompt: initialPrompt}, nil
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
	pNorm, err := canvasacp.NormalizeProvider(provider)
	if err != nil {
		return "", "", err
	}
	provider = string(pNorm)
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
	maxBuildBriefRunes      = 6000
	maxBuildTasks           = 20
	maxBuildBodyRunes       = 500
	maxBuildFileRefs        = 10
	maxBuildOutcomes        = 10
	maxBuildConstraints     = 10
	maxBuildPlanRunes       = 1500
	maxBuildPromptRunes     = 1500
)

func buildBuildBrief(kind string, thoughts []canvasstore.Thought, edges []canvasstore.Edge, outcomes []canvasstore.Outcome, scopedIDs, subtreeIDs []string, planMarkdown, promptOverride string) string {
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
	sb.WriteString("Build Brief — implement the scoped canvas work below. Keep the diff minimal and run the repo's tests/lint/build gates before finishing.\n")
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
	sb.WriteString("\nRules: stdlib first, smallest diff that meets acceptance, never delete/skip tests, report Done/Next when finished.\n")
	out := strings.TrimSpace(sb.String())
	if utf8.RuneCountInString(out) > maxBuildBriefRunes {
		runes := []rune(out)
		return strings.TrimSpace(string(runes[:maxBuildBriefRunes])) + "…"
	}
	return out
}

func buildVerifyBrief(thoughts []canvasstore.Thought, scopedIDs, subtreeIDs []string, planMarkdown, promptOverride string) string {
	byID := make(map[string]canvasstore.Thought, len(thoughts))
	for _, t := range thoughts {
		byID[t.ID] = t
	}
	ids := subtreeIDs
	if len(ids) == 0 {
		ids = scopedIDs
	}
	var sb strings.Builder
	sb.WriteString("Verify Brief — confirm the scoped work is green. Run tests, lint and build gates, report findings, fix only what the brief covers.\n")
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
	sb.WriteString("\nGates: run the repo test, lint and build commands from AGENTS.md. Report pass/fail per gate with evidence.\n")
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

func writeBuildConstraints(sb *strings.Builder, byID map[string]canvasstore.Thought, edges []canvasstore.Edge, scopedIDs []string) {
	if len(scopedIDs) == 0 {
		return
	}
	scopedSet := map[string]bool{}
	for _, id := range scopedIDs {
		scopedSet[id] = true
	}
	var lines []string
	for _, e := range edges {
		if e.Kind != canvasstore.EdgeKindContext && e.Kind != "relates" {
			// Keep constraint + context neighbors; relates is low-signal for builds.
			if e.Kind != canvasstore.ThoughtKindConstraint && e.Kind != canvasstore.ThoughtKindContext {
				continue
			}
		}
		var peer canvasstore.Thought
		var ok bool
		if scopedSet[e.FromID] {
			peer, ok = byID[e.ToID]
		} else if scopedSet[e.ToID] {
			peer, ok = byID[e.FromID]
		} else {
			continue
		}
		if !ok {
			continue
		}
		if peer.Kind != canvasstore.ThoughtKindConstraint && peer.Kind != canvasstore.ThoughtKindContext {
			continue
		}
		title := strings.TrimSpace(peer.Title)
		if title == "" {
			title = peer.ID
		}
		line := fmt.Sprintf("- [%s] %s", peer.Kind, truncateRunes(title, 120))
		if body := strings.TrimSpace(peer.Body); body != "" {
			line += ": " + truncateRunes(singleLine(body), 200)
		}
		lines = append(lines, line)
		if len(lines) >= maxBuildConstraints {
			break
		}
	}
	// Also surface constraint/context cards that are themselves in scope.
	for _, id := range scopedIDs {
		if t, ok := byID[id]; ok && (t.Kind == canvasstore.ThoughtKindConstraint || t.Kind == canvasstore.ThoughtKindContext) {
			dup := false
			for _, l := range lines {
				if strings.Contains(l, t.ID) {
					dup = true
					break
				}
			}
			if !dup && len(lines) < maxBuildConstraints {
				title := strings.TrimSpace(t.Title)
				if title == "" {
					title = t.ID
				}
				lines = append(lines, fmt.Sprintf("- [%s] %s", t.Kind, truncateRunes(title, 120)))
			}
		}
	}
	if len(lines) == 0 {
		return
	}
	sb.WriteString("\nConstraints & context:\n")
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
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
			lines = append(lines, fmt.Sprintf("  - [%s] %s", strings.TrimSpace(o.Status), truncateRunes(singleLine(strings.TrimSpace(o.Summary)), 200)))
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
	return prefix + "scoped work"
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
			sRepo, rerr := boardRepoPath(sBoard)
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
	repoRoot := ""
	if strings.TrimSpace(board.ProjectID) != "" {
		if proj, perr := canvasstore.GetProject(ctx, board.ProjectID); perr == nil && proj.RepoPath != nil {
			repoRoot = strings.TrimSpace(*proj.RepoPath)
		}
	}
	type dirStat struct {
		files, adds, dels int
		dirty              bool
		ok                 bool
	}
	cache := map[string]dirStat{}
	statFor := func(dir string) dirStat {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return dirStat{}
		}
		if st, ok := cache[dir]; ok {
			return st
		}
		st := dirStat{}
		if info, serr := os.Stat(dir); serr != nil || !info.IsDir() {
			cache[dir] = st
			return st
		}
		if out, gerr := gitRun(ctx, dir, "rev-parse", "--show-toplevel"); gerr != nil || strings.TrimSpace(out) == "" {
			cache[dir] = st
			return st
		}
		files, adds, dels := 0, 0, 0
		if out, gerr := gitRun(ctx, dir, "diff", "--numstat", "HEAD"); gerr == nil {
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
		}
		untracked := 0
		if out, gerr := gitRun(ctx, dir, "status", "--porcelain"); gerr == nil {
			for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				if strings.HasPrefix(line, "??") {
					path := strings.TrimSpace(line[2:])
					path = strings.Trim(path, `"`)
					if path == ".fabrik" || strings.HasPrefix(path, ".fabrik/") {
						continue
					}
					untracked++
				}
			}
		}
		files += untracked
		st = dirStat{files: files, adds: adds, dels: dels, dirty: files > 0, ok: true}
		cache[dir] = st
		return st
	}
	out := make([]SessionDiffStat, 0, len(sessions))
	for _, sess := range sessions {
		if strings.TrimSpace(sess.ArchivedAt) != "" {
			continue
		}
		dir := strings.TrimSpace(sess.WorktreePath)
		if dir == "" {
			dir = repoRoot
		}
		if dir == "" {
			out = append(out, SessionDiffStat{SessionID: sess.ID})
			continue
		}
		// Only report non-zero stats for sessions with their own worktree or
		// build/verify threads; other local-checkout sessions share the stat.
		st := statFor(dir)
		if !st.ok {
			out = append(out, SessionDiffStat{SessionID: sess.ID})
			continue
		}
		out = append(out, SessionDiffStat{
			SessionID: sess.ID, FilesChanged: st.files, Additions: st.adds, Deletions: st.dels, Dirty: st.dirty,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SessionID < out[j].SessionID })
	if out == nil {
		out = []SessionDiffStat{}
	}
	return out, nil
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
