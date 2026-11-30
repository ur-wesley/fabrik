import { Events } from '@wailsio/runtime';
import { createSignal, untrack } from 'solid-js';
import { api } from '../lib/api';
import type {
  CatalogAgent,
  CatalogNativeTool,
  CatalogPreset,
  CatalogSkill,
  FlowDefinition,
  FlowNode,
  FlowNodePosition,
  WorkflowEventPayload,
  WorkflowRecord,
  WorkflowRunRecord,
} from '../types/flow';
import { FLOW_EVENT_STEP_STREAM, FLOW_EVENT_UPDATED } from '../types/flow';
import {
  buildWorkflowSavePayload,
  computeFlowAutoLayoutPositions,
  disconnectFlowNode,
  duplicateFlowNode,
  isFlowUpdatedPayload,
  isWorkflowEventPayload,
  parseFlowDefinitionJson,
  slugifyTitle,
  stepRunsToStateMap,
} from './flow-store-helpers';
import {
  appendFlowEdge,
  applyFlowAutoLayoutPositions,
  buildClonedFlowDefinition,
  buildImportedFlowDefinition,
  buildNewFlowNode,
  buildStarterFlowDefinition,
  removeFlowDefinitionNode,
  updateFlowDefinitionNode,
} from './flow-store-blueprints';

export { slugifyTitle };

const [catalogAgents, setCatalogAgents] = createSignal<readonly CatalogAgent[]>([]);
const [catalogSkills, setCatalogSkills] = createSignal<readonly CatalogSkill[]>([]);
const [catalogNativeTools, setCatalogNativeTools] = createSignal<readonly CatalogNativeTool[]>([]);
const [catalogPresets, setCatalogPresets] = createSignal<readonly CatalogPreset[]>([]);
const [workflows, setWorkflows] = createSignal<readonly WorkflowRecord[]>([]);
const [activeSlug, setActiveSlug] = createSignal<string | null>(null);
const [activeWorkflow, setActiveWorkflow] = createSignal<WorkflowRecord | null>(null);
const [definition, setDefinition] = createSignal<FlowDefinition | null>(null);
const [dirty, setDirty] = createSignal(false);
const [saving, setSaving] = createSignal(false);
const [loadError, setLoadError] = createSignal<string | null>(null);
const [activeRunId, setActiveRunId] = createSignal<string | null>(null);
const [runStatus, setRunStatus] = createSignal<string | null>(null);
const [stepStates, setStepStates] = createSignal<Record<string, WorkflowEventPayload>>({});
const [recentRuns, setRecentRuns] = createSignal<readonly WorkflowRunRecord[]>([]);
const [selectedRunId, setSelectedRunId] = createSignal<string | null>(null);

let eventsSubscribed = false;

export function subscribeFlowEvents(): () => void {
  if (eventsSubscribed) {
    return () => {};
  }
  eventsSubscribed = true;
  let offStep: (() => void) | undefined;
  let offUpdated: (() => void) | undefined;
  try {
    offStep = Events.On(FLOW_EVENT_STEP_STREAM, (payload) => {
      untrack(() => {
        const raw: unknown = payload.data;
        if (!isWorkflowEventPayload(raw) || !raw.node_id) {
          return;
        }
        const ev = raw;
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
    });
    offUpdated = Events.On(FLOW_EVENT_UPDATED, (payload) => {
      untrack(() => {
        const raw: unknown = payload.data;
        if (!isFlowUpdatedPayload(raw)) {
          return;
        }
        const currentRun = activeRunId();
        if (raw.status && (!currentRun || raw.id === currentRun)) {
          setRunStatus(raw.status);
          const wfId = activeWorkflow()?.id;
          if (wfId) {
            void loadWorkflowRuns(wfId);
          }
        }
      });
    });
  } catch {
    /* vite dev: no Wails event bus */
  }
  return () => {
    eventsSubscribed = false;
    try {
      offStep?.();
      offUpdated?.();
    } catch {
      /* noop */
    }
  };
}

export function useFlowStore() {
  return {
    catalogAgents,
    catalogSkills,
    catalogNativeTools,
    catalogPresets,
    workflows,
    activeSlug,
    activeWorkflow,
    definition,
    dirty,
    saving,
    loadError,
    activeRunId,
    runStatus,
    stepStates,
    recentRuns,
    selectedRunId,
    setActiveSlug,
    loadCatalog,
    loadWorkflows,
    loadWorkflowBySlug,
    loadWorkflowRuns,
    loadRunSteps,
    createWorkflow,
    cloneWorkflowAsCustom,
    importWorkflowDefinition,
    updateWorkflowMeta,
    saveWorkflow,
    deleteWorkflow,
    syncRepoFlows,
    startRun,
    resumeRun,
    cancelRun,
    addNode,
    duplicateNode,
    disconnectNode,
    moveNode,
    updateNode,
    removeNode,
    addEdge,
    removeEdge,
    autoLayout,
  };
}

export async function loadCatalog(repoPath?: string): Promise<void> {
  const res = await api.canvasGetFlowCatalog(repoPath ?? '');
  if (res.isErr()) {
    setLoadError(res.error.message);
    return;
  }
  const cat = res.value;
  setCatalogAgents(cat.agents ?? []);
  setCatalogSkills(cat.skills ?? []);
  setCatalogNativeTools(cat.native_tools ?? []);
  setCatalogPresets(cat.presets ?? []);
  setLoadError(null);
}

export async function loadWorkflows(projectId?: string): Promise<void> {
  const res = await api.canvasListWorkflows(projectId ?? '');
  if (res.isErr()) {
    setLoadError(res.error.message);
    return;
  }
  setWorkflows(res.value);
  setLoadError(null);
}

export async function loadWorkflowRuns(workflowId: string, limit = 15): Promise<void> {
  if (!workflowId) {
    setRecentRuns([]);
    return;
  }
  const res = await api.canvasListWorkflowRuns(workflowId, limit);
  if (res.isErr()) {
    return;
  }
  setRecentRuns(res.value);
}

export async function loadRunSteps(run: WorkflowRunRecord): Promise<void> {
  const res = await api.canvasListWorkflowStepRuns(run.id);
  if (res.isErr()) {
    setLoadError(res.error.message);
    return;
  }
  setSelectedRunId(run.id);
  setActiveRunId(run.id);
  setRunStatus(run.status);
  setStepStates(stepRunsToStateMap(run, res.value));
}

export async function loadWorkflowBySlug(slug: string, projectId?: string): Promise<void> {
  const res = await api.canvasGetWorkflow(slug, projectId ?? '');
  if (res.isErr()) {
    setLoadError(res.error.message);
    return;
  }
  const w = res.value;
  setActiveSlug(slug);
  setActiveWorkflow(w);
  setDefinition(parseFlowDefinitionJson(w.definition_json));
  setDirty(false);
  setStepStates({});
  setRunStatus(null);
  setActiveRunId(null);
  setSelectedRunId(null);
  setLoadError(null);
  void loadWorkflowRuns(w.id);
}

export function createWorkflow(title: string, slug?: string, description = ''): void {
  const starter = buildStarterFlowDefinition(title, slug, description);
  resetDraftRunState(starter.slug, starter);
}

function resetDraftRunState(nextSlug: string, nextDef: FlowDefinition): void {
  setActiveSlug(nextSlug);
  setActiveWorkflow(null);
  setDefinition(nextDef);
  setDirty(true);
  setStepStates({});
  setRunStatus(null);
  setActiveRunId(null);
  setSelectedRunId(null);
  setRecentRuns([]);
  setLoadError(null);
}

export function cloneWorkflowAsCustom(): FlowDefinition | null {
  const cur = definition();
  if (!cur) {
    return null;
  }
  const cloned = buildClonedFlowDefinition(cur);
  resetDraftRunState(cloned.slug, cloned);
  return cloned;
}

export function importWorkflowDefinition(rawJson: string): string | null {
  const res = buildImportedFlowDefinition(rawJson);
  if (res.error !== null) {
    return res.error;
  }
  resetDraftRunState(res.def.slug, res.def);
  return null;
}

export function updateWorkflowMeta(
  patch: Partial<Pick<FlowDefinition, 'title' | 'description' | 'category'>>,
): void {
  updateDefinition((d) => ({
    ...d,
    ...(patch.title !== undefined ? { title: patch.title } : {}),
    ...(patch.description !== undefined ? { description: patch.description } : {}),
    ...(patch.category !== undefined ? { category: patch.category } : {}),
  }));
}

export async function saveWorkflow(
  projectId: string,
  repoRoot: string,
  scopeOverride?: 'repo' | 'global',
): Promise<WorkflowRecord | null> {
  const def = definition();
  if (!def) {
    return null;
  }
  const current = activeWorkflow();
  let scope = scopeOverride ?? current?.scope ?? (repoRoot ? 'repo' : 'global');
  let slug = def.slug;
  let title = def.title;
  if (scope === 'preset') {
    scope = repoRoot ? 'repo' : 'global';
    if (!slug.endsWith('-custom')) {
      slug = `${slug}-custom`;
      title = `${title} (Custom)`;
    }
  }
  setSaving(true);
  try {
    const payload = buildWorkflowSavePayload(def, slug, title);
    const res = await api.canvasSaveWorkflow(projectId, repoRoot, payload, scope);
    if (res.isErr()) {
      setLoadError(res.error.message);
      return null;
    }
    const saved = res.value;
    setActiveSlug(saved.slug);
    setActiveWorkflow(saved);
    setDefinition(parseFlowDefinitionJson(saved.definition_json));
    setDirty(false);
    setLoadError(null);
    await loadWorkflows(projectId);
    void loadWorkflowRuns(saved.id);
    return saved;
  } finally {
    setSaving(false);
  }
}

export async function deleteWorkflow(id: string, projectId?: string): Promise<void> {
  const res = await api.canvasDeleteWorkflow(id);
  if (res.isErr()) {
    setLoadError(res.error.message);
    return;
  }
  await loadWorkflows(projectId);
  const remaining = workflows();
  const first = remaining[0];
  if (first) {
    await loadWorkflowBySlug(first.slug, projectId);
  } else {
    setActiveSlug(null);
    setActiveWorkflow(null);
    setDefinition(null);
    setRecentRuns([]);
    setDirty(false);
  }
  setLoadError(null);
}

export async function syncRepoFlows(repoRoot: string, projectId?: string): Promise<void> {
  if (!repoRoot) {
    return;
  }
  const res = await api.canvasSyncRepoFlows(repoRoot, projectId ?? '');
  if (res.isErr()) {
    setLoadError(res.error.message);
    return;
  }
  await loadWorkflows(projectId);
  setLoadError(null);
}

export interface FlowRunStartOutcome {
  readonly ok: boolean;
  readonly runId: string | null;
  readonly workflowTitle: string;
  readonly error: string | null;
}

export async function startRun(
  slug: string,
  repoPath: string,
  issueId?: string,
): Promise<FlowRunStartOutcome> {
  subscribeFlowEvents();
  setStepStates({});
  setSelectedRunId(null);
  setRunStatus('running');
  const res = await api.canvasStartWorkflowRun({
    slug,
    repo_path: repoPath,
    issue_id: issueId ?? '',
    workflow_id: '',
    project_id: '',
    board_id: '',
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
  setRunStatus('cancelled');
  setLoadError(null);
}

function updateDefinition(updater: (prev: FlowDefinition) => FlowDefinition): void {
  const prev = definition();
  if (!prev) {
    return;
  }
  setDefinition(updater(prev));
  setDirty(true);
}

export function addNode(
  kind: string,
  title: string,
  position?: FlowNodePosition,
  extra?: {
    readonly description?: string;
    readonly skills?: readonly string[];
    readonly config?: Record<string, unknown>;
  },
): FlowNode | null {
  const prev = definition();
  if (!prev) {
    return null;
  }
  const node = buildNewFlowNode(prev, { kind, title, position, extra });
  updateDefinition((d) => ({ ...d, nodes: [...d.nodes, node] }));
  return node;
}

export function moveNode(id: string, position: FlowNodePosition): void {
  updateDefinition((d) => updateFlowDefinitionNode(d, id, { position }));
}

export function updateNode(
  id: string,
  patch: Partial<Pick<FlowNode, 'title' | 'description' | 'provider' | 'skills' | 'config'>>,
): void {
  updateDefinition((d) => updateFlowDefinitionNode(d, id, patch));
}

export function removeNode(id: string): void {
  updateDefinition((d) => removeFlowDefinitionNode(d, id));
}

export function duplicateNode(id: string): FlowNode | null {
  const prev = definition();
  if (!prev) {
    return null;
  }
  const result = duplicateFlowNode(prev, id);
  if (!result) {
    return null;
  }
  setDefinition(result.nextDef);
  setDirty(true);
  return result.created;
}

export function disconnectNode(id: string): void {
  updateDefinition((d) => disconnectFlowNode(d, id));
}

export function addEdge(from: string, fromPort: string, to: string, toPort = 'in'): void {
  if (!from || !to || from === to) {
    return;
  }
  updateDefinition((d) => appendFlowEdge(d, { from, fromPort, to, toPort }));
}

export function removeEdge(id: string): void {
  updateDefinition((d) => ({
    ...d,
    edges: d.edges.filter((e) => e.id !== id),
  }));
}

export async function autoLayout(): Promise<void> {
  const def = definition();
  if (!def || def.nodes.length === 0) {
    return;
  }
  const posMap = await computeFlowAutoLayoutPositions(def);
  updateDefinition((d) => applyFlowAutoLayoutPositions(d, posMap));
}
