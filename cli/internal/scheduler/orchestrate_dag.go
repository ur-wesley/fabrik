package scheduler

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func isBuildableTaskThought(th canvasstore.Thought) bool {
	if strings.TrimSpace(th.ArchivedAt) != "" {
		return false
	}
	k := strings.ToLower(strings.TrimSpace(th.Kind))
	return k == canvasstore.ThoughtKindTask || k == canvasstore.ThoughtKindTodoDraft
}

func thoughtHasActiveQueueJob(jobs []canvasstore.QueueJob, thoughtID string) bool {
	tid := strings.TrimSpace(thoughtID)
	if tid == "" {
		return false
	}
	for _, j := range jobs {
		if j.Status != canvasstore.QueueStatusQueued && j.Status != canvasstore.QueueStatusRunning {
			continue
		}
		if j.ThoughtID != nil && strings.TrimSpace(*j.ThoughtID) == tid {
			return true
		}
	}
	return false
}

func collectBuildableSubtree(thoughts []canvasstore.Thought, edges []canvasstore.Edge, rootID string) ([]canvasstore.Thought, error) {
	rootID = strings.TrimSpace(rootID)
	byID := map[string]canvasstore.Thought{}
	for _, th := range thoughts {
		byID[th.ID] = th
	}
	root, ok := byID[rootID]
	if !ok {
		return nil, fmt.Errorf("fabrik: canvas thought %s not found", rootID)
	}
	var buildable []canvasstore.Thought
	for _, id := range canvasstore.CollectPlanSubtreeIDs(thoughts, edges, rootID) {
		if th, ok := byID[id]; ok && isBuildableTaskThought(th) {
			buildable = append(buildable, th)
		}
	}
	if len(buildable) == 0 && isBuildableTaskThought(root) {
		return []canvasstore.Thought{root}, nil
	}
	if len(buildable) == 0 {
		return nil, fmt.Errorf("fabrik: no buildable task nodes under %q", rootID)
	}
	return buildable, nil
}

type buildableDAGPlan struct {
	Ordered       []canvasstore.Thought
	DirectPreds   map[string][]string
	DirectSuccs   map[string][]string
	WaveByThought map[string]int
}

func planBuildableDAG(tasks []canvasstore.Thought, edges []canvasstore.Edge, issueDeps []issuestore.Dep, layout map[string]canvasstore.Position) (buildableDAGPlan, error) {
	taskSet, issueToThought, candidateIssues := indexTaskSet(tasks)
	adj, preds, inDeg := collectBuildableDAGEdges(taskSet, issueToThought, candidateIssues, edges, issueDeps)
	wave := map[string]int{}
	var queue []string
	for id := range taskSet {
		wave[id] = 0
		if inDeg[id] == 0 {
			queue = append(queue, id)
		}
	}
	sortWave := func(ids []string) {
		sort.SliceStable(ids, func(i, j int) bool {
			if wave[ids[i]] != wave[ids[j]] {
				return wave[ids[i]] < wave[ids[j]]
			}
			return compareThoughtOrder(taskSet[ids[i]], taskSet[ids[j]], layout) < 0
		})
	}
	sortWave(queue)
	order := make([]canvasstore.Thought, 0, len(taskSet))
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		order = append(order, taskSet[id])
		for _, next := range adj[id] {
			if wave[id]+1 > wave[next] {
				wave[next] = wave[id] + 1
			}
			inDeg[next]--
			if inDeg[next] == 0 {
				queue = append(queue, next)
			}
		}
		sortWave(queue)
	}
	if len(order) != len(taskSet) {
		return buildableDAGPlan{}, fmt.Errorf("fabrik: cyclic task dependencies under subtree")
	}
	return buildableDAGPlan{Ordered: order, DirectPreds: preds, DirectSuccs: adj, WaveByThought: wave}, nil
}

func indexTaskSet(tasks []canvasstore.Thought) (map[string]canvasstore.Thought, map[string]string, map[string]bool) {
	taskSet := map[string]canvasstore.Thought{}
	issueToThought := map[string]string{}
	candidateIssues := map[string]bool{}
	for _, th := range tasks {
		taskSet[th.ID] = th
		if th.IssueID != nil && strings.TrimSpace(*th.IssueID) != "" {
			iid := strings.TrimSpace(*th.IssueID)
			issueToThought[iid] = th.ID
			candidateIssues[iid] = true
		}
	}
	return taskSet, issueToThought, candidateIssues
}

func collectBuildableDAGEdges(taskSet map[string]canvasstore.Thought, issueToThought map[string]string, candidateIssues map[string]bool, edges []canvasstore.Edge, issueDeps []issuestore.Dep) (map[string][]string, map[string][]string, map[string]int) {
	adj := map[string][]string{}
	preds := map[string][]string{}
	inDeg := map[string]int{}
	seenEdge := map[string]bool{}
	addEdge := func(from, to string) {
		if from == "" || to == "" || from == to {
			return
		}
		if _, ok := taskSet[from]; !ok {
			return
		}
		if _, ok := taskSet[to]; !ok {
			return
		}
		key := from + "->" + to
		if seenEdge[key] {
			return
		}
		seenEdge[key] = true
		adj[from] = append(adj[from], to)
		preds[to] = append(preds[to], from)
		inDeg[to]++
	}
	for _, e := range edges {
		if e.Kind == canvasstore.EdgeKindBlocks {
			addEdge(e.FromID, e.ToID)
		}
	}
	for _, d := range issueDeps {
		if d.Kind != "blocks" {
			continue
		}
		blocked, okB := issueToThought[strings.TrimSpace(d.BlockedID)]
		blocker, okFrom := issueToThought[strings.TrimSpace(d.BlockerID)]
		if okB && okFrom && candidateIssues[d.BlockerID] && candidateIssues[d.BlockedID] {
			addEdge(blocker, blocked)
		}
	}
	return adj, preds, inDeg
}

func topoSortBuildableTasks(tasks []canvasstore.Thought, edges []canvasstore.Edge, issueDeps []issuestore.Dep, layout map[string]canvasstore.Position) ([]canvasstore.Thought, error) {
	plan, err := planBuildableDAG(tasks, edges, issueDeps, layout)
	if err != nil {
		return nil, err
	}
	return plan.Ordered, nil
}

func sortQueueIDs(ids []string, byID map[string]canvasstore.Thought, layout map[string]canvasstore.Position) {
	sort.SliceStable(ids, func(i, j int) bool {
		return compareThoughtOrder(byID[ids[i]], byID[ids[j]], layout) < 0
	})
}

func compareThoughtOrder(a, b canvasstore.Thought, layout map[string]canvasstore.Position) int {
	pa, okA := layout[a.ID]
	pb, okB := layout[b.ID]
	if okA && okB {
		if pa.Y != pb.Y {
			if pa.Y < pb.Y {
				return -1
			}
			return 1
		}
		if pa.X != pb.X {
			if pa.X < pb.X {
				return -1
			}
			return 1
		}
	}
	if a.CreatedAt != b.CreatedAt {
		if a.CreatedAt < b.CreatedAt {
			return -1
		}
		return 1
	}
	return strings.Compare(a.ID, b.ID)
}
