import { toast } from 'solid-sonner';
import type {
  CatalogAgent,
  CatalogNativeTool,
  FlowNode,
  FlowValidationReport,
} from '../../types/flow';
import { claimFlowDuplicateShortcut } from './flow-keyboard';
import { resolveFlowIcon } from './flow-icons';
import {
  installGitHooks,
  saveWorkflow,
  startRun,
  syncRepoFlows,
  testFireTrigger,
  uninstallGitHooks,
  updateNode,
} from '../../stores/flow-store';

export interface FlowKeyDownOptions {
  readonly active: boolean;
  readonly selectedId: string | null;
  readonly selectedEdgeId: string | null;
  readonly onCancelWire: () => void;
  readonly onDuplicateNode: (id: string) => void;
  readonly onDeleteNode: (id: string) => void;
  readonly onDeleteEdge: (id: string) => void;
}

export function handleFlowKeyDown(e: KeyboardEvent, opts: FlowKeyDownOptions): void {
  if (!opts.active) return;
  const tag = e.target instanceof HTMLElement ? e.target.tagName : undefined;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return;
  if (e.key === 'Escape') {
    opts.onCancelWire();
    return;
  }
  if (opts.selectedId !== null && claimFlowDuplicateShortcut(e, opts.selectedId)) {
    opts.onDuplicateNode(opts.selectedId);
    return;
  }
  if (e.key === 'Delete' || e.key === 'Backspace') {
    if (opts.selectedId) {
      e.preventDefault();
      opts.onDeleteNode(opts.selectedId);
    } else if (opts.selectedEdgeId) {
      e.preventDefault();
      opts.onDeleteEdge(opts.selectedEdgeId);
    }
  }
}

export function resolveFlowCatalogIcon(
  tools: ReadonlyMap<string, CatalogNativeTool>,
  agents: ReadonlyMap<string, CatalogAgent>,
  kind: string,
): string {
  const tool = tools.get(kind);
  if (tool?.icon) return resolveFlowIcon(kind, tool.icon);
  if (kind.startsWith('subagent.')) {
    return resolveFlowIcon(kind, agents.get(kind)?.icon);
  }
  return resolveFlowIcon(kind);
}

export function resolveFlowCatalogDesc(
  tools: ReadonlyMap<string, CatalogNativeTool>,
  agents: ReadonlyMap<string, CatalogAgent>,
  kind: string,
): string | undefined {
  const tool = tools.get(kind);
  if (tool?.description) return tool.description;
  if (kind.startsWith('subagent.')) {
    return agents.get(kind)?.description;
  }
  return undefined;
}

export async function testFireFlowTrigger(
  nodeId: string,
  repoPath: string,
  needsSave: boolean,
): Promise<void> {
  if (needsSave) {
    const saved = await saveWorkflow('', repoPath);
    if (!saved) return;
  }
  const outcome = await testFireTrigger(nodeId, repoPath, '{}');
  if (!outcome.ok) {
    toast.error(outcome.error ?? 'Failed to test fire trigger');
    return;
  }
  toast.success(`Test fired ${outcome.workflowTitle}`, {
    description: `Run ${outcome.runId ?? ''} started`,
  });
}

export async function installFlowGitHooks(repoPath: string): Promise<void> {
  if (!repoPath) {
    toast.error('Select a repository first');
    return;
  }
  if (await installGitHooks(repoPath)) {
    toast.success('Installed / synced Fabrik git hooks');
  }
}

export async function uninstallFlowGitHooks(repoPath: string): Promise<void> {
  if (!repoPath) return;
  if (await uninstallGitHooks(repoPath)) {
    toast.success('Removed Fabrik git hooks');
  }
}

export async function syncFlowRepoAction(
  repoPath: string,
  loadError: () => string | null,
): Promise<void> {
  if (!repoPath) {
    toast.error('Select a repository before syncing .fabrik/flows');
    return;
  }
  await syncRepoFlows(repoPath);
  if (!loadError()) {
    toast.success('Synced .fabrik/flows/*.yaml');
  }
}

export function toggleFlowSkillAction(node: FlowNode | null, skillId: string): void {
  if (!node) return;
  const prev = node.skills ?? [];
  const next = prev.includes(skillId) ? prev.filter((s) => s !== skillId) : [...prev, skillId];
  updateNode(node.id, { skills: next });
}

export async function executeFlowRunAction(opts: {
  readonly validation: FlowValidationReport;
  readonly dirty: boolean;
  readonly activeSlug: string | null;
  readonly repoPath: string;
  readonly issueId: string;
  readonly inputs?: Readonly<Record<string, unknown>>;
  readonly onInvalidNode: (nodeId?: string) => void;
}): Promise<void> {
  if (!opts.validation.valid && opts.validation.errors[0]) {
    toast.error(opts.validation.errors[0].message);
    opts.onInvalidNode(opts.validation.errors[0].node_id);
    return;
  }
  if (opts.dirty) {
    const saved = await saveWorkflow('', opts.repoPath);
    if (!saved) return;
  }
  if (opts.activeSlug) {
    void startRun(opts.activeSlug, opts.repoPath, opts.issueId.trim(), opts.inputs);
  }
}
