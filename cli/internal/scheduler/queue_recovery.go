package scheduler

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

type cascadeSpec struct {
	byID           map[string]canvasstore.QueueJob
	targetStatus   string
	cause          string
	rootJob        canvasstore.QueueJob
	includeSameRun bool
}

// includeSameRunQueued adds queued same-run jobs to the cascade set.
func includeSameRunQueued(sp cascadeSpec, affected map[string]string) {
	runID := strings.TrimSpace(sp.rootJob.RunID)
	if runID == "" {
		return
	}
	for _, cand := range sp.byID {
		if cand.ID == sp.rootJob.ID || cand.Status != canvasstore.QueueStatusQueued {
			continue
		}
		if strings.TrimSpace(cand.RunID) != runID {
			continue
		}
		if _, seen := affected[cand.ID]; !seen {
			affected[cand.ID] = sp.rootJob.ID
		}
	}
}

func (q *SequentialQueue) cascadeDependents(ctx context.Context, sp cascadeSpec) {
	affected := map[string]string{}
	queue := []string{sp.rootJob.ID}
	for len(queue) > 0 {
		curID := queue[0]
		queue = queue[1:]
		for _, cand := range sp.byID {
			if cand.ID == sp.rootJob.ID || cand.Status != canvasstore.QueueStatusQueued {
				continue
			}
			if _, seen := affected[cand.ID]; seen {
				continue
			}
			for _, dep := range effectiveJobDeps(cand) {
				if dep == curID {
					affected[cand.ID] = sp.rootJob.ID
					queue = append(queue, cand.ID)
					break
				}
			}
		}
	}
	if sp.includeSameRun {
		includeSameRunQueued(sp, affected)
	}
	evType, msg := QueueEventFailed, fmt.Sprintf("blocked: upstream step %q failed: %s", sp.rootJob.Title, sp.cause)
	if sp.targetStatus == canvasstore.QueueStatusCancelled {
		evType, msg = QueueEventCancelled, fmt.Sprintf("blocked: upstream step %q cancelled", sp.rootJob.Title)
	}
	for jid, blockerID := range affected {
		updated, err := canvasstore.UpdateQueueJob(ctx, jid, canvasstore.QueueJobUpdate{
			Status: sp.targetStatus, ErrorText: msg, BlockedByJobID: blockerID, HasBlockedBy: true,
		})
		if err != nil {
			continue
		}
		sp.byID[jid] = updated
		q.emit(jobQueueEvent(updated, evType, msg, 0, 0))
	}
}

func (q *SequentialQueue) recoverOrphanedRunning(ctx context.Context, jobs []canvasstore.QueueJob,
	byID map[string]canvasstore.QueueJob) int {
	count := 0
	for _, j := range jobs {
		if j.Status != canvasstore.QueueStatusRunning || !q.coord.isOrphanRunning(j.ID) {
			continue
		}
		reason := "interrupted: worker no longer active"
		failed, err := canvasstore.UpdateQueueJob(ctx, j.ID, canvasstore.QueueJobUpdate{
			Status: canvasstore.QueueStatusFailed, ErrorText: reason,
		})
		if err != nil {
			continue
		}
		count++
		byID[j.ID] = failed
		q.emit(jobQueueEvent(failed, QueueEventFailed, reason, 0, 0))
		failFast := strings.EqualFold(strings.TrimSpace(failed.FailPolicy), canvasstore.QueueFailPolicyFailFast)
		q.cascadeDependents(ctx, cascadeSpec{byID: byID, targetStatus: canvasstore.QueueStatusFailed,
			cause: reason, rootJob: failed, includeSameRun: failFast})
	}
	return count
}

func (q *SequentialQueue) resolveBlockedQueuedJobs(ctx context.Context, jobs []canvasstore.QueueJob,
	byID map[string]canvasstore.QueueJob) int {
	if resolved := q.resolveDependencyFailures(ctx, jobs, byID); resolved > 0 {
		return resolved
	}
	resolved := 0
	for _, j := range jobs {
		if j.Status != canvasstore.QueueStatusQueued {
			continue
		}
		msg := "blocked: dependency cycle detected among queued jobs"
		updated, err := canvasstore.UpdateQueueJob(ctx, j.ID, canvasstore.QueueJobUpdate{
			Status: canvasstore.QueueStatusFailed, ErrorText: msg,
		})
		if err == nil {
			byID[j.ID] = updated
			resolved++
			q.emit(jobQueueEvent(updated, QueueEventFailed, msg, 0, 0))
		}
	}
	return resolved
}

// resolveDependencyFailures cancels or fails queued jobs whose dependencies have terminated
// unsuccessfully and returns how many it resolved.
func (q *SequentialQueue) resolveDependencyFailures(ctx context.Context, jobs []canvasstore.QueueJob,
	byID map[string]canvasstore.QueueJob) int {
	resolved := 0
	for _, j := range jobs {
		if j.Status != canvasstore.QueueStatusQueued {
			continue
		}
		targetStatus, blockerID, errMsg := findBlockingDependency(j, byID)
		if targetStatus == "" {
			continue
		}
		updated, err := canvasstore.UpdateQueueJob(ctx, j.ID, canvasstore.QueueJobUpdate{
			Status: targetStatus, ErrorText: errMsg, BlockedByJobID: blockerID, HasBlockedBy: true,
		})
		if err != nil {
			continue
		}
		byID[j.ID] = updated
		resolved++
		evType := QueueEventFailed
		if targetStatus == canvasstore.QueueStatusCancelled {
			evType = QueueEventCancelled
		}
		q.emit(jobQueueEvent(updated, evType, errMsg, 0, 0))
	}
	return resolved
}

func findBlockingDependency(j canvasstore.QueueJob,
	byID map[string]canvasstore.QueueJob) (status, blockerID, msg string) {
	for _, dep := range effectiveJobDeps(j) {
		parent, ok := byID[dep]
		if !ok {
			return canvasstore.QueueStatusFailed, dep, fmt.Sprintf("blocked: missing upstream dependency %s", dep)
		}
		if parent.Status == canvasstore.QueueStatusFailed {
			return canvasstore.QueueStatusFailed, parent.ID, fmt.Sprintf("blocked: upstream step %q failed", parent.Title)
		}
		if parent.Status == canvasstore.QueueStatusCancelled {
			return canvasstore.QueueStatusCancelled, parent.ID, fmt.Sprintf("blocked: upstream step %q cancelled", parent.Title)
		}
	}
	return "", "", ""
}

// RetryRun re-enqueues failed/cancelled steps from a batch without redoing completed steps.
func RetryRun(ctx context.Context, boardID, runID string) (SubtreeBuildResult, error) {
	boardID, runID = strings.TrimSpace(boardID), strings.TrimSpace(runID)
	if boardID == "" || runID == "" {
		return SubtreeBuildResult{}, fmt.Errorf("fabrik: board_id and run_id are required")
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return SubtreeBuildResult{}, err
	}
	boardByID := indexJobsByID(jobs)
	var candidates []canvasstore.QueueJob
	hasBatch := false
	for _, j := range jobs {
		if strings.TrimSpace(j.RunID) == runID {
			hasBatch = true
			if j.Status == canvasstore.QueueStatusFailed || j.Status == canvasstore.QueueStatusCancelled {
				candidates = append(candidates, j)
			}
		}
	}
	if !hasBatch {
		return SubtreeBuildResult{}, fmt.Errorf("fabrik: run %s not found", runID)
	}
	if len(candidates) == 0 {
		return SubtreeBuildResult{}, fmt.Errorf("fabrik: nothing to retry in run %s", runID)
	}
	newRunID, err := store.NewHashID("cqr-")
	if err != nil {
		return SubtreeBuildResult{}, err
	}
	return enqueueRetryCandidates(ctx, boardID, newRunID, candidates, jobs, boardByID)
}

// RetryFromJob re-enqueues a job and its blocked failed/cancelled downstream dependents,
// or skips the job itself (skipSelf=true) to continue running downstream dependents.
func RetryFromJob(ctx context.Context, boardID, jobID string, skipSelf bool) (SubtreeBuildResult, error) {
	boardID, jobID = strings.TrimSpace(boardID), strings.TrimSpace(jobID)
	if boardID == "" || jobID == "" {
		return SubtreeBuildResult{}, fmt.Errorf("fabrik: board_id and job_id are required")
	}
	jobs, err := canvasstore.ListQueueJobs(ctx, boardID)
	if err != nil {
		return SubtreeBuildResult{}, err
	}
	boardByID := indexJobsByID(jobs)
	root, ok := boardByID[jobID]
	if !ok {
		return SubtreeBuildResult{}, fmt.Errorf("fabrik: queue job %s not found", jobID)
	}
	if skipSelf {
		if root.Status != canvasstore.QueueStatusFailed && root.Status != canvasstore.QueueStatusCancelled {
			return SubtreeBuildResult{}, fmt.Errorf("fabrik: only failed or cancelled jobs can be skipped (got %s)",
				root.Status)
		}
	} else if root.Status != canvasstore.QueueStatusFailed && root.Status != canvasstore.QueueStatusCancelled &&
		root.Status != canvasstore.QueueStatusDone {
		return SubtreeBuildResult{}, fmt.Errorf("fabrik: cannot retry job %s while %s", jobID, root.Status)
	}

	rootRun := strings.TrimSpace(root.RunID)
	var scope []canvasstore.QueueJob
	for _, j := range jobs {
		if rootRun != "" && strings.TrimSpace(j.RunID) != rootRun {
			continue
		}
		scope = append(scope, j)
	}
	downstream := collectRetryableDownstream(jobID, scope)
	var candidates []canvasstore.QueueJob
	if !skipSelf {
		candidates = append(candidates, root)
	}
	candidates = append(candidates, downstream...)
	if len(candidates) == 0 {
		return SubtreeBuildResult{}, fmt.Errorf("fabrik: no blocked downstream steps to continue after %s", jobID)
	}

	newRunID := ""
	if rootRun != "" || len(candidates) > 1 {
		newRunID, err = store.NewHashID("cqr-")
		if err != nil {
			return SubtreeBuildResult{}, err
		}
	}
	return enqueueRetryCandidates(ctx, boardID, newRunID, candidates, jobs, boardByID)
}

func collectRetryableDownstream(rootJobID string, scope []canvasstore.QueueJob) []canvasstore.QueueJob {
	seen := map[string]bool{rootJobID: true}
	queue := []string{rootJobID}
	var out []canvasstore.QueueJob
	for len(queue) > 0 {
		curID := queue[0]
		queue = queue[1:]
		for _, cand := range scope {
			if seen[cand.ID] {
				continue
			}
			if cand.Status != canvasstore.QueueStatusFailed && cand.Status != canvasstore.QueueStatusCancelled {
				continue
			}
			linked := strings.TrimSpace(cand.BlockedByJobID) == curID
			if !linked {
				for _, dep := range effectiveJobDeps(cand) {
					if dep == curID {
						linked = true
						break
					}
				}
			}
			if linked {
				seen[cand.ID] = true
				queue = append(queue, cand.ID)
				out = append(out, cand)
			}
		}
	}
	return out
}

func enqueueRetryCandidates(
	ctx context.Context,
	boardID, newRunID string,
	candidates []canvasstore.QueueJob,
	allJobs []canvasstore.QueueJob,
	boardByID map[string]canvasstore.QueueJob,
) (SubtreeBuildResult, error) {
	ordered := topoSortRetryCandidates(candidates)
	activeByThought := indexLatestActiveByThought(allJobs)
	var out []canvasstore.QueueJob
	oldToNew := map[string]string{}
	for _, j := range ordered {
		newDeps := resolveRetryDeps(j, oldToNew, boardByID, activeByThought)
		primaryDep := ""
		if len(newDeps) > 0 {
			primaryDep = newDeps[0]
		}
		job, err := EnqueueAuto(ctx, boardID, canvasstore.QueueJobInput{
			RepoPath: j.RepoPath, ThoughtID: derefStr(j.ThoughtID), IssueID: derefStr(j.IssueID),
			Title: j.Title, Kind: j.Kind, Lane: j.Lane, Provider: j.Provider, Model: j.Model,
			Status: canvasstore.QueueStatusQueued, RunID: newRunID, DependsOnJobID: primaryDep,
			DependsOnJobIDs: newDeps, StepIndex: j.StepIndex, Wave: j.Wave,
			FailPolicy: j.FailPolicy, Isolation: j.Isolation,
			Agent: j.Agent, AllowedSubagents: append([]string(nil), j.AllowedSubagents...),
			SubagentModels: canvasstore.CloneSubagentModels(j.SubagentModels),
		})
		if err != nil {
			return SubtreeBuildResult{}, err
		}
		oldToNew[j.ID] = job.ID
		out = append(out, job)
	}
	return SubtreeBuildResult{RunID: newRunID, Jobs: out}, nil
}

func indexLatestActiveByThought(jobs []canvasstore.QueueJob) map[string]string {
	out := map[string]string{}
	chronological := append([]canvasstore.QueueJob(nil), jobs...)
	sort.SliceStable(chronological, func(i, k int) bool {
		if chronological[i].CreatedAt != chronological[k].CreatedAt {
			return chronological[i].CreatedAt < chronological[k].CreatedAt
		}
		return chronological[i].Position < chronological[k].Position
	})
	for _, j := range chronological {
		if j.Status != canvasstore.QueueStatusQueued && j.Status != canvasstore.QueueStatusRunning {
			continue
		}
		if tid := derefStr(j.ThoughtID); tid != "" {
			out[tid] = j.ID
		}
	}
	return out
}

func resolveRetryDeps(
	j canvasstore.QueueJob,
	oldToNew map[string]string,
	boardByID map[string]canvasstore.QueueJob,
	activeByThought map[string]string,
) []string {
	var newDeps []string
	seen := map[string]bool{}
	addDep := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			newDeps = append(newDeps, id)
		}
	}
	for _, oldDep := range effectiveJobDeps(j) {
		if mapped, ok := oldToNew[oldDep]; ok {
			addDep(mapped)
			continue
		}
		prev, exists := boardByID[oldDep]
		if !exists {
			continue
		}
		switch prev.Status {
		case canvasstore.QueueStatusQueued, canvasstore.QueueStatusRunning:
			addDep(oldDep)
		case canvasstore.QueueStatusFailed, canvasstore.QueueStatusCancelled:
			if tid := derefStr(prev.ThoughtID); tid != "" {
				if activeID := activeByThought[tid]; activeID != "" {
					addDep(activeID)
				}
			}
		}
	}
	return newDeps
}

func topoSortRetryCandidates(candidates []canvasstore.QueueJob) []canvasstore.QueueJob {
	byID := indexJobsByID(candidates)
	inDeg := make(map[string]int, len(candidates))
	succs := make(map[string][]string, len(candidates))
	for _, j := range candidates {
		seenDep := map[string]bool{}
		for _, dep := range effectiveJobDeps(j) {
			if _, ok := byID[dep]; ok && dep != j.ID && !seenDep[dep] {
				seenDep[dep] = true
				inDeg[j.ID]++
				succs[dep] = append(succs[dep], j.ID)
			}
		}
		if blk := strings.TrimSpace(j.BlockedByJobID); blk != "" {
			if _, ok := byID[blk]; ok && blk != j.ID && !seenDep[blk] {
				seenDep[blk] = true
				inDeg[j.ID]++
				succs[blk] = append(succs[blk], j.ID)
			}
		}
	}
	var ready []canvasstore.QueueJob
	for _, j := range candidates {
		if inDeg[j.ID] == 0 {
			ready = append(ready, j)
		}
	}
	sortReady := func() {
		sort.SliceStable(ready, func(i, k int) bool { return queueJobOrderLess(ready[i], ready[k]) })
	}
	sortReady()
	ordered := make([]canvasstore.QueueJob, 0, len(candidates))
	seen := map[string]bool{}
	for len(ordered) < len(candidates) {
		if len(ready) == 0 {
			for _, j := range candidates {
				if !seen[j.ID] {
					ready = append(ready, j)
				}
			}
			sortReady()
		}
		cur := ready[0]
		ready = ready[1:]
		if seen[cur.ID] {
			continue
		}
		seen[cur.ID] = true
		ordered = append(ordered, cur)
		for _, nxtID := range succs[cur.ID] {
			inDeg[nxtID]--
			if inDeg[nxtID] <= 0 && !seen[nxtID] {
				ready = append(ready, byID[nxtID])
			}
		}
		sortReady()
	}
	return ordered
}
