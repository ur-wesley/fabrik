import { api } from '../lib/api';
import {
  activeFlowCountForRepo,
  activeFlowsByRepo,
  resetActiveRunsForTest,
} from './flow-store-active-runs';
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
import {
  buildWorkflowSavePayload,
  computeFlowAutoLayoutPositions,
  disconnectFlowNode,
  duplicateFlowNode,
  parseFlowDefinitionJson,
  slugifyTitle,
} from './flow-store-helpers';
import { createFlowLoadGuard } from './flow-store-loads';
import {
  cancelRun,
  installGitHooks,
  loadRunSteps,
  loadWorkflowRuns,
  resumeRun,
  setWorkflowEnabledById,
  startRun,
  subscribeFlowEvents,
  testFireTrigger,
  toggleWorkflowEnabled,
  uninstallGitHooks,
  type FlowRunStartOutcome,
} from './flow-store-runs';
import {
  activeRunId,
  activeSlug,
  activeWorkflow,
  catalogAgents,
  catalogNativeTools,
  catalogPresets,
  catalogSkills,
  definition,
  dirty,
  loadError,
  recentRuns,
  runStatus,
  saving,
  selectedRunId,
  setActiveRunId,
  setActiveSlug,
  setActiveWorkflow,
  setCatalogAgents,
  setCatalogNativeTools,
  setCatalogPresets,
  setCatalogSkills,
  setDefinition,
  setDirty,
  setLoadError,
  setRecentRuns,
  setRunStatus,
  setSaving,
  setSelectedRunId,
  setStepLogs,
  setStepStates,
  setWorkflows,
  stepLogs,
  stepStates,
  workflows,
} from './flow-store-signals';
import {
  loadTriggerEvents,
  loadTriggerStatus,
  triggerEvents,
  triggerStatus,
} from './flow-store-triggers';
import type { FlowDefinition, FlowNode, FlowNodePosition, WorkflowRecord } from '../types/flow';

export {
  activeFlowCountForRepo,
  activeFlowsByRepo,
  cancelRun,
  installGitHooks,
  loadRunSteps,
  loadTriggerEvents,
  loadTriggerStatus,
  loadWorkflowRuns,
  resetActiveRunsForTest,
  resumeRun,
  setWorkflowEnabledById,
  slugifyTitle,
  startRun,
  subscribeFlowEvents,
  testFireTrigger,
  toggleWorkflowEnabled,
  uninstallGitHooks,
};
export type { FlowRunStartOutcome };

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
    stepLogs,
    recentRuns,
    selectedRunId,
    triggerStatus,
    triggerEvents,
    activeFlowsByRepo,
    activeFlowCountForRepo,
    setActiveSlug,
    loadCatalog,
    loadWorkflows,
    ensureFlowsLoaded,
    loadWorkflowBySlug,
    loadWorkflowRuns,
    loadRunSteps,
    loadTriggerStatus,
    loadTriggerEvents,
    toggleWorkflowEnabled,
    testFireTrigger,
    installGitHooks,
    uninstallGitHooks,
    applyParsedDefinition,
    createWorkflow,
    cloneWorkflowAsCustom,
    importWorkflowDefinition,
    updateWorkflowMeta,
    saveWorkflow,
    deleteWorkflow,
    syncRepoFlows,
    startRun,
    resumeRun,
    setWorkflowEnabledById,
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

const FLOW_CACHE_TTL_MS = 30_000;
let lastCatalogRepo: string | null = null;
let lastCatalogAt = 0;
let lastWorkflowsProject: string | null = null;
let lastWorkflowsAt = 0;
const catalogLoads = createFlowLoadGuard();
const workflowsLoads = createFlowLoadGuard();
const workflowLoads = createFlowLoadGuard();

export function loadCatalog(repoPath?: string, force = false): Promise<void> {
  const key = repoPath ?? '';
  if (
    !force &&
    lastCatalogRepo === key &&
    catalogPresets().length + catalogNativeTools().length + catalogAgents().length > 0 &&
    Date.now() - lastCatalogAt < FLOW_CACHE_TTL_MS
  ) {
    return Promise.resolve();
  }
  return catalogLoads.run(key, async (isStale) => {
    const res = await api.canvasGetFlowCatalog(key);
    if (isStale()) {
      return;
    }
    if (res.isErr()) {
      setLoadError(res.error.message);
      return;
    }
    const cat = res.value;
    lastCatalogRepo = key;
    lastCatalogAt = Date.now();
    setCatalogAgents(cat.agents ?? []);
    setCatalogSkills(cat.skills ?? []);
    setCatalogNativeTools(cat.native_tools ?? []);
    setCatalogPresets(cat.presets ?? []);
    setLoadError(null);
  });
}

export function loadWorkflows(projectId?: string, force = false): Promise<void> {
  const key = projectId ?? '';
  if (
    !force &&
    lastWorkflowsProject === key &&
    workflows().length > 0 &&
    Date.now() - lastWorkflowsAt < FLOW_CACHE_TTL_MS
  ) {
    return Promise.resolve();
  }
  return workflowsLoads.run(key, async (isStale) => {
    const res = await api.canvasListWorkflows(key);
    if (isStale()) {
      return;
    }
    if (res.isErr()) {
      setLoadError(res.error.message);
      return;
    }
    lastWorkflowsProject = key;
    lastWorkflowsAt = Date.now();
    setWorkflows(res.value);
    setLoadError(null);
  });
}

export async function ensureFlowsLoaded(repoPath?: string): Promise<void> {
  const repo = repoPath ?? '';
  await Promise.all([
    loadCatalog(repo),
    loadWorkflows(),
    loadTriggerStatus(repo),
    loadTriggerEvents(''),
  ]);
}

export function loadWorkflowBySlug(slug: string, projectId?: string): Promise<void> {
  return workflowLoads.run(`${projectId ?? ''}|${slug}`, async (isStale) => {
    const res = await api.canvasGetWorkflow(slug, projectId ?? '');
    if (isStale()) {
      return;
    }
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
    setStepLogs({});
    setRunStatus(null);
    setActiveRunId(null);
    setSelectedRunId(null);
    setLoadError(null);
    void loadWorkflowRuns(w.id);
    void loadTriggerEvents(w.id);
  });
}

export function applyParsedDefinition(nextDef: FlowDefinition): void {
  setDefinition(nextDef);
  setDirty(true);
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
  patch: Partial<
    Pick<
      FlowDefinition,
      'title' | 'description' | 'category' | 'enabled' | 'env' | 'concurrency' | 'timeout_sec'
    >
  >,
): void {
  updateDefinition((d) => ({
    ...d,
    ...(patch.title !== undefined ? { title: patch.title } : {}),
    ...(patch.description !== undefined ? { description: patch.description } : {}),
    ...(patch.category !== undefined ? { category: patch.category } : {}),
    ...(patch.enabled !== undefined ? { enabled: patch.enabled } : {}),
    ...(patch.env !== undefined ? { env: patch.env } : {}),
    ...(patch.concurrency !== undefined ? { concurrency: patch.concurrency } : {}),
    ...(patch.timeout_sec !== undefined ? { timeout_sec: patch.timeout_sec } : {}),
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
    await loadWorkflows(projectId, true);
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
  await loadWorkflows(projectId, true);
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
  await loadWorkflows(projectId, true);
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
  patch: Partial<
    Pick<
      FlowNode,
      | 'title'
      | 'description'
      | 'provider'
      | 'skills'
      | 'config'
      | 'if'
      | 'env'
      | 'working_directory'
      | 'timeout_sec'
      | 'continue_on_error'
    >
  >,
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
