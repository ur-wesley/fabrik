import type { Accessor, Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import type { AppActions } from '../../context/app-context';
import { api } from '../../lib/api';
import { routeChatOpen } from '../../lib/chat-open-route';
import { notifyIssuesChanged, notifyIssuesChangedIfAnyClosed } from '../../lib/issue-events';
import { readPreferredBuildModel } from '../../lib/use-acp-model-selection';
import { normalizeCardType, type CanvasThought } from '../../types/canvas';
import { saveGraphCollapsedIds } from './graph-background';
import { emitGraphChanged } from './graph-view-helpers';

export interface UseGraphBulkActionsOptions {
  readonly activeBoard: () => string;
  readonly repoPath: Accessor<string>;
  readonly currentRepo: Accessor<string | null>;
  readonly thoughts: Accessor<readonly CanvasThought[]>;
  readonly setThoughts: Setter<readonly CanvasThought[]>;
  readonly thoughtsById: Accessor<ReadonlyMap<string, CanvasThought>>;
  readonly collapsedRootIds: Accessor<ReadonlySet<string>>;
  readonly setCollapsedRootIds: Setter<ReadonlySet<string>>;
  readonly clearSelection: () => void;
  readonly refreshBoard: (board: string, silent?: boolean) => Promise<void>;
  readonly restoreArchivedThought: (thoughtId: string, includeSubtree: boolean) => void;
  readonly appActions: AppActions;
}

/**
 * Bulk workflow and lifecycle actions for multi-selected canvas thoughts:
 * stage conversion, issue materialization, build/verify queueing, fold/unfold, and archive/ship with undo.
 */
export function useGraphBulkActions(opts: UseGraphBulkActionsOptions) {
  const convertSelectedKind = (ids: readonly string[], nextKind: string): void => {
    const targets = ids
      .map((id) => opts.thoughtsById().get(id))
      .filter(
        (thought): thought is CanvasThought =>
          thought !== undefined && normalizeCardType(thought.kind) !== nextKind,
      );
    if (targets.length === 0) {
      return;
    }
    void (async () => {
      const updatedMap = new Map<string, CanvasThought>();
      let failed = 0;
      for (const current of targets) {
        const res = await api.canvasUpdateThought(current.id, {
          BranchID: current.branch_id ?? '',
          Kind: nextKind,
          Title: current.title,
          Body: current.body,
          FileRefsJSON: current.file_refs_json,
          MetaJSON: current.meta_json,
        });
        if (res.isOk()) {
          updatedMap.set(current.id, res.value);
        } else {
          failed += 1;
        }
      }
      if (updatedMap.size > 0) {
        opts.setThoughts((prev) => prev.map((item) => updatedMap.get(item.id) ?? item));
        emitGraphChanged();
        toast.success(`Updated ${String(updatedMap.size)} node(s) → ${nextKind}`);
      }
      if (failed > 0) {
        toast.error(`Stage update failed on ${String(failed)} node(s)`);
      }
    })();
  };

  const materializeSelected = (ids: readonly string[]): void => {
    const board = opts.activeBoard();
    if (board === '' || ids.length === 0) {
      return;
    }
    void (async () => {
      let synced = 0;
      let failed = 0;
      for (const id of ids) {
        const res = await api.canvasMaterializeThought(board, id);
        if (res.isOk()) {
          synced += 1;
        } else {
          failed += 1;
        }
      }
      if (synced > 0) {
        await opts.refreshBoard(board, true);
        emitGraphChanged();
        notifyIssuesChanged((opts.currentRepo() ?? '').trim());
        toast.success(`Materialized issues for ${String(synced)} node(s)`);
      }
      if (failed > 0) {
        toast.error(`Materialize failed on ${String(failed)} node(s)`);
      }
    })();
  };

  const buildSelected = (ids: readonly string[]): void => {
    const board = opts.activeBoard();
    if (board === '' || ids.length === 0) {
      return;
    }
    const pref = readPreferredBuildModel();
    const provider = pref.provider !== '' ? pref.provider : 'opencode';
    void (async () => {
      const res = await api.canvasChatSpawnBuild({
        board_id: board,
        scope_thought_ids: [...ids],
        provider,
        model: pref.model,
        isolation: 'auto',
        auto_start: true,
        thread_kind: 'build',
      });
      if (!res.isOk()) {
        toast.error(`Build chat failed: ${res.error.message}`);
        return;
      }
      toast.success(
        res.value.worktree_created
          ? 'Build chat started in isolated worktree'
          : 'Build chat started',
      );
      emitGraphChanged();
      await opts.refreshBoard(board, true);
      emitGraphChanged();
      routeChatOpen({
        threadId: res.value.session.id,
        navigate: () => {
          opts.appActions.navigateCanvas({ boardId: board, sessionId: res.value.session.id });
          opts.appActions.setScreen('chats');
        },
      });
    })();
  };

  const buildSelectedParallel = (ids: readonly string[]): void => {
    const board = opts.activeBoard();
    if (board === '' || ids.length === 0) {
      return;
    }
    const pref = readPreferredBuildModel();
    const provider = pref.provider !== '' ? pref.provider : 'opencode';
    void (async () => {
      const spawned: string[] = [];
      let failed = 0;
      for (const id of ids) {
        const res = await api.canvasChatSpawnBuild({
          board_id: board,
          scope_thought_ids: [id],
          provider,
          model: pref.model,
          isolation: 'worktree',
          auto_start: true,
          thread_kind: 'build',
        });
        if (res.isOk()) {
          spawned.push(res.value.session.id);
        } else {
          failed += 1;
        }
      }
      if (spawned.length === 0) {
        toast.error(`Parallel builds failed on ${String(failed)} node(s)`);
        return;
      }
      toast.success(`Started ${String(spawned.length)} parallel worktree build chats`);
      emitGraphChanged();
      await opts.refreshBoard(board, true);
      emitGraphChanged();
      routeChatOpen({
        threadId: spawned[0],
        navigate: () => {
          opts.appActions.navigateCanvas({ boardId: board, sessionId: spawned[0] });
          opts.appActions.setScreen('chats');
        },
      });
      if (failed > 0) {
        toast.error(`Build spawn failed on ${String(failed)} node(s)`);
      }
    })();
  };

  const verifySelected = (ids: readonly string[]): void => {
    const board = opts.activeBoard();
    if (board === '' || ids.length === 0) {
      return;
    }
    const pref = readPreferredBuildModel();
    void (async () => {
      const res = await api.canvasChatSpawnBuild({
        board_id: board,
        scope_thought_ids: [...ids],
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
      toast.success('Verify chat started');
      emitGraphChanged();
      await opts.refreshBoard(board, true);
      emitGraphChanged();
      routeChatOpen({
        threadId: res.value.session.id,
        navigate: () => {
          opts.appActions.navigateCanvas({ boardId: board, sessionId: res.value.session.id });
          opts.appActions.setScreen('chats');
        },
      });
    })();
  };

  const foldSelected = (ids: readonly string[], fold: boolean): void => {
    if (ids.length === 0) {
      return;
    }
    const board = opts.activeBoard();
    const next = new Set(opts.collapsedRootIds());
    for (const id of ids) {
      if (fold) {
        next.add(id);
      } else {
        next.delete(id);
      }
    }
    opts.setCollapsedRootIds(next);
    if (board !== '') {
      saveGraphCollapsedIds(board, [...next]);
    }
  };

  const archiveSelectedNodes = (
    ids: readonly string[],
    archiveOpts?: { readonly ship?: boolean; readonly includeSubtree?: boolean },
  ): void => {
    const board = opts.activeBoard();
    if (board === '' || ids.length === 0) {
      return;
    }
    const includeSubtree = archiveOpts?.includeSubtree === true;
    const ship = archiveOpts?.ship === true;
    const reason = ship ? 'Shipped on canvas' : 'Archived on canvas';
    void (async () => {
      const archivedRoots: string[] = [];
      const updatedMap = new Map<string, CanvasThought>();
      const allClosedIssues: string[] = [];
      let failed = 0;
      for (const id of ids) {
        const res = await api.canvasArchiveThought({
          thought_id: id,
          include_subtree: includeSubtree,
          archived: true,
          close_issues: true,
          archive_chats: true,
          issue_reason: reason,
        });
        if (!res.isOk()) {
          failed += 1;
          continue;
        }
        archivedRoots.push(id);
        for (const t of res.value.thoughts ?? []) {
          updatedMap.set(t.id, t);
        }
        allClosedIssues.push(...(res.value.closed_issues ?? []));
      }
      if (archivedRoots.length === 0) {
        toast.error('Archive failed on selected nodes');
        return;
      }
      opts.setThoughts((prev) => prev.map((t) => updatedMap.get(t.id) ?? t));
      opts.clearSelection();
      void opts.refreshBoard(board, true);
      emitGraphChanged();
      notifyIssuesChangedIfAnyClosed((opts.currentRepo() ?? '').trim(), allClosedIssues);
      const count = updatedMap.size > 0 ? updatedMap.size : archivedRoots.length;
      const issueNote =
        allClosedIssues.length > 0 ? ` · ${String(allClosedIssues.length)} issue(s) closed` : '';
      const prefix = ship ? 'Shipped & archived' : 'Archived';
      toast(`${prefix} ${String(count)} node(s)${issueNote}`, {
        duration: 6000,
        action: {
          label: 'Undo',
          onClick: () => {
            for (const rootId of archivedRoots) {
              opts.restoreArchivedThought(rootId, includeSubtree);
            }
          },
        },
      });
      if (failed > 0) {
        toast.error(`Archive failed on ${String(failed)} node(s)`);
      }
    })();
  };

  return {
    convertSelectedKind,
    materializeSelected,
    buildSelected,
    buildSelectedParallel,
    verifySelected,
    foldSelected,
    archiveSelectedNodes,
  };
}
