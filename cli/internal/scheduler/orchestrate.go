package scheduler

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// SubtreeBuildInput enqueues a dependency-ordered build batch for one Canvas node.
type SubtreeBuildInput struct {
	SubagentModels   map[string]string `json:"subagent_models,omitempty"`
	RepoPath         string            `json:"repo_path"`
	ThoughtID        string            `json:"thought_id"`
	Provider         string            `json:"provider"`
	Model            string            `json:"model"`
	Isolation        string            `json:"isolation,omitempty"`
	FailPolicy       string            `json:"fail_policy,omitempty"`
	Agent            string            `json:"agent,omitempty"`
	OriginSessionID  string            `json:"origin_session_id,omitempty"`
	OriginTurnID     string            `json:"origin_turn_id,omitempty"`
	AllowedSubagents []string          `json:"allowed_subagents,omitempty"`
}

// SubtreeBuildResult is the ordered batch written to the queue.
type SubtreeBuildResult struct {
	RunID string                 `json:"run_id"`
	Jobs  []canvasstore.QueueJob `json:"jobs"`
}

type preparedSubtree struct {
	fullPlan           buildableDAGPlan
	filteredSet        map[string]bool
	doneThoughts       map[string]bool
	activeJobByThought map[string]string
	isolation          string
	failPolicy         string
	boardID            string
	repo               string
	thoughtID          string
	thoughts           []canvasstore.Thought
	buildable          []canvasstore.Thought
	ordered            []canvasstore.Thought
	filtered           []canvasstore.Thought
	needsVerify        bool
}

// PlanAndEnqueueSubtreeBuild topologically enqueues build steps preserving true
// multi-parent DAG dependencies, topological wave indices, and a leaf-joined trailing verify job.
func PlanAndEnqueueSubtreeBuild(ctx context.Context, boardID string, in SubtreeBuildInput) (SubtreeBuildResult, error) {
	prep, err := prepareSubtreeEnqueue(ctx, boardID, in)
	if err != nil {
		return SubtreeBuildResult{}, err
	}
	runID, err := store.NewHashID("cqr-")
	if err != nil {
		return SubtreeBuildResult{}, err
	}
	if len(prep.ordered) == 0 {
		if prep.repo == "" {
			// No linked repo (Home/Scratch board): never create an orphan verify job.
			return SubtreeBuildResult{}, fmt.Errorf("fabrik: all subtree tasks are already done or active")
		}
		verifyJob, verr := enqueueSubtreeVerifyJob(ctx, prep, in, runID, nil, map[string]string{}, 0)
		if verr != nil {
			return SubtreeBuildResult{}, verr
		}
		return SubtreeBuildResult{RunID: runID, Jobs: []canvasstore.QueueJob{verifyJob}}, nil
	}
	out, jobIDByThought, maxBuildWave, err := enqueueSubtreeBuildJobs(ctx, prep, in, runID)
	if err != nil {
		return SubtreeBuildResult{}, err
	}
	if prep.repo == "" {
		// Repo-less scratch boards skip the repo verify pass (there is nothing
		// to test/lint/build); return the ordered build jobs directly.
		return SubtreeBuildResult{RunID: runID, Jobs: out}, nil
	}
	verifyJob, err := enqueueSubtreeVerifyJob(ctx, prep, in, runID, out, jobIDByThought, maxBuildWave)
	if err != nil {
		return SubtreeBuildResult{}, err
	}
	out = append(out, verifyJob)
	return SubtreeBuildResult{RunID: runID, Jobs: out}, nil
}

// loadBoardLayout reads the board layout for DAG planning; it is best-effort.
func loadBoardLayout(ctx context.Context, boardID string) map[string]canvasstore.Position {
	rows, lerr := canvasstore.ListLayout(ctx, boardID)
	if lerr != nil {
		return map[string]canvasstore.Position{}
	}
	layout := map[string]canvasstore.Position{}
	for _, p := range rows {
		layout[p.ThoughtID] = p
	}
	return layout
}

// pendingSubtreeThoughts keeps the thoughts that are neither active nor done.
func pendingSubtreeThoughts(buildable []canvasstore.Thought, activeJobByThought map[string]string,
	doneThoughts map[string]bool,
) []canvasstore.Thought {
	var filtered []canvasstore.Thought
	for _, th := range buildable {
		if activeJobByThought[th.ID] == "" && !doneThoughts[th.ID] {
			filtered = append(filtered, th)
		}
	}
	return filtered
}

func prepareSubtreeEnqueue(ctx context.Context, boardID string, in SubtreeBuildInput) (preparedSubtree, error) {
	boardID = strings.TrimSpace(boardID)
	thoughtID := strings.TrimSpace(in.ThoughtID)
	if boardID == "" || thoughtID == "" {
		return preparedSubtree{}, fmt.Errorf("fabrik: board_id and thought_id are required")
	}
	isolation, err := canvasstore.NormalizeQueueIsolation(in.Isolation)
	if err != nil {
		return preparedSubtree{}, err
	}
	failPolicy, err := canvasstore.NormalizeQueueFailPolicy(in.FailPolicy)
	if err != nil {
		return preparedSubtree{}, err
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return preparedSubtree{}, err
	}
	edges, err := canvasstore.ListEdges(ctx, boardID)
	if err != nil {
		return preparedSubtree{}, err
	}
	buildable, err := collectBuildableSubtree(thoughts, edges, thoughtID)
	if err != nil {
		return preparedSubtree{}, err
	}
	existing, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return preparedSubtree{}, err
	}
	repo := strings.TrimSpace(in.RepoPath)
	if repo == "" {
		repo = resolveBoardRepoPath(ctx, boardID, "")
	}
	issueDeps, issueDoneByID := loadIssueDoneMap(ctx, repo)
	activeJobByThought, doneThoughts, needsVerify := mapSubtreeThoughtQueueStates(thoughtID, thoughts,
		edges, existing, issueDoneByID)
	if repo == "" {
		// Home/Scratch boards have no repo: never plan a repo verify job.
		needsVerify = false
	}
	filtered := pendingSubtreeThoughts(buildable, activeJobByThought, doneThoughts)
	if len(filtered) == 0 && !needsVerify {
		return preparedSubtree{}, fmt.Errorf("fabrik: all subtree tasks are already done or active")
	}
	layout := loadBoardLayout(ctx, boardID)
	fullPlan, err := planBuildableDAG(buildable, edges, issueDeps, layout)
	if err != nil {
		return preparedSubtree{}, err
	}
	filteredSet := map[string]bool{}
	for _, th := range filtered {
		filteredSet[th.ID] = true
	}
	ordered := make([]canvasstore.Thought, 0, len(filtered))
	for _, th := range fullPlan.Ordered {
		if filteredSet[th.ID] {
			ordered = append(ordered, th)
		}
	}
	return preparedSubtree{
		boardID: boardID, thoughtID: thoughtID, repo: repo, isolation: isolation, failPolicy: failPolicy,
		thoughts: thoughts, buildable: buildable, ordered: ordered, filtered: filtered, filteredSet: filteredSet,
		activeJobByThought: activeJobByThought, doneThoughts: doneThoughts, needsVerify: needsVerify, fullPlan: fullPlan,
	}, nil
}

// loadIssueDoneMap returns issue deps and done-issue IDs for repo.
// An empty repo or unreadable store yields empty results.
func loadIssueDoneMap(ctx context.Context, repo string) ([]issuestore.Dep, map[string]bool) {
	issueDoneByID := map[string]bool{}
	if repo == "" {
		return nil, issueDoneByID
	}
	st, oerr := issuestore.Open(ctx, repo)
	if oerr != nil {
		return nil, issueDoneByID
	}
	defer closeQuiet(st)
	var issueDeps []issuestore.Dep
	if deps, derr := st.IssueDeps(ctx); derr == nil {
		issueDeps = deps
	}
	if issues, lerr := st.List(ctx, ""); lerr == nil {
		for _, iss := range issues {
			if s := strings.ToLower(strings.TrimSpace(iss.Status)); s == "done" || s == "closed" || s == "verified" {
				issueDoneByID[iss.ID] = true
			}
		}
	}
	return issueDeps, issueDoneByID
}

// indexSubtreeThoughts builds lookup indexes and seeds doneThoughts from done issues.
func indexSubtreeThoughts(thoughts []canvasstore.Thought, edges []canvasstore.Edge, issueDoneByID map[string]bool,
	doneThoughts map[string]bool) (map[string]canvasstore.Thought, map[string][]string,
	map[string][]string, map[string]map[string]bool) {
	thoughtByID := map[string]canvasstore.Thought{}
	thoughtsByIssue := map[string][]string{}
	for _, th := range thoughts {
		thoughtByID[th.ID] = th
		if th.IssueID != nil {
			if iid := strings.TrimSpace(*th.IssueID); iid != "" {
				thoughtsByIssue[iid] = append(thoughtsByIssue[iid], th.ID)
				if issueDoneByID[iid] {
					doneThoughts[th.ID] = true
				}
			}
		}
	}
	buildSources := map[string][]string{}
	buildTargets := map[string]map[string]bool{}
	for _, e := range edges {
		if e.Kind != canvasstore.EdgeKindLeadsTo && e.Kind != canvasstore.EdgeKindImplements {
			continue
		}
		if toTh, ok := thoughtByID[e.ToID]; ok && strings.EqualFold(toTh.Kind, canvasstore.ThoughtKindBuild) {
			buildSources[toTh.ID] = append(buildSources[toTh.ID], e.FromID)
			if buildTargets[e.FromID] == nil {
				buildTargets[e.FromID] = map[string]bool{}
			}
			buildTargets[e.FromID][toTh.ID] = true
		}
	}
	return thoughtByID, thoughtsByIssue, buildSources, buildTargets
}

func mapSubtreeThoughtQueueStates(
	rootThoughtID string,
	thoughts []canvasstore.Thought,
	edges []canvasstore.Edge,
	existing []canvasstore.QueueJob,
	issueDoneByID map[string]bool,
) (activeJobByThought map[string]string, doneThoughts map[string]bool, needsVerify bool) {
	activeJobByThought = map[string]string{}
	doneThoughts = map[string]bool{}
	thoughtByID, thoughtsByIssue, buildSources, buildTargets := indexSubtreeThoughts(thoughts, edges,
		issueDoneByID, doneThoughts)

	chronological := append([]canvasstore.QueueJob(nil), existing...)
	sort.SliceStable(chronological, func(i, k int) bool {
		if chronological[i].CreatedAt != chronological[k].CreatedAt {
			return chronological[i].CreatedAt < chronological[k].CreatedAt
		}
		if chronological[i].Position != chronological[k].Position {
			return chronological[i].Position < chronological[k].Position
		}
		return chronological[i].ID < chronological[k].ID
	})

	rootVerifyDoneOrActive := false
	for _, j := range chronological {
		tid := derefStr(j.ThoughtID)
		iid := derefStr(j.IssueID)
		if j.Kind == canvasstore.QueueKindVerify {
			rootVerifyDoneOrActive = trackVerifyJob(j, rootThoughtID, thoughtByID, buildTargets,
				rootVerifyDoneOrActive)
			continue
		}
		applyBuildJobState(j, tid, iid, buildSources, thoughtsByIssue, thoughtByID, issueDoneByID,
			activeJobByThought, doneThoughts)
	}
	return activeJobByThought, doneThoughts, !rootVerifyDoneOrActive
}

// trackVerifyJob folds a verify job into the root verify state.
func trackVerifyJob(j canvasstore.QueueJob, rootThoughtID string, thoughtByID map[string]canvasstore.Thought,
	buildTargets map[string]map[string]bool, current bool) bool {
	tid, iid := derefStr(j.ThoughtID), derefStr(j.IssueID)
	matchesRoot := tid == rootThoughtID || buildTargets[rootThoughtID][tid]
	if !matchesRoot && iid != "" {
		if rootTh, ok := thoughtByID[rootThoughtID]; ok && derefStr(rootTh.IssueID) == iid {
			matchesRoot = true
		}
	}
	if !matchesRoot {
		return current
	}
	switch j.Status {
	case canvasstore.QueueStatusQueued, canvasstore.QueueStatusRunning, canvasstore.QueueStatusDone:
		return true
	default:
		return false
	}
}

// applyBuildJobState folds a build job into active/done thought sets.
func applyBuildJobState(j canvasstore.QueueJob, tid, iid string, buildSources map[string][]string,
	thoughtsByIssue map[string][]string, thoughtByID map[string]canvasstore.Thought, issueDoneByID map[string]bool,
	activeJobByThought map[string]string, doneThoughts map[string]bool) {
	matchedSet := map[string]bool{}
	if tid != "" {
		matchedSet[tid] = true
		for _, srcID := range buildSources[tid] {
			matchedSet[srcID] = true
		}
	}
	if iid != "" {
		for _, linkedThID := range thoughtsByIssue[iid] {
			matchedSet[linkedThID] = true
		}
	}
	for matchedID := range matchedSet {
		switch j.Status {
		case canvasstore.QueueStatusQueued, canvasstore.QueueStatusRunning:
			activeJobByThought[matchedID] = j.ID
			delete(doneThoughts, matchedID)
		case canvasstore.QueueStatusDone:
			if activeJobByThought[matchedID] == "" {
				doneThoughts[matchedID] = true
			}
		default:
			clearStaleDone(matchedID, thoughtByID, issueDoneByID, activeJobByThought, doneThoughts)
		}
	}
}

// clearStaleDone drops done markers not backed by an active job or done issue.
func clearStaleDone(matchedID string, thoughtByID map[string]canvasstore.Thought, issueDoneByID map[string]bool,
	activeJobByThought map[string]string, doneThoughts map[string]bool) {
	if activeJobByThought[matchedID] == "" && !issueDoneByID[derefStr(thoughtByID[matchedID].IssueID)] {
		delete(doneThoughts, matchedID)
	}
}

func enqueueSubtreeBuildJobs(ctx context.Context, prep preparedSubtree, in SubtreeBuildInput,
	runID string) ([]canvasstore.QueueJob, map[string]string, int, error) {
	var out []canvasstore.QueueJob
	jobIDByThought := map[string]string{}
	maxBuildWave := 0
	for step, th := range prep.ordered {
		issueID := derefStr(th.IssueID)
		var depJobIDs []string
		for _, predThoughtID := range prep.fullPlan.DirectPreds[th.ID] {
			if predJobID, ok := jobIDByThought[predThoughtID]; ok {
				depJobIDs = append(depJobIDs, predJobID)
			} else if activeJobID, ok := prep.activeJobByThought[predThoughtID]; ok && activeJobID != "" {
				depJobIDs = append(depJobIDs, activeJobID)
			}
		}
		primaryDep := ""
		if len(depJobIDs) > 0 {
			primaryDep = depJobIDs[0]
		}
		wave := prep.fullPlan.WaveByThought[th.ID]
		if wave > maxBuildWave {
			maxBuildWave = wave
		}
		job, err := Enqueue(ctx, prep.boardID, canvasstore.QueueJobInput{
			RepoPath: prep.repo, ThoughtID: th.ID, IssueID: issueID, Title: th.Title,
			Kind: canvasstore.QueueKindBuild, Lane: canvasstore.QueueLaneSequential,
			Provider: in.Provider, Model: in.Model, Status: canvasstore.QueueStatusQueued,
			RunID: runID, DependsOnJobID: primaryDep, DependsOnJobIDs: depJobIDs,
			StepIndex: step, Wave: wave, FailPolicy: prep.failPolicy, Isolation: prep.isolation,
			Agent: in.Agent, AllowedSubagents: in.AllowedSubagents, SubagentModels: in.SubagentModels,
			OriginSessionID: in.OriginSessionID, OriginTurnID: in.OriginTurnID,
		})
		if err != nil {
			return nil, nil, 0, err
		}
		out = append(out, job)
		jobIDByThought[th.ID] = job.ID
	}
	return out, jobIDByThought, maxBuildWave, nil
}

func enqueueSubtreeVerifyJob(ctx context.Context, prep preparedSubtree, in SubtreeBuildInput, runID string,
	built []canvasstore.QueueJob, jobIDByThought map[string]string,
	maxBuildWave int) (canvasstore.QueueJob, error) {
	var leafJobIDs []string
	seenLeaf := map[string]bool{}
	addLeaf := func(id string) {
		if id != "" && !seenLeaf[id] {
			seenLeaf[id] = true
			leafJobIDs = append(leafJobIDs, id)
		}
	}
	for _, th := range prep.fullPlan.Ordered {
		jid := jobIDByThought[th.ID]
		if jid == "" {
			jid = prep.activeJobByThought[th.ID]
		}
		if jid == "" {
			continue
		}
		hasUncompletedSucc := false
		for _, succID := range prep.fullPlan.DirectSuccs[th.ID] {
			if prep.filteredSet[succID] || prep.activeJobByThought[succID] != "" {
				hasUncompletedSucc = true
				break
			}
		}
		if !hasUncompletedSucc {
			addLeaf(jid)
		}
	}
	if len(leafJobIDs) == 0 && len(built) > 0 {
		addLeaf(built[len(built)-1].ID)
	}
	verifyPrimaryDep := ""
	if len(leafJobIDs) > 0 {
		verifyPrimaryDep = leafJobIDs[0]
	}
	fallbackTitle := "Subtree"
	if len(prep.filtered) > 0 {
		fallbackTitle = strings.TrimSpace(prep.filtered[0].Title)
	} else if len(prep.buildable) > 0 {
		fallbackTitle = strings.TrimSpace(prep.buildable[0].Title)
	}
	verifyIn := canvasstore.QueueJobInput{
		RepoPath: prep.repo, ThoughtID: prep.thoughtID,
		Title: "Verify: " + fallbackTitle,
		Kind:  canvasstore.QueueKindVerify, Lane: canvasstore.QueueLaneSequential,
		Provider: in.Provider, Model: in.Model, Status: canvasstore.QueueStatusQueued,
		RunID: runID, DependsOnJobID: verifyPrimaryDep, DependsOnJobIDs: leafJobIDs,
		StepIndex: len(prep.ordered), Wave: maxBuildWave + 1, FailPolicy: prep.failPolicy,
		Isolation:       canvasstore.QueueIsolationShared,
		OriginSessionID: in.OriginSessionID, OriginTurnID: in.OriginTurnID,
	}
	if root, ok := findThoughtByID(prep.thoughts, prep.thoughtID); ok {
		verifyIn.Title = fmt.Sprintf("Verify: %s", strings.TrimSpace(root.Title))
		if root.IssueID != nil {
			verifyIn.IssueID = strings.TrimSpace(*root.IssueID)
		}
	}
	return Enqueue(ctx, prep.boardID, verifyIn)
}

func findThoughtByID(thoughts []canvasstore.Thought, id string) (canvasstore.Thought, bool) {
	for _, th := range thoughts {
		if th.ID == id {
			return th, true
		}
	}
	return canvasstore.Thought{}, false
}
