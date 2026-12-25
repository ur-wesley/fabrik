import type { Accessor, Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import type { AppActions } from '../../context/app-context';
import { api } from '../../lib/api';
import { routeChatOpen } from '../../lib/chat-open-route';
import { isChatAvailable } from '../../lib/embed';
import { notifyIssuesChanged, notifyIssuesChangedIfAnyClosed } from '../../lib/issue-events';
import { readPreferredBuildModel } from '../../lib/use-acp-model-selection';
import {
  normalizeCardType,
  type CanvasChatAgentId,
  type CanvasEdge,
  type CanvasThought,
} from '../../types/canvas';
import { loadDismissedDone, saveDismissedDone, type DismissedDoneMap } from './done-candidates';
import { computeElkLayout } from './elk-layout';
import { saveGraphCollapsedIds, type GraphPrefs } from './graph-background';
import { emitGraphChanged, type PlacedNode } from './graph-view-helpers';
import type { createNodeGeometryStore, WorldPos } from './node-geometry-store';

export interface UseGraphBuildArchiveOptions {
  readonly activeBoard: () => string;
  readonly repoPath: Accessor<string>;
  readonly currentRepo: Accessor<string | null>;
  readonly thoughts: Accessor<readonly CanvasThought[]>;
  readonly setThoughts: Setter<readonly CanvasThought[]>;
  readonly edges: Accessor<readonly CanvasEdge[]>;
  readonly setEdges: Setter<readonly CanvasEdge[]>;
  readonly thoughtsById: Accessor<ReadonlyMap<string, CanvasThought>>;
  readonly visibleThoughts: Accessor<readonly CanvasThought[]>;
  readonly visibleEdges: Accessor<readonly CanvasEdge[]>;
  readonly prefs: Accessor<GraphPrefs>;
  readonly layouting: Accessor<boolean>;
  readonly setLayouting: Setter<boolean>;
  readonly selectedId: Accessor<string | null>;
  readonly setSelectedId: Setter<string | null>;
  readonly selectedIds: Accessor<ReadonlySet<string>>;
  readonly setSelectedIds: Setter<ReadonlySet<string>>;
  readonly collapsedRootIds: Accessor<ReadonlySet<string>>;
  readonly setCollapsedRootIds: Setter<ReadonlySet<string>>;
  readonly dismissedDone: Accessor<DismissedDoneMap>;
  readonly setDismissedDone: Setter<DismissedDoneMap>;
  readonly doneById: Accessor<ReadonlyMap<string, { readonly fingerprint: string }>>;
  readonly nodeGeo: ReturnType<typeof createNodeGeometryStore>;
  readonly nodePosFor: (id: string) => WorldPos;
  readonly placedSnapshot: () => readonly PlacedNode[];
  readonly fitToContent: (nodes: readonly PlacedNode[]) => void;
  readonly centerOnThought: (pos: WorldPos) => void;
  readonly clearSelection: () => void;
  readonly refreshBoard: (board: string, silent?: boolean) => Promise<void>;
  readonly appActions: AppActions;
  readonly openChatForThoughts: (
    thoughtIds: readonly string[],
    opts?: {
      readonly sessionId?: string | null;
      readonly agent?: CanvasChatAgentId;
      readonly title?: string;
    },
  ) => void;
}

export function useGraphBuildArchiveActions(opts: UseGraphBuildArchiveOptions) {
  const runAutoLayout = (): void => {
    const nodes = opts.visibleThoughts();
    if (nodes.length === 0 || opts.layouting()) {
      return;
    }
    opts.setLayouting(true);
    const currentPrefs = opts.prefs();
    const layoutInput = nodes.map((item) => {
      const size = opts.nodeGeo.getSize(item.id);
      const pos = opts.nodePosFor(item.id);
      return {
        id: item.id,
        width: size.w,
        height: size.h,
        x: pos.x,
        y: pos.y,
        kind: normalizeCardType(item.kind),
      };
    });
    void computeElkLayout(layoutInput, opts.visibleEdges(), {
      direction: currentPrefs.layoutDirection,
      gridSize: currentPrefs.snapToGrid ? currentPrefs.spacing : 0,
    })
      .then((laidOut) => {
        const changed = laidOut.filter((row) => {
          const cur = opts.nodeGeo.getPos(row.thought_id);
          return cur === undefined || cur.x !== row.x || cur.y !== row.y;
        });
        if (changed.length > 0) {
          opts.nodeGeo.batchSetPositions(
            changed.map((row) => [row.thought_id, { x: row.x, y: row.y }] as const),
          );
        }
        opts.fitToContent(opts.placedSnapshot());
        if (changed.length > 0) {
          void api.canvasSetPositions(changed).then((res) => {
            if (!res.isOk()) {
              toast.error(`Save layout failed: ${res.error.message}`);
              return;
            }
            emitGraphChanged();
          });
        }
      })
      .catch((error: unknown) => {
        toast.error(error instanceof Error ? error.message : String(error));
      })
      .finally(() => {
        opts.setLayouting(false);
      });
  };

  const enqueueBuild = (thoughtId: string): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    const pref = readPreferredBuildModel();
    void (async () => {
      const res = await api.canvasChatSpawnBuild({
        board_id: board,
        scope_thought_ids: [thoughtId],
        provider: pref.provider !== '' ? pref.provider : 'opencode',
        model: pref.model,
        isolation: 'auto',
        auto_start: true,
        thread_kind: 'build',
      });
      if (!res.isOk()) {
        toast.error(`Build chat failed: ${res.error.message}`);
        return;
      }
      const session = res.value.session;
      toast.success(
        res.value.worktree_created
          ? 'Build chat started in isolated worktree'
          : 'Build chat started',
      );
      emitGraphChanged();
      await opts.refreshBoard(board, true);
      emitGraphChanged();
      routeChatOpen({
        threadId: session.id,
        navigate: () => {
          opts.appActions.navigateCanvas({ boardId: board, sessionId: session.id });
          opts.appActions.setScreen('chats');
        },
      });
    })();
  };

  const enqueueSwarmBuild = (thoughtId: string, agentRef: string): void => {
    const board = opts.activeBoard();
    const agent = agentRef.trim();
    if (board === '' || agent === '') {
      return;
    }
    const pref = readPreferredBuildModel();
    const repoPath = opts.repoPath().trim() || (opts.currentRepo() ?? '').trim();
    void (async () => {
      const res = await api.canvasSchedulerEnqueueSubtreeBuild(board, {
        repo_path: repoPath,
        thought_id: thoughtId,
        provider: pref.provider !== '' ? pref.provider : 'opencode',
        model: pref.model,
        isolation: 'auto',
        agent,
      });
      if (!res.isOk()) {
        toast.error(`Swarm run failed: ${res.error.message}`);
        return;
      }
      const jobs = res.value.jobs ?? [];
      const steps = jobs.length;
      toast.success(
        steps > 0
          ? `Swarm run queued with ${agent} · ${String(steps)} step${steps === 1 ? '' : 's'}`
          : `Swarm run queued with ${agent}`,
      );
      void api.canvasSchedulerStartBoard(board);
      emitGraphChanged();
      await opts.refreshBoard(board, true);
      emitGraphChanged();
    })();
  };

  const enqueueVerify = (thoughtId: string): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    const pref = readPreferredBuildModel();
    void (async () => {
      const res = await api.canvasChatSpawnBuild({
        board_id: board,
        scope_thought_ids: [thoughtId],
        provider: pref.provider !== '' ? pref.provider : 'opencode',
        model: pref.model,
        isolation: 'auto',
        auto_start: true,
        thread_kind: 'verify',
      });
      if (!res.isOk()) {
        toast.error(`Verify chat failed: ${res.error.message}`);
        return;
      }
      const session = res.value.session;
      toast.success(
        res.value.worktree_created
          ? 'Verify chat started in isolated worktree'
          : 'Verify chat started',
      );
      emitGraphChanged();
      await opts.refreshBoard(board, true);
      emitGraphChanged();
      routeChatOpen({
        threadId: session.id,
        navigate: () => {
          opts.appActions.navigateCanvas({ boardId: board, sessionId: session.id });
          opts.appActions.setScreen('chats');
        },
      });
    })();
  };

  const toggleFoldSubtree = (thoughtId: string): void => {
    const board = opts.activeBoard();
    const next = new Set(opts.collapsedRootIds());
    if (next.has(thoughtId)) {
      next.delete(thoughtId);
    } else {
      next.add(thoughtId);
    }
    opts.setCollapsedRootIds(next);
    if (board !== '') {
      saveGraphCollapsedIds(board, [...next]);
    }
  };

  const restoreArchivedThought = (thoughtId: string, includeSubtree: boolean): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    void (async () => {
      const res = await api.canvasArchiveThought({
        thought_id: thoughtId,
        include_subtree: includeSubtree,
        archived: false,
        close_issues: false,
        archive_chats: true,
        issue_reason: '',
      });
      if (!res.isOk()) {
        toast.error(`Restore failed: ${res.error.message}`);
        return;
      }
      const updatedThoughts = res.value.thoughts ?? [];
      opts.setThoughts((prev) => {
        const byId = new Map(updatedThoughts.map((t) => [t.id, t] as const));
        return prev.map((t) => byId.get(t.id) ?? t);
      });
      await opts.refreshBoard(board, true);
      emitGraphChanged();
      opts.setSelectedId(thoughtId);
      opts.setSelectedIds(new Set([thoughtId]));
      const count = updatedThoughts.length;
      toast.success(count > 1 ? `Restored ${String(count)} nodes` : 'Node restored to canvas');
    })();
  };

  const archiveThought = (
    thoughtId: string,
    archiveOpts: {
      readonly includeSubtree: boolean;
      readonly closeIssues: boolean;
      readonly archiveChats: boolean;
      readonly ship?: boolean;
    },
  ): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    void (async () => {
      const res = await api.canvasArchiveThought({
        thought_id: thoughtId,
        include_subtree: archiveOpts.includeSubtree,
        archived: true,
        close_issues: archiveOpts.closeIssues,
        archive_chats: archiveOpts.archiveChats,
        issue_reason: archiveOpts.ship === true ? 'Shipped on canvas' : 'Archived on canvas',
      });
      if (!res.isOk()) {
        toast.error(`Archive failed: ${res.error.message}`);
        return;
      }
      const updatedThoughts = res.value.thoughts ?? [];
      const archivedSet = new Set(updatedThoughts.map((t) => t.id));
      const updatedMap = new Map(updatedThoughts.map((t) => [t.id, t] as const));
      opts.setThoughts((prev) => prev.map((t) => updatedMap.get(t.id) ?? t));
      const curSel = opts.selectedId();
      if (curSel !== null && archivedSet.has(curSel)) {
        opts.setSelectedId(null);
      }
      opts.setSelectedIds((prev) => {
        const next = new Set(prev);
        for (const id of archivedSet) {
          next.delete(id);
        }
        return next;
      });
      void opts.refreshBoard(board, true);
      emitGraphChanged();

      const count = updatedThoughts.length;
      const closedCount = (res.value.closed_issues ?? []).length;
      notifyIssuesChangedIfAnyClosed((opts.currentRepo() ?? '').trim(), res.value.closed_issues);
      const issueNote = closedCount > 0 ? ` · ${String(closedCount)} issue(s) closed` : '';
      let label = `Node archived${issueNote}`;
      if (archiveOpts.ship === true) {
        label = `Shipped & archived ${String(count)} node(s)${issueNote}`;
      } else if (count > 1) {
        label = `Archived tree (${String(count)} nodes)${issueNote}`;
      }
      toast(label, {
        duration: 6000,
        action: {
          label: 'Undo',
          onClick: () => restoreArchivedThought(thoughtId, archiveOpts.includeSubtree),
        },
      });
    })();
  };

  const dismissDone = (ids: readonly string[]): void => {
    const board = opts.activeBoard();
    const currentById = opts.doneById();
    const next: Record<string, string> = { ...opts.dismissedDone() };
    for (const id of ids) {
      const cand = currentById.get(id);
      if (cand !== undefined) {
        next[id] = cand.fingerprint;
      }
    }
    opts.setDismissedDone(next);
    if (board !== '') {
      saveDismissedDone(board, next);
    }
  };

  const archiveDoneBatch = (ids: readonly string[]): void => {
    const board = opts.activeBoard();
    if (board === '' || ids.length === 0) {
      return;
    }
    void (async () => {
      const archivedRoots: string[] = [];
      const allUpdated: CanvasThought[] = [];
      const allClosedIssues: string[] = [];
      for (const id of ids) {
        const res = await api.canvasArchiveThought({
          thought_id: id,
          include_subtree: true,
          archived: true,
          close_issues: true,
          archive_chats: true,
          issue_reason: 'Shipped on canvas',
        });
        if (!res.isOk()) {
          toast.error(`Archive failed on ${id}: ${res.error.message}`);
          continue;
        }
        archivedRoots.push(id);
        allUpdated.push(...(res.value.thoughts ?? []));
        allClosedIssues.push(...(res.value.closed_issues ?? []));
      }
      if (archivedRoots.length === 0) {
        return;
      }
      const archivedSet = new Set(allUpdated.map((t) => t.id));
      const updatedMap = new Map(allUpdated.map((t) => [t.id, t] as const));
      opts.setThoughts((prev) => prev.map((t) => updatedMap.get(t.id) ?? t));
      const curSel = opts.selectedId();
      if (curSel !== null && archivedSet.has(curSel)) {
        opts.setSelectedId(null);
      }
      opts.setSelectedIds((prev) => {
        const next = new Set(prev);
        for (const id of archivedSet) {
          next.delete(id);
        }
        return next;
      });
      void opts.refreshBoard(board, true);
      emitGraphChanged();
      notifyIssuesChangedIfAnyClosed((opts.currentRepo() ?? '').trim(), allClosedIssues);

      const issueNote =
        allClosedIssues.length > 0 ? ` · ${String(allClosedIssues.length)} issue(s) closed` : '';
      toast(`Closed & archived ${String(allUpdated.length)} node(s)${issueNote}`, {
        duration: 6000,
        action: {
          label: 'Undo',
          onClick: () => {
            for (const rootId of archivedRoots) {
              restoreArchivedThought(rootId, true);
            }
          },
        },
      });
    })();
  };

  const focusDoneThought = (id: string): void => {
    opts.setSelectedId(id);
    opts.setSelectedIds(new Set([id]));
    opts.centerOnThought(opts.nodePosFor(id));
  };

  const deleteArchivedPermanent = (thoughtId: string): void => {
    const board = opts.activeBoard();
    void (async () => {
      const res = await api.canvasDeleteThought(thoughtId);
      if (!res.isOk()) {
        toast.error(`Delete failed: ${res.error.message}`);
        return;
      }
      opts.setThoughts((prev) => prev.filter((item) => item.id !== thoughtId));
      opts.setEdges((prev) =>
        prev.filter((edge) => edge.from_id !== thoughtId && edge.to_id !== thoughtId),
      );
      if (board !== '') {
        void opts.refreshBoard(board, true);
      }
      emitGraphChanged();
      notifyIssuesChanged((opts.currentRepo() ?? '').trim());
      toast.success('Archived node deleted permanently');
    })();
  };

  const debugFailedInChat = (thoughtId: string): void => {
    if (!isChatAvailable()) {
      return;
    }
    const target = opts.thoughtsById().get(thoughtId);
    opts.openChatForThoughts([thoughtId], {
      agent: 'discuss',
      title: `Debug: ${target?.title || thoughtId}`,
    });
    toast('Opened chat to debug failed build');
  };

  return {
    loadDismissedDone,
    runAutoLayout,
    enqueueBuild,
    enqueueSwarmBuild,
    enqueueVerify,
    toggleFoldSubtree,
    restoreArchivedThought,
    archiveThought,
    dismissDone,
    archiveDoneBatch,
    focusDoneThought,
    deleteArchivedPermanent,
    debugFailedInChat,
  };
}
