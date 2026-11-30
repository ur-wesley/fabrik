package canvaslink

import (
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

const maxAutoLinksPerThought = 2

type disjointSet struct {
	parent map[string]string
}

func newDisjointSet(profiles []thoughtProfile) *disjointSet {
	parent := make(map[string]string, len(profiles))
	for _, p := range profiles {
		parent[p.thought.ID] = p.thought.ID
	}
	return &disjointSet{parent: parent}
}

func (d *disjointSet) find(x string) string {
	p, ok := d.parent[x]
	if !ok {
		d.parent[x] = x
		return x
	}
	if p != x {
		d.parent[x] = d.find(p)
	}
	return d.parent[x]
}

func (d *disjointSet) union(a, b string) {
	ra, rb := d.find(a), d.find(b)
	if ra != rb {
		d.parent[rb] = ra
	}
}

func kindBridgeRank(kind string) int {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case canvasstore.ThoughtKindRoot:
		return 0
	case canvasstore.ThoughtKindIdea, canvasstore.ThoughtKindFeature, canvasstore.ThoughtKindSpec:
		return 1
	case canvasstore.ThoughtKindThread, canvasstore.ThoughtKindDiscuss, canvasstore.ThoughtKindDecision:
		return 2
	case canvasstore.ThoughtKindContext, canvasstore.ThoughtKindConstraint, canvasstore.ThoughtKindNote:
		return 3
	default:
		return 4
	}
}

type bridgeCandidate struct {
	edge       EdgeSuggestion
	bridgeRank int
}

func suggestEdges(profiles []thoughtProfile, existing []canvasstore.Edge) []EdgeSuggestion {
	uf := newDisjointSet(profiles)
	pairSeen := map[string]bool{}
	degree := map[string]int{}
	for _, e := range existing {
		pairSeen[undirectedPair(e.FromID, e.ToID)] = true
		uf.union(e.FromID, e.ToID)
		degree[e.FromID]++
		degree[e.ToID]++
	}
	candidates := collectBridgeCandidates(profiles, existing, uf, pairSeen, degree)
	sortBridgeCandidates(candidates)
	return pickBridgeEdges(candidates, uf)
}

func collectBridgeCandidates(
	profiles []thoughtProfile,
	_ []canvasstore.Edge,
	uf *disjointSet,
	pairSeen map[string]bool,
	degree map[string]int,
) []bridgeCandidate {
	var candidates []bridgeCandidate
	for i := 0; i < len(profiles); i++ {
		for j := i + 1; j < len(profiles); j++ {
			a, b := profiles[i], profiles[j]
			if pairSeen[undirectedPair(a.thought.ID, b.thought.ID)] || uf.find(a.thought.ID) == uf.find(b.thought.ID) {
				continue
			}
			shared := intersectCount(a.nodes, b.nodes)
			prefixHit, pathScore := sharedPathPrefix(a.paths, b.paths)
			conf := linkConfidence(shared, prefixHit, pathScore)
			isolatedPair := degree[a.thought.ID] == 0 && degree[b.thought.ID] == 0
			if isolatedPair {
				if conf < 0.35 {
					continue
				}
			} else if shared == 0 && pathScore < 0.55 {
				continue
			}
			fromID, toID := orderThoughts(a.thought, b.thought)
			candidates = append(candidates, bridgeCandidate{
				edge: EdgeSuggestion{
					FromID: fromID, ToID: toID, Kind: canvasstore.EdgeKindRelates,
					Confidence: roundConf(conf), Reason: suggestionReason(shared, prefixHit, pathScore),
				},
				bridgeRank: kindBridgeRank(a.thought.Kind) + kindBridgeRank(b.thought.Kind),
			})
		}
	}
	return candidates
}

func suggestionReason(shared int, prefixHit bool, pathScore float64) string {
	if shared > 0 {
		return "shared graph nodes"
	}
	if pathScore >= 0.55 {
		return "shared code file"
	}
	if prefixHit {
		return "shared path prefix"
	}
	return "shared graph nodes"
}

func sortBridgeCandidates(candidates []bridgeCandidate) {
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].edge.Confidence != candidates[j].edge.Confidence {
			return candidates[i].edge.Confidence > candidates[j].edge.Confidence
		}
		if candidates[i].bridgeRank != candidates[j].bridgeRank {
			return candidates[i].bridgeRank < candidates[j].bridgeRank
		}
		if candidates[i].edge.FromID != candidates[j].edge.FromID {
			return candidates[i].edge.FromID < candidates[j].edge.FromID
		}
		return candidates[i].edge.ToID < candidates[j].edge.ToID
	})
}

func pickBridgeEdges(candidates []bridgeCandidate, uf *disjointSet) []EdgeSuggestion {
	var out []EdgeSuggestion
	autoCount := map[string]int{}
	for _, c := range candidates {
		if uf.find(c.edge.FromID) == uf.find(c.edge.ToID) {
			continue
		}
		if autoCount[c.edge.FromID] >= maxAutoLinksPerThought || autoCount[c.edge.ToID] >= maxAutoLinksPerThought {
			continue
		}
		uf.union(c.edge.FromID, c.edge.ToID)
		autoCount[c.edge.FromID]++
		autoCount[c.edge.ToID]++
		out = append(out, c.edge)
	}
	return out
}

func linkConfidence(sharedNodes int, prefixHit bool, pathScore float64) float64 {
	c := pathScore
	if sharedNodes > 0 {
		c += 0.2 + 0.1*float64(min(sharedNodes, 5))
	} else if prefixHit {
		c += 0.35
	}
	if c > 1 {
		c = 1
	}
	return c
}

func sharedPathPrefix(pa, pb []string) (bool, float64) {
	best := 0.0
	hit := false
	for _, a := range pa {
		a = normSlash(a)
		for _, b := range pb {
			b = normSlash(b)
			if a == b {
				hit = true
				best = max(best, 0.55)
				continue
			}
			if da, db := pathDir(a), pathDir(b); da != "" && da == db {
				hit = true
				best = max(best, 0.4)
			}
			if strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/") {
				hit = true
				best = max(best, 0.45)
			}
		}
	}
	return hit, best
}

func pathDir(p string) string {
	p = normSlash(p)
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return ""
}

func orderThoughts(a, b canvasstore.Thought) (string, string) {
	if a.CreatedAt != b.CreatedAt {
		if a.CreatedAt < b.CreatedAt {
			return a.ID, b.ID
		}
		return b.ID, a.ID
	}
	if a.ID < b.ID {
		return a.ID, b.ID
	}
	return b.ID, a.ID
}

func intersectCount(a, b map[string]bool) int {
	n := 0
	for k := range a {
		if b[k] {
			n++
		}
	}
	return n
}

func undirectedPair(a, b string) string {
	if a < b {
		return a + "|" + b
	}
	return b + "|" + a
}

func roundConf(c float64) float64 {
	return float64(int(c*100+0.5)) / 100
}
