package canvasapi

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasdecide"
	"github.com/ur-wesley/fabrik/cli/internal/canvasflow"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

// FlowVerdict is the gate decision (exported for Wails bindings; gui cannot import internal packages).
type FlowVerdict = canvasflow.Verdict

// FlowGateInput selects a build-flow gate for a plan subtree on a board.
type FlowGateInput struct {
	BoardID           string `json:"board_id"`
	RootID            string `json:"root_id"`
	Gate              string `json:"gate"`
	PendingPatches    int    `json:"pending_patches"`
	VerifySkipped     bool   `json:"verify_skipped"`
	Type2Threshold    int    `json:"type2_threshold"`
	AutoBuildMaxTasks int    `json:"auto_build_max_tasks"`
}

// flowClassification is the cached risk classification of a plan root.
type flowClassification struct {
	Reversibility string
	Model         string
	Reasons       []string
	Confidence    int
}

//nolint:gochecknoglobals // classification cache is intentionally process-wide and mutex-guarded.
var (
	flowClassifyMu    sync.Mutex
	flowClassifyCache = map[string]flowClassification{}
)

// FlowEvaluateGate loads the board facts for a plan subtree and evaluates the gate.
func FlowEvaluateGate(in FlowGateInput) (canvasflow.Verdict, error) {
	ctx := background()
	boardID := strings.TrimSpace(in.BoardID)
	rootID := strings.TrimSpace(in.RootID)
	gate := strings.ToLower(strings.TrimSpace(in.Gate))
	if boardID == "" {
		return canvasflow.Verdict{}, fmt.Errorf("fabrik: board id is required")
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return canvasflow.Verdict{}, err
	}
	project, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return canvasflow.Verdict{}, err
	}
	repo := ""
	if project.RepoPath != nil {
		repo = strings.TrimSpace(*project.RepoPath)
	}
	facts := canvasflow.Facts{
		Gate:              gate,
		HasRepo:           repo != "",
		PendingPatches:    in.PendingPatches,
		VerifySkipped:     in.VerifySkipped,
		Type2Threshold:    in.Type2Threshold,
		AutoBuildMaxTasks: in.AutoBuildMaxTasks,
	}
	if rootID == "" {
		return canvasflow.Evaluate(facts), nil
	}
	queue, err := SchedulerGetBoardQueueState(boardID)
	if err != nil {
		return canvasflow.Verdict{}, err
	}
	facts.BoardPaused = queue.Paused

	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return canvasflow.Verdict{}, err
	}
	var root *canvasstore.Thought
	for i := range thoughts {
		if thoughts[i].ID == rootID {
			root = &thoughts[i]
			break
		}
	}
	if root == nil {
		return canvasflow.Verdict{}, fmt.Errorf("fabrik: root thought %q not found on board", rootID)
	}
	edges, err := canvasstore.ListEdges(ctx, boardID)
	if err != nil {
		return canvasflow.Verdict{}, err
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return canvasflow.Verdict{}, err
	}

	facts.HasRoot = true
	subtree := map[string]bool{}
	for _, id := range canvasstore.CollectPlanSubtreeIDs(thoughts, edges, rootID) {
		subtree[id] = true
	}
	countPlanTasks(&facts, thoughts, rootID, subtree)
	applyJobFacts(&facts, jobs, subtree)

	if gate == "approve" || gate == "build" || gate == "ship" {
		applyClassification(&facts, root)
	}
	return canvasflow.Evaluate(facts), nil
}

// countPlanTasks tallies open plan-subtree tasks and bodies for gate facts.
func countPlanTasks(facts *canvasflow.Facts, thoughts []canvasstore.Thought, rootID string, subtree map[string]bool) {
	for _, th := range thoughts {
		if !subtree[th.ID] || th.ID == rootID || th.ArchivedAt != "" {
			continue
		}
		if th.Kind != canvasstore.ThoughtKindTask && th.Kind != canvasstore.ThoughtKindTodoDraft {
			continue
		}
		facts.TaskCount++
		if strings.TrimSpace(th.Body) == "" {
			facts.TasksWithoutBody++
		}
	}
}

// applyJobFacts derives queue facts for jobs whose thought is in the plan subtree.
func applyJobFacts(facts *canvasflow.Facts, jobs []canvasstore.QueueJob, subtree map[string]bool) {
	var planJobs []canvasstore.QueueJob
	for _, j := range jobs {
		if j.ThoughtID != nil && subtree[*j.ThoughtID] {
			planJobs = append(planJobs, j)
		}
	}
	if len(planJobs) == 0 {
		return
	}
	// Newest first by created_at (stable on ties keeps board order).
	sort.SliceStable(planJobs, func(a, b int) bool {
		return planJobs[a].CreatedAt > planJobs[b].CreatedAt
	})
	for _, j := range planJobs {
		if j.Status != canvasstore.QueueStatusQueued && j.Status != canvasstore.QueueStatusRunning {
			continue
		}
		// The trailing verify job must not block the build gate; every other gate counts it.
		if facts.Gate == "build" && j.Kind == canvasstore.QueueKindVerify {
			continue
		}
		facts.ActiveJobs++
	}
	latestRun := planJobs[0].RunID
	for _, j := range planJobs {
		if j.Kind == canvasstore.QueueKindVerify {
			facts.VerifyPassed = j.Status == canvasstore.QueueStatusDone
			break
		}
	}
	buildJobs, buildDone := 0, true
	for _, j := range planJobs {
		if j.RunID != latestRun {
			continue
		}
		if j.Status == canvasstore.QueueStatusFailed || j.Status == canvasstore.QueueStatusCancelled {
			facts.FailedJobs++
		}
		if j.Kind == canvasstore.QueueKindBuild {
			buildJobs++
			if j.Status != canvasstore.QueueStatusDone {
				buildDone = false
			}
		}
	}
	facts.BuildJobsDone = buildJobs > 0 && buildDone
}

// applyClassification fills Reversibility, Confidence, Reasons and Model from D01.
func applyClassification(facts *canvasflow.Facts, root *canvasstore.Thought) {
	key := root.ID + "|" + root.UpdatedAt + "|" + fmt.Sprint(facts.TaskCount)
	flowClassifyMu.Lock()
	cached, ok := flowClassifyCache[key]
	flowClassifyMu.Unlock()
	if ok {
		applyCached(facts, cached)
		return
	}
	th, repoPath, err := repoPathForThought(root.ID)
	if err != nil {
		facts.Reasons = append(facts.Reasons, fmt.Sprintf("Risk classification failed: %v", err))
		return
	}
	cfg, err := canvasstore.GetCanvasConfig(background())
	if err != nil {
		cfg = canvasstore.DefaultCanvasConfig()
	}
	cl, err := canvasdecide.EvaluateThought(background(), canvasdecide.EvaluateInput{
		Thought:  th,
		RepoPath: repoPath,
		Config:   cfg,
	})
	if err != nil {
		facts.Reasons = append(facts.Reasons, fmt.Sprintf("Risk classification failed: %v", err))
		return
	}
	entry := flowClassification{
		Reversibility: cl.Reversibility,
		Confidence:    cl.Confidence,
		Reasons:       append([]string{}, cl.Reasons...),
		Model:         cfg.Decision.DefaultModel,
	}
	flowClassifyMu.Lock()
	flowClassifyCache[key] = entry
	flowClassifyMu.Unlock()
	applyCached(facts, entry)
}

func applyCached(facts *canvasflow.Facts, c flowClassification) {
	facts.Reversibility = c.Reversibility
	facts.Confidence = c.Confidence
	facts.Reasons = append(append([]string{}, c.Reasons...), facts.Reasons...)
	facts.Model = c.Model
}
