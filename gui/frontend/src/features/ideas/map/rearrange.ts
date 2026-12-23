import type { IdeaPosition, IdeaSnapshot } from '../../../types/ideas';
import { ideaDegrees, ideaNodeDimensions, type MapRect } from './map-model';
import { findFreeSpot } from './placement';
import type { LayoutRequest, LayoutResponse } from '../../lookup/graph-layout.worker';

export type IdeaLayoutPositions = LayoutResponse['positions'];
export type IdeaLayoutRunner = (request: LayoutRequest) => Promise<IdeaLayoutPositions>;

/** ForceAtlas2 treats nodes as points a few units apart; idea cards need far more room. */
const LAYOUT_UNIT = 12;

/** Seeds ForceAtlas2 with the current map and marks hand-moved ideas as fixed. */
export function buildRearrangeRequest(snapshot: IdeaSnapshot): LayoutRequest {
  const known = new Set(snapshot.ideas.map((idea) => idea.id));
  const edges = snapshot.links
    .filter((link) => link.a_id !== link.b_id && known.has(link.a_id) && known.has(link.b_id))
    .map((link) => ({ src: link.a_id, dst: link.b_id }));
  const nodes = snapshot.ideas.map((idea) => ({
    id: idea.id,
    x: (idea.x ?? 0) / LAYOUT_UNIT,
    y: (idea.y ?? 0) / LAYOUT_UNIT,
    size: 12,
    fixed: idea.pinned,
  }));
  return { nodes, edges };
}

/** Applies worker positions to unpinned ideas without overlaps and keeps pinned ideas verbatim. */
export function applyRearrangePositions(
  snapshot: IdeaSnapshot,
  positions: IdeaLayoutPositions,
): readonly IdeaPosition[] {
  const degrees = ideaDegrees(snapshot.links);
  const sizeOf = (id: string) => ideaNodeDimensions(degrees.get(id) ?? 0);
  const occupied: MapRect[] = snapshot.ideas
    .filter((idea) => idea.pinned)
    .map((idea) => ({ x: idea.x ?? 0, y: idea.y ?? 0, ...sizeOf(idea.id) }));
  return snapshot.ideas.map((idea) => {
    const old = { x: idea.x ?? 0, y: idea.y ?? 0 };
    if (idea.pinned) {
      return { id: idea.id, ...old, pinned: true };
    }
    const next = positions[idea.id];
    const wanted =
      next !== undefined && Number.isFinite(next.x) && Number.isFinite(next.y)
        ? { x: Math.round(next.x * LAYOUT_UNIT), y: Math.round(next.y * LAYOUT_UNIT) }
        : old;
    const size = sizeOf(idea.id);
    const spot = findFreeSpot(wanted, size, occupied);
    occupied.push({ ...spot, ...size });
    return { id: idea.id, x: spot.x, y: spot.y, pinned: false };
  });
}

function runWorkerLayout(request: LayoutRequest): Promise<IdeaLayoutPositions> {
  return new Promise((resolve, reject) => {
    let worker: Worker;
    try {
      worker = new Worker(new URL('../../lookup/graph-layout.worker.ts', import.meta.url), {
        type: 'module',
      });
    } catch (error) {
      reject(error instanceof Error ? error : new Error('Could not start the layout worker'));
      return;
    }
    const stop = (): void => {
      worker.terminate();
    };
    worker.addEventListener('message', (event: MessageEvent<LayoutResponse>) => {
      stop();
      resolve(event.data.positions);
    });
    worker.addEventListener('error', () => {
      stop();
      reject(new Error('The layout worker failed'));
    });
    worker.postMessage(request, { transfer: [] });
  });
}

/** Rearranges all unpinned ideas with the shared ForceAtlas2 worker. */
export async function rearrangeIdeas(
  snapshot: IdeaSnapshot,
  runLayout: IdeaLayoutRunner = runWorkerLayout,
): Promise<readonly IdeaPosition[]> {
  const request = buildRearrangeRequest(snapshot);
  if (request.nodes.length <= 1) {
    return applyRearrangePositions(snapshot, {});
  }
  const positions = await runLayout(request);
  return applyRearrangePositions(snapshot, positions);
}
