import { createEffect } from 'solid-js';
import { loadTriggerStatus } from '../../stores/flow-store';

export interface FlowTriggerStatusSyncInput {
  readonly repo: () => string;
  readonly visible: () => boolean;
}

/**
 * Keeps the flow trigger status in sync with the active repo, but only while the Flows screen
 * is visible: a repo change made from another screen marks the status dirty and refreshes it
 * on the way back. `ensureFlowsLoaded` already covers the first repo, so the mount run never
 * fires a second `canvasFlowTriggerStatus` call.
 */
export function createFlowTriggerStatusSync(input: FlowTriggerStatusSyncInput): void {
  let lastRepo: string | null = null;
  let pending = false;
  createEffect(() => {
    const repo = input.repo();
    if (repo === '') {
      return;
    }
    const visible = input.visible();
    const changed = lastRepo !== null && repo !== lastRepo;
    lastRepo = repo;
    if (changed && !visible) {
      pending = true;
      return;
    }
    if (changed || (visible && pending)) {
      pending = false;
      void loadTriggerStatus(repo);
    }
  });
}
