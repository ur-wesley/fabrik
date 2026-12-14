import type { Accessor, Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import { notifyIssuesChanged } from '../../lib/issue-events';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import type { CanvasSidePanelTabId } from './canvas-chat-tabs';
import { emitGraphChanged, type EdgeSnapshot, type ThoughtSnapshot } from './graph-view-helpers';
import type { createNodeGeometryStore, WorldPos } from './node-geometry-store';

export interface UseGraphCrudActionsOptions {
  readonly activeBoard: () => string;
  readonly currentRepo: Accessor<string | null>;
  readonly thoughts: Accessor<readonly CanvasThought[]>;
  readonly visibleThoughts: Accessor<readonly CanvasThought[]>;
  readonly setThoughts: Setter<readonly CanvasThought[]>;
  readonly edges: Accessor<readonly CanvasEdge[]>;
  readonly setEdges: Setter<readonly CanvasEdge[]>;
  readonly selectedId: Accessor<string | null>;
  readonly setSelectedId: Setter<string | null>;
  readonly selectedIds: Accessor<ReadonlySet<string>>;
  readonly setSelectedIds: Setter<ReadonlySet<string>>;
  readonly selectedEdgeId: Accessor<string | null>;
  readonly setSelectedEdgeId: Setter<string | null>;
  readonly connectMode: Accessor<boolean>;
  readonly setConnectMode: Setter<boolean>;
  readonly connectFromId: Accessor<string | null>;
  readonly setConnectFromId: Setter<string | null>;
  readonly setActivePanelTab: (tab: CanvasSidePanelTabId) => void;
  readonly setSplitOpen: Setter<boolean>;
  readonly nodeGeo: ReturnType<typeof createNodeGeometryStore>;
  readonly nodePosFor: (id: string) => WorldPos;
  readonly refreshBoard: (board: string, silent?: boolean) => Promise<void>;
  readonly onSyncThoughtParam?: (thoughtId: string | null) => void;
}

export function useGraphCrudActions(opts: UseGraphCrudActionsOptions) {
  const restoreSnapshot = (snap: ThoughtSnapshot): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    void (async () => {
      const createdRes = await api.canvasCreateThought(board, {
        BranchID: snap.thought.branch_id ?? '',
        Kind: snap.thought.kind,
        Title: snap.thought.title,
        Body: snap.thought.body,
        FileRefsJSON: snap.thought.file_refs_json,
        MetaJSON: snap.thought.meta_json,
      });
      if (createdRes.isErr()) {
        toast.error(createdRes.error.message);
        return;
      }
      const created = createdRes.value;
      await api.canvasSetPosition(created.id, Math.round(snap.x), Math.round(snap.y));
      for (const edge of snap.incident) {
        const from = edge.from_id === snap.thought.id ? created.id : edge.from_id;
        const to = edge.to_id === snap.thought.id ? created.id : edge.to_id;
        const edgeRes = await api.canvasCreateEdge(board, from, to, {
          kind: edge.kind,
          autoLinked: false,
          confidence: 1,
        });
        if (edgeRes.isErr()) {
          toast.error(edgeRes.error.message);
          return;
        }
      }
      await opts.refreshBoard(board);
      emitGraphChanged();
      toast.success('Node restored');
    })();
  };

  const restoreEdgeSnapshot = (snap: EdgeSnapshot): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    void (async () => {
      const edgeRes = await api.canvasCreateEdge(board, snap.edge.from_id, snap.edge.to_id, {
        kind: snap.edge.kind,
        autoLinked: false,
        confidence: 1,
      });
      if (edgeRes.isErr()) {
        toast.error(edgeRes.error.message);
        return;
      }
      await opts.refreshBoard(board);
      emitGraphChanged();
      toast.success('Link restored');
    })();
  };

  const deleteThoughtUndo = (thoughtId: string): void => {
    const thought = opts.thoughts().find((item) => item.id === thoughtId);
    if (thought === undefined) {
      return;
    }
    const pos = opts.nodePosFor(thoughtId);
    const incident = opts
      .edges()
      .filter((edge) => edge.from_id === thoughtId || edge.to_id === thoughtId);
    const snap: ThoughtSnapshot = { thought, x: pos.x, y: pos.y, incident };
    opts.setThoughts((prev) => prev.filter((item) => item.id !== thoughtId));
    opts.setEdges((prev) =>
      prev.filter((edge) => edge.from_id !== thoughtId && edge.to_id !== thoughtId),
    );
    opts.nodeGeo.removeNode(thoughtId);
    if (opts.selectedId() === thoughtId) {
      opts.setSelectedId(null);
    }
    opts.setSelectedIds((prev) => {
      const next = new Set(prev);
      next.delete(thoughtId);
      return next;
    });
    toast('Node removed', {
      duration: 6000,
      action: { label: 'Undo', onClick: () => restoreSnapshot(snap) },
    });
    void (async () => {
      const res = await api.canvasDeleteThought(thoughtId);
      if (!res.isOk()) {
        toast.error(`Delete failed: ${res.error.message}`);
        await opts.refreshBoard(opts.activeBoard());
        return;
      }
      emitGraphChanged();
      notifyIssuesChanged((opts.currentRepo() ?? '').trim());
    })();
  };

  const deleteEdgeUndo = (edgeId: string): void => {
    const edge = opts.edges().find((item) => item.id === edgeId);
    if (edge === undefined) {
      return;
    }
    const snap: EdgeSnapshot = { edge };
    opts.setEdges((prev) => prev.filter((item) => item.id !== edgeId));
    if (opts.selectedEdgeId() === edgeId) {
      opts.setSelectedEdgeId(null);
    }
    toast('Link removed', {
      duration: 6000,
      action: { label: 'Undo', onClick: () => restoreEdgeSnapshot(snap) },
    });
    void (async () => {
      const res = await api.canvasDeleteEdge(edgeId);
      if (!res.isOk()) {
        toast.error(`Unlink failed: ${res.error.message}`);
        await opts.refreshBoard(opts.activeBoard());
        return;
      }
      emitGraphChanged();
    })();
  };

  const deleteSelectedNodes = (explicitIds?: readonly string[]): void => {
    const ids =
      explicitIds !== undefined && explicitIds.length > 0
        ? [...explicitIds]
        : [...opts.selectedIds()];
    const fallback = opts.selectedId();
    let targets = ids;
    if (targets.length === 0) {
      targets = fallback === null ? [] : [fallback];
    }
    if (targets.length === 0) {
      return;
    }
    const snaps: ThoughtSnapshot[] = [];
    for (const id of targets) {
      const thought = opts.thoughts().find((item) => item.id === id);
      if (thought === undefined) {
        continue;
      }
      const pos = opts.nodePosFor(id);
      const incident = opts.edges().filter((edge) => edge.from_id === id || edge.to_id === id);
      snaps.push({ thought, x: pos.x, y: pos.y, incident });
    }
    if (snaps.length === 0) {
      return;
    }
    const snapIds = new Set(snaps.map((snap) => snap.thought.id));
    opts.setThoughts((prev) => prev.filter((item) => !snapIds.has(item.id)));
    opts.setEdges((prev) =>
      prev.filter((edge) => !snapIds.has(edge.from_id) && !snapIds.has(edge.to_id)),
    );
    for (const id of snapIds) {
      opts.nodeGeo.removeNode(id);
    }
    opts.setSelectedId(null);
    opts.setSelectedIds(new Set<string>());
    toast(`${String(snaps.length)} nodes removed`, {
      duration: 6000,
      action: {
        label: 'Undo',
        onClick: () => {
          for (const snap of snaps) {
            restoreSnapshot(snap);
          }
        },
      },
    });
    void (async () => {
      for (const snap of snaps) {
        await api.canvasDeleteThought(snap.thought.id);
      }
      await opts.refreshBoard(opts.activeBoard());
      emitGraphChanged();
      notifyIssuesChanged((opts.currentRepo() ?? '').trim());
    })();
  };

  const clearCanvasBoard = (): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    const allThoughts = opts.thoughts();
    if (allThoughts.length === 0 && opts.edges().length === 0) {
      toast('Canvas already empty');
      return;
    }
    void (async () => {
      for (const thought of allThoughts) {
        await api.canvasDeleteThought(thought.id);
      }
      for (const edge of opts.edges()) {
        await api.canvasDeleteEdge(edge.id);
      }
      opts.setSelectedId(null);
      opts.setSelectedIds(new Set<string>());
      opts.setSelectedEdgeId(null);
      opts.onSyncThoughtParam?.(null);
      await opts.refreshBoard(board);
      emitGraphChanged();
      notifyIssuesChanged((opts.currentRepo() ?? '').trim());
      toast.success(`Canvas cleared (${String(allThoughts.length)} nodes)`);
    })();
  };

  const handleConnectPick = async (id: string): Promise<void> => {
    const from = opts.connectFromId();
    if (from === null) {
      opts.setConnectFromId(id);
      opts.setSelectedId(id);
      opts.setSelectedIds(new Set([id]));
      toast('Connect: pick target node');
      return;
    }
    if (from === id) {
      opts.setConnectFromId(null);
      return;
    }
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    const createdRes = await api.canvasCreateEdge(board, from, id, {
      kind: 'leads_to',
      autoLinked: false,
      confidence: 1,
    });
    if (createdRes.isErr()) {
      toast.error(createdRes.error.message);
    } else {
      const created = createdRes.value;
      opts.setEdges((prev) =>
        prev.some((item) => item.id === created.id) ? prev : [...prev, created],
      );
      emitGraphChanged();
      toast.success('Nodes connected');
    }
    opts.setConnectFromId(null);
    opts.setConnectMode(false);
  };

  const applySelectionSet = (
    next: ReadonlySet<string>,
    options?: { readonly preservePanelTab?: boolean },
  ): void => {
    opts.setSelectedEdgeId(null);
    opts.setSplitOpen(false);
    if (next.size === 0) {
      opts.setSelectedId(null);
      opts.setSelectedIds(new Set<string>());
      opts.onSyncThoughtParam?.(null);
      return;
    }
    if (next.size === 1) {
      const [only] = next;
      const onlyId = only ?? null;
      opts.setSelectedId(onlyId);
      opts.setSelectedIds(new Set(next));
      if (options?.preservePanelTab !== true) {
        opts.setActivePanelTab('node');
      }
      opts.onSyncThoughtParam?.(onlyId);
      return;
    }
    opts.setSelectedId(null);
    opts.setSelectedIds(new Set(next));
    opts.onSyncThoughtParam?.(null);
  };

  const selectSingle = (
    id: string | null,
    options?: { readonly preservePanelTab?: boolean },
  ): void => {
    if (id !== null && opts.connectMode()) {
      void handleConnectPick(id);
      return;
    }
    if (id === null) {
      applySelectionSet(new Set<string>(), options);
      return;
    }
    applySelectionSet(new Set([id]), options);
  };

  const selectMultiple = (
    ids: readonly string[],
    options?: { readonly additive?: boolean },
  ): void => {
    if (opts.connectMode()) {
      return;
    }
    const next = new Set<string>(options?.additive === true ? opts.selectedIds() : []);
    for (const id of ids) {
      if (id.trim() !== '') {
        next.add(id);
      }
    }
    applySelectionSet(next);
  };

  const selectSubtree = (ids: readonly string[]): void => {
    if (ids.length === 0 || opts.connectMode()) {
      return;
    }
    selectMultiple(ids);
  };

  const toggleSelect = (id: string): void => {
    if (opts.connectMode()) {
      void handleConnectPick(id);
      return;
    }
    const next = new Set<string>(opts.selectedIds());
    const curSingle = opts.selectedId();
    if (next.size === 0 && curSingle !== null) {
      next.add(curSingle);
    }
    if (next.has(id)) {
      next.delete(id);
    } else {
      next.add(id);
    }
    applySelectionSet(next);
  };

  const clearSelection = (): void => {
    opts.setSelectedId(null);
    opts.setSelectedIds(new Set<string>());
    opts.setSelectedEdgeId(null);
    opts.setConnectFromId(null);
    opts.onSyncThoughtParam?.(null);
  };

  const selectEdge = (edgeId: string): void => {
    opts.setSelectedEdgeId(edgeId);
    opts.setSelectedId(null);
    opts.setSelectedIds(new Set<string>());
  };

  return {
    deleteThoughtUndo,
    deleteEdgeUndo,
    deleteSelectedNodes,
    clearCanvasBoard,
    selectSingle,
    selectMultiple,
    selectSubtree,
    toggleSelect,
    clearSelection,
    selectEdge,
  };
}
