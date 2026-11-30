/**
 * Graph canvas store: nodes, edges, elkjs layout + roll-up states.
 * Reactive SolidJS store, `Result`-typed API boundary, zero `any`.
 */

import { createRoot, createSignal } from 'solid-js';
import { computeElkLayout } from '../features/graph/elk-layout';
import { api } from '../lib/api';
import { createAsyncDecisionPreset } from '../lib/decision-machine';
import {
  fetchCanvasBranches,
  fetchCanvasEdges,
  fetchCanvasLayout,
  fetchCanvasOutcomes,
  fetchCanvasThoughts,
} from '../lib/queries';
import type {
  CanvasBranch,
  CanvasEdge,
  CanvasOutcome,
  CanvasPosition,
  CanvasThought,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';

export interface GraphSelection {
  readonly nodeId: string | null;
  readonly sessionId: string | null;
}

export interface GraphStoreState {
  readonly thoughts: () => readonly CanvasThought[];
  readonly branches: () => readonly CanvasBranch[];
  readonly edges: () => readonly CanvasEdge[];
  readonly positions: () => readonly CanvasPosition[];
  readonly outcomes: () => readonly CanvasOutcome[];
  readonly loading: () => boolean;
  readonly error: () => string | null;
  readonly selection: () => GraphSelection;
  readonly layouting: () => boolean;
}

export interface GraphStoreActions {
  readonly refresh: (boardID: string) => Promise<void>;
  readonly setSelection: (sel: GraphSelection) => void;
  readonly selectNode: (nodeId: string | null) => void;
  readonly autoLayout: () => Promise<void>;
  readonly setPosition: (thoughtID: string, x: number, y: number) => Promise<void>;
}

export interface GraphStore {
  readonly state: GraphStoreState;
  readonly actions: GraphStoreActions;
}

const NODE_W = 260;
const NODE_H = 140;

function positionMap(list: readonly CanvasPosition[]): Readonly<Record<string, CanvasPosition>> {
  const out: Record<string, CanvasPosition> = {};
  for (const p of list) {
    out[p.thought_id] = p;
  }
  return out;
}

interface GraphBoardData {
  readonly thoughts: readonly CanvasThought[];
  readonly branches: readonly CanvasBranch[];
  readonly edges: readonly CanvasEdge[];
  readonly positions: readonly CanvasPosition[];
  readonly outcomes: readonly CanvasOutcome[];
}

export interface GraphStoreDeps {
  readonly loadBoard?: (boardID: string) => Promise<GraphBoardData>;
}

function createStoreInner(deps?: GraphStoreDeps): GraphStore {
  const [thoughts, setThoughts] = createSignal<readonly CanvasThought[]>([]);
  const [branches, setBranches] = createSignal<readonly CanvasBranch[]>([]);
  const [edges, setEdges] = createSignal<readonly CanvasEdge[]>([]);
  const [positions, setPositions] = createSignal<readonly CanvasPosition[]>([]);
  const [outcomes, setOutcomes] = createSignal<readonly CanvasOutcome[]>([]);
  const [layouting, setLayouting] = createSignal(false);
  const [mutationError, setMutationError] = createSignal<string | null>(null);
  const [selection, setSelection] = createSignal<GraphSelection>({ nodeId: null, sessionId: null });

  const loadBoardFn =
    deps?.loadBoard ??
    (async (boardID: string): Promise<GraphBoardData> => {
      const [nextThoughts, nextBranches, nextEdges, nextLayout, nextOutcomes] = await Promise.all([
        fetchCanvasThoughts(boardID),
        fetchCanvasBranches(boardID),
        fetchCanvasEdges(boardID),
        fetchCanvasLayout(boardID),
        fetchCanvasOutcomes(boardID),
      ]);
      return {
        thoughts: nextThoughts,
        branches: nextBranches,
        edges: nextEdges,
        positions: nextLayout,
        outcomes: nextOutcomes,
      };
    });

  const fetchMachine = createAsyncDecisionPreset<string, GraphBoardData>({
    id: 'graph-store:load',
    run: (boardID) => loadBoardFn(boardID),
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK' && snap.context.data !== null) {
        setThoughts(snap.context.data.thoughts);
        setBranches(snap.context.data.branches);
        setEdges(snap.context.data.edges);
        setPositions(snap.context.data.positions);
        setOutcomes(snap.context.data.outcomes);
      } else if (entry.eventType === 'LOAD' || entry.eventType === 'RESET') {
        setMutationError(null);
      }
    },
  });

  const loading = (): boolean =>
    fetchMachine.status() === 'loading' || fetchMachine.status() === 'revalidating';
  const error = (): string | null => mutationError() ?? fetchMachine.context().error;

  const refresh = async (boardID: string): Promise<void> => {
    setSelection({ nodeId: null, sessionId: null });
    if (boardID.trim() === '') {
      fetchMachine.send({ type: 'RESET' });
      setThoughts([]);
      setBranches([]);
      setEdges([]);
      setPositions([]);
      setOutcomes([]);
      return;
    }
    fetchMachine.send({ type: 'LOAD', input: boardID });
    await fetchMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  const selectNode = (nodeId: string | null): void => {
    setSelection((prev) => ({ ...prev, nodeId }));
  };

  const autoLayout = async (): Promise<void> => {
    const nodes = thoughts();
    if (nodes.length === 0) {
      return;
    }
    setLayouting(true);
    try {
      const posById = positionMap(positions());
      const next = await computeElkLayout(
        nodes.map((t) => {
          const p = posById[t.id];
          return {
            id: t.id,
            width: NODE_W,
            height: NODE_H,
            x: p?.x ?? 0,
            y: p?.y ?? 0,
            kind: t.kind,
          };
        }),
        edges(),
        { direction: 'RIGHT', gridSize: 24 },
      );
      if (next.length > 0) {
        setPositions(next);
        const res = await api.canvasSetPositions(next);
        if (res.isErr()) {
          setMutationError(res.error.message);
        }
      }
    } catch (err) {
      setMutationError(err instanceof Error ? err.message : String(err));
    } finally {
      setLayouting(false);
    }
  };

  const setPosition = async (thoughtID: string, x: number, y: number): Promise<void> => {
    setPositions((prev) => {
      const idx = prev.findIndex((p) => p.thought_id === thoughtID);
      const row: CanvasPosition = { thought_id: thoughtID, x, y };
      if (idx < 0) {
        return [...prev, row];
      }
      return prev.map((p, i) => (i === idx ? row : p));
    });
    const res = await api.canvasSetPosition(thoughtID, x, y);
    if (res.isErr()) {
      setMutationError(res.error.message);
    }
  };

  return {
    state: { thoughts, branches, edges, positions, outcomes, loading, error, selection, layouting },
    actions: {
      refresh,
      setSelection,
      selectNode,
      autoLayout,
      setPosition,
    },
  };
}

export function createGraphStore(deps?: GraphStoreDeps): GraphStore {
  return createRoot(() => createStoreInner(deps));
}
