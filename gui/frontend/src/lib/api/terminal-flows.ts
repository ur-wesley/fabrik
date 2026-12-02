import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { TerminalService, WorkflowService } from './services.gen';
import type {
  TerminalBufferSnapshot,
  TerminalCreateRequest,
  TerminalSessionInfo,
  TerminalShellProfile,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type {
  CanvasWorkflow,
  CanvasWorkflowRun,
  CanvasWorkflowStepRun,
  DiscoveredMCPServer,
  FlowCatalogResponse,
  FlowPresetDefinition,
  FlowStartInput,
  FlowStartResult,
  FlowTriggerStatus,
  FlowValidationReport,
  GitHooksStatus,
  MCPResourceContent,
  MCPToolCallResult,
  MCPToolInfo,
  SandboxExecResult,
  WorkflowTriggerEventRecord,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { mcpMockHandlers } from './mock/mock-canvas-chat-tools';
import { terminalMockHandlers } from './mock/mock-terminal';
import { callResult, requireNonNull } from './runtime';

export const terminalFlowsApi = {
  terminalDetectShells(): ResultAsync<readonly TerminalShellProfile[], Error> {
    return callResult<readonly TerminalShellProfile[]>(
      async () => (await TerminalService.DetectShells()) ?? [],
      'TerminalDetectShells',
      terminalMockHandlers.TerminalDetectShells,
    );
  },

  terminalCreate(req: TerminalCreateRequest): ResultAsync<TerminalSessionInfo, Error> {
    return callResult<TerminalSessionInfo>(
      async () => requireNonNull(await TerminalService.Create(req), 'TerminalCreate'),
      'TerminalCreate',
      () => terminalMockHandlers.TerminalCreate([req]),
    );
  },

  terminalList(repoPath: string): ResultAsync<readonly TerminalSessionInfo[], Error> {
    return callResult<readonly TerminalSessionInfo[]>(
      async () => (await TerminalService.List(repoPath)) ?? [],
      'TerminalList',
      terminalMockHandlers.TerminalList,
    );
  },

  terminalWrite(sessionID: string, data: string): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      async () => {
        await TerminalService.Write(sessionID, data);
        return true;
      },
      'TerminalWrite',
      terminalMockHandlers.TerminalWrite,
    );
  },

  terminalResize(sessionID: string, cols: number, rows: number): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      async () => {
        await TerminalService.Resize(sessionID, cols, rows);
        return true;
      },
      'TerminalResize',
      terminalMockHandlers.TerminalResize,
    );
  },

  terminalBuffer(sessionID: string): ResultAsync<string, Error> {
    return callResult<string>(
      () => TerminalService.Buffer(sessionID),
      'TerminalBuffer',
      terminalMockHandlers.TerminalBuffer,
    );
  },

  /** The replay buffer and the sequence number of its last chunk, for exact live-output dedupe. */
  terminalBufferSnapshot(sessionID: string): ResultAsync<TerminalBufferSnapshot, Error> {
    return callResult<TerminalBufferSnapshot>(
      () => TerminalService.BufferSnapshot(sessionID),
      'TerminalBufferSnapshot',
      terminalMockHandlers.TerminalBufferSnapshot,
    );
  },

  terminalSendSignal(sessionID: string, signal: string): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      async () => {
        await TerminalService.SendSignal(sessionID, signal);
        return true;
      },
      'TerminalSendSignal',
      terminalMockHandlers.TerminalSendSignal,
    );
  },

  terminalClose(sessionID: string): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      async () => {
        await TerminalService.Close(sessionID);
        return true;
      },
      'TerminalClose',
      terminalMockHandlers.TerminalClose,
    );
  },

  terminalCloseRepo(repoPath: string): ResultAsync<boolean, Error> {
    return callResult<boolean>(
      async () => {
        await TerminalService.CloseRepo(repoPath);
        return true;
      },
      'TerminalCloseRepo',
      terminalMockHandlers.TerminalCloseRepo,
    );
  },

  terminalActiveCounts(): ResultAsync<Readonly<Record<string, number>>, Error> {
    return callResult<Readonly<Record<string, number>>>(
      async () => {
        const out = await TerminalService.ActiveCounts();
        if (out === null) {
          return {};
        }
        const clean: Record<string, number> = {};
        for (const [k, v] of Object.entries(out)) {
          if (typeof v === 'number') {
            clean[k] = v;
          }
        }
        return clean;
      },
      'TerminalActiveCounts',
      terminalMockHandlers.TerminalActiveCounts,
    );
  },

  canvasGetFlowCatalog(repoPath: string): ResultAsync<FlowCatalogResponse, Error> {
    return callResult<FlowCatalogResponse>(
      () => WorkflowService.GetFlowCatalog(repoPath),
      'CanvasGetFlowCatalog',
    );
  },

  canvasListWorkflows(projectID: string): ResultAsync<readonly CanvasWorkflow[], Error> {
    return callResult<readonly CanvasWorkflow[]>(
      async () => (await WorkflowService.List(projectID)) ?? [],
      'CanvasListWorkflows',
    );
  },

  canvasGetWorkflow(slug: string, projectID: string): ResultAsync<CanvasWorkflow, Error> {
    return callResult<CanvasWorkflow>(
      () => WorkflowService.Get(slug, projectID),
      'CanvasGetWorkflow',
    );
  },

  canvasSaveWorkflow(
    projectID: string,
    repoRoot: string,
    def: FlowPresetDefinition,
    scope: string,
  ): ResultAsync<CanvasWorkflow, Error> {
    return callResult<CanvasWorkflow>(
      () => WorkflowService.Save(projectID, repoRoot, def, scope),
      'CanvasSaveWorkflow',
    );
  },

  canvasDeleteWorkflow(id: string): ResultAsync<void, Error> {
    return callResult<void>(() => WorkflowService.Delete(id), 'CanvasDeleteWorkflow');
  },

  canvasDiscoverMCPConnectors(
    repoPath: string,
  ): ResultAsync<readonly DiscoveredMCPServer[], Error> {
    return callResult<readonly DiscoveredMCPServer[]>(
      async () => (await WorkflowService.DiscoverMCPConnectors(repoPath)) ?? [],
      'CanvasDiscoverMCPConnectors',
      () => mcpMockHandlers.CanvasDiscoverMCPConnectors(),
    );
  },

  canvasListMCPTools(
    repoPath: string,
    serverName: string,
  ): ResultAsync<readonly MCPToolInfo[], Error> {
    return callResult<readonly MCPToolInfo[]>(
      async () => (await WorkflowService.ListMCPTools(repoPath, serverName)) ?? [],
      'CanvasListMCPTools',
      () => mcpMockHandlers.CanvasListMCPTools(repoPath, serverName),
    );
  },

  canvasCallMCPTool(
    repoPath: string,
    serverName: string,
    toolName: string,
    args: Readonly<Record<string, unknown>> = {},
  ): ResultAsync<MCPToolCallResult, Error> {
    return callResult<MCPToolCallResult>(
      () => WorkflowService.CallMCPTool(repoPath, serverName, toolName, JSON.stringify(args)),
      'CanvasCallMCPTool',
      () => mcpMockHandlers.CanvasCallMCPTool(repoPath, serverName, toolName),
    );
  },

  canvasReadMCPResource(
    repoPath: string,
    serverName: string,
    uri: string,
  ): ResultAsync<MCPResourceContent, Error> {
    return callResult<MCPResourceContent>(
      () => WorkflowService.ReadMCPResource(repoPath, serverName, uri),
      'CanvasReadMCPResource',
      () => mcpMockHandlers.CanvasReadMCPResource(repoPath, serverName, uri),
    );
  },

  canvasStartWorkflowRun(input: FlowStartInput): ResultAsync<FlowStartResult, Error> {
    return callResult<FlowStartResult>(
      () => WorkflowService.StartRun(input),
      'CanvasStartWorkflowRun',
    );
  },

  canvasResumeWorkflowRun(runID: string, humanChoice: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => WorkflowService.ResumeRun(runID, humanChoice),
      'CanvasResumeWorkflowRun',
    );
  },

  canvasCancelWorkflowRun(runID: string): ResultAsync<void, Error> {
    return callResult<void>(() => WorkflowService.CancelRun(runID), 'CanvasCancelWorkflowRun');
  },

  canvasValidateWorkflow(def: FlowPresetDefinition): ResultAsync<FlowValidationReport, Error> {
    return callResult<FlowValidationReport>(
      () => WorkflowService.ValidateDefinition(def),
      'CanvasValidateWorkflow',
    );
  },

  canvasCompleteSandboxStep(result: SandboxExecResult): ResultAsync<void, Error> {
    return callResult<void>(
      () => WorkflowService.CompleteSandboxStep(result),
      'CanvasCompleteSandboxStep',
    );
  },

  canvasSyncRepoFlows(
    repoRoot: string,
    projectID: string,
  ): ResultAsync<readonly CanvasWorkflow[], Error> {
    return callResult<readonly CanvasWorkflow[]>(
      async () => (await WorkflowService.SyncRepoFlows(repoRoot, projectID)) ?? [],
      'CanvasSyncRepoFlows',
    );
  },

  canvasListWorkflowRuns(
    workflowID: string,
    limit = 15,
  ): ResultAsync<readonly CanvasWorkflowRun[], Error> {
    return callResult<readonly CanvasWorkflowRun[]>(
      async () => (await WorkflowService.ListRuns(workflowID, limit)) ?? [],
      'CanvasListWorkflowRuns',
    );
  },

  canvasListActiveWorkflowRuns(): ResultAsync<readonly CanvasWorkflowRun[], Error> {
    return callResult<readonly CanvasWorkflowRun[]>(
      async () => (await WorkflowService.ListActiveRuns()) ?? [],
      'CanvasListActiveWorkflowRuns',
    );
  },

  canvasListWorkflowStepRuns(runID: string): ResultAsync<readonly CanvasWorkflowStepRun[], Error> {
    return callResult<readonly CanvasWorkflowStepRun[]>(
      async () => (await WorkflowService.ListStepRuns(runID)) ?? [],
      'CanvasListWorkflowStepRuns',
    );
  },

  canvasSetWorkflowEnabled(id: string, enabled: boolean): ResultAsync<CanvasWorkflow, Error> {
    return callResult<CanvasWorkflow>(
      () => WorkflowService.SetEnabled(id, enabled),
      'CanvasSetWorkflowEnabled',
    );
  },

  canvasWorkflowToYAML(def: FlowPresetDefinition): ResultAsync<string, Error> {
    return callResult<string>(() => WorkflowService.ToYAML(def), 'CanvasWorkflowToYAML');
  },

  canvasParseWorkflowYAML(raw: string): ResultAsync<FlowPresetDefinition, Error> {
    return callResult<FlowPresetDefinition>(
      () => WorkflowService.ParseYAML(raw),
      'CanvasParseWorkflowYAML',
    );
  },

  canvasPreviewCron(expr: string, tz: string, count = 3): ResultAsync<readonly string[], Error> {
    return callResult<readonly string[]>(
      async () => (await WorkflowService.PreviewCron(expr, tz, count)) ?? [],
      'CanvasPreviewCron',
    );
  },

  canvasFlowTriggerStatus(repoPath: string): ResultAsync<FlowTriggerStatus, Error> {
    return callResult<FlowTriggerStatus>(
      () => WorkflowService.TriggerStatus(repoPath),
      'CanvasFlowTriggerStatus',
    );
  },

  canvasListTriggerEvents(
    workflowID: string,
    limit = 25,
  ): ResultAsync<readonly WorkflowTriggerEventRecord[], Error> {
    return callResult<readonly WorkflowTriggerEventRecord[]>(
      async () => (await WorkflowService.ListTriggerEvents(workflowID, limit)) ?? [],
      'CanvasListTriggerEvents',
    );
  },

  canvasTestFireTrigger(
    workflowID: string,
    nodeID: string,
    repoPath: string,
    payloadJSON = '{}',
  ): ResultAsync<FlowStartResult, Error> {
    return callResult<FlowStartResult>(
      () => WorkflowService.TestFireTrigger(workflowID, nodeID, repoPath, payloadJSON),
      'CanvasTestFireTrigger',
    );
  },

  canvasInstallGitHooks(repoPath: string): ResultAsync<GitHooksStatus, Error> {
    return callResult<GitHooksStatus>(
      () => WorkflowService.InstallGitHooks(repoPath),
      'CanvasInstallGitHooks',
    );
  },

  canvasUninstallGitHooks(repoPath: string): ResultAsync<GitHooksStatus, Error> {
    return callResult<GitHooksStatus>(
      () => WorkflowService.UninstallGitHooks(repoPath),
      'CanvasUninstallGitHooks',
    );
  },

  canvasGitHooksStatus(repoPath: string): ResultAsync<GitHooksStatus, Error> {
    return callResult<GitHooksStatus>(
      () => WorkflowService.GitHooksStatus(repoPath),
      'CanvasGitHooksStatus',
    );
  },
};
