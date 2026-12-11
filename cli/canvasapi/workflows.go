package canvasapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/flowtrigger"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

type (
	CanvasWorkflow             = canvasstore.Workflow
	CanvasWorkflowRun          = canvasstore.WorkflowRun
	CanvasWorkflowStepRun      = canvasstore.WorkflowStepRun
	WorkflowTriggerEventRecord = canvasstore.WorkflowTriggerEvent
	FlowCatalogResponse        = flowcatalog.CatalogResponse
	FlowPresetDefinition       = flowcatalog.PresetDefinition
	FlowValidationIssue        = flowcatalog.ValidationIssue
	FlowValidationReport       = flowcatalog.ValidationReport
	DiscoveredMCPServer        = connectors.DiscoveredServer
	SandboxExecRequest         = scheduler.SandboxExecRequest
	SandboxExecResult          = scheduler.SandboxExecResult
	WorkflowNotifyEvent        = scheduler.WorkflowNotifyEvent
	FlowTriggerStatus          = flowtrigger.TriggerStatus
	GitHooksStatus             = flowtrigger.GitHooksStatus
	FabrikTriggerEvent         = flowtrigger.FabrikEvent
)

//nolint:gochecknoglobals // flow runtime wiring is intentionally process-wide and mutex-guarded.
var (
	flowCallbacksMu   sync.RWMutex
	flowSandboxBridge = scheduler.NewSandboxBridge(nil)
	flowEventEmitter  func(event string, data any)
	flowNotifyHandler func(scheduler.WorkflowNotifyEvent)
	activeFlowRunsMu  sync.Mutex
	activeFlowRuns    = map[string]context.CancelFunc{}
	activeFlowGroups  = map[string]string{} // concurrency group -> active runID
)

// SetFlowSandboxEmitter wires Wails event emission for sandbox steps and live workflow progress.
func SetFlowSandboxEmitter(emit func(event string, data any)) {
	flowCallbacksMu.Lock()
	flowEventEmitter = emit
	flowSandboxBridge = scheduler.NewSandboxBridge(emit)
	flowCallbacksMu.Unlock()
}

// SetFlowNotifyHandler registers a desktop/UI callback for connector.notify flow steps.
func SetFlowNotifyHandler(fn func(scheduler.WorkflowNotifyEvent)) {
	flowCallbacksMu.Lock()
	flowNotifyHandler = fn
	flowCallbacksMu.Unlock()
}

func emitWorkflowEvent(event string, data any) {
	flowCallbacksMu.RLock()
	emit := flowEventEmitter
	flowCallbacksMu.RUnlock()
	if emit != nil {
		emit(event, data)
	}
}

// FlowCompleteSandboxStep receives UI results for sandbox.unkernel nodes.
func FlowCompleteSandboxStep(result SandboxExecResult) error {
	return FlowSandboxBridge().Complete(result)
}

// GetWorkflow fetches a workflow definition row by id.
func GetWorkflow(id string) (CanvasWorkflow, error) {
	return canvasstore.GetWorkflowByID(background(), id)
}

// GetWorkflowRun fetches a workflow run row by id.
func GetWorkflowRun(id string) (CanvasWorkflowRun, error) {
	return canvasstore.GetWorkflowRun(background(), id)
}

// FlowSandboxBridge exposes the in-process bridge for the workflow engine.
func FlowSandboxBridge() *scheduler.SandboxBridge {
	flowCallbacksMu.RLock()
	bridge := flowSandboxBridge
	flowCallbacksMu.RUnlock()
	return bridge
}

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
	return canvasCancelWorkflowRun(background(), runID)
}

// canvasCancelWorkflowRun cancels an in-flight workflow run bound to ctx.
func canvasCancelWorkflowRun(ctx context.Context, runID string) error {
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
	return canvasstore.UpdateWorkflowRunStatus(ctx, runID, "cancelled", "", true)
}

func CanvasDiscoverMCPConnectors(repoPath string) ([]DiscoveredMCPServer, error) {
	return connectors.DiscoverMCP(connectors.FabrikRepoRoot(repoPath))
}

func CanvasListWorkflowRuns(workflowID string, limit int) ([]CanvasWorkflowRun, error) {
	return canvasstore.ListWorkflowRuns(background(), workflowID, limit)
}

// CanvasListActiveWorkflowRuns returns the runs across all workflows that are queued, running, or waiting for a human.
func CanvasListActiveWorkflowRuns() ([]CanvasWorkflowRun, error) {
	return canvasstore.ListActiveWorkflowRuns(background())
}

func CanvasListWorkflowStepRuns(runID string) ([]CanvasWorkflowStepRun, error) {
	return canvasstore.ListWorkflowStepRuns(background(), runID)
}

type FlowStartInput struct {
	Inputs         map[string]any `json:"inputs,omitempty"`
	TriggerPayload map[string]any `json:"trigger_payload,omitempty"`
	WorkflowID     string         `json:"workflow_id"`
	Slug           string         `json:"slug"`
	ProjectID      string         `json:"project_id"`
	RepoPath       string         `json:"repo_path"`
	IssueID        string         `json:"issue_id"`
	BoardID        string         `json:"board_id"`
	TriggerKind    string         `json:"trigger_kind,omitempty"`
	TriggerNodeID  string         `json:"trigger_node_id,omitempty"`
	TriggerRef     string         `json:"trigger_ref,omitempty"`
	Depth          int            `json:"depth,omitempty"`
	Sync           bool           `json:"sync,omitempty"`
	DryRun         bool           `json:"dry_run,omitempty"`
}

type FlowStartResult struct {
	Workflow CanvasWorkflow    `json:"workflow"`
	Run      CanvasWorkflowRun `json:"run"`
}

func CanvasStartWorkflowRun(in FlowStartInput) (FlowStartResult, error) {
	return canvasStartWorkflowRun(background(), in)
}

// canvasStartWorkflowRun starts a workflow run bound to ctx.
func canvasStartWorkflowRun(ctx context.Context, in FlowStartInput) (FlowStartResult, error) {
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
	def, err := scheduler.LoadWorkflowDefinition(wf)
	if err != nil {
		return FlowStartResult{}, err
	}
	if rep := flowcatalog.ValidateDefinition(def); !rep.Valid {
		return FlowStartResult{}, fmt.Errorf("fabrik: invalid workflow %q: %s", wf.Slug, rep.Errors[0].Message)
	}
	repo := defaultRepoPathCtx(ctx, in.RepoPath)
	trigKind := strings.TrimSpace(in.TriggerKind)
	if trigKind == "" {
		trigKind = "manual"
	}
	trigRef := strings.TrimSpace(in.TriggerRef)
	if trigRef == "" {
		trigRef = in.IssueID
	}
	concGroup, concMode := resolveConcurrency(def, repo, in.TriggerPayload)
	if concGroup != "" && concMode == "skip" {
		activeFlowRunsMu.Lock()
		existingID := activeFlowGroups[concGroup]
		activeFlowRunsMu.Unlock()
		if existingID != "" {
			return FlowStartResult{}, fmt.Errorf(
				"fabrik: workflow run skipped by concurrency group %q (active run %s)",
				concGroup, existingID,
			)
		}
	}
	if concGroup != "" && concMode == "cancel" {
		activeFlowRunsMu.Lock()
		existingID := activeFlowGroups[concGroup]
		activeFlowRunsMu.Unlock()
		if existingID != "" {
			//nolint:errcheck // best-effort: cancel the previous run in the group before starting this one.
			_ = canvasCancelWorkflowRun(ctx, existingID)
		}
	}

	inputsJSON := marshalMapJSON(in.Inputs)
	payloadJSON := marshalMapJSON(in.TriggerPayload)
	run, err := canvasstore.CreateWorkflowRunDetailed(ctx, canvasstore.WorkflowRunCreateInput{
		WorkflowID:         wf.ID,
		RepoPath:           repo,
		TriggerKind:        trigKind,
		TriggerRef:         trigRef,
		BoardID:            in.BoardID,
		InputsJSON:         inputsJSON,
		TriggerPayloadJSON: payloadJSON,
	})
	if err != nil {
		return FlowStartResult{}, err
	}
	runOpts := scheduler.WorkflowRunOptions{
		RunID:          run.ID,
		RepoPath:       repo,
		IssueID:        in.IssueID,
		TriggerKind:    trigKind,
		TriggerNodeID:  in.TriggerNodeID,
		TriggerRef:     trigRef,
		Inputs:         in.Inputs,
		TriggerPayload: in.TriggerPayload,
		Depth:          in.Depth,
		DryRun:         in.DryRun,
	}
	if in.Sync {
		if runErr := runWorkflowBlocking(ctx, run, def, runOpts, concGroup); runErr != nil {
			return FlowStartResult{Run: run, Workflow: wf}, runErr
		}
		updatedRun, gerr := canvasstore.GetWorkflowRun(ctx, run.ID)
		if gerr == nil && updatedRun.ID != "" {
			run = updatedRun
		}
		return FlowStartResult{Run: run, Workflow: wf}, nil
	}
	launchWorkflowRun(ctx, run, def, runOpts, concGroup)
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
	launchWorkflowRun(ctx, run, def, scheduler.WorkflowRunOptions{
		RunID:       run.ID,
		RepoPath:    run.RepoPath,
		IssueID:     run.TriggerRef,
		TriggerKind: run.TriggerKind,
		TriggerRef:  run.TriggerRef,
		ResumeNode:  resumeNode,
		HumanChoice: humanChoice,
	}, "")
	return nil
}

func buildWorkflowEngine(ctx context.Context, run CanvasWorkflowRun) *scheduler.WorkflowEngine {
	return &scheduler.WorkflowEngine{
		Pool:           scheduler.NewParallelPool(4),
		Sandbox:        FlowSandboxBridge(),
		SubagentRunner: RunWorkflowSubagent,
		WikiRunner:     RunWorkflowWikiOp,
		Notify: func(_ context.Context, ev scheduler.WorkflowNotifyEvent) {
			emitWorkflowEvent("canvas-workflow-notify", ev)
			flowCallbacksMu.RLock()
			handler := flowNotifyHandler
			flowCallbacksMu.RUnlock()
			if handler != nil {
				handler(ev)
			}
		},
		OnLog: func(chunk scheduler.WorkflowLogChunk) {
			emitWorkflowEvent("canvas-workflow-step-log", chunk)
		},
		Emit: func(ev scheduler.WorkflowEvent) {
			if ev.RepoPath == "" {
				ev.RepoPath = run.RepoPath
			}
			emitWorkflowEvent("canvas-workflow-step-stream", ev)
			if ev.Status != scheduler.StepStatusRunning {
				outJSON, merr := json.Marshal(ev.Output)
				if merr != nil {
					outJSON = []byte("null")
				}
				//nolint:errcheck,gosec // best-effort: step history persistence; the emitted event above carries progress.
				canvasstore.UpsertWorkflowStepRun(context.WithoutCancel(ctx), canvasstore.WorkflowStepRun{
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
				canvasstore.UpdateWorkflowRunStatus(context.WithoutCancel(ctx), run.ID, "running", ev.NodeID, false)
			}
		},
	}
}

func executeRegisteredWorkflowRun(runCtx context.Context, run CanvasWorkflowRun, def FlowPresetDefinition,
	opts scheduler.WorkflowRunOptions, concGroup string) error {
	engine := buildWorkflowEngine(runCtx, run)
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
	canvasstore.UpdateWorkflowRunStatus(context.WithoutCancel(runCtx), run.ID, status, lastNode, status != "waiting_human")
	if concGroup != "" {
		activeFlowRunsMu.Lock()
		if activeFlowGroups[concGroup] == run.ID {
			delete(activeFlowGroups, concGroup)
		}
		activeFlowRunsMu.Unlock()
	}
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
	return runErr
}

func runWorkflowBlocking(
	ctx context.Context,
	run CanvasWorkflowRun,
	def FlowPresetDefinition,
	opts scheduler.WorkflowRunOptions,
	concGroup string,
) error {
	runCtx, cancel := context.WithCancel(ctx)
	activeFlowRunsMu.Lock()
	activeFlowRuns[run.ID] = cancel
	if concGroup != "" {
		activeFlowGroups[concGroup] = run.ID
	}
	activeFlowRunsMu.Unlock()
	defer func() {
		cancel()
		activeFlowRunsMu.Lock()
		delete(activeFlowRuns, run.ID)
		activeFlowRunsMu.Unlock()
	}()
	return executeRegisteredWorkflowRun(runCtx, run, def, opts, concGroup)
}

func launchWorkflowRun(
	ctx context.Context,
	run CanvasWorkflowRun,
	def FlowPresetDefinition,
	opts scheduler.WorkflowRunOptions,
	concGroup string,
) {
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	activeFlowRunsMu.Lock()
	activeFlowRuns[run.ID] = cancel
	if concGroup != "" {
		activeFlowGroups[concGroup] = run.ID
	}
	activeFlowRunsMu.Unlock()

	go func() {
		defer func() {
			cancel()
			activeFlowRunsMu.Lock()
			delete(activeFlowRuns, run.ID)
			activeFlowRunsMu.Unlock()
		}()
		//nolint:errcheck // run status and completion are persisted and emitted by executeRegisteredWorkflowRun.
		_ = executeRegisteredWorkflowRun(runCtx, run, def, opts, concGroup)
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
	provider, model := resolveQueueProviderAndModel(ctx, rawProv, subagentConfigString(req.Node.Config, "model"))
	prov, err := providerFor(ctx, provider, model)
	if err != nil {
		return scheduler.StepOutput{}, err
	}
	handle, err := prov.StartSession(ctx, subagentBoardID(req.Node.ID), model, nil)
	if err != nil {
		return scheduler.StepOutput{}, err
	}
	handle.RepoPath = req.RepoPath
	agentID := strings.TrimPrefix(strings.TrimSpace(req.Node.Kind), "subagent.")
	handle.Agent = agentID
	handle.AccessMode = subagentAccessMode(req.Node.Config, agentID)
	// Standalone workflow subagents get their real role prompt prepended (the
	// workflow node's compiled prompt only carries the task context), and nested
	// subagent spawning is disabled so they cannot recursively orchestrate.
	handle.HasAllowedSubagents = true
	handle.AllowedSubagents = []string{}
	compiledPrompt := withSubagentRolePrompt(agentID, req.CompiledPrompt)
	ch, err := prov.Send(ctx, handle, compiledPrompt)
	if err != nil {
		//nolint:errcheck,gosec // best-effort cleanup on failed workflow subagent send
		prov.Cancel(handle)
		return scheduler.StepOutput{}, err
	}
	defer func() {
		//nolint:errcheck,gosec // best-effort cleanup after workflow subagent turn completes
		prov.Cancel(handle)
	}()
	//nolint:errcheck // optional interface: nil interactive simply skips headless control replies.
	interactive, _ := prov.(canvasacp.InteractiveProvider)
	runID := "workflow:" + strings.TrimSpace(req.Node.ID)
	env, hasEnv := subagentEnvFromContext(ctx)
	reply, _, _, streamErr := streamSubagentReply(ctx, interactive, handle, ch,
		workflowSubagentPromptForwarder(ctx, runID, env, hasEnv))
	return scheduler.StepOutput{
		NodeID:  req.Node.ID,
		Kind:    req.Node.Kind,
		Payload: subagentPayload(provider, model, req.CompiledPrompt),
		Stdout:  reply,
	}, streamErr
}

// subagentConfigString reads a trimmed string value from a node config map.
func subagentConfigString(cfg map[string]any, key string) string {
	if cfg == nil {
		return ""
	}
	if v, ok := cfg[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// subagentBoardID scopes a subagent session to its workflow node.
func subagentBoardID(nodeID string) string {
	if id := strings.TrimSpace(nodeID); id != "" {
		return "workflow:" + id
	}
	return "workflow"
}

// subagentAccessMode resolves the node's access mode, defaulting by agent kind.
func subagentAccessMode(cfg map[string]any, agentID string) string {
	switch override := strings.ToLower(subagentConfigString(cfg, "access_mode")); override {
	case "full":
		return canvasstore.AccessModeFull
	case "read_only":
		return canvasstore.AccessModeReadOnly
	}
	switch agentID {
	case "builder", "build", "tester", "canvas-writer", "planner", "discuss", "canvas-discuss":
		return canvasstore.AccessModeFull
	default:
		return canvasstore.AccessModeReadOnly
	}
}

// streamSubagentReply drains a subagent's stream, returning its reply log,
// the observed token totals, and the first stream-level error. Unanswered
// child questions get the safe default (see handleSubagentStreamControlEvent).
func streamSubagentReply(
	ctx context.Context,
	interactive canvasacp.InteractiveProvider,
	handle canvasacp.SessionHandle,
	ch <-chan PatchEvent,
	forward subagentPromptForwarder,
) (reply string, tokensIn, tokensOut int, err error) {
	return streamSubagentReplyWithEvents(ctx, interactive, handle, ch, nil, forward)
}

// streamSubagentReplyWithEvents drains a subagent's stream like
// streamSubagentReply, additionally handing each event to onEvent (when set) so
// a host can stream nested subagent progress into the parent turn.
func streamSubagentReplyWithEvents(
	ctx context.Context,
	interactive canvasacp.InteractiveProvider,
	handle canvasacp.SessionHandle,
	ch <-chan PatchEvent,
	onEvent func(canvasacp.PatchEvent),
	forward subagentPromptForwarder,
) (reply string, tokensIn, tokensOut int, err error) {
	var logBuf strings.Builder
	var stepIn, stepOut, summaryIn, summaryOut int
	var streamErr error
	for ev := range ch {
		if ctx.Err() != nil {
			break
		}
		if handled, qerr := handleSubagentStreamControlEvent(ctx, interactive, handle, ev, forward, onEvent); handled {
			if qerr != nil && streamErr == nil {
				streamErr = qerr
			}
			continue
		}
		if onEvent != nil {
			onEvent(ev)
		}
		if ev.Kind == canvasacp.EventKindActivity && ev.Status == "finish" {
			stepIn += ev.TokensIn
			stepOut += ev.TokensOut
		} else {
			summaryIn = max(summaryIn, ev.TokensIn)
			summaryOut = max(summaryOut, ev.TokensOut)
		}
		appendPatchLog(&logBuf, ev)
		if ev.Kind == canvasacp.EventKindError && streamErr == nil {
			streamErr = subagentTurnError(ev)
		}
	}
	return strings.TrimSpace(logBuf.String()), max(stepIn, summaryIn), max(stepOut, summaryOut), streamErr
}

// subagentTurnError builds the error a failed subagent stream event carries.
func subagentTurnError(ev PatchEvent) error {
	detail := strings.TrimSpace(ev.Detail)
	if detail == "" {
		detail = strings.TrimSpace(ev.Title)
	}
	if detail == "" {
		detail = "subagent failed"
	}
	return fmt.Errorf("%s", detail)
}

// subagentPayload marshals the step payload that records the provider, model
// and compiled prompt, falling back to an empty object on marshal failure.
func subagentPayload(provider, model, prompt string) []byte {
	payload, err := json.Marshal(map[string]string{
		"provider":        provider,
		"model":           model,
		"compiled_prompt": prompt,
	})
	if err != nil {
		return []byte("{}")
	}
	return payload
}

func CanvasWorkflowDefinitionJSON(def FlowPresetDefinition) (string, error) {
	b, err := json.Marshal(def)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// RunWorkflowWikiOp executes fabrik.wiki_ops with full Wiki UI option parity and live ACP synthesis.
func RunWorkflowWikiOp(ctx context.Context, req scheduler.WikiOpRequest) (scheduler.StepOutput, error) {
	switch req.Op {
	case "status":
		st, err := wiki.CheckStatus(ctx, exec.OSRunner{}, req.RepoPath, req.OutDir)
		if err != nil {
			return scheduler.StepOutput{}, err
		}
		b, merr := json.Marshal(st)
		if merr != nil {
			return scheduler.StepOutput{}, merr
		}
		summary := fmt.Sprintf("Wiki status: exists=%t stale=%t pages=%d", st.Exists, st.Stale, st.PagesTotal)
		if req.FailIfStale && (!st.Exists || st.Stale) {
			return scheduler.StepOutput{
				Payload: b,
				Stdout:  summary,
				Error:   summary,
			}, errors.New(summary)
		}
		return scheduler.StepOutput{
			Payload: b,
			Stdout:  summary,
		}, nil
	case "export_site":
		exported, err := wikiExportSiteCtx(ctx, req.RepoPath, req.OutDir, req.SiteDir)
		if err != nil {
			return scheduler.StepOutput{}, err
		}
		b, merr := json.Marshal(map[string]string{"site_dir": exported})
		if merr != nil {
			return scheduler.StepOutput{}, merr
		}
		return scheduler.StepOutput{
			Payload: b,
			Stdout:  "Exported GitBook static site to " + exported,
		}, nil
	case "ask":
		if strings.TrimSpace(req.Question) == "" {
			return scheduler.StepOutput{}, errors.New("fabrik: wiki_ops ask requires question")
		}
		ans, err := WikiAsk(ctx, req.RepoPath, req.OutDir, req.Question, req.Provider, req.Model)
		if err != nil {
			return scheduler.StepOutput{}, err
		}
		b, merr := json.Marshal(ans)
		if merr != nil {
			return scheduler.StepOutput{}, merr
		}
		return scheduler.StepOutput{
			Payload: b,
			Stdout:  ans.Answer,
		}, nil
	default:
		mode := strings.TrimSpace(req.Mode)
		if mode == "" {
			mode = "auto"
		}
		res, err := WikiBuild(ctx, WikiBuildOpts{
			RepoPath:    req.RepoPath,
			OutDir:      req.OutDir,
			Mode:        mode,
			Provider:    req.Provider,
			Model:       req.Model,
			Concurrency: req.Concurrency,
			Fresh:       req.Fresh,
			Replan:      req.Replan,
			Site:        req.Site,
			SiteSet:     true,
			RootLLMsTxt: req.RootLLMsTxt,
			Progress: func(ev WikiBuildProgressEvent) {
				emitWikiProgress(ev)
				if req.OnLog != nil {
					msg := strings.TrimSpace(ev.Activity)
					if msg == "" && ev.CurrentTitle != "" {
						msg = fmt.Sprintf("[%s] %s (%d/%d)", ev.Stage, ev.CurrentTitle, ev.CompletedPages, ev.TotalPages)
					}
					if msg == "" {
						msg = fmt.Sprintf("[%s] %d/%d", ev.Stage, ev.CompletedPages, ev.TotalPages)
					}
					req.OnLog("stdout", msg+"\n")
				}
			},
		})
		if err != nil {
			return scheduler.StepOutput{}, err
		}
		b, merr := json.Marshal(res)
		if merr != nil {
			return scheduler.StepOutput{}, merr
		}
		return scheduler.StepOutput{
			Payload: b,
			Stdout: fmt.Sprintf("Wiki built (%s): %d pages (%d written), %d search chunks",
				res.ModeUsed, res.PagesTotal, res.PagesWritten, res.IndexedChunks),
		}, nil
	}
}

// defaultRepoPathCtx resolves the repo path for runs, bounding git lookups with
// ctx. It mirrors scheduler.DefaultRepoPath but takes a context.
func defaultRepoPathCtx(ctx context.Context, start string) string {
	if root, ok := store.RepoRootContext(ctx, start); ok {
		return root
	}
	if start != "" {
		return start
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return ""
}
