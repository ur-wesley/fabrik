package canvasapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/trim2"
	"github.com/ur-wesley/fabrik/cli/internal/trimproxy"
)

func hydrateHandle(ctx context.Context, sess canvasstore.ACPSession, handle SessionHandle) SessionHandle {
	handle.ProviderSessionID = strings.TrimSpace(sess.ProviderSessionID)
	handle.HostSessionID = strings.TrimSpace(sess.ID)
	handle.HostBoardID = strings.TrimSpace(sess.BoardID)
	// Wave 4: when a live host registered its minter, every spawned agent
	// process gets FABRIK_HOST_TOKEN (plus session/turn/board ids) so its
	// `fabrik mcp` subprocess can reach the host control plane over hostipc.
	handle.HostToken = mintHostToken(sess.ID, sess.BoardID)
	handle.ThinkingLevel = strings.TrimSpace(sess.ThinkingLevel)
	handle.Agent = strings.TrimSpace(sess.Agent)
	handle.ParentProvider = strings.TrimSpace(sess.Provider)
	handle.ParentAgent = handle.Agent
	handle.AccessMode = strings.TrimSpace(sess.AccessMode)
	if handle.AccessMode == "" {
		if cfg, err := canvasstore.GetCanvasConfig(ctx); err == nil && strings.TrimSpace(cfg.ACP.DefaultAccessMode) != "" {
			handle.AccessMode = cfg.ACP.DefaultAccessMode
		} else {
			handle.AccessMode = canvasstore.AccessModeFull
		}
	}
	// Chat handles also carry the configured cross-provider subagent targets so
	// `fabrik mcp` (env: FABRIK_SUBAGENT_MODELS / FABRIK_FAST_SUBAGENT_MODEL) can
	// route subagent_run to the right provider. Re-reading them on every turn
	// makes global Settings edits and per-thread overrides take effect on the
	// next turn of an already-cached session, instead of only on a fresh one.
	handle = refreshHandleSubagentModels(ctx, handle, sess.ToolsConfigJSON)
	lookupOK := false
	repo := ""
	if board, err := canvasstore.GetBoard(ctx, sess.BoardID); err == nil {
		if proj, err := canvasstore.GetProject(ctx, board.ProjectID); err == nil {
			lookupOK = true
			if proj.RepoPath != nil {
				repo = strings.TrimSpace(*proj.RepoPath)
			}
		}
	}
	handle.ScopeContext = buildScopedContext(ctx, sess.BoardID, scopeList(sess.ScopeJSON))
	if !lookupOK {
		// Fail-open: session tools are not applied on this path, so the
		// Fabrik-MCP-disabled guard would read stale overrides and could
		// strand all delegation by setting the flag. Never block here.
		handle.NativeSubagentsBlocked = false
		return handle
	}
	if repo != "" {
		handle.RepoPath = repo
	} else if dir, derr := homeapi.ScratchDir(); derr == nil {
		handle.RepoPath = dir
		if scope := strings.TrimSpace(handle.ScopeContext); scope != "" {
			handle.ScopeContext = homeapi.Primer() + "\n\n" + scope
		} else {
			handle.ScopeContext = homeapi.Primer()
		}
	}
	// Per-thread worktree isolation (E5, E9): chat turns run inside the
	// session worktree when one is bound and present on disk.
	if wt := strings.TrimSpace(sess.WorktreePath); wt != "" {
		if info, serr := os.Stat(wt); serr == nil && info.IsDir() {
			handle.RepoPath = wt
		}
	}
	handle = applySessionToolsToHandle(ctx, handle, repo, sess.ToolsConfigJSON)
	if cfg, err := canvasstore.GetCanvasConfig(ctx); err == nil && cfg.Compression.OutEnabled {
		directive := trimproxy.CavemanDirective(cfg.Compression.OutMode)
		if scope := strings.TrimSpace(handle.ScopeContext); scope != "" {
			handle.ScopeContext = scope + "\n\n" + directive
		} else {
			handle.ScopeContext = directive
		}
	}
	return withNativeSubagentsBlocked(ctx, sess, handle)
}

// withNativeSubagentsBlocked sets the session's native-subagent block from
// the effective subagent pool (Task 8's single source of truth): a non-empty
// pool routes every delegation through Fabrik MCP subagent_run. It stays off
// when the session disabled the built-in Fabrik MCP, which would otherwise
// strand delegation with no pool route. The pool result is memoized per
// process for 30s so hydrateHandle stays cheap on every chat turn.
func withNativeSubagentsBlocked(ctx context.Context, sess canvasstore.ACPSession, handle SessionHandle) SessionHandle {
	if canvasacp.FabrikMCPDisabled(handle) {
		handle.NativeSubagentsBlocked = false
		return handle
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return handle
	}
	parent := strings.TrimSpace(sess.Provider)
	if parent == "" {
		parent = strings.TrimSpace(handle.ParentProvider)
	}
	handle.NativeSubagentsBlocked = len(cachedEffectiveSubagentPool(ctx, cfg, parent)) > 0
	return handle
}

const maxScopedContextRunes = 4000

const (
	maxScopedBuildRows       = 8
	maxScopedBuildErrorRunes = 160
)

// buildScopedContext formats the scoped thoughts, their immediate canvas
// neighbors (constraints/contexts/parents/children), and rolled-up outcomes
// so ACP agents start with live board grounding.
func buildScopedContext(ctx context.Context, boardID string, scopeIDs []string) string {
	if strings.TrimSpace(boardID) == "" || len(scopeIDs) == 0 {
		return ""
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil || len(thoughts) == 0 {
		return ""
	}
	byID := make(map[string]canvasstore.Thought, len(thoughts))
	for _, t := range thoughts {
		byID[t.ID] = t
	}
	scoped, scopedSet := collectScopedThoughts(byID, scopeIDs)
	if len(scoped) == 0 {
		return ""
	}
	posByID := make(map[string]canvasstore.Position)
	if layout, lerr := canvasstore.ListLayout(ctx, boardID); lerr == nil {
		for _, pos := range layout {
			posByID[pos.ThoughtID] = pos
		}
	}

	var sb strings.Builder
	// Builds come right after the targets: the context is cut at maxScopedContextRunes,
	// and the newest build results matter more than neighbors, subtree detail or outcomes.
	writeScopedTargets(&sb, scoped, posByID)
	boardEdges, eerr := canvasstore.ListEdges(ctx, boardID)
	if eerr != nil {
		log.Printf("canvasapi: read board edges for session context: %v", eerr)
	}
	writeScopedBuilds(ctx, &sb, boardID, thoughts, scopedSet)
	writeScopedSubtreeTasks(&sb, thoughts, boardEdges, scoped)
	writeScopedNeighbors(ctx, &sb, boardID, byID, posByID, scopedSet)
	writeScopedOutcomes(ctx, &sb, boardID, scopedSet)
	if summary, serr := canvasstore.BoardLayoutSummary(ctx, boardID); serr == nil {
		writeBoardLayoutSummary(&sb, summary)
	}

	out := strings.TrimSpace(sb.String())
	if utf8.RuneCountInString(out) > maxScopedContextRunes {
		if st := trimproxy.DefaultManager.Status(); st.InEnabled {
			res := trim2.Compress(out, "scoped board context", trim2.Options{
				Point:           trimproxy.NormalizeInMode(st.InMode),
				AnnotateOmitted: true,
			})
			if !res.Unchanged && res.RemovedLines > 0 && len(res.Output) < len(out) {
				out = strings.TrimSpace(res.Output)
			}
		}
	}
	if utf8.RuneCountInString(out) > maxScopedContextRunes {
		runes := []rune(out)
		return strings.TrimSpace(string(runes[:maxScopedContextRunes])) + "…"
	}
	return out
}

func collectScopedThoughts(
	byID map[string]canvasstore.Thought,
	scopeIDs []string,
) ([]canvasstore.Thought, map[string]bool) {
	scopedSet := make(map[string]bool, len(scopeIDs))
	var scoped []canvasstore.Thought
	for _, id := range scopeIDs {
		clean := strings.TrimSpace(id)
		if clean == "" || scopedSet[clean] {
			continue
		}
		if t, ok := byID[clean]; ok {
			scopedSet[clean] = true
			scoped = append(scoped, t)
		}
	}
	return scoped, scopedSet
}

func writeScopedTargets(sb *strings.Builder, scoped []canvasstore.Thought, posByID map[string]canvasstore.Position) {
	for _, t := range scoped {
		title := strings.TrimSpace(t.Title)
		if title == "" {
			title = t.ID
		}
		fmt.Fprintf(sb, "- Target [%s] %s (%q)", t.Kind, t.ID, title)
		if t.IssueID != nil && strings.TrimSpace(*t.IssueID) != "" {
			fmt.Fprintf(sb, " [issue:%s]", strings.TrimSpace(*t.IssueID))
		}
		if pos, ok := posByID[t.ID]; ok {
			fmt.Fprintf(sb, " @ (%.0f, %.0f)", pos.X, pos.Y)
		}
		sb.WriteByte('\n')
		if body := strings.TrimSpace(t.Body); body != "" {
			fmt.Fprintf(sb, "  Body: %s\n", body)
		}
		if refs := strings.TrimSpace(t.FileRefsJSON); refs != "" && refs != "[]" && refs != "null" {
			fmt.Fprintf(sb, "  File refs: %s\n", refs)
		}
	}
}

// writeScopedSubtreeTasks expands each scoped card via CollectPlanSubtreeIDs so
// build threads see the full task breakdown with acceptance criteria,
// constraints/context bodies and file refs clearly formatted.
func writeScopedSubtreeTasks(
	sb *strings.Builder,
	thoughts []canvasstore.Thought,
	edges []canvasstore.Edge,
	scoped []canvasstore.Thought,
) {
	if len(scoped) == 0 {
		return
	}
	byID := make(map[string]canvasstore.Thought, len(thoughts))
	for _, t := range thoughts {
		byID[t.ID] = t
	}
	seen := map[string]bool{}
	var lines []string
	for _, root := range scoped {
		sub := canvasstore.CollectPlanSubtreeIDs(thoughts, edges, root.ID)
		if len(sub) == 0 {
			sub = []string{root.ID}
		}
		for _, id := range sub {
			if seen[id] {
				continue
			}
			seen[id] = true
			t, ok := byID[id]
			if !ok {
				continue
			}
			title := truncateBriefTitle(t)
			if body := strings.TrimSpace(t.Body); body != "" {
				lines = append(lines, fmt.Sprintf("  - [%s] %s (%s) acceptance: %s", t.Kind, title, t.ID, truncateBriefBody(body)))
			} else {
				lines = append(lines, fmt.Sprintf("  - [%s] %s (%s)", t.Kind, title, t.ID))
			}
			if refs := strings.TrimSpace(t.FileRefsJSON); refs != "" && refs != "[]" && refs != "null" {
				lines = append(lines, fmt.Sprintf("    file_refs: %s", refs))
			}
			if len(lines) >= 40 {
				break
			}
		}
		if len(lines) >= 40 {
			break
		}
	}
	if len(lines) == 0 {
		return
	}
	sb.WriteString("Subtree tasks (acceptance + file refs):\n")
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
}

func truncateBriefTitle(t canvasstore.Thought) string {
	title := strings.TrimSpace(t.Title)
	if title == "" {
		return t.ID
	}
	if utf8.RuneCountInString(title) > 120 {
		return string([]rune(title)[:120])
	}
	return title
}

func truncateBriefBody(body string) string {
	body = strings.TrimSpace(strings.SplitN(strings.TrimSpace(body), "\n", 2)[0])
	if utf8.RuneCountInString(body) > 300 {
		return string([]rune(body)[:300])
	}
	return body
}

func writeScopedNeighbors(
	ctx context.Context,
	sb *strings.Builder,
	boardID string,
	byID map[string]canvasstore.Thought,
	posByID map[string]canvasstore.Position,
	scopedSet map[string]bool,
) {
	edges, err := canvasstore.ListEdges(ctx, boardID)
	if err != nil || len(edges) == 0 {
		return
	}
	var relLines []string
	for _, e := range edges {
		var line string
		if scopedSet[e.FromID] {
			if peer, ok := byID[e.ToID]; ok {
				line = formatNeighborLine(e.FromID, e.Kind, peer, posByID, true)
			}
		} else if scopedSet[e.ToID] {
			if peer, ok := byID[e.FromID]; ok {
				line = formatNeighborLine(e.ToID, e.Kind, peer, posByID, false)
			}
		}
		if line != "" {
			relLines = append(relLines, line)
		}
	}
	if len(relLines) > 0 {
		sb.WriteString("Connected nodes:\n")
		for _, line := range relLines {
			sb.WriteString(line)
			sb.WriteByte('\n')
		}
	}
}

func formatNeighborLine(
	anchorID, edgeKind string,
	peer canvasstore.Thought,
	posByID map[string]canvasstore.Position,
	outgoing bool,
) string {
	coord := ""
	if pos, ok := posByID[peer.ID]; ok {
		coord = fmt.Sprintf(" @ (%.0f, %.0f)", pos.X, pos.Y)
	}
	var line string
	if outgoing {
		line = fmt.Sprintf(
			"  - %s --[%s]--> %s (%s: %q)%s",
			anchorID, edgeKind, peer.ID, peer.Kind, peer.Title, coord,
		)
	} else {
		line = fmt.Sprintf(
			"  - %s (%s: %q)%s --[%s]--> %s",
			peer.ID, peer.Kind, peer.Title, coord, edgeKind, anchorID,
		)
	}
	if isContextualKind(peer.Kind) && strings.TrimSpace(peer.Body) != "" {
		line += fmt.Sprintf(" :: %s", strings.TrimSpace(peer.Body))
	}
	return line
}

// isContextualKind reports whether a thought kind carries body context worth quoting.
func isContextualKind(kind string) bool {
	return kind == canvasstore.ThoughtKindContext || kind == canvasstore.ThoughtKindConstraint
}

func writeBoardLayoutSummary(sb *strings.Builder, summary canvasstore.BoardLayoutBounds) {
	if summary.OccupiedCount == 0 {
		fmt.Fprintf(sb, "Board layout: 0 active cards (~%.0fx%.0f), next free slot (%.0f, %.0f).\n",
			summary.CardWidth, summary.CardHeight, summary.SuggestedNextX, summary.SuggestedNextY)
		return
	}
	fmt.Fprintf(sb,
		"Board layout: %d active cards (~%.0fx%.0f), bounds x=[%.0f..%.0f] y=[%.0f..%.0f], next free slot (%.0f, %.0f).\n",
		summary.OccupiedCount, summary.CardWidth, summary.CardHeight,
		summary.MinX, summary.MaxX, summary.MinY, summary.MaxY,
		summary.SuggestedNextX, summary.SuggestedNextY)
	fmt.Fprintf(sb,
		"Pass parent_id or non-overlapping x/y (spacing >=%.0fx%.0f) when creating cards.\n",
		canvasstore.PlacementStepX, canvasstore.PlacementStepY)
}

func writeScopedOutcomes(
	ctx context.Context,
	sb *strings.Builder,
	boardID string,
	scopedSet map[string]bool,
) {
	outcomes, err := canvasstore.ListOutcomes(ctx, boardID)
	if err != nil || len(outcomes) == 0 {
		return
	}
	var outLines []string
	for _, o := range outcomes {
		tid := ""
		if o.ThoughtID != nil {
			tid = *o.ThoughtID
		}
		targetID := ""
		if o.TargetThoughtID != nil {
			targetID = *o.TargetThoughtID
		}
		if (tid != "" && scopedSet[tid]) || (targetID != "" && scopedSet[targetID]) {
			outLines = append(outLines, fmt.Sprintf("  - [%s] %s", o.Status, strings.TrimSpace(o.Summary)))
		}
	}
	if len(outLines) > 0 {
		sb.WriteString("Outcomes:\n")
		for _, line := range outLines {
			sb.WriteString(line)
			sb.WriteByte('\n')
		}
	}
}

// writeScopedBuilds appends the most recent queue jobs whose thought lies in
// the scoped subtree. Best effort: any load error skips the section.
func writeScopedBuilds(
	ctx context.Context,
	sb *strings.Builder,
	boardID string,
	thoughts []canvasstore.Thought,
	scopedSet map[string]bool,
) {
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil || len(jobs) == 0 {
		return
	}
	edges, err := canvasstore.ListEdges(ctx, boardID)
	if err != nil {
		return
	}
	subtree := make(map[string]bool)
	for id := range scopedSet {
		for _, tid := range canvasstore.CollectPlanSubtreeIDs(thoughts, edges, id) {
			subtree[tid] = true
		}
	}
	sb.WriteString(formatScopedBuilds(jobs, subtree, maxScopedBuildRows))
}

// formatScopedBuilds renders jobs attached to thoughts in subtree, newest
// first, capped at limit rows. Returns "" when no job qualifies.
func formatScopedBuilds(jobs []canvasstore.QueueJob, subtree map[string]bool, limit int) string {
	if limit <= 0 {
		return ""
	}
	var picked []canvasstore.QueueJob
	for _, j := range jobs {
		if j.ThoughtID == nil || !subtree[*j.ThoughtID] {
			continue
		}
		picked = append(picked, j)
	}
	if len(picked) == 0 {
		return ""
	}
	sort.SliceStable(picked, func(a, b int) bool {
		return picked[a].CreatedAt > picked[b].CreatedAt
	})
	if len(picked) > limit {
		picked = picked[:limit]
	}
	var sb strings.Builder
	sb.WriteString("Recent builds for scoped work (newest first):\n")
	for _, j := range picked {
		fmt.Fprintf(&sb, "- [%s] %s %q job=%s run=%s\n",
			j.Status, j.Kind, strings.TrimSpace(j.Title), j.ID, j.RunID)
		if j.Status == canvasstore.QueueStatusFailed {
			if msg := firstLineRunes(j.ErrorText, maxScopedBuildErrorRunes); msg != "" {
				fmt.Fprintf(&sb, "    error: %s\n", msg)
			}
		}
	}
	return sb.String()
}

// firstLineRunes returns the trimmed first line of text, truncated to max runes.
func firstLineRunes(text string, max int) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
	if utf8.RuneCountInString(line) > max {
		return string([]rune(line)[:max])
	}
	return line
}

// scopeList parses a scope JSON array; ""/invalid => nil.
func scopeList(scopeJSON string) []string {
	s := strings.TrimSpace(scopeJSON)
	if s == "" {
		return nil
	}
	var list []string
	if err := json.Unmarshal([]byte(s), &list); err == nil {
		return list
	}
	return nil
}
