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
		s.emit.Emit(CanvasEventWorkflowUpdated, w)
	}
	return w, err
}

func (s *WorkflowService) Delete(id string) error {
	return canvasapi.CanvasDeleteWorkflow(id)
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
	return canvasapi.CanvasSyncRepoFlows(repoRoot, projectID)
}

func (s *WorkflowService) ListRuns(workflowID string, limit int) ([]canvasapi.CanvasWorkflowRun, error) {
	return canvasapi.CanvasListWorkflowRuns(workflowID, limit)
}

func (s *WorkflowService) ListStepRuns(runID string) ([]canvasapi.CanvasWorkflowStepRun, error) {
	return canvasapi.CanvasListWorkflowStepRuns(runID)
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
