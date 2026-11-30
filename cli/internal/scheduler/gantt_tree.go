package scheduler

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func parseTimeAny(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func formatTimeUTC(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func clampDurationSec(sec int) int {
	if sec < minDurationSampleSec {
		return minDurationSampleSec
	}
	if sec > maxDurationSampleSec {
		return maxDurationSampleSec
	}
	return sec
}

func medianDurationByKind(jobs []canvasstore.QueueJob) (buildSec, verifySec int,
	buildFromMedian, verifyFromMedian bool) {
	var buildSamples, verifySamples []int
	for _, j := range jobs {
		if j.Status != canvasstore.QueueStatusDone || j.StartedAt == nil || j.FinishedAt == nil {
			continue
		}
		st, okS := parseTimeAny(*j.StartedAt)
		en, okE := parseTimeAny(*j.FinishedAt)
		if !okS || !okE {
			continue
		}
		sec := int(en.Sub(st).Seconds())
		if sec <= 0 {
			continue
		}
		sec = clampDurationSec(sec)
		if strings.EqualFold(j.Kind, canvasstore.QueueKindVerify) {
			verifySamples = append(verifySamples, sec)
		} else {
			buildSamples = append(buildSamples, sec)
		}
	}
	median := func(samples []int, fallback int) (int, bool) {
		if len(samples) == 0 {
			return fallback, false
		}
		sort.Ints(samples)
		mid := len(samples) / 2
		if len(samples)%2 == 1 {
			return samples[mid], true
		}
		return (samples[mid-1] + samples[mid]) / 2, true
	}
	bSec, bMed := median(buildSamples, defaultBuildDurationSec)
	vSec, vMed := median(verifySamples, defaultVerifyDurationSec)
	return bSec, vSec, bMed, vMed
}

func isFeatureRootCandidate(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case canvasstore.ThoughtKindRoot, canvasstore.ThoughtKindFeature, canvasstore.ThoughtKindSpec:
		return true
	default:
		return false
	}
}

func thoughtLabel(th canvasstore.Thought) string {
	if strings.TrimSpace(th.Title) != "" {
		return strings.TrimSpace(th.Title)
	}
	return th.ID
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

func buildAvailableRoots(thoughts []canvasstore.Thought, selectedID string) []FeatureRootOption {
	out := make([]FeatureRootOption, 0)
	for _, th := range thoughts {
		if !isFeatureRootCandidate(th.Kind) && th.ID != selectedID {
			continue
		}
		out = append(out, FeatureRootOption{
			ID:         th.ID,
			Kind:       th.Kind,
			Title:      thoughtLabel(th),
			ArchivedAt: th.ArchivedAt,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		archI := strings.TrimSpace(out[i].ArchivedAt) != ""
		archJ := strings.TrimSpace(out[j].ArchivedAt) != ""
		if archI != archJ {
			return !archI
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func pickRootThought(thoughts []canvasstore.Thought, requestedID string) (canvasstore.Thought, bool) {
	req := strings.TrimSpace(requestedID)
	if req != "" {
		for _, th := range thoughts {
			if th.ID == req {
				return th, true
			}
		}
		return canvasstore.Thought{}, false
	}
	for _, kind := range []string{
		canvasstore.ThoughtKindRoot, canvasstore.ThoughtKindFeature, canvasstore.ThoughtKindSpec,
	} {
		for _, th := range thoughts {
			if strings.TrimSpace(th.ArchivedAt) == "" && strings.EqualFold(th.Kind, kind) {
				return th, true
			}
		}
	}
	for _, th := range thoughts {
		if strings.TrimSpace(th.ArchivedAt) == "" {
			return th, true
		}
	}
	if len(thoughts) > 0 {
		return thoughts[0], true
	}
	return canvasstore.Thought{}, false
}

type subtreeTraverseResult struct {
	depth         map[string]int
	parentByID    map[string]string
	attachedExtra map[string]bool
	order         []string
}

func collectFeatureSubtree(thoughts []canvasstore.Thought, edges []canvasstore.Edge,
	rootID string) subtreeTraverseResult {
	byID := map[string]canvasstore.Thought{}
	for _, th := range thoughts {
		byID[th.ID] = th
	}
	adj := map[string][]string{}
	for _, e := range edges {
		switch e.Kind {
		case canvasstore.EdgeKindLeadsTo, canvasstore.EdgeKindImplements,
			canvasstore.EdgeKindBranchOf, canvasstore.EdgeKindBlocks:
			adj[e.FromID] = append(adj[e.FromID], e.ToID)
		}
		if e.Kind == canvasstore.EdgeKindImplements {
			if fromTh, ok := byID[e.FromID]; ok && (isBuildableTaskThought(fromTh) ||
				strings.EqualFold(fromTh.Kind, canvasstore.ThoughtKindBuild)) {
				adj[e.ToID] = append(adj[e.ToID], e.FromID)
			}
		}
	}

	seen := map[string]bool{rootID: true}
	order := []string{rootID}
	depth := map[string]int{rootID: 0}
	parent := map[string]string{}

	for head := 0; head < len(order); head++ {
		cur := order[head]
		for _, next := range adj[cur] {
			if next == "" || seen[next] {
				continue
			}
			if _, ok := byID[next]; !ok {
				continue
			}
			seen[next] = true
			depth[next] = depth[cur] + 1
			parent[next] = cur
			order = append(order, next)
		}
	}

	attached := map[string]bool{}
	for _, e := range edges {
		if e.Kind != canvasstore.EdgeKindRollup && e.Kind != canvasstore.EdgeKindContext {
			continue
		}
		if seen[e.ToID] && !seen[e.FromID] {
			if _, ok := byID[e.FromID]; ok {
				seen[e.FromID] = true
				attached[e.FromID] = true
				depth[e.FromID] = depth[e.ToID] + 1
				parent[e.FromID] = e.ToID
				order = append(order, e.FromID)
			}
		} else if seen[e.FromID] && !seen[e.ToID] {
			if _, ok := byID[e.ToID]; ok {
				seen[e.ToID] = true
				attached[e.ToID] = true
				depth[e.ToID] = depth[e.FromID] + 1
				parent[e.ToID] = e.FromID
				order = append(order, e.ToID)
			}
		}
	}

	return subtreeTraverseResult{
		order:         order,
		depth:         depth,
		parentByID:    parent,
		attachedExtra: attached,
	}
}

func scopeContainsAnyThought(scopeJSON string, thoughtSet map[string]bool) (string, bool) {
	s := strings.TrimSpace(scopeJSON)
	if s == "" || s == "{}" {
		return "", false
	}
	var parsed map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &parsed); err != nil {
		return firstThoughtSubstring(s, thoughtSet)
	}
	if id, ok := matchThoughtIDs(parsed, thoughtSet); ok {
		return id, true
	}
	return firstThoughtSubstring(s, thoughtSet)
}

func matchThoughtIDs(parsed map[string]json.RawMessage, thoughtSet map[string]bool) (string, bool) {
	if rawIDs, ok := parsed["thought_ids"]; ok {
		var ids []string
		if json.Unmarshal(rawIDs, &ids) == nil {
			for _, id := range ids {
				if thoughtSet[id] {
					return id, true
				}
			}
		}
	}
	if rawID, ok := parsed["thought_id"]; ok {
		var id string
		if json.Unmarshal(rawID, &id) == nil && thoughtSet[id] {
			return id, true
		}
	}
	return "", false
}

func firstThoughtSubstring(s string, thoughtSet map[string]bool) (string, bool) {
	for id := range thoughtSet {
		if id != "" && strings.Contains(s, id) {
			return id, true
		}
	}
	return "", false
}

// taskGraph is the dependency graph backing topoSortTasksCycleSafe.
type taskGraph struct {
	taskSet        map[string]canvasstore.Thought
	issueToThought map[string]string
	adj            map[string][]string
	blockerMap     map[string][]string
	inDeg          map[string]int
	seenEdge       map[string]bool
}

func buildTaskGraph(tasks []canvasstore.Thought, edges []canvasstore.Edge, issueDeps []issuestore.Dep) *taskGraph {
	g := &taskGraph{
		taskSet:        make(map[string]canvasstore.Thought, len(tasks)),
		issueToThought: map[string]string{},
		adj:            map[string][]string{},
		blockerMap:     map[string][]string{},
		inDeg:          map[string]int{},
		seenEdge:       map[string]bool{},
	}
	for _, th := range tasks {
		g.taskSet[th.ID] = th
		if iid := derefStr(th.IssueID); iid != "" {
			g.issueToThought[iid] = th.ID
		}
	}
	for id := range g.taskSet {
		g.inDeg[id] = 0
	}
	for _, e := range edges {
		if e.Kind == canvasstore.EdgeKindBlocks {
			g.addEdge(e.FromID, e.ToID)
		}
	}
	for _, d := range issueDeps {
		if d.Kind != "blocks" {
			continue
		}
		blocker, okA := g.issueToThought[strings.TrimSpace(d.BlockerID)]
		blocked, okB := g.issueToThought[strings.TrimSpace(d.BlockedID)]
		if okA && okB {
			g.addEdge(blocker, blocked)
		}
	}
	return g
}

func (g *taskGraph) addEdge(from, to string) {
	if from == "" || to == "" || from == to {
		return
	}
	if _, ok := g.taskSet[from]; !ok {
		return
	}
	if _, ok := g.taskSet[to]; !ok {
		return
	}
	key := from + "->" + to
	if g.seenEdge[key] {
		return
	}
	g.seenEdge[key] = true
	g.adj[from] = append(g.adj[from], to)
	g.blockerMap[to] = append(g.blockerMap[to], from)
	g.inDeg[to]++
}

// pickCycleBreak selects a fallback node when no zero-in-degree task remains.
func (g *taskGraph) pickCycleBreak(done map[string]bool, layout map[string]canvasstore.Position) (string, string) {
	var remaining []string
	for id := range g.taskSet {
		if !done[id] {
			remaining = append(remaining, id)
		}
	}
	sortQueueIDs(remaining, g.taskSet, layout)
	var names []string
	for _, rid := range remaining {
		names = append(names, thoughtLabel(g.taskSet[rid]))
	}
	warn := fmt.Sprintf("Dependency cycle detected among tasks (%s); using fallback creation order.",
		strings.Join(names, ", "))
	return remaining[0], warn
}

func topoSortTasksCycleSafe(
	tasks []canvasstore.Thought,
	edges []canvasstore.Edge,
	issueDeps []issuestore.Dep,
	layout map[string]canvasstore.Position,
) (ordered []canvasstore.Thought, blockerMap map[string][]string, hasCycle bool, cycleWarn string) {
	g := buildTaskGraph(tasks, edges, issueDeps)
	var queue []string
	for id := range g.taskSet {
		if g.inDeg[id] == 0 {
			queue = append(queue, id)
		}
	}
	sortQueueIDs(queue, g.taskSet, layout)

	done := map[string]bool{}
	ordered = make([]canvasstore.Thought, 0, len(g.taskSet))
	for len(ordered) < len(g.taskSet) {
		if len(queue) == 0 {
			hasCycle = true
			pick, warn := g.pickCycleBreak(done, layout)
			if cycleWarn == "" {
				cycleWarn = warn
			}
			queue = append(queue, pick)
		}
		id := queue[0]
		queue = queue[1:]
		if done[id] {
			continue
		}
		done[id] = true
		ordered = append(ordered, g.taskSet[id])
		for _, next := range g.adj[id] {
			g.inDeg[next]--
			if g.inDeg[next] <= 0 && !done[next] {
				queue = append(queue, next)
			}
		}
		sortQueueIDs(queue, g.taskSet, layout)
	}
	return ordered, g.blockerMap, hasCycle, cycleWarn
}
