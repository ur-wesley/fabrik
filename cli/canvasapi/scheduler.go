package canvasapi

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvashandoff"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

// Public scheduler type aliases: identical JSON shapes to the store structs.
type (
	SchedulerTriageSuggestion = scheduler.TriageSuggestion
	SchedulerRollupOptions    = scheduler.RollupOptions
	SchedulerQueueEvent       = scheduler.QueueEvent
	BoardQueueState           = scheduler.BoardQueueState
	SubtreeBuildInput         = scheduler.SubtreeBuildInput
	SubtreeBuildResult        = scheduler.SubtreeBuildResult
	RunContextReceipt         = canvasstore.RunContextReceipt
)

// QueueJobPreview carries the pre-execution preview of a queued job.
type QueueJobPreview struct {
	SubagentModels    map[string]string `json:"subagent_models,omitempty"`
	RunID             string            `json:"run_id,omitempty"`
	PromptMarkdown    string            `json:"prompt_markdown"`
	Status            string            `json:"status"`
	Provider          string            `json:"provider"`
	Model             string            `json:"model"`
	Agent             string            `json:"agent,omitempty"`
	JobID             string            `json:"job_id"`
	Kind              string            `json:"kind"`
	FastSubagentModel string            `json:"fast_subagent_model,omitempty"`
	IssueTitle        string            `json:"issue_title,omitempty"`
	Lane              string            `json:"lane"`
	RepoPath          string            `json:"repo_path"`
	ThoughtID         string            `json:"thought_id,omitempty"`
	Isolation         string            `json:"isolation,omitempty"`
	IssueAcceptance   string            `json:"issue_acceptance,omitempty"`
	BlockedByJobID    string            `json:"blocked_by_job_id,omitempty"`
	IssueStatus       string            `json:"issue_status,omitempty"`
	ThoughtTitle      string            `json:"thought_title,omitempty"`
	ThoughtKind       string            `json:"thought_kind,omitempty"`
	IssueID           string            `json:"issue_id,omitempty"`
	AllowedSubagents  []string          `json:"allowed_subagents,omitempty"`
	DependsOnJobIDs   []string          `json:"depends_on_job_ids,omitempty"`
	Wave              int               `json:"wave"`
	MaxRetries        int               `json:"max_retries,omitempty"`
}

// Scheduler event kind constants (mirrors).
const (
	SchedulerEventQueued       = scheduler.QueueEventQueued
	SchedulerEventRunning      = scheduler.QueueEventRunning
	SchedulerEventLog          = scheduler.QueueEventLog
	SchedulerEventDiff         = scheduler.QueueEventDiff
	SchedulerEventStream       = scheduler.QueueEventStream
	SchedulerEventProgress     = scheduler.QueueEventProgress
	SchedulerEventDone         = scheduler.QueueEventDone
	SchedulerEventFailed       = scheduler.QueueEventFailed
	SchedulerEventCancelled    = scheduler.QueueEventCancelled
	SchedulerEventIssueClaimed = scheduler.QueueEventIssueClaimed
	SchedulerEventIssueClosed  = scheduler.QueueEventIssueClosed
	SchedulerEventBoardState   = scheduler.QueueEventBoardState

	SchedulerTriageCluster    = scheduler.TriageActionCluster
	SchedulerTriageNewRoot    = scheduler.TriageActionNewRoot
	SchedulerTriageConstraint = scheduler.TriageActionConstraint
	SchedulerTriageContext    = scheduler.TriageActionContext
	SchedulerTriageTask       = scheduler.TriageActionTask
)

type parallelPoolHolder struct {
	pool *scheduler.ParallelPool
	mu   sync.Mutex
}

func (h *parallelPoolHolder) get() *scheduler.ParallelPool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pool == nil {
		h.pool = scheduler.NewParallelPool(4)
	}
	return h.pool
}

//nolint:gochecknoglobals // pool holder is intentionally process-wide and mutex-guarded.
var defaultPoolHolder = &parallelPoolHolder{}

// SchedulerIsParallelKind reports whether kind belongs on the parallel pool.
func SchedulerIsParallelKind(kind string) bool { return scheduler.IsParallelKind(kind) }

// SchedulerIsSequentialKind reports whether kind belongs on the FIFO queue.
func SchedulerIsSequentialKind(kind string) bool { return scheduler.IsSequentialKind(kind) }

// NewSchedulerParallelPool builds a bounded parallel pool (n <= 0 => 4).
func NewSchedulerParallelPool(concurrency int) *scheduler.ParallelPool {
	return scheduler.NewParallelPool(concurrency)
}

// resolveQueueProviderAndModel resolves the provider/model a queue job, workflow
// node or delegation target runs on. Defaults only fill gaps: an explicit
// provider (built-in driver or agent instance) and an explicit model are never
// replaced. An unresolvable explicit provider is returned unchanged so
// providerFor can report it with its "did you mean" suggestions instead of
// silently falling back to the default provider.
func resolveQueueProviderAndModel(ctx context.Context, provider, model string) (string, string) {
	p, m := strings.TrimSpace(provider), strings.TrimSpace(model)
	cfg, cfgErr := canvasstore.GetCanvasConfig(ctx)
	if p == "" {
		if cfgErr == nil && strings.TrimSpace(cfg.ACP.DefaultProvider) != "" {
			p = strings.TrimSpace(cfg.ACP.DefaultProvider)
		} else {
			p = canvasstore.ACPProviderOpenCode
		}
	}
	if cfgErr == nil {
		if id, isInstance, err := resolveProviderOrInstanceIn(cfg, p); err == nil {
			p = id
			if isInstance && m == "" {
				inst, _ := AgentInstance(cfg, id)
				m = strings.TrimSpace(inst.DefaultModel)
			}
		}
	} else if pNorm, err := canvasacp.NormalizeProvider(p); err == nil {
		p = string(pNorm)
	}
	if m == "" && cfgErr == nil {
		if pc, ok := cfg.ACP.Providers[p]; ok {
			m = strings.TrimSpace(pc.DefaultModel)
		}
	}
	if m == "" && os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		m = canvasacp.DefaultFakeModels[0].ID
	}
	if m == "" {
		if models, err := ListModels(ctx, p); err == nil && len(models) > 0 {
			m = strings.TrimSpace(models[0].ID)
		}
	}
	return p, m
}

type resolvedOrchestration struct {
	subagentModels map[string]string
	agent          string
	fastModel      string
	subagents      []string
	maxRetries     int
}

func resolveQueueOrchestration(
	ctx context.Context,
	kind, agent string,
	subagents []string,
	subagentModels map[string]string,
) resolvedOrchestration {
	k := strings.ToLower(strings.TrimSpace(kind))
	switch k {
	case canvasstore.QueueKindVerify:
		return resolvedOrchestration{agent: "queue-verify"}
	case canvasstore.QueueKindDiscuss, canvasstore.QueueKindThread:
		return resolvedOrchestration{agent: "discuss"}
	case canvasstore.QueueKindImprove, canvasstore.QueueKindDropTriage:
		return resolvedOrchestration{}
	}
	cfg, cfgErr := canvasstore.GetCanvasConfig(ctx)
	ag := strings.ToLower(strings.TrimSpace(agent))
	agentWasExplicit := ag != ""
	if !agentWasExplicit {
		if cfgErr == nil && strings.TrimSpace(cfg.Build.DefaultOrchestrator) != "" {
			ag = cfg.Build.DefaultOrchestrator
		} else {
			ag = canvasstore.BuildAgentOrchestrator
		}
	}
	var subs []string
	if subagents != nil {
		if norm, err := canvasstore.NormalizeAllowedSubagents(subagents); err == nil {
			subs = norm
		}
	} else if cfgErr == nil && cfg.Build.DefaultSubagents != nil {
		subs = append([]string(nil), cfg.Build.DefaultSubagents...)
	} else {
		subs = []string{"explore", "builder", "tester", "reviewer"}
	}
	var resolvedModels map[string]string
	if subagentModels != nil {
		resolvedModels = canvasstore.SanitizeSubagentModels(subagentModels)
	} else if !agentWasExplicit && cfgErr == nil && len(cfg.Build.SubagentModels) > 0 {
		resolvedModels = canvasstore.CloneSubagentModels(cfg.Build.SubagentModels)
	}
	if len(resolvedModels) == 0 {
		resolvedModels = nil
	}
	var fastModel string
	maxRetries := 2
	if cfgErr == nil {
		fastModel = strings.TrimSpace(cfg.Build.FastSubagentModel)
		maxRetries = cfg.Build.MaxRetries
	}
	return resolvedOrchestration{
		agent:          ag,
		subagents:      subs,
		subagentModels: resolvedModels,
		fastModel:      fastModel,
		maxRetries:     maxRetries,
	}
}

// SchedulerEnqueue persists one build/verify or parallel job.
func SchedulerEnqueue(boardID string, in canvasstore.QueueJobInput) (canvasstore.QueueJob, error) {
	ctx := background()
	in.Provider, in.Model = resolveQueueProviderAndModel(ctx, in.Provider, in.Model)
	kind, err := canvasstore.NormalizeQueueKind(in.Kind)
	if err == nil && kind == canvasstore.QueueKindBuild {
		res := resolveQueueOrchestration(ctx, kind, in.Agent, in.AllowedSubagents, in.SubagentModels)
		in.Agent = res.agent
		in.AllowedSubagents = res.subagents
		in.SubagentModels = res.subagentModels
	}
	return scheduler.EnqueueAuto(ctx, boardID, in)
}

func SchedulerPauseBoard(boardID string, cancelActive bool) (BoardQueueState, error) {
	return scheduler.PauseBoard(background(), boardID, cancelActive)
}

func SchedulerResumeBoard(boardID string) (BoardQueueState, error) {
	return scheduler.ResumeBoard(background(), boardID)
}

func SchedulerGetBoardQueueState(boardID string) (BoardQueueState, error) {
	return scheduler.GetBoardQueueState(background(), boardID)
}

func SchedulerRecoverOrphans() (int, error) {
	return scheduler.RecoverOrphanedRunningJobs(background())
}

func SchedulerShutdown() int {
	return scheduler.ShutdownAllActiveJobs(background())
}

func SchedulerEnqueueSubtreeBuild(boardID string, in SubtreeBuildInput) (SubtreeBuildResult, error) {
	ctx := background()
	in.Provider, in.Model = resolveQueueProviderAndModel(ctx, in.Provider, in.Model)
	res := resolveQueueOrchestration(ctx, canvasstore.QueueKindBuild, in.Agent, in.AllowedSubagents, in.SubagentModels)
	in.Agent = res.agent
	in.AllowedSubagents = res.subagents
	in.SubagentModels = res.subagentModels
	return scheduler.PlanAndEnqueueSubtreeBuild(ctx, boardID, in)
}

func SchedulerRetryRun(boardID, runID string) (SubtreeBuildResult, error) {
	return scheduler.RetryRun(background(), boardID, runID)
}

func SchedulerRetryFromJob(boardID, jobID string, skipSelf bool) (SubtreeBuildResult, error) {
	return scheduler.RetryFromJob(background(), boardID, jobID, skipSelf)
}

func SchedulerQueueExecutor() scheduler.JobExecutor {
	return executeQueueJob
}

func SchedulerStartBoard(boardID string, onEvent func(SchedulerQueueEvent)) {
	go func() {
		if err := SchedulerProcessBoard(boardID, onEvent); err != nil && onEvent != nil {
			onEvent(SchedulerQueueEvent{
				BoardID: boardID,
				Event:   scheduler.QueueEventLog,
				Message: err.Error(),
			})
		}
	}()
}

func SchedulerPreviewJob(jobID string) (QueueJobPreview, error) {
	ctx := background()
	job, err := canvasstore.GetQueueJob(ctx, jobID)
	if err != nil {
		return QueueJobPreview{}, err
	}
	prov, mod := resolveQueueProviderAndModel(ctx, job.Provider, job.Model)
	prev, prompt := buildQueueJobContext(ctx, job, prov, mod)
	prev.PromptMarkdown = prompt
	return prev, nil
}

func SchedulerCancelJob(jobID string) error {
	ctx := background()
	id := strings.TrimSpace(jobID)
	if id == "" {
		return fmt.Errorf("fabrik: queue job id is required")
	}
	if scheduler.CancelActiveJob(id) {
		return nil
	}
	_, _, err := canvasstore.CancelQueueJobIfActive(ctx, id, "cancelled")
	return err
}

func SchedulerProcessBoard(boardID string, onEvent func(SchedulerQueueEvent)) error {
	q := scheduler.NewSequentialQueue(onEvent, executeQueueJob)
	q.SetParallelPool(defaultPoolHolder.get())
	q.SetParallelExecutor(executeQueueJob)
	q.SetImproveDeepScanner(SchedulerDeepScanImproveCtx)
	q.SetPostBuildImprove(true)
	return q.ProcessBoard(background(), boardID)
}

func buildQueueJobContext(
	ctx context.Context,
	job canvasstore.QueueJob,
	provider, model string,
) (QueueJobPreview, string) {
	res := resolveQueueOrchestration(ctx, job.Kind, job.Agent, job.AllowedSubagents, job.SubagentModels)
	prev := QueueJobPreview{
		JobID: job.ID, Kind: job.Kind, Lane: job.Lane, Status: job.Status,
		Provider: provider, Model: model,
		Agent: res.agent, AllowedSubagents: res.subagents,
		SubagentModels: res.subagentModels, FastSubagentModel: res.fastModel, MaxRetries: res.maxRetries,
		RepoPath: strings.TrimSpace(job.RepoPath),
		RunID:    job.RunID, Wave: job.Wave, Isolation: job.Isolation,
		DependsOnJobIDs: job.DependsOnJobIDs, BlockedByJobID: job.BlockedByJobID,
	}
	if prev.RepoPath == "" {
		if board, err := canvasstore.GetBoard(ctx, job.BoardID); err == nil {
			if proj, err := canvasstore.GetProject(ctx, board.ProjectID); err == nil && proj.RepoPath != nil {
				prev.RepoPath = strings.TrimSpace(*proj.RepoPath)
			}
		}
	}
	if job.ThoughtID != nil && strings.TrimSpace(*job.ThoughtID) != "" {
		prev.ThoughtID = strings.TrimSpace(*job.ThoughtID)
		if th, err := canvasstore.GetThought(ctx, prev.ThoughtID); err == nil {
			prev.ThoughtTitle, prev.ThoughtKind = th.Title, th.Kind
		}
	}
	issueBody := attachPreviewIssue(ctx, &prev, job)
	var prompt strings.Builder
	if prev.ThoughtID != "" {
		if md, _, err := canvashandoff.CompileContextPacket(ctx, prev.ThoughtID); err == nil && strings.TrimSpace(md) != "" {
			prompt.WriteString(strings.TrimSpace(md))
			prompt.WriteString("\n\n")
		}
	}
	if prev.IssueID != "" {
		fmt.Fprintf(&prompt, "## Linked Issue: %s\n\n", prev.IssueID)
		if prev.IssueTitle != "" {
			fmt.Fprintf(&prompt, "**Title:** %s\n\n", prev.IssueTitle)
		}
		if strings.TrimSpace(issueBody) != "" {
			prompt.WriteString(strings.TrimSpace(issueBody) + "\n\n")
		}
		if strings.TrimSpace(prev.IssueAcceptance) != "" {
			prompt.WriteString("### Acceptance Criteria\n\n" + strings.TrimSpace(prev.IssueAcceptance) + "\n\n")
		}
	}
	if prompt.Len() == 0 {
		writeFallbackPrompt(&prompt, prev.Kind)
	} else {
		writeModeSuffix(&prompt, prev)
	}
	return prev, strings.TrimSpace(prompt.String())
}

// attachPreviewIssue loads linked-issue facts into prev, returning the issue body.
func attachPreviewIssue(ctx context.Context, prev *QueueJobPreview, job canvasstore.QueueJob) string {
	if job.IssueID == nil || strings.TrimSpace(*job.IssueID) == "" {
		return ""
	}
	prev.IssueID = strings.TrimSpace(*job.IssueID)
	if prev.RepoPath == "" {
		return ""
	}
	st, err := issuestore.Open(ctx, prev.RepoPath)
	if err != nil {
		return ""
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort: preview already collected; close failure only leaks a handle.
		st.Close()
	}()
	iss, gerr := st.Get(ctx, prev.IssueID)
	if gerr != nil {
		return ""
	}
	prev.IssueTitle, prev.IssueStatus, prev.IssueAcceptance = iss.Title, iss.Status, iss.Acceptance
	return iss.Body
}

// writeFallbackPrompt writes the default build/verify prompt when no scoped content exists.
func writeFallbackPrompt(prompt *strings.Builder, kind string) {
	if kind == canvasstore.QueueKindVerify {
		prompt.WriteString("# Verify Queue Job\n\nRun project test, lint, and build verification gates" +
			" in the repository and summarize the pass/fail results.\n")
		return
	}
	prompt.WriteString("# Build Queue Job\n\nInspect ready work and recent changes in the repository," +
		" implement the next build step cleanly with tests, and verify everything passes.\n")
}

// writeModeSuffix appends the execution-mode section for scoped prompts.
func writeModeSuffix(prompt *strings.Builder, prev QueueJobPreview) {
	if prev.Kind == canvasstore.QueueKindVerify {
		prompt.WriteString("## Execution Mode: Verify\n\nVerify all acceptance criteria," +
			" run test/lint/build gates, and report exact results.\n")
		return
	}
	if prev.Agent == canvasstore.BuildAgentOrchestrator {
		fmt.Fprintf(prompt,
			"## Execution Mode: Build (Orchestrator)\n\nCoordinate the build through the enabled subagents (%s)."+
				" Keep single-writer discipline, verify independently when tester is enabled,"+
				" and return the Wave State Ledger + Done/Next.\n",
			strings.Join(prev.AllowedSubagents, ", "))
		return
	}
	prompt.WriteString("## Execution Mode: Build\n\nImplement the specification above with minimal diffs," +
		" run tests/checks, and report the final status.\n")
}

func SchedulerClaimIssue(repoPath, issueID, by string) error {
	return scheduler.ClaimIssueForJob(background(), repoPath, issueID, by)
}

func SchedulerCloseIssue(repoPath, issueID, reason, by string) error {
	return scheduler.CloseIssueForJob(background(), repoPath, issueID, reason, by)
}

func SchedulerRollup(
	boardID, discussThoughtID, targetThoughtID, summary, sessionID string,
	persistMemory bool,
	memoryTitle string,
) (canvasstore.Outcome, error) {
	ctx := background()
	return scheduler.RollupOutcome(ctx, boardID, discussThoughtID, targetThoughtID, scheduler.RollupOptions{
		Summary:       summary,
		SessionID:     sessionID,
		PersistMemory: persistMemory,
		MemoryTitle:   memoryTitle,
		Summarizer:    SummarizeOutcome,
	})
}

func SchedulerTriage(boardID string) ([]scheduler.TriageSuggestion, error) {
	return scheduler.TriageDropItems(background(), boardID)
}

func SchedulerApplyTriage(boardID string, suggestions []scheduler.TriageSuggestion) error {
	return scheduler.ApplyTriageSuggestions(background(), boardID, suggestions)
}

func SchedulerScanImprove(boardID, repoPath string) ([]canvasstore.ImproveItem, error) {
	return scheduler.ScanImproveItems(background(), boardID, repoPath)
}

func SchedulerImportImprove(boardID, improveID string, createIssue bool, repoPath string) (canvasstore.Thought, error) {
	return scheduler.ImportImproveAsRoot(background(), boardID, improveID, createIssue, repoPath)
}

func SchedulerOpenIssueAsRoot(boardID, repoPath, issueID string) (canvasstore.Thought, error) {
	return scheduler.OpenIssueAsRoot(background(), boardID, repoPath, issueID)
}
