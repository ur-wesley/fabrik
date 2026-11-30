package scheduler

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

type ganttData struct {
	trav             subtreeTraverseResult
	now              time.Time
	layoutMap        map[string]canvasstore.Position
	depSeen          map[string]bool
	barByID          map[string]FeatureGanttBar
	barEndByID       map[string]time.Time
	nodeSeen         map[string]bool
	featureJobSet    map[string]bool
	thoughtByID      map[string]canvasstore.Thought
	subtreeSet       map[string]bool
	buildParent      map[string]string
	issuesByID       map[string]issuestore.Issue
	root             canvasstore.Thought
	boardID          string
	issueDeps        []issuestore.Dep
	jobs             []canvasstore.QueueJob
	sessions         []canvasstore.ACPSession
	thoughts         []canvasstore.Thought
	deps             []FeatureGanttDep
	edges            []canvasstore.Edge
	featureJobs      []canvasstore.QueueJob
	nodes            []FeatureGanttNode
	outcomes         []canvasstore.Outcome
	bars             []FeatureGanttBar
	estVerifySec     int
	estBuildSec      int
	verifyFromMedian bool
	buildFromMedian  bool
}

func (gd *ganttData) resolveLaneID(thoughtID string) string {
	if p, ok := gd.buildParent[thoughtID]; ok {
		return p
	}
	return thoughtID
}

func (gd *ganttData) estDurationFor(kind string) int {
	if strings.EqualFold(strings.TrimSpace(kind), canvasstore.QueueKindVerify) {
		return gd.estVerifySec
	}
	return gd.estBuildSec
}

func (gd *ganttData) durSourceFor(kind string) string {
	if strings.EqualFold(strings.TrimSpace(kind), canvasstore.QueueKindVerify) {
		if gd.verifyFromMedian {
			return "median"
		}
		return "fallback"
	}
	if gd.buildFromMedian {
		return "median"
	}
	return "fallback"
}

func (gd *ganttData) addDep(fromID, toID, kind string) {
	if fromID == "" || toID == "" || fromID == toID {
		return
	}
	k := fromID + "->" + toID + ":" + kind
	if gd.depSeen[k] {
		return
	}
	gd.depSeen[k] = true
	gd.deps = append(gd.deps, FeatureGanttDep{FromBarID: fromID, ToBarID: toID, Kind: kind})
}

func (gd *ganttData) laneForJob(j canvasstore.QueueJob) string {
	if tid := derefStr(j.ThoughtID); tid != "" {
		lane := gd.resolveLaneID(tid)
		if !gd.nodeSeen[lane] {
			if th, ok := gd.thoughtByID[lane]; ok {
				gd.nodes = append(gd.nodes, FeatureGanttNode{
					ID: lane, ParentID: gd.root.ID, Kind: th.Kind,
					Title: thoughtLabel(th), IssueID: derefStr(th.IssueID),
					Archived: strings.TrimSpace(th.ArchivedAt) != "", Depth: 1, CreatedAt: th.CreatedAt,
				})
				gd.nodeSeen[lane] = true
			}
		}
		if gd.nodeSeen[lane] {
			return lane
		}
	}
	if iid := derefStr(j.IssueID); iid != "" {
		for _, n := range gd.nodes {
			if n.IssueID == iid {
				return n.ID
			}
		}
	}
	synthID := "orphan:" + j.ID
	if !gd.nodeSeen[synthID] {
		gd.nodes = append(gd.nodes, FeatureGanttNode{
			ID: synthID, ParentID: gd.root.ID, Kind: j.Kind,
			Title: j.Title, IssueID: derefStr(j.IssueID), Depth: 1,
		})
		gd.nodeSeen[synthID] = true
	}
	return synthID
}

func loadGanttBoardData(ctx context.Context, boardID, rootThoughtID string,
	now time.Time) (*ganttData, *FeatureGanttSnapshot, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return nil, nil, fmt.Errorf("fabrik: board id is required")
	}
	if _, err := canvasstore.GetBoard(ctx, boardID); err != nil {
		return nil, nil, err
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return nil, nil, err
	}
	root, ok := pickRootThought(thoughts, rootThoughtID)
	if !ok {
		if strings.TrimSpace(rootThoughtID) != "" {
			return nil, nil, fmt.Errorf("fabrik: canvas thought %s not found", rootThoughtID)
		}
		empty := FeatureGanttSnapshot{
			BoardID: boardID, AvailableRoots: []FeatureRootOption{},
			Nodes: []FeatureGanttNode{}, Bars: []FeatureGanttBar{},
			Milestones: []FeatureGanttMilestone{}, Dependencies: []FeatureGanttDep{},
			Runs: []FeatureGanttRunSummary{}, EstimatedBuildSec: defaultBuildDurationSec,
			EstimatedVerifySec: defaultVerifyDurationSec, GeneratedAt: formatTimeUTC(now),
		}
		return nil, &empty, nil
	}
	edges, err := canvasstore.ListEdges(ctx, boardID)
	if err != nil {
		return nil, nil, err
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return nil, nil, err
	}
	jobs = EnrichQueueJobTitles(ctx, jobs)

	layoutRows, lerr := canvasstore.ListLayout(ctx, boardID)
	if lerr != nil {
		// Best-effort enrichment; an empty layout is usable.
		layoutRows = nil
	}
	layoutMap := map[string]canvasstore.Position{}
	for _, p := range layoutRows {
		layoutMap[p.ThoughtID] = p
	}
	outcomes, oerr := canvasstore.ListOutcomes(ctx, boardID)
	if oerr != nil {
		// Best-effort enrichment; empty outcomes are usable.
		outcomes = nil
	}
	sessions, serr := canvasstore.ListACPSessions(ctx, boardID)
	if serr != nil {
		// Best-effort enrichment; empty sessions are usable.
		sessions = nil
	}

	thoughtByID := map[string]canvasstore.Thought{}
	for _, th := range thoughts {
		thoughtByID[th.ID] = th
	}
	trav := collectFeatureSubtree(thoughts, edges, root.ID)
	subtreeSet, subtreeIssueSet, buildParent := indexSubtreeSets(trav, edges, thoughtByID)
	issuesByID, issueDeps := loadGanttIssueData(ctx, boardID)
	featureJobs, featureJobSet := matchFeatureJobs(jobs, subtreeSet, subtreeIssueSet)
	estBuild, estVerify, bMed, vMed := medianDurationByKind(jobs)

	gd := &ganttData{
		boardID: boardID, now: now, root: root, thoughts: thoughts, edges: edges, jobs: jobs,
		layoutMap: layoutMap, outcomes: outcomes, sessions: sessions, thoughtByID: thoughtByID,
		trav: trav, subtreeSet: subtreeSet, buildParent: buildParent,
		issuesByID: issuesByID, issueDeps: issueDeps, featureJobs: featureJobs, featureJobSet: featureJobSet,
		estBuildSec: estBuild, estVerifySec: estVerify, buildFromMedian: bMed, verifyFromMedian: vMed,
		nodeSeen: map[string]bool{}, barEndByID: map[string]time.Time{}, barByID: map[string]FeatureGanttBar{},
		deps: make([]FeatureGanttDep, 0), depSeen: map[string]bool{},
	}
	gd.initNodes()
	return gd, nil, nil
}

func indexSubtreeSets(trav subtreeTraverseResult, edges []canvasstore.Edge,
	thoughtByID map[string]canvasstore.Thought) (map[string]bool, map[string]bool, map[string]string) {
	subtreeSet := map[string]bool{}
	subtreeIssueSet := map[string]bool{}
	for _, id := range trav.order {
		subtreeSet[id] = true
		if th, ok := thoughtByID[id]; ok {
			if iid := derefStr(th.IssueID); iid != "" {
				subtreeIssueSet[iid] = true
			}
		}
	}
	buildParent := map[string]string{}
	for _, e := range edges {
		if e.Kind != canvasstore.EdgeKindLeadsTo && e.Kind != canvasstore.EdgeKindImplements {
			continue
		}
		if toTh, ok := thoughtByID[e.ToID]; ok && strings.EqualFold(toTh.Kind, canvasstore.ThoughtKindBuild) &&
			subtreeSet[e.FromID] {
			if _, exists := buildParent[toTh.ID]; !exists {
				buildParent[toTh.ID] = e.FromID
			}
		}
	}
	return subtreeSet, subtreeIssueSet, buildParent
}

func loadGanttIssueData(ctx context.Context, boardID string) (map[string]issuestore.Issue, []issuestore.Dep) {
	issuesByID := map[string]issuestore.Issue{}
	var issueDeps []issuestore.Dep
	repoPath := resolveBoardRepoPath(ctx, boardID, "")
	if repoPath == "" {
		return issuesByID, issueDeps
	}
	st, oerr := issuestore.Open(ctx, repoPath)
	if oerr != nil {
		return issuesByID, issueDeps
	}
	defer closeQuiet(st)
	if list, lerr := st.List(ctx, ""); lerr == nil {
		for _, iss := range list {
			issuesByID[iss.ID] = iss
		}
	}
	if deps, derr := st.IssueDeps(ctx); derr == nil {
		issueDeps = deps
	}
	return issuesByID, issueDeps
}

func matchFeatureJobs(jobs []canvasstore.QueueJob, subtreeSet, subtreeIssueSet map[string]bool) (
	[]canvasstore.QueueJob, map[string]bool) {
	matchedRuns := map[string]bool{}
	directMatched := map[string]bool{}
	for _, j := range jobs {
		match := (j.ThoughtID != nil && subtreeSet[strings.TrimSpace(*j.ThoughtID)]) ||
			(j.IssueID != nil && subtreeIssueSet[strings.TrimSpace(*j.IssueID)])
		if match {
			directMatched[j.ID] = true
			if rid := strings.TrimSpace(j.RunID); rid != "" {
				matchedRuns[rid] = true
			}
		}
	}
	featureJobs := make([]canvasstore.QueueJob, 0)
	featureJobSet := map[string]bool{}
	for _, j := range jobs {
		if directMatched[j.ID] || (strings.TrimSpace(j.RunID) != "" && matchedRuns[strings.TrimSpace(j.RunID)]) {
			featureJobs = append(featureJobs, j)
			featureJobSet[j.ID] = true
		}
	}
	return featureJobs, featureJobSet
}

func (gd *ganttData) initNodes() {
	gd.nodes = make([]FeatureGanttNode, 0, len(gd.trav.order))
	for _, id := range gd.trav.order {
		th := gd.thoughtByID[id]
		if strings.EqualFold(th.Kind, canvasstore.ThoughtKindBuild) {
			if _, collapsed := gd.buildParent[id]; collapsed {
				continue
			}
		}
		gd.nodes = append(gd.nodes, FeatureGanttNode{
			ID: th.ID, ParentID: gd.trav.parentByID[th.ID], Kind: th.Kind, Title: thoughtLabel(th),
			IssueID: derefStr(th.IssueID), Archived: strings.TrimSpace(th.ArchivedAt) != "",
			ArchivedAt: th.ArchivedAt, Depth: gd.trav.depth[th.ID], CreatedAt: th.CreatedAt,
		})
		gd.nodeSeen[th.ID] = true
	}
	gd.bars = make([]FeatureGanttBar, 0, len(gd.featureJobs)+8)
}

func buildFeatureGanttAt(ctx context.Context, boardID, rootThoughtID string,
	now time.Time) (FeatureGanttSnapshot, error) {
	gd, empty, err := loadGanttBoardData(ctx, boardID, rootThoughtID, now)
	if err != nil {
		return FeatureGanttSnapshot{}, err
	}
	if empty != nil {
		return *empty, nil
	}

	runningEnd := gd.appendExecutedBars()
	queueCursor, aheadCount, aheadSec := gd.appendQueuedBars(runningEnd)
	hasCycle, cycleWarn := gd.appendPlannedBarsAndDeps(queueCursor)

	criticalPathSec, projectedFinishAt := markCriticalPath(gd.bars, gd.deps)
	milestones := buildLifecycleMilestones(ctx, gd)
	runs := summarizeGanttRuns(gd.bars)

	return FeatureGanttSnapshot{
		BoardID: gd.boardID, RootThought: gd.root,
		AvailableRoots: buildAvailableRoots(gd.thoughts, gd.root.ID),
		Nodes:          gd.nodes, Bars: gd.bars, Milestones: milestones, Dependencies: gd.deps, Runs: runs,
		EstimatedBuildSec: gd.estBuildSec, EstimatedVerifySec: gd.estVerifySec,
		AheadInQueueCount: aheadCount, AheadEstimatedSec: aheadSec,
		CriticalPathSec: criticalPathSec, ProjectedFinishAt: projectedFinishAt,
		HasDependencyCycle: hasCycle, CycleWarning: cycleWarn, GeneratedAt: formatTimeUTC(now),
	}, nil
}
