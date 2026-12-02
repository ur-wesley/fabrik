package main

import (
	"os"
	"path/filepath"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// WorkflowService exposes Flow Studio catalog, workflow persistence, and execution over Wails RPC.
type WorkflowService struct {
	emit events.Emitter
}

func (s *WorkflowService) GetFlowCatalog(repoPath string) (canvasapi.FlowCatalogResponse, error) {
	return canvasapi.CanvasGetFlowCatalog(repoPath)
}

func (s *WorkflowService) List(projectID string) ([]canvasapi.CanvasWorkflow, error) {
	//nolint:errcheck // best-effort: preset seeding; ListWorkflows below reports readable state.
	_ = canvasapi.CanvasSeedFlowPresets()
	return canvasapi.CanvasListWorkflows(projectID)
}

func (s *WorkflowService) Get(slug, projectID string) (canvasapi.CanvasWorkflow, error) {
	return canvasapi.CanvasGetWorkflow(slug, projectID)
}

func (s *WorkflowService) Save(
	projectID, repoRoot string,
	def canvasapi.FlowPresetDefinition,
	scope string,
) (canvasapi.CanvasWorkflow, error) {
	w, err := canvasapi.CanvasSaveWorkflow(projectID, repoRoot, def, scope)
	if err == nil {
		_ = canvasapi.CanvasReloadFlowTriggers()
		s.emit.Emit(CanvasEventWorkflowUpdated, w)
	}
	return w, err
}

func (s *WorkflowService) Delete(id string) error {
	err := canvasapi.CanvasDeleteWorkflow(id)
	if err == nil {
		_ = canvasapi.CanvasReloadFlowTriggers()
	}
	return err
}

func (s *WorkflowService) DiscoverMCPConnectors(repoPath string) ([]canvasapi.DiscoveredMCPServer, error) {
	return canvasapi.CanvasDiscoverMCPConnectors(repoPath)
}

func (s *WorkflowService) ListMCPTools(repoPath, serverName string) ([]canvasapi.MCPToolInfo, error) {
	return canvasapi.CanvasListMCPTools(repoPath, serverName)
}

func (s *WorkflowService) CallMCPTool(
	repoPath, serverName, toolName, argsJSON string,
) (canvasapi.MCPToolCallResult, error) {
	return canvasapi.CanvasCallMCPTool(repoPath, serverName, toolName, argsJSON)
}

func (s *WorkflowService) ReadMCPResource(repoPath, serverName, uri string) (canvasapi.MCPResourceContent, error) {
	return canvasapi.CanvasReadMCPResource(repoPath, serverName, uri)
}

func (s *WorkflowService) StartRun(in canvasapi.FlowStartInput) (canvasapi.FlowStartResult, error) {
	res, err := canvasapi.CanvasStartWorkflowRun(in)
	if err == nil {
		s.emit.Emit(CanvasEventWorkflowUpdated, res.Run)
	}
	return res, err
}

func (s *WorkflowService) ResumeRun(runID, humanChoice string) error {
	return canvasapi.CanvasResumeWorkflowRun(runID, humanChoice)
}

func (s *WorkflowService) CancelRun(runID string) error {
	return canvasapi.CanvasCancelWorkflowRun(runID)
}

func (s *WorkflowService) ValidateDefinition(def canvasapi.FlowPresetDefinition) canvasapi.FlowValidationReport {
	return canvasapi.CanvasValidateWorkflow(def)
}

func (s *WorkflowService) CompleteSandboxStep(result canvasapi.SandboxExecResult) error {
	return canvasapi.FlowCompleteSandboxStep(result)
}

func (s *WorkflowService) SyncRepoFlows(repoRoot, projectID string) ([]canvasapi.CanvasWorkflow, error) {
	list, err := canvasapi.CanvasSyncRepoFlows(repoRoot, projectID)
	if err == nil {
		_ = canvasapi.CanvasReloadFlowTriggers()
	}
	return list, err
}

func (s *WorkflowService) SetEnabled(id string, enabled bool) (canvasapi.CanvasWorkflow, error) {
	w, err := canvasapi.CanvasSetWorkflowEnabled(id, enabled)
	if err == nil {
		s.emit.Emit(CanvasEventWorkflowUpdated, w)
	}
	return w, err
}

func (s *WorkflowService) ToYAML(def canvasapi.FlowPresetDefinition) (string, error) {
	return canvasapi.CanvasWorkflowToYAML(def)
}

func (s *WorkflowService) ParseYAML(raw string) (canvasapi.FlowPresetDefinition, error) {
	return canvasapi.CanvasParseWorkflowYAML(raw)
}

func (s *WorkflowService) PreviewCron(expr, tz string, count int) ([]string, error) {
	return canvasapi.CanvasPreviewCron(expr, tz, count)
}

func (s *WorkflowService) TriggerStatus(repoPath string) (canvasapi.FlowTriggerStatus, error) {
	return canvasapi.CanvasFlowTriggerStatus(repoPath)
}

func (s *WorkflowService) ListTriggerEvents(workflowID string, limit int) ([]canvasapi.WorkflowTriggerEventRecord, error) {
	return canvasapi.CanvasListTriggerEvents(workflowID, limit)
}

func (s *WorkflowService) TestFireTrigger(workflowID, nodeID, repoPath, payloadJSON string) (canvasapi.FlowStartResult, error) {
	res, err := canvasapi.CanvasTestFireTrigger(workflowID, nodeID, repoPath, payloadJSON)
	if err == nil {
		s.emit.Emit(CanvasEventWorkflowUpdated, res.Run)
	}
	return res, err
}

func (s *WorkflowService) InstallGitHooks(repoPath string) (canvasapi.GitHooksStatus, error) {
	return canvasapi.CanvasInstallGitHooks(repoPath)
}

func (s *WorkflowService) UninstallGitHooks(repoPath string) (canvasapi.GitHooksStatus, error) {
	return canvasapi.CanvasUninstallGitHooks(repoPath)
}

func (s *WorkflowService) GitHooksStatus(repoPath string) (canvasapi.GitHooksStatus, error) {
	return canvasapi.CanvasGitHooksStatus(repoPath)
}

func (s *WorkflowService) ListRuns(workflowID string, limit int) ([]canvasapi.CanvasWorkflowRun, error) {
	return canvasapi.CanvasListWorkflowRuns(workflowID, limit)
}

func (s *WorkflowService) ListStepRuns(runID string) ([]canvasapi.CanvasWorkflowStepRun, error) {
	return canvasapi.CanvasListWorkflowStepRuns(runID)
}

// ListActiveRuns returns the flow runs, in every workflow, that are queued, running, or waiting for a human.
func (s *WorkflowService) ListActiveRuns() ([]canvasapi.CanvasWorkflowRun, error) {
	return canvasapi.CanvasListActiveWorkflowRuns()
}

func (s *WorkflowService) UnkernelCacheDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".fabrik", "cache", "unkernel")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	return dir, nil
}
