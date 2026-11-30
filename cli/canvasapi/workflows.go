package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

type (
	CanvasWorkflow        = canvasstore.Workflow
	CanvasWorkflowRun     = canvasstore.WorkflowRun
	CanvasWorkflowStepRun = canvasstore.WorkflowStepRun
	FlowCatalogResponse   = flowcatalog.CatalogResponse
	FlowPresetDefinition  = flowcatalog.PresetDefinition
	FlowValidationIssue   = flowcatalog.ValidationIssue
	FlowValidationReport  = flowcatalog.ValidationReport
	DiscoveredMCPServer   = connectors.DiscoveredServer
	SandboxExecRequest    = scheduler.SandboxExecRequest
	SandboxExecResult     = scheduler.SandboxExecResult
	WorkflowNotifyEvent   = scheduler.WorkflowNotifyEvent
)

//nolint:gochecknoglobals // flow runtime wiring is intentionally process-wide and mutex-guarded.
var (
	flowSandboxBridge = scheduler.NewSandboxBridge(nil)
	flowEventEmitter  func(event string, data any)
	flowNotifyHandler func(scheduler.WorkflowNotifyEvent)
	activeFlowRunsMu  sync.Mutex
	activeFlowRuns    = map[string]context.CancelFunc{}
)

// SetFlowSandboxEmitter wires Wails event emission for sandbox steps and live workflow progress.
func SetFlowSandboxEmitter(emit func(event string, data any)) {
	flowEventEmitter = emit
	flowSandboxBridge = scheduler.NewSandboxBridge(emit)
}

// SetFlowNotifyHandler registers a desktop/UI callback for connector.notify flow steps.
func SetFlowNotifyHandler(fn func(scheduler.WorkflowNotifyEvent)) {
	flowNotifyHandler = fn
}

func emitWorkflowEvent(event string, data any) {
	if flowEventEmitter != nil {
		flowEventEmitter(event, data)
	}
}

// FlowCompleteSandboxStep receives UI results for sandbox.unkernel nodes.
func FlowCompleteSandboxStep(result SandboxExecResult) error {
	return flowSandboxBridge.Complete(result)
}

// FlowSandboxBridge exposes the in-process bridge for the workflow engine.
func FlowSandboxBridge() *scheduler.SandboxBridge { return flowSandboxBridge }

func CanvasGetFlowCatalog(repoPath string) (FlowCatalogResponse, error) {
	return flowcatalog.Discover(connectors.FabrikRepoRoot(repoPath))
}

func CanvasListWorkflows(projectID string) ([]CanvasWorkflow, error) {
	return canvasstore.ListWorkflows(background(), projectID)
}

func CanvasGetWorkflow(slug, projectID string) (CanvasWorkflow, error) {
	return canvasstore.GetWorkflowBySlug(background(), projectID, slug)
}

func CanvasSaveWorkflow(projectID, repoRoot string, def FlowPresetDefinition, scope string) (CanvasWorkflow, error) {
	return canvasstore.SaveWorkflow(background(), canvasstore.WorkflowSaveInput{
		ProjectID:   projectID,
		Slug:        def.Slug,
		Title:       def.Title,
		Description: def.Description,
		Scope:       scope,
		RepoRoot:    repoRoot,
		Definition:  def,
		WriteYAML:   scope == canvasstore.WorkflowScopeRepo,
	})
}

func CanvasDeleteWorkflow(id string) error {
	return canvasstore.DeleteWorkflow(background(), id)
}

func CanvasSeedFlowPresets() error {
	return canvasstore.SeedPresetWorkflows(background())
}

func CanvasSyncRepoFlows(repoRoot, projectID string) ([]CanvasWorkflow, error) {
	return canvasstore.SyncRepoWorkflows(background(), repoRoot, projectID)
}

// CanvasValidateWorkflow checks workflow structure, ports, config, and forward DAG acyclicity.
func CanvasValidateWorkflow(def FlowPresetDefinition) FlowValidationReport {
	return flowcatalog.ValidateDefinition(def)
}

// CanvasCancelWorkflowRun cancels an in-flight workflow run if active.
func CanvasCancelWorkflowRun(runID string) error {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return errors.New("fabrik: run_id required")
	}
	activeFlowRunsMu.Lock()
	cancel, ok := activeFlowRuns[runID]
	activeFlowRunsMu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
	return canvasstore.UpdateWorkflowRunStatus(background(), runID, "cancelled", "", true)
}

func CanvasDiscoverMCPConnectors(repoPath string) ([]DiscoveredMCPServer, error) {
	return connectors.DiscoverMCP(connectors.FabrikRepoRoot(repoPath))
}

func CanvasListWorkflowRuns(workflowID string, limit int) ([]CanvasWorkflowRun, error) {
	return canvasstore.ListWorkflowRuns(background(), workflowID, limit)
}

func CanvasListWorkflowStepRuns(runID string) ([]CanvasWorkflowStepRun, error) {
	return canvasstore.ListWorkflowStepRuns(background(), runID)
}

type FlowStartInput struct {
	WorkflowID string `json:"workflow_id"`
	Slug       string `json:"slug"`
	ProjectID  string `json:"project_id"`
	RepoPath   string `json:"repo_path"`
	IssueID    string `json:"issue_id"`
	BoardID    string `json:"board_id"`
	DryRun     bool   `json:"dry_run,omitempty"`
}

type FlowStartResult struct {
	Workflow CanvasWorkflow    `json:"workflow"`
	Run      CanvasWorkflowRun `json:"run"`
}

func CanvasStartWorkflowRun(in FlowStartInput) (FlowStartResult, error) {
	ctx := background()
	var wf CanvasWorkflow
	var err error
	if in.WorkflowID != "" {
		wf, err = canvasstore.GetWorkflowByID(ctx, in.WorkflowID)
	} else {
		wf, err = canvasstore.GetWorkflowBySlug(ctx, in.ProjectID, in.Slug)
	}
	if err != nil {
		return FlowStartResult{}, err
	}
	repo := scheduler.DefaultRepoPath(in.RepoPath)
	run, err := canvasstore.CreateWorkflowRun(ctx, wf.ID, repo, "manual", in.IssueID, in.BoardID)
	if err != nil {
		return FlowStartResult{}, err
	}
	def, err := scheduler.LoadWorkflowDefinition(wf)
	if err != nil {
		return FlowStartResult{}, err
	}
	if rep := flowcatalog.ValidateDefinition(def); !rep.Valid {
		return FlowStartResult{}, fmt.Errorf("fabrik: invalid workflow %q: %s", wf.Slug, rep.Errors[0].Message)
	}
	launchWorkflowRun(run, def, scheduler.WorkflowRunOptions{
		RunID:    run.ID,
		RepoPath: repo,
		IssueID:  in.IssueID,
		DryRun:   in.DryRun,
	})
	return FlowStartResult{Run: run, Workflow: wf}, nil
}

func CanvasResumeWorkflowRun(runID, humanChoice string) error {
	ctx := background()
	run, err := canvasstore.GetWorkflowRun(ctx, runID)
	if err != nil {
		return err
	}
	wf, err := canvasstore.GetWorkflowByID(ctx, run.WorkflowID)
	if err != nil {
		return err
	}
	def, err := scheduler.LoadWorkflowDefinition(wf)
	if err != nil {
		return err
	}
	resumeNode := strings.TrimSpace(run.CurrentNodeID)
	if resumeNode == "" {
		if steps, serr := canvasstore.ListWorkflowStepRuns(ctx, run.ID); serr == nil {
			for i := len(steps) - 1; i >= 0; i-- {
				if steps[i].Status == scheduler.StepStatusWaitingHuman {
					resumeNode = steps[i].NodeID
					break
				}
			}
		}
	}
	launchWorkflowRun(run, def, scheduler.WorkflowRunOptions{
		RunID:       run.ID,
		RepoPath:    run.RepoPath,
		IssueID:     run.TriggerRef,
		TriggerRef:  run.TriggerRef,
		ResumeNode:  resumeNode,
		HumanChoice: humanChoice,
	})
	return nil
}

func launchWorkflowRun(run CanvasWorkflowRun, def FlowPresetDefinition, opts scheduler.WorkflowRunOptions) {
	engine := &scheduler.WorkflowEngine{
		Pool:           scheduler.NewParallelPool(4),
		Sandbox:        FlowSandboxBridge(),
		SubagentRunner: RunWorkflowSubagent,
		Notify: func(_ context.Context, ev scheduler.WorkflowNotifyEvent) {
			emitWorkflowEvent("canvas-workflow-notify", ev)
			if flowNotifyHandler != nil {
				flowNotifyHandler(ev)
			}
		},
		Emit: func(ev scheduler.WorkflowEvent) {
			emitWorkflowEvent("canvas-workflow-step-stream", ev)
			if ev.Status != scheduler.StepStatusRunning {
				outJSON, merr := json.Marshal(ev.Output)
				if merr != nil {
					outJSON = []byte("null")
				}
				//nolint:errcheck,gosec // best-effort: step history persistence; the emitted event above carries progress.
				canvasstore.UpsertWorkflowStepRun(context.Background(), canvasstore.WorkflowStepRun{
					RunID:      run.ID,
					NodeID:     ev.NodeID,
					NodeKind:   ev.NodeKind,
					Title:      ev.Title,
					Status:     ev.Status,
					Attempt:    ev.Attempt,
					OutputJSON: string(outJSON),
					ErrorText:  ev.Message,
					StartedAt:  ev.Output.StartedAt,
					FinishedAt: ev.Output.FinishedAt,
				})
			}
			if ev.Status == scheduler.StepStatusRunning || ev.Status == scheduler.StepStatusWaitingHuman {
				//nolint:errcheck,gosec // best-effort: run status persistence; engine state carries truth.
				canvasstore.UpdateWorkflowRunStatus(context.Background(), run.ID, "running", ev.NodeID, false)
			}
		},
	}

	runCtx, cancel := context.WithCancel(context.Background())
	activeFlowRunsMu.Lock()
	activeFlowRuns[run.ID] = cancel
	activeFlowRunsMu.Unlock()

	go func() {
		defer func() {
			cancel()
			activeFlowRunsMu.Lock()
			delete(activeFlowRuns, run.ID)
			activeFlowRunsMu.Unlock()
		}()
		//nolint:errcheck,gosec // best-effort: run status persistence; the terminal emit below carries completion.
		canvasstore.UpdateWorkflowRunStatus(runCtx, run.ID, "running", opts.ResumeNode, false)
		runErr := engine.Run(runCtx, def, opts)
		status := "passed"
		lastNode := ""
		if runErr != nil {
			if errors.Is(runErr, context.Canceled) {
				status = "cancelled"
			} else if strings.Contains(runErr.Error(), "paused at human CTA") {
				status = "waiting_human"
				lastNode = extractPausedNodeID(runErr.Error())
			} else {
				status = "failed"
			}
		}
		//nolint:errcheck,gosec // best-effort: run status persistence; the terminal emit below carries completion.
		canvasstore.UpdateWorkflowRunStatus(runCtx, run.ID, status, lastNode, status != "waiting_human")
		emitWorkflowEvent("canvas-workflow-updated", map[string]string{
			"id":          run.ID,
			"status":      status,
			"repo_path":   run.RepoPath,
			"board_id":    run.BoardID,
			"workflow_id": run.WorkflowID,
			"slug":        def.Slug,
			"title":       def.Title,
			"node_id":     lastNode,
		})
	}()
}

func extractPausedNodeID(msg string) string {
	const marker = "paused at human CTA node "
	if idx := strings.Index(msg, marker); idx >= 0 {
		return strings.TrimSpace(msg[idx+len(marker):])
	}
	return ""
}

// RunWorkflowSubagent executes a subagent.* workflow node via the configured ACP provider.
func RunWorkflowSubagent(ctx context.Context, req scheduler.SubagentRunRequest) (scheduler.StepOutput, error) {
	rawProv := strings.TrimSpace(req.Node.Provider)
	if strings.EqualFold(rawProv, "default") {
		rawProv = ""
	}
	provider, model := resolveQueueProviderAndModel(ctx, rawProv, "")
	prov, err := providerFor(ctx, provider, model)
	if err != nil {
		return scheduler.StepOutput{}, err
	}
	boardID := "workflow"
	if id := strings.TrimSpace(req.Node.ID); id != "" {
		boardID = "workflow:" + id
	}
	handle, err := prov.StartSession(ctx, boardID, model, nil)
	if err != nil {
		return scheduler.StepOutput{}, err
	}
	handle.RepoPath = req.RepoPath
	agentID := strings.TrimPrefix(strings.TrimSpace(req.Node.Kind), "subagent.")
	handle.Agent = agentID
	switch agentID {
	case "builder", "build", "tester", "canvas-writer", "planner", "discuss", "canvas-discuss":
		handle.AccessMode = canvasstore.AccessModeFull
	default:
		handle.AccessMode = canvasstore.AccessModeReadOnly
	}
	ch, err := prov.Send(ctx, handle, req.CompiledPrompt)
	if err != nil {
		return scheduler.StepOutput{}, err
	}
	//nolint:errcheck // optional interface: nil interactive simply skips headless control replies.
	interactive, _ := prov.(canvasacp.InteractiveProvider)
	var logBuf strings.Builder
	var streamErr error
	for ev := range ch {
		if ctx.Err() != nil {
			break
		}
		if handled, qerr := handleHeadlessQueueControlEvent(ctx, interactive, handle, ev); handled {
			if qerr != nil && streamErr == nil {
				streamErr = qerr
			}
			continue
		}
		appendPatchLog(&logBuf, ev)
		if ev.Kind == canvasacp.EventKindError && streamErr == nil {
			detail := strings.TrimSpace(ev.Detail)
			if detail == "" {
				detail = strings.TrimSpace(ev.Title)
			}
			if detail == "" {
				detail = "subagent failed"
			}
			streamErr = fmt.Errorf("%s", detail)
		}
	}
	reply := strings.TrimSpace(logBuf.String())
	payload, merr := json.Marshal(map[string]string{
		"provider":        provider,
		"model":           model,
		"compiled_prompt": req.CompiledPrompt,
	})
	if merr != nil {
		payload = []byte("{}")
	}
	return scheduler.StepOutput{
		NodeID:  req.Node.ID,
		Kind:    req.Node.Kind,
		Payload: payload,
		Stdout:  reply,
	}, streamErr
}

func CanvasWorkflowDefinitionJSON(def FlowPresetDefinition) (string, error) {
	b, err := json.Marshal(def)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
