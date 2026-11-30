import type { Accessor, Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { emitDropChanged, removeSharedTriageSuggestion } from '../../stores/drop-store';
import type { CanvasChatAgentId, CanvasThought } from '../../types/canvas';
import type { CardRect } from './edge-geometry';
import type { GraphPrefs } from './graph-background';
import { CARD_H, CARD_W, emitGraphChanged, parseDropPayload, titleOf } from './graph-view-helpers';
import type { NodeGeometryStore, WorldPos } from './node-geometry-store';
import { findFreeCanvasPos } from './node-placement';

export interface UseGraphDropIntakeOptions {
  readonly activeBoard: () => string;
  readonly activeBranchId: Accessor<string | null>;
  readonly thoughts: Accessor<readonly CanvasThought[]>;
  readonly setSelectedId: Setter<string | null>;
  readonly setSelectedIds: Setter<ReadonlySet<string>>;
  readonly nodeGeo?: NodeGeometryStore;
  readonly fallbackPos?: (id: string) => WorldPos | undefined;
  readonly prefs?: Accessor<GraphPrefs>;
  readonly viewportWorld?: Accessor<{
    readonly x: number;
    readonly y: number;
    readonly width: number;
    readonly height: number;
  }>;
  readonly nodePosFor: (id: string) => WorldPos;
  readonly snapPoint: (world: WorldPos) => WorldPos;
  readonly toWorld: (clientX: number, clientY: number) => WorldPos;
  readonly refreshBoard: (board: string, silent?: boolean) => Promise<void>;
  readonly openChatForThoughts: (
    thoughtIds: readonly string[],
    opts?: {
      readonly sessionId?: string | null;
      readonly agent?: CanvasChatAgentId;
      readonly title?: string;
    },
  ) => void;
}

async function consumeDroppedItem(dropId: string | null): Promise<void> {
  if (dropId === null || dropId === '') {
    return;
  }
  const res = await api.canvasDeleteDropItem(dropId);
  if (res.isOk()) {
    removeSharedTriageSuggestion(dropId);
    emitDropChanged();
  }
}

/**
 * Thought creation, drag-and-drop intake, and child spawning actions for GraphView.
 */
export function useGraphDropIntake(opts: UseGraphDropIntakeOptions) {
  const pendingRects = new Map<string, CardRect>();
  let pendingSeq = 0;

  const collectOccupiedRects = (): CardRect[] => {
    const rects: CardRect[] = [];
    for (const thought of opts.thoughts()) {
      if ((thought.archived_at ?? '') !== '') {
        continue;
      }
      const fallback = opts.fallbackPos?.(thought.id) ?? opts.nodePosFor(thought.id);
      const fromStore = opts.nodeGeo?.getRect(thought.id, fallback);
      rects.push(
        fromStore ?? {
          x: fallback.x,
          y: fallback.y,
          width: CARD_W,
          height: CARD_H,
        },
      );
    }
    for (const pending of pendingRects.values()) {
      rects.push(pending);
    }
    return rects;
  };

  const reserveFreePos = (
    preferred: WorldPos,
  ): { readonly key: string; readonly pos: WorldPos } => {
    const graphPrefs = opts.prefs?.();
    const gridSize = graphPrefs?.snapToGrid ? graphPrefs.spacing : 0;
    const viewport = opts.viewportWorld?.();
    const maxRowWidth =
      viewport !== undefined ? Math.max(CARD_W + 24, viewport.width - 160) : undefined;
    const pos = findFreeCanvasPos(opts.snapPoint(preferred), collectOccupiedRects(), {
      gridSize,
      maxRowWidth,
    });
    pendingSeq += 1;
    const key = `pending-${String(pendingSeq)}`;
    pendingRects.set(key, { x: pos.x, y: pos.y, width: CARD_W, height: CARD_H });
    return { key, pos };
  };

  const createThoughtAt = async (
    kind: string,
    title: string,
    body: string,
    at: WorldPos,
  ): Promise<boolean> => {
    const board = opts.activeBoard();
    if (board === '') {
      return false;
    }
    const { key, pos } = reserveFreePos(at);
    try {
      const createdRes = await api.canvasCreateThought(board, {
        BranchID: opts.activeBranchId() ?? '',
        Kind: kind,
        Title: title,
        Body: body,
        FileRefsJSON: '[]',
        MetaJSON: '{}',
      });
      if (createdRes.isErr()) {
        toast.error(createdRes.error.message);
        return false;
      }
      const created = createdRes.value;
      const snappedPos = { x: Math.round(pos.x), y: Math.round(pos.y) };
      opts.nodeGeo?.setPos(created.id, snappedPos);
      await api.canvasSetPosition(created.id, snappedPos.x, snappedPos.y);
      await opts.refreshBoard(board);
      emitGraphChanged();
      opts.setSelectedId(created.id);
      opts.setSelectedIds(new Set([created.id]));
      return true;
    } finally {
      pendingRects.delete(key);
    }
  };

  const handleCanvasDrop = (event: DragEvent): void => {
    event.preventDefault();
    const raw = event.dataTransfer?.getData('application/x-fabrik-drop') ?? '';
    const parsed = raw === '' ? null : parseDropPayload(raw);
    const text = event.dataTransfer?.getData('text/plain') ?? '';
    const world = opts.snapPoint(opts.toWorld(event.clientX, event.clientY));
    if (parsed === null && text.trim() === '') {
      return;
    }
    const body = parsed?.body ?? text.trim();
    const parsedKind = parsed?.kind ?? 'note';
    const kind =
      parsedKind === 'root' ||
      parsedKind === 'idea' ||
      parsedKind === 'constraint' ||
      parsedKind === 'context'
        ? parsedKind
        : 'note';
    const title = body.length > 60 ? `${body.slice(0, 60)}…` : body;
    void (async () => {
      const ok = await createThoughtAt(kind, title, body, world);
      if (ok) {
        await consumeDroppedItem(parsed?.id ?? null);
      }
    })();
  };

  const handleNodeDrop = (event: DragEvent, targetId: string): void => {
    event.preventDefault();
    event.stopPropagation();
    const raw = event.dataTransfer?.getData('application/x-fabrik-drop') ?? '';
    const parsed = raw === '' ? null : parseDropPayload(raw);
    if (parsed === null) {
      return;
    }
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    const target = opts.nodePosFor(targetId);
    const { key, pos: at } = reserveFreePos({ x: target.x + CARD_W + 32, y: target.y + 24 });
    let kind = 'note';
    if (parsed.kind === 'constraint' || parsed.kind === 'context') {
      kind = parsed.kind;
    }
    void (async () => {
      try {
        const createdRes = await api.canvasCreateThought(board, {
          BranchID: opts.activeBranchId() ?? '',
          Kind: kind,
          Title: parsed.body.length > 56 ? `${parsed.body.slice(0, 56)}…` : parsed.body,
          Body: parsed.body,
          FileRefsJSON: '[]',
          MetaJSON: '{}',
        });
        if (createdRes.isErr()) {
          toast.error(createdRes.error.message);
          return;
        }
        const created = createdRes.value;
        const snappedPos = { x: Math.round(at.x), y: Math.round(at.y) };
        opts.nodeGeo?.setPos(created.id, snappedPos);
        await api.canvasSetPosition(created.id, snappedPos.x, snappedPos.y);
        const edgeRes = await api.canvasCreateEdge(board, targetId, created.id, {
          kind: 'context',
          autoLinked: false,
          confidence: 1,
        });
        if (edgeRes.isErr()) {
          toast.error(edgeRes.error.message);
          return;
        }
        await consumeDroppedItem(parsed.id);
        await opts.refreshBoard(board);
        emitGraphChanged();
      } finally {
        pendingRects.delete(key);
      }
    })();
  };

  const spawnChild = (parentId: string, kind: string): void => {
    const board = opts.activeBoard();
    const parent = opts.thoughts().find((item) => item.id === parentId);
    if (board === '' || parent === undefined) {
      return;
    }
    const target = opts.nodePosFor(parentId);
    const { key, pos: at } = reserveFreePos({ x: target.x + CARD_W + 48, y: target.y + 40 });
    void (async () => {
      try {
        const createdRes = await api.canvasCreateThought(board, {
          BranchID: opts.activeBranchId() ?? '',
          Kind: kind,
          Title: kind === 'discuss' ? `Discuss: ${titleOf(parent)}` : `Task: ${titleOf(parent)}`,
          Body: '',
          FileRefsJSON: '[]',
          MetaJSON: '{}',
        });
        if (createdRes.isErr()) {
          toast.error(createdRes.error.message);
          return;
        }
        const created = createdRes.value;
        const snappedPos = { x: Math.round(at.x), y: Math.round(at.y) };
        opts.nodeGeo?.setPos(created.id, snappedPos);
        await api.canvasSetPosition(created.id, snappedPos.x, snappedPos.y);
        const edgeRes = await api.canvasCreateEdge(board, parentId, created.id, {
          kind: 'branch_of',
          autoLinked: false,
          confidence: 1,
        });
        if (edgeRes.isErr()) {
          toast.error(edgeRes.error.message);
          return;
        }
        await opts.refreshBoard(board, true);
        emitGraphChanged();
        opts.setSelectedId(created.id);
        opts.setSelectedIds(new Set([created.id]));
        if (kind === 'discuss') {
          opts.openChatForThoughts([created.id], {
            sessionId: null,
            agent: 'discuss',
            title: created.title || `Discuss: ${titleOf(parent)}`,
          });
        }
      } finally {
        pendingRects.delete(key);
      }
    })();
  };

  return {
    createThoughtAt,
    handleCanvasDrop,
    handleNodeDrop,
    spawnChild,
  };
}
