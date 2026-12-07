package main

import (
	"context"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// CanvasDropUpdatedEvent is emitted after triage/apply.
type CanvasDropUpdatedEvent struct {
	BoardID string `json:"board_id"`
	Count   int    `json:"count"`
}

// CanvasQueueUpdatedEvent is emitted per queue job event during process.
type CanvasQueueUpdatedEvent struct {
	SubagentModels   map[string]string `json:"subagent_models,omitempty"`
	Model            string            `json:"model,omitempty"`
	Message          string            `json:"message,omitempty"`
	ThoughtID        string            `json:"thought_id,omitempty"`
	IssueID          string            `json:"issue_id,omitempty"`
	Event            string            `json:"event"`
	Status           string            `json:"status"`
	BoardID          string            `json:"board_id"`
	Title            string            `json:"title,omitempty"`
	Kind             string            `json:"kind,omitempty"`
	Lane             string            `json:"lane,omitempty"`
	JobID            string            `json:"job_id"`
	Provider         string            `json:"provider,omitempty"`
	BlockedByJobID   string            `json:"blocked_by_job_id,omitempty"`
	Agent            string            `json:"agent,omitempty"`
	RepoPath         string            `json:"repo_path,omitempty"`
	RunID            string            `json:"run_id,omitempty"`
	AllowedSubagents []string          `json:"allowed_subagents,omitempty"`
	DependsOnJobIDs  []string          `json:"depends_on_job_ids,omitempty"`
	Wave             int               `json:"wave,omitempty"`
	QueueIndex       int               `json:"queue_index,omitempty"`
	QueueTotal       int               `json:"queue_total,omitempty"`
	TokensIn         int               `json:"tokens_in,omitempty"`
	TokensOut        int               `json:"tokens_out,omitempty"`
	Paused           bool              `json:"paused,omitempty"`
}

// CanvasQueueStreamEvent is emitted for each live PatchEvent from an active queue execution.
type CanvasQueueStreamEvent struct {
	Event      *CanvasPatchEvent `json:"event,omitempty"`
	BoardID    string            `json:"board_id"`
	JobID      string            `json:"job_id"`
	Phase      string            `json:"phase,omitempty"`
	Provider   string            `json:"provider,omitempty"`
	Model      string            `json:"model,omitempty"`
	Index      int               `json:"index"`
	QueueIndex int               `json:"queue_index,omitempty"`
	QueueTotal int               `json:"queue_total,omitempty"`
	TokensIn   int               `json:"tokens_in,omitempty"`
	TokensOut  int               `json:"tokens_out,omitempty"`
}

// CanvasImproveUpdatedEvent is emitted after scan/import.
type CanvasImproveUpdatedEvent struct {
	BoardID string `json:"board_id"`
	Count   int    `json:"count"`
}

// CanvasOutcomeReadyEvent is emitted after a roll-up completes.
type CanvasOutcomeReadyEvent struct {
	BoardID         string `json:"board_id"`
	OutcomeID       string `json:"outcome_id"`
	TargetThoughtID string `json:"target_thought_id,omitempty"`
}

// SchedulerService exposes the Loop Factory CRUD, dual queue scheduler, triage, rollup, improve, and Gantt RPCs.
type SchedulerService struct {
	emit events.Emitter

	// continuation wakes origin chat threads when a dispatched run finishes.
	// Set by coreServices wiring; nil disables the wake (passive summaries
	// only). notifiedRuns dedupes one wake per run_id.
	continuation *canvasapi.ChatContinuationService
	runMu        sync.Mutex
	notifiedRuns map[string]bool
}

func queueJobIDs(job CanvasQueueJob) (thoughtID, issueID string) {
	if job.ThoughtID != nil {
		thoughtID = *job.ThoughtID
	}
	if job.IssueID != nil {
		issueID = *job.IssueID
	}
	return thoughtID, issueID
}

func resolveBoardRepoPath(boardID, jobRepoPath string) string {
	if jobRepoPath != "" {
		return jobRepoPath
	}
	if boardID == "" {
		return ""
	}
	board, err := canvasapi.GetBoard(boardID)
	if err != nil || board.ProjectID == "" {
		return ""
	}
	proj, err := canvasapi.GetProject(board.ProjectID)
	if err == nil && proj.RepoPath != nil {
		return *proj.RepoPath
	}
	return ""
}

func (s *SchedulerService) emitQueueJob(eventName string, job CanvasQueueJob) {
	thID, issID := queueJobIDs(job)
	s.emit.Emit(CanvasEventQueueUpdated, CanvasQueueUpdatedEvent{
		BoardID:          job.BoardID,
		RepoPath:         resolveBoardRepoPath(job.BoardID, job.RepoPath),
		JobID:            job.ID,
		ThoughtID:        thID,
		IssueID:          issID,
		Event:            eventName,
		Status:           job.Status,
		Title:            job.Title,
		Kind:             job.Kind,
		Provider:         job.Provider,
		Model:            job.Model,
		Agent:            job.Agent,
		AllowedSubagents: job.AllowedSubagents,
		SubagentModels:   job.SubagentModels,
	})
}

func (s *SchedulerService) emitEvent(ev CanvasSchedulerEvent) {
	if ev.Event == canvasapi.SchedulerEventStream && ev.StreamEvent != nil {
		s.emit.Emit(CanvasEventQueueStream, CanvasQueueStreamEvent{
			BoardID:    ev.BoardID,
			JobID:      ev.JobID,
			Index:      ev.StreamIndex,
			Phase:      ev.Phase,
			Provider:   ev.Provider,
			Model:      ev.Model,
			QueueIndex: ev.QueueIndex,
			QueueTotal: ev.QueueTotal,
			TokensIn:   ev.TokensIn,
			TokensOut:  ev.TokensOut,
			Event:      ev.StreamEvent,
		})
		return
	}
	thID, issID := queueJobIDs(ev.Job)
	s.emit.Emit(CanvasEventQueueUpdated, CanvasQueueUpdatedEvent{
		BoardID:          ev.BoardID,
		RepoPath:         resolveBoardRepoPath(ev.BoardID, ev.Job.RepoPath),
		JobID:            ev.JobID,
		ThoughtID:        thID,
		IssueID:          issID,
		Event:            ev.Event,
		Status:           ev.Status,
		Message:          ev.Message,
		Title:            ev.Job.Title,
		Kind:             ev.Kind,
		Lane:             ev.Lane,
		Provider:         ev.Provider,
		Model:            ev.Model,
		Agent:            ev.Agent,
		AllowedSubagents: ev.AllowedSubagents,
		SubagentModels:   ev.SubagentModels,
		RunID:            ev.RunID,
		Wave:             ev.Wave,
		BlockedByJobID:   ev.BlockedByJobID,
		DependsOnJobIDs:  ev.DependsOnJobIDs,
		Paused:           ev.Paused,
		QueueIndex:       ev.QueueIndex,
		QueueTotal:       ev.QueueTotal,
		TokensIn:         ev.TokensIn,
		TokensOut:        ev.TokensOut,
	})
	s.maybeNotifyRunFinished(ev.BoardID, ev.Job)
}

// maybeNotifyRunFinished wakes the origin chat thread once its dispatched run
// reaches a terminal state on every job. Jobs without origin_session_id (headless
// CLI) are ignored. Deduped per run_id so multi-job runs notify exactly once;
// the continuation's own dedupe_key makes redelivery idempotent regardless.
func (s *SchedulerService) maybeNotifyRunFinished(boardID string, job CanvasQueueJob) {
	runID := strings.TrimSpace(job.RunID)
	origin := strings.TrimSpace(job.OriginSessionID)
	if runID == "" || origin == "" || s.continuation == nil {
		return
	}
	switch strings.TrimSpace(job.Status) {
	case canvasapi.QueueStatusDone, canvasapi.QueueStatusFailed, canvasapi.QueueStatusCancelled:
	default:
		return
	}
	s.runMu.Lock()
	if s.notifiedRuns == nil {
		s.notifiedRuns = map[string]bool{}
	}
	if s.notifiedRuns[runID] {
		s.runMu.Unlock()
		return
	}
	s.runMu.Unlock()

	jobs, err := canvasapi.ListQueueJobs(boardID)
	if err != nil {
		return
	}
	var runJobs []CanvasQueueJob
	for _, j := range jobs {
		if strings.TrimSpace(j.RunID) == runID {
			runJobs = append(runJobs, j)
		}
	}
	if len(runJobs) == 0 {
		return
	}
	summary := canvasapi.BuildRunSummary{RunID: runID}
	terminal := 0
	for _, j := range runJobs {
		switch strings.TrimSpace(j.Status) {
		case canvasapi.QueueStatusDone:
			summary.JobsDone++
			terminal++
		case canvasapi.QueueStatusFailed:
			summary.JobsFailed++
			terminal++
			if summary.ErrorText == "" {
				summary.ErrorText = strings.TrimSpace(j.ErrorText)
			}
			if summary.Title == "" {
				summary.Title = strings.TrimSpace(j.Title)
			}
		case canvasapi.QueueStatusCancelled:
			terminal++
		}
	}
	summary.JobsTotal = len(runJobs)
	if terminal < len(runJobs) {
		return // run still in flight: a later terminal event retries.
	}
	switch {
	case summary.JobsFailed > 0:
		summary.Status = "failed"
	case summary.JobsDone == len(runJobs):
		summary.Status = "done"
	default:
		summary.Status = "cancelled"
	}
	s.runMu.Lock()
	if s.notifiedRuns[runID] {
		s.runMu.Unlock()
		return
	}
	s.notifiedRuns[runID] = true
	cont := s.continuation
	s.runMu.Unlock()
	_ = cont.OnRunFinished(context.Background(), boardID, origin, runID, summary)
}

func (s *SchedulerService) Rollup(
	boardID, discussThoughtID, targetThoughtID, summary, sessionID string,
	persistMemory bool,
	memoryTitle string,
) (*CanvasOutcome, error) {
	out, err := canvasapi.SchedulerRollup(
		boardID, discussThoughtID, targetThoughtID, summary, sessionID, persistMemory, memoryTitle,
	)
	if err != nil {
		return nil, err
	}
	target := ""
	if out.TargetThoughtID != nil {
		target = *out.TargetThoughtID
	}
	s.emit.Emit(CanvasEventOutcomeReady, CanvasOutcomeReadyEvent{
		BoardID: out.BoardID, OutcomeID: out.ID, TargetThoughtID: target,
	})
	return &out, nil
}

func (s *SchedulerService) Triage(boardID string) ([]CanvasTriageSuggestion, error) {
	out, err := canvasapi.SchedulerTriage(boardID)
	if err != nil {
		return nil, err
	}
	out = nonNilSlice(out)
	s.emit.Emit(CanvasEventDropUpdated, CanvasDropUpdatedEvent{BoardID: boardID, Count: len(out)})
	return out, nil
}

func (s *SchedulerService) ApplyTriage(boardID string, suggestions []CanvasTriageSuggestion) error {
	if suggestions == nil {
		suggestions = []CanvasTriageSuggestion{}
	}
	if err := canvasapi.SchedulerApplyTriage(boardID, suggestions); err != nil {
		return err
	}
	s.emit.Emit(CanvasEventDropUpdated, CanvasDropUpdatedEvent{BoardID: boardID, Count: len(suggestions)})
	return nil
}

func (s *SchedulerService) EnqueueSubtreeBuild(
	boardID string,
	in canvasapi.SubtreeBuildInput,
) (*canvasapi.SubtreeBuildResult, error) {
	out, err := canvasapi.SchedulerEnqueueSubtreeBuild(boardID, in)
	if err != nil {
		return nil, err
	}
	for _, q := range out.Jobs {
		s.emitQueueJob("queued", q)
	}
	return &out, nil
}

func (s *SchedulerService) RetryRun(boardID, runID string) (*canvasapi.SubtreeBuildResult, error) {
	out, err := canvasapi.SchedulerRetryRun(boardID, runID)
	if err != nil {
		return nil, err
	}
	for _, q := range out.Jobs {
		s.emitQueueJob("queued", q)
	}
	return &out, nil
}

func (s *SchedulerService) RetryFromJob(boardID, jobID string, skipSelf bool) (*canvasapi.SubtreeBuildResult, error) {
	out, err := canvasapi.SchedulerRetryFromJob(boardID, jobID, skipSelf)
	if err != nil {
		return nil, err
	}
	for _, q := range out.Jobs {
		s.emitQueueJob("queued", q)
	}
	return &out, nil
}

func (s *SchedulerService) StartBoard(boardID string) {
	canvasapi.SchedulerStartBoard(boardID, s.emitEvent)
}

func (s *SchedulerService) PauseBoard(boardID string, cancelActive bool) (*CanvasBoardQueueState, error) {
	st, err := canvasapi.SchedulerPauseBoard(boardID, cancelActive)
	if err != nil {
		return nil, err
	}
	s.emit.Emit(CanvasEventQueueUpdated, CanvasQueueUpdatedEvent{
		BoardID: st.BoardID,
		Event:   canvasapi.SchedulerEventBoardState,
		Status:  "paused",
		Paused:  st.Paused,
	})
	return &st, nil
}

func (s *SchedulerService) ResumeBoard(boardID string) (*CanvasBoardQueueState, error) {
	st, err := canvasapi.SchedulerResumeBoard(boardID)
	if err != nil {
		return nil, err
	}
	s.emit.Emit(CanvasEventQueueUpdated, CanvasQueueUpdatedEvent{
		BoardID: st.BoardID,
		Event:   canvasapi.SchedulerEventBoardState,
		Status:  "resumed",
		Paused:  st.Paused,
	})
	if st.QueuedCount > 0 && !st.Running {
		s.StartBoard(boardID)
	}
	return &st, nil
}

func (s *SchedulerService) GetBoardState(boardID string) (*CanvasBoardQueueState, error) {
	st, err := canvasapi.SchedulerGetBoardQueueState(boardID)
	if err != nil {
		return nil, err
	}
	return &st, nil
}

func (s *SchedulerService) RecoverOrphans() (int, error) {
	return canvasapi.SchedulerRecoverOrphans()
}

func (s *SchedulerService) Enqueue(boardID string, in CanvasQueueJobInput) (*CanvasQueueJob, error) {
	q, err := canvasapi.SchedulerEnqueue(boardID, in)
	if err != nil {
		return nil, err
	}
	s.emitQueueJob("queued", q)
	return &q, nil
}

func (s *SchedulerService) PreviewJob(jobID string) (*CanvasQueueJobPreview, error) {
	prev, err := canvasapi.SchedulerPreviewJob(jobID)
	if err != nil {
		return nil, err
	}
	return &prev, nil
}

func (s *SchedulerService) CancelJob(jobID string) error {
	if err := canvasapi.SchedulerCancelJob(jobID); err != nil {
		return err
	}
	if job, gerr := canvasapi.GetQueueJob(jobID); gerr == nil {
		s.emitQueueJob("cancelled", job)
	}
	return nil
}

func (s *SchedulerService) ProcessBoard(boardID string) error {
	return canvasapi.SchedulerProcessBoard(boardID, s.emitEvent)
}

func (s *SchedulerService) ScanImprove(boardID, repoPath string) ([]CanvasImproveItem, error) {
	out, err := canvasapi.SchedulerScanImprove(boardID, repoPath)
	if err != nil {
		return nil, err
	}
	out = nonNilSlice(out)
	s.emit.Emit(CanvasEventImproveUpdated, CanvasImproveUpdatedEvent{BoardID: boardID, Count: len(out)})
	return out, nil
}

func (s *SchedulerService) DeepScanImprove(boardID, repoPath, provider, model string) ([]CanvasImproveItem, error) {
	out, err := canvasapi.SchedulerDeepScanImprove(boardID, repoPath, provider, model)
	if err != nil {
		return nil, err
	}
	out = nonNilSlice(out)
	s.emit.Emit(CanvasEventImproveUpdated, CanvasImproveUpdatedEvent{BoardID: boardID, Count: len(out)})
	return out, nil
}

func (s *SchedulerService) ImportImprove(
	boardID, improveID string,
	createIssue bool,
	repoPath string,
) (*CanvasThought, error) {
	th, err := canvasapi.SchedulerImportImprove(boardID, improveID, createIssue, repoPath)
	if err != nil {
		return nil, err
	}
	s.emit.Emit(CanvasEventImproveUpdated, CanvasImproveUpdatedEvent{BoardID: boardID, Count: 1})
	return &th, nil
}

func (s *SchedulerService) OpenIssueAsRoot(boardID, repoPath, issueID string) (*CanvasThought, error) {
	th, err := canvasapi.SchedulerOpenIssueAsRoot(boardID, repoPath, issueID)
	if err != nil {
		return nil, err
	}
	s.emit.Emit(CanvasEventQueueUpdated, CanvasQueueUpdatedEvent{
		BoardID:   th.BoardID,
		ThoughtID: th.ID,
		Event:     "open-issue-as-root",
		Status:    th.Kind,
	})
	return &th, nil
}

func (s *SchedulerService) FeatureGantt(boardID, rootThoughtID string) (*CanvasFeatureGanttSnap, error) {
	snap, err := canvasapi.SchedulerFeatureGantt(boardID, rootThoughtID)
	if err != nil {
		return nil, err
	}
	snap.AvailableRoots = nonNilSlice(snap.AvailableRoots)
	snap.Nodes = nonNilSlice(snap.Nodes)
	snap.Bars = nonNilSlice(snap.Bars)
	snap.Milestones = nonNilSlice(snap.Milestones)
	snap.Dependencies = nonNilSlice(snap.Dependencies)
	snap.Runs = nonNilSlice(snap.Runs)
	return &snap, nil
}

// ListNextAlerts returns non-retryable failed runs + squad escalations for the Next inbox.
func (s *SchedulerService) ListNextAlerts(repo string) ([]canvasapi.NextAlert, error) {
	return sliceResult(canvasapi.ListNextAlerts(context.Background(), repo))
}

// SnoozeTriageItem snoozes a Next inbox item until snoozedUntil (RFC3339).
func (s *SchedulerService) SnoozeTriageItem(repo, itemKey, snoozedUntil string) error {
	return canvasapi.SnoozeTriageItem(context.Background(), itemKey, snoozedUntil)
}

// UnsnoozeTriageItem clears a snooze.
func (s *SchedulerService) UnsnoozeTriageItem(repo, itemKey string) error {
	return canvasapi.UnsnoozeTriageItem(context.Background(), itemKey)
}
