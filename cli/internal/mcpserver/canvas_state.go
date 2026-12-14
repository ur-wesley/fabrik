// Command canvas MCP tools for the global thinking-canvas sidecar.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// CanvasThoughtView is one thought with its layout position joined.
type CanvasThoughtView struct {
	ID              string  `json:"id"`
	BoardID         string  `json:"board_id"`
	BranchID        *string `json:"branch_id,omitempty"`
	Kind            string  `json:"kind"`
	Title           string  `json:"title"`
	Body            string  `json:"body"`
	IssueID         *string `json:"issue_id,omitempty"`
	IssueRepo       *string `json:"issue_repo,omitempty"`
	FileRefsJSON    string  `json:"file_refs_json"`
	MetaJSON        string  `json:"meta_json"`
	ArchivedAt      string  `json:"archived_at,omitempty"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
	X               float64 `json:"x"`
	Y               float64 `json:"y"`
	PositionDefault bool    `json:"position_default"`
}

// CanvasQueueSummary is a compact active queue-job row in canvas_state.
type CanvasQueueSummary struct {
	ID             string `json:"id"`
	ThoughtID      string `json:"thought_id,omitempty"`
	IssueID        string `json:"issue_id,omitempty"`
	Status         string `json:"status"`
	Kind           string `json:"kind"`
	Agent          string `json:"agent,omitempty"`
	AgentProfileID string `json:"agent_profile_id,omitempty"`
	SquadID        string `json:"squad_id,omitempty"`
	RunID          string `json:"run_id,omitempty"`
}

// CanvasStateOut is the canvas_state shape (spec 8.2).
type CanvasStateOut struct {
	Decisions     map[string]canvasstore.DecisionRecord `json:"decisions"`
	Board         canvasstore.Board                     `json:"board"`
	Project       canvasstore.Project                   `json:"project"`
	Branches      []canvasstore.Branch                  `json:"branches"`
	Thoughts      []CanvasThoughtView                   `json:"thoughts"`
	Edges         []canvasstore.Edge                    `json:"edges"`
	ACPSessions   []canvasstore.ACPSession              `json:"acp_sessions"`
	ActiveJobs    []CanvasQueueSummary                  `json:"active_jobs,omitempty"`
	Notes         []string                              `json:"notes,omitempty"`
	LayoutSummary canvasstore.BoardLayoutBounds         `json:"layout_summary"`
	TotalThoughts int                                   `json:"total_thoughts"`
	Truncated     bool                                  `json:"truncated,omitempty"`
}

type canvasStateIn struct {
	BoardID  string   `json:"board_id"`
	FocusIDs []string `json:"focus_ids,omitempty"` // only these cards and their neighborhood
	// Depth hops from focus_ids over edges in both directions; default 2, max 5.
	Depth           int  `json:"depth,omitempty"`
	IncludeArchived bool `json:"include_archived,omitempty"` // archived cards are left out by default
	Full            bool `json:"full,omitempty"`             // skip the size budget (may exceed agent limits)
}

const (
	maxCanvasStateChars     = 60000
	maxCanvasActiveJobs     = 20
	canvasStateDefaultDepth = 2
	canvasStateMaxDepth     = 5
	canvasStateFinalNote    = "board too large for one snapshot: call canvas_state with focus_ids " +
		"(e.g. a feature card id) and depth for full detail"
)

// activeCanvasJobs filters queue jobs to queued/running and maps them to the
// compact summary kept in canvas_state, capped at maxCanvasActiveJobs.
func activeCanvasJobs(jobs []canvasstore.QueueJob) []CanvasQueueSummary {
	out := make([]CanvasQueueSummary, 0, min(len(jobs), maxCanvasActiveJobs))
	for _, j := range jobs {
		if j.Status != canvasstore.QueueStatusQueued && j.Status != canvasstore.QueueStatusRunning {
			continue
		}
		if len(out) >= maxCanvasActiveJobs {
			break
		}
		s := CanvasQueueSummary{
			ID: j.ID, Status: j.Status, Kind: j.Kind, Agent: j.Agent,
			AgentProfileID: j.AgentProfileID, SquadID: j.SquadID, RunID: j.RunID,
		}
		if j.ThoughtID != nil {
			s.ThoughtID = strings.TrimSpace(*j.ThoughtID)
		}
		if j.IssueID != nil {
			s.IssueID = strings.TrimSpace(*j.IssueID)
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CanvasState loads the full board snapshot (read-only).
func CanvasState(ctx context.Context, boardID string) (CanvasStateOut, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return CanvasStateOut{}, fmt.Errorf("fabrik: board id is required")
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	project, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	branches, err := canvasstore.ListBranches(ctx, boardID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	layout, err := canvasstore.ListLayout(ctx, boardID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	edges, err := canvasstore.ListEdges(ctx, boardID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	sessions, err := canvasstore.ListACPSessions(ctx, boardID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	queueJobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	posByThought := map[string]canvasstore.Position{}
	for _, p := range layout {
		posByThought[p.ThoughtID] = p
	}
	views := make([]CanvasThoughtView, 0, len(thoughts))
	decisions := map[string]canvasstore.DecisionRecord{}
	for _, th := range thoughts {
		v := CanvasThoughtView{
			ID: th.ID, BoardID: th.BoardID, BranchID: th.BranchID,
			Kind: th.Kind, Title: th.Title, Body: th.Body,
			IssueID: th.IssueID, IssueRepo: th.IssueRepo,
			FileRefsJSON: th.FileRefsJSON, MetaJSON: th.MetaJSON,
			ArchivedAt: th.ArchivedAt,
			CreatedAt:  th.CreatedAt, UpdatedAt: th.UpdatedAt,
			PositionDefault: true,
		}
		if p, ok := posByThought[th.ID]; ok {
			v.X, v.Y = p.X, p.Y
			v.PositionDefault = false
		}
		views = append(views, v)
		if rec, derr := canvasstore.GetDecision(ctx, th.ID); derr == nil {
			decisions[th.ID] = rec
		}
	}
	if branches == nil {
		branches = []canvasstore.Branch{}
	}
	if edges == nil {
		edges = []canvasstore.Edge{}
	}
	if sessions == nil {
		sessions = []canvasstore.ACPSession{}
	}
	summary, err := canvasstore.BoardLayoutSummary(ctx, boardID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	return CanvasStateOut{
		Project: project, Board: board, Branches: branches,
		Thoughts: views, Edges: edges, Decisions: decisions, ACPSessions: sessions,
		ActiveJobs:    activeCanvasJobs(queueJobs),
		LayoutSummary: summary, TotalThoughts: len(thoughts),
	}, nil
}

// CanvasStateView is the agent-facing snapshot: archived cards are dropped
// unless requested, focus_ids narrow to a neighborhood, and the result is
// trimmed to maxCanvasStateChars unless Full is set.
func CanvasStateView(ctx context.Context, in canvasStateIn) (CanvasStateOut, error) {
	out, err := CanvasState(ctx, in.BoardID)
	if err != nil {
		return CanvasStateOut{}, err
	}
	boardID := strings.TrimSpace(in.BoardID)

	// Existence is checked against the whole board, so an archived focus id is
	// not reported as unknown.
	focus := cleanCanvasIDs(in.FocusIDs)
	var archivedFocus []string
	if len(focus) > 0 {
		all := map[string]bool{}
		archived := map[string]bool{}
		for _, v := range out.Thoughts {
			all[v.ID] = true
			if v.ArchivedAt != "" {
				archived[v.ID] = true
			}
		}
		if !anyPresent(focus, all) {
			return CanvasStateOut{}, fmt.Errorf("fabrik: none of focus_ids found on board %s", boardID)
		}
		for _, id := range focus {
			if archived[id] && !in.IncludeArchived {
				archivedFocus = append(archivedFocus, id)
			}
		}
	}

	if !in.IncludeArchived {
		keep := map[string]bool{}
		for _, v := range out.Thoughts {
			if v.ArchivedAt == "" {
				keep[v.ID] = true
			}
		}
		// An explicitly requested archived focus card stays visible, with a note.
		for _, id := range archivedFocus {
			keep[id] = true
		}
		out = restrictCanvasState(out, keep)
	}

	if len(focus) > 0 {
		depth := in.Depth
		if depth <= 0 {
			depth = canvasStateDefaultDepth
		}
		if depth > canvasStateMaxDepth {
			depth = canvasStateMaxDepth
		}
		out = focusCanvasState(out, focus, depth)
	}
	for _, id := range archivedFocus {
		out.Notes = append(out.Notes, fmt.Sprintf("focus card %s is archived", id))
	}

	if !in.Full {
		applyCanvasStateBudget(&out)
	}
	return out, nil
}

// cleanCanvasIDs trims ids and drops empty entries.
func cleanCanvasIDs(ids []string) []string {
	var res []string
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			res = append(res, id)
		}
	}
	return res
}

func anyPresent(ids []string, set map[string]bool) bool {
	for _, id := range ids {
		if set[id] {
			return true
		}
	}
	return false
}

// focusCanvasState keeps the cards within depth hops of the focus ids, walking
// edges in both directions.
func focusCanvasState(in CanvasStateOut, focus []string, depth int) CanvasStateOut {
	present := map[string]bool{}
	for _, v := range in.Thoughts {
		present[v.ID] = true
	}
	adj := map[string][]string{}
	for _, e := range in.Edges {
		adj[e.FromID] = append(adj[e.FromID], e.ToID)
		adj[e.ToID] = append(adj[e.ToID], e.FromID)
	}
	visited := map[string]bool{}
	var frontier []string
	for _, id := range focus {
		if present[id] && !visited[id] {
			visited[id] = true
			frontier = append(frontier, id)
		}
	}
	for hop := 0; hop < depth && len(frontier) > 0; hop++ {
		var next []string
		for _, id := range frontier {
			for _, n := range adj[id] {
				if present[n] && !visited[n] {
					visited[n] = true
					next = append(next, n)
				}
			}
		}
		frontier = next
	}
	return restrictCanvasState(in, visited)
}

// restrictCanvasState returns a copy of in limited to the thoughts in keep,
// the edges between them, and their decisions. Thought order is preserved.
func restrictCanvasState(in CanvasStateOut, keep map[string]bool) CanvasStateOut {
	out := in
	thoughts := make([]CanvasThoughtView, 0, len(in.Thoughts))
	for _, v := range in.Thoughts {
		if keep[v.ID] {
			thoughts = append(thoughts, v)
		}
	}
	out.Thoughts = thoughts
	edges := make([]canvasstore.Edge, 0, len(in.Edges))
	for _, e := range in.Edges {
		if keep[e.FromID] && keep[e.ToID] {
			edges = append(edges, e)
		}
	}
	out.Edges = edges
	decisions := make(map[string]canvasstore.DecisionRecord, len(in.Decisions))
	for id, d := range in.Decisions {
		if keep[id] {
			decisions[id] = d
		}
	}
	out.Decisions = decisions
	return out
}

// sizeWithNote measures the marshaled snapshot as it will be returned, including
// the final note when the snapshot is truncated.
func sizeWithNote(out CanvasStateOut) int {
	if out.Truncated {
		out.Notes = append(append([]string(nil), out.Notes...), canvasStateFinalNote)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return maxCanvasStateChars + 1
	}
	return len(b)
}

// applyCanvasStateBudget reduces out, step by step, until it fits the budget.
func applyCanvasStateBudget(out *CanvasStateOut) {
	if sizeWithNote(*out) <= maxCanvasStateChars {
		return
	}
	note := func(s string) {
		out.Truncated = true
		out.Notes = append(out.Notes, s)
	}
	steps := []func(){
		func() {
			trimCanvasBodies(out, 400)
			for i := range out.Thoughts {
				out.Thoughts[i].MetaJSON = ""
			}
			note("bodies trimmed to 400 chars; meta omitted")
		},
		func() {
			out.ACPSessions = []canvasstore.ACPSession{}
			note("acp_sessions omitted")
		},
		func() {
			trimCanvasBodies(out, 120)
			for i := range out.Thoughts {
				out.Thoughts[i].FileRefsJSON = ""
			}
			note("bodies trimmed to 120 chars; file refs omitted")
		},
		func() {
			for i := range out.Thoughts {
				out.Thoughts[i].Body = ""
			}
			out.Decisions = map[string]canvasstore.DecisionRecord{}
			note("bodies and decisions omitted")
		},
		func() {
			out.ActiveJobs = nil
			note("active_jobs omitted")
		},
	}
	for i := 0; i < len(steps) && sizeWithNote(*out) > maxCanvasStateChars; i++ {
		steps[i]()
	}
	// Branches run before the thought shrink: shrink measures against whatever
	// branches remain, so trimming them first keeps thoughts on branch-heavy boards.
	if sizeWithNote(*out) > maxCanvasStateChars {
		trimCanvasBranches(out)
	}
	if sizeWithNote(*out) > maxCanvasStateChars {
		shrinkCanvasStateThoughts(out)
	}
	if out.Truncated {
		out.Notes = append(out.Notes, canvasStateFinalNote)
	}
}

const (
	canvasBranchTextRunes = 200
	canvasBranchKeep      = 50
)

// trimCanvasBranches is the budget fallback for boards whose branches alone are
// too large. It cuts branch text, then keeps the 50 most recently updated
// branches, and as a last resort omits branches and ACP sessions.
func trimCanvasBranches(out *CanvasStateOut) {
	note := func(s string) {
		out.Truncated = true
		out.Notes = append(out.Notes, s)
	}
	for i := range out.Branches {
		out.Branches[i].Name = truncateCanvasRunes(out.Branches[i].Name, canvasBranchTextRunes)
		out.Branches[i].CommitRationale = truncateCanvasRunes(out.Branches[i].CommitRationale, canvasBranchTextRunes)
	}
	note("branches trimmed")
	if sizeWithNote(*out) > maxCanvasStateChars && len(out.Branches) > canvasBranchKeep {
		sorted := append([]canvasstore.Branch(nil), out.Branches...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].UpdatedAt > sorted[j].UpdatedAt })
		keep := map[string]bool{}
		for _, b := range sorted[:canvasBranchKeep] {
			keep[b.ID] = true
		}
		kept := make([]canvasstore.Branch, 0, canvasBranchKeep)
		for _, b := range out.Branches {
			if keep[b.ID] {
				kept = append(kept, b)
			}
		}
		out.Branches = kept
	}
	if sizeWithNote(*out) > maxCanvasStateChars {
		out.Branches = []canvasstore.Branch{}
		out.ACPSessions = []canvasstore.ACPSession{}
		note("branches omitted")
	}
}

func truncateCanvasRunes(s string, max int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

// trimCanvasBodies cuts every thought body to max runes, marking cuts with an ellipsis.
func trimCanvasBodies(out *CanvasStateOut, max int) {
	for i := range out.Thoughts {
		r := []rune(out.Thoughts[i].Body)
		if len(r) > max {
			out.Thoughts[i].Body = string(r[:max]) + "…"
		}
	}
}

// shrinkCanvasStateThoughts keeps the most recently updated thoughts that fit,
// found by binary search over the update-ordered list.
func shrinkCanvasStateThoughts(out *CanvasStateOut) {
	sorted := append([]CanvasThoughtView(nil), out.Thoughts...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].UpdatedAt > sorted[j].UpdatedAt })
	keepTop := func(n int) map[string]bool {
		keep := make(map[string]bool, n)
		for _, v := range sorted[:n] {
			keep[v.ID] = true
		}
		return keep
	}
	fits := func(n int) bool {
		c := restrictCanvasState(*out, keepTop(n))
		c.Truncated = true
		c.Notes = append(append([]string(nil), out.Notes...),
			fmt.Sprintf("showing %d of %d cards (most recently updated)", n, out.TotalThoughts))
		return sizeWithNote(c) <= maxCanvasStateChars
	}
	lo, hi := 0, len(sorted)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	*out = restrictCanvasState(*out, keepTop(lo))
	out.Truncated = true
	out.Notes = append(out.Notes, fmt.Sprintf("showing %d of %d cards (most recently updated)", lo, out.TotalThoughts))
}

func handleCanvasState(ctx context.Context, _ *mcp.CallToolRequest,
	in canvasStateIn) (*mcp.CallToolResult, CanvasStateOut, error) {
	out, err := CanvasStateView(ctx, in)
	if err != nil {
		return nil, CanvasStateOut{}, err
	}
	return nil, out, nil
}

func mustJSON(v map[string]any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func patchStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

func patchFloat(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch n := v.(type) {
			case float64:
				return n, true
			case int:
				return float64(n), true
			case json.Number:
				if f, err := n.Float64(); err == nil {
					return f, true
				}
			}
		}
	}
	return 0, false
}

func jsonValueString(v any, def string) (string, error) {
	if v == nil {
		return def, nil
	}
	if s, ok := v.(string); ok {
		if strings.TrimSpace(s) == "" {
			return def, nil
		}
		if !json.Valid([]byte(s)) {
			return "", fmt.Errorf("fabrik: invalid JSON document")
		}
		return s, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("fabrik: invalid JSON document: %w", err)
	}
	return string(b), nil
}

func firstPresent(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return nil
}
