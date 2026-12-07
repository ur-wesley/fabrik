import { untrack } from 'solid-js';
import { api } from '../lib/api';
import type { WorkflowRecord, WorkflowRunRecord } from '../types/flow';
import {
  mountRefCountedFlowEvents,
  registerFlowSubscriptionReset,
  removeActiveRun,
  upsertActiveRun,
} from './flow-store-active-runs';
import { parseFlowDefinitionJson, stepRunsToStateMap } from './flow-store-helpers';
import { createFlowLoadGuard } from './flow-store-loads';
import {
  activeRunId,
  activeSlug,
  activeWorkflow,
  definition,
  setActiveRunId,
  setActiveSlug,
  setActiveWorkflow,
  setDefinition,
  setDirty,
  setLoadError,
  setRecentRuns,
  setRunStatus,
  setSelectedRunId,
  setStepLogs,
  setStepStates,
  setWorkflows,
} from './flow-store-signals';
import {
  installGitHooks as installGitHooksWithError,
  loadTriggerEvents,
  loadTriggerStatus,
  setTriggerStatus,
  uninstallGitHooks as uninstallGitHooksWithError,
} from './flow-store-triggers';

export { loadTriggerEvents, loadTriggerStatus };

export interface FlowRunStartOutcome {
  readonly ok: boolean;
  readonly runId: string | null;
  readonly workflowTitle: string;
  readonly error: string | null;
}

const MAX_STEP_LOG_CHARS = 256 * 1024;
let sharedRunSubUnsub: (() => void) | null = null;
const runsLoads = createFlowLoadGuard();
const stepsLoads = createFlowLoadGuard();

// The shared subscription lives for the window's lifetime. A test reset drops the stale handle so a test file
// that ran earlier cannot leave the event bus subscribed for the next file.
registerFlowSubscriptionReset(() => {
  sharedRunSubUnsub = null;
});

function ensureFlowEventsSubscribed(): void {
  if (sharedRunSubUnsub === null) {
    sharedRunSubUnsub = subscribeFlowEvents();
  }
}

export function subscribeFlowEvents(): () => void {
  return mountRefCountedFlowEvents({
    onStep: (ev) => {
      untrack(() => {
        const currentRun = activeRunId();
        if (ev.run_id && currentRun && ev.run_id !== currentRun) {
          return;
        }
        if (!currentRun && ev.run_id) {
          setActiveRunId(ev.run_id);
        }
        setStepStates((prev) => ({ ...prev, [ev.node_id]: ev }));
        if (ev.status === 'waiting_human') {
          setRunStatus('waiting_human');
        } else if (ev.status === 'failed') {
          setRunStatus('failed');
        }
      });
    },
    onLog: (chunk) => {
      untrack(() => {
        const currentRun = activeRunId();
        if (chunk.run_id && currentRun && chunk.run_id !== currentRun) {
          return;
        }
        setStepLogs((prev) => {
          const combined = (prev[chunk.node_id] ?? '') + chunk.chunk;
          const bounded =
            combined.length > MAX_STEP_LOG_CHARS
              ? combined.slice(combined.length - MAX_STEP_LOG_CHARS)
              : combined;
          return {
            ...prev,
            [chunk.node_id]: bounded,
          };
        });
      });
    },
    onTriggerStatus: (st) => {
      untrack(() => {
        setTriggerStatus(st);
      });
    },
    onTriggerFired: () => {
      untrack(() => {
        const wfId = activeWorkflow()?.id;
        if (wfId) {
          void loadWorkflowRuns(wfId);
          void loadTriggerEvents(wfId);
        }
      });
    },
    onUpdated: (raw) => {
      untrack(() => {
        const currentRun = activeRunId();
        if (raw.status && (!currentRun || raw.id === currentRun)) {
          setRunStatus(raw.status);
          const wfId = activeWorkflow()?.id;
          if (wfId) {
            void loadWorkflowRuns(wfId);
          }
        }
      });
    },
  });
}

export function loadWorkflowRuns(workflowId: string, limit = 15): Promise<void> {
  if (!workflowId) {
    setRecentRuns([]);
    return Promise.resolve();
  }
  return runsLoads.run(`${workflowId}|${limit}`, async (isStale) => {
    const res = await api.canvasListWorkflowRuns(workflowId, limit);
    if (isStale() || res.isErr()) {
      return;
    }
    setRecentRuns(res.value);
  });
}

export function loadRunSteps(run: WorkflowRunRecord): Promise<void> {
  return stepsLoads.run(run.id, async (isStale) => {
    const res = await api.canvasListWorkflowStepRuns(run.id);
    if (isStale()) {
      return;
    }
    if (res.isErr()) {
      setLoadError(res.error.message);
      return;
    }
    setSelectedRunId(run.id);
    setActiveRunId(run.id);
    setRunStatus(run.status);
    setStepLogs({});
    setStepStates(stepRunsToStateMap(run, res.value));
  });
}

export async function toggleWorkflowEnabled(
  enabled: boolean,
  repoPath = '',
): Promise<WorkflowRecord | null> {
  const cur = activeWorkflow();
  if (!cur) {
    const prev = definition();
    if (prev) {
      setDefinition({ ...prev, enabled });
      setDirty(true);
    }
    return null;
  }
  return setWorkflowEnabledById(cur.id, enabled, repoPath);
}

export async function setWorkflowEnabledById(
  workflowId: string,
  enabled: boolean,
  repoPath = '',
): Promise<WorkflowRecord | null> {
  const res = await api.canvasSetWorkflowEnabled(workflowId, enabled);
  if (res.isErr()) {
    setLoadError(res.error.message);
    return null;
  }
  const updated = res.value;
  if (activeWorkflow()?.id === updated.id) {
    setActiveWorkflow(updated);
    setDefinition(parseFlowDefinitionJson(updated.definition_json));
  }
  setWorkflows((prev) => prev.map((w) => (w.id === updated.id ? updated : w)));
  void loadTriggerStatus(repoPath);
  void loadTriggerEvents('');
  return updated;
}

export async function testFireTrigger(
  nodeId: string,
  repoPath: string,
  payloadJson = '{}',
): Promise<FlowRunStartOutcome> {
  const cur = activeWorkflow();
  if (!cur) {
    return {
      ok: false,
      runId: null,
      workflowTitle: activeSlug() ?? '',
      error: 'Save the workflow before test firing a trigger',
    };
  }
  ensureFlowEventsSubscribed();
  setStepStates({});
  setStepLogs({});
  setRunStatus('running');
  const res = await api.canvasTestFireTrigger(cur.id, nodeId, repoPath, payloadJson);
  if (res.isErr()) {
    setRunStatus('failed');
    setLoadError(res.error.message);
    return {
      ok: false,
      runId: null,
      workflowTitle: cur.title || cur.slug,
      error: res.error.message,
    };
  }
  const { run, workflow } = res.value;
  setActiveRunId(run.id);
  setSelectedRunId(run.id);
  setRunStatus(run.status || 'running');
  upsertActiveRun(run.id, run.repo_path || repoPath, run.status || 'running');
  void loadWorkflowRuns(workflow.id);
  void loadTriggerEvents(workflow.id);
  return {
    ok: true,
    runId: run.id,
    workflowTitle: workflow.title || workflow.slug,
    error: null,
  };
}

export function installGitHooks(repoPath: string): Promise<boolean> {
  return installGitHooksWithError(repoPath, setLoadError);
}

export function uninstallGitHooks(repoPath: string): Promise<boolean> {
  return uninstallGitHooksWithError(repoPath, setLoadError);
}

export async function startRun(
  slug: string,
  repoPath: string,
  issueId?: string,
  inputs?: Readonly<Record<string, unknown>>,
): Promise<FlowRunStartOutcome> {
  ensureFlowEventsSubscribed();
  setStepStates({});
  setStepLogs({});
  setSelectedRunId(null);
  setRunStatus('running');
  const res = await api.canvasStartWorkflowRun({
    slug,
    repo_path: repoPath,
    issue_id: issueId ?? '',
    workflow_id: '',
    project_id: '',
    board_id: '',
    ...(inputs && Object.keys(inputs).length > 0 ? { inputs: { ...inputs } } : {}),
  });
  if (res.isErr()) {
    setRunStatus('failed');
    setLoadError(res.error.message);
    return { ok: false, runId: null, workflowTitle: slug, error: res.error.message };
  }
  const { run, workflow } = res.value;
  setActiveSlug(workflow.slug);
  setActiveWorkflow(workflow);
  setDefinition(parseFlowDefinitionJson(workflow.definition_json));
  setDirty(false);
  setActiveRunId(run.id);
  setSelectedRunId(run.id);
  setRunStatus(run.status || 'running');
  upsertActiveRun(run.id, run.repo_path || repoPath, run.status || 'running');
  setLoadError(null);
  void loadWorkflowRuns(workflow.id);
  return {
    ok: true,
    runId: run.id,
    workflowTitle: workflow.title || workflow.slug,
    error: null,
  };
}

export async function resumeRun(
  runId: string,
  humanChoice: 'approve' | 'review' | 'stop',
): Promise<void> {
  setRunStatus('running');
  const res = await api.canvasResumeWorkflowRun(runId, humanChoice);
  if (res.isErr()) {
    setRunStatus('failed');
    setLoadError(res.error.message);
    return;
  }
  setLoadError(null);
}

export async function cancelRun(runId: string): Promise<void> {
  const res = await api.canvasCancelWorkflowRun(runId);
  if (res.isErr()) {
    setLoadError(res.error.message);
    return;
  }
  removeActiveRun(runId);
  setRunStatus('cancelled');
  setLoadError(null);
}
