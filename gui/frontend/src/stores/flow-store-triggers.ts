import { createSignal } from 'solid-js';
import { api } from '../lib/api';
import type { FlowTriggerStatusInfo, WorkflowTriggerEventItem } from '../types/flow';
import { createFlowLoadGuard } from './flow-store-loads';

const TRIGGER_CACHE_TTL_MS = 30_000;
const [triggerStatus, setTriggerStatus] = createSignal<FlowTriggerStatusInfo | null>(null);
const [triggerEvents, setTriggerEvents] = createSignal<readonly WorkflowTriggerEventItem[]>([]);
let lastTriggerStatusRepo: string | null = null;
let lastTriggerStatusAt = 0;
let lastTriggerEventsKey: string | null = null;
let lastTriggerEventsAt = 0;
const triggerStatusLoads = createFlowLoadGuard();
const triggerEventsLoads = createFlowLoadGuard();

export { triggerEvents, triggerStatus, setTriggerStatus };

export function loadTriggerStatus(repoPath: string, force = false): Promise<void> {
  if (
    !force &&
    lastTriggerStatusRepo === repoPath &&
    triggerStatus() !== null &&
    Date.now() - lastTriggerStatusAt < TRIGGER_CACHE_TTL_MS
  ) {
    return Promise.resolve();
  }
  return triggerStatusLoads.run(repoPath, async (isStale) => {
    const res = await api.canvasFlowTriggerStatus(repoPath);
    if (isStale() || res.isErr()) {
      return;
    }
    lastTriggerStatusRepo = repoPath;
    lastTriggerStatusAt = Date.now();
    setTriggerStatus(res.value);
  });
}

export function loadTriggerEvents(workflowID = '', limit = 25, force = false): Promise<void> {
  const key = `${workflowID}:${limit}`;
  if (
    !force &&
    lastTriggerEventsKey === key &&
    Date.now() - lastTriggerEventsAt < TRIGGER_CACHE_TTL_MS
  ) {
    return Promise.resolve();
  }
  return triggerEventsLoads.run(key, async (isStale) => {
    const res = await api.canvasListTriggerEvents(workflowID, limit);
    if (isStale() || res.isErr()) {
      return;
    }
    lastTriggerEventsKey = key;
    lastTriggerEventsAt = Date.now();
    setTriggerEvents(res.value);
  });
}

export async function installGitHooks(
  repoPath: string,
  onError: (msg: string) => void,
): Promise<boolean> {
  const res = await api.canvasInstallGitHooks(repoPath);
  if (res.isErr()) {
    onError(res.error.message);
    return false;
  }
  await loadTriggerStatus(repoPath, true);
  return true;
}

export async function uninstallGitHooks(
  repoPath: string,
  onError: (msg: string) => void,
): Promise<boolean> {
  const res = await api.canvasUninstallGitHooks(repoPath);
  if (res.isErr()) {
    onError(res.error.message);
    return false;
  }
  await loadTriggerStatus(repoPath, true);
  return true;
}
