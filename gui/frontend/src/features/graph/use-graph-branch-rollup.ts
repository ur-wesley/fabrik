import type { Accessor, Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import type { RollupTranscriptEntry } from '../../components/graph/rollup-preview-modal';
import { api } from '../../lib/api';
import type { CanvasBranch, CanvasThought } from '../../types/canvas';
import type { CanvasSidePanelTabId } from './canvas-chat-tabs';
import { emitGraphChanged, findSessionFor } from './graph-view-helpers';
import type { CanvasACPSession } from '../../types/canvas';

export interface UseGraphBranchRollupOptions {
  readonly activeBoard: () => string;
  readonly thoughts: Accessor<readonly CanvasThought[]>;
  readonly setThoughts: Setter<readonly CanvasThought[]>;
  readonly edges: Accessor<readonly { readonly from_id: string; readonly to_id: string }[]>;
  readonly branches: Accessor<readonly CanvasBranch[]>;
  readonly setBranches: Setter<readonly CanvasBranch[]>;
  readonly activeBranchId: Accessor<string | null>;
  readonly setActiveBranchId: Setter<string | null>;
  readonly sessions: Accessor<readonly CanvasACPSession[]>;
  readonly selectedThought: Accessor<CanvasThought | null>;
  readonly rollupId: Accessor<string | null>;
  readonly setRollupId: Setter<string | null>;
  readonly rollupText: Accessor<string>;
  readonly setRollupText: Setter<string>;
  readonly setRollupTranscript: Setter<readonly RollupTranscriptEntry[]>;
  readonly rollupMemory: Accessor<boolean>;
  readonly setRolling: Setter<boolean>;
  readonly setSelectedId: Setter<string | null>;
  readonly setSelectedIds: Setter<ReadonlySet<string>>;
  readonly setActivePanelTab: (tab: CanvasSidePanelTabId) => void;
  readonly setSplitOpen: Setter<boolean>;
  readonly refreshBoard: (board: string, silent?: boolean) => Promise<void>;
}

/**
 * Branch management, node stage/content updates, and discuss-outcome rollup for GraphView.
 */
export function useGraphBranchRollup(opts: UseGraphBranchRollupOptions) {
  const handleSelectBranch = (id: string | null): void => {
    opts.setActiveBranchId(id);
  };

  const handleCreateBranch = (name: string): void => {
    const board = opts.activeBoard();
    if (board === '' || name.trim() === '') {
      return;
    }
    void (async () => {
      const res = await api.canvasThinkCreateBranch(board, '', name.trim());
      if (!res.isOk()) {
        toast.error(`Branch create failed: ${res.error.message}`);
        return;
      }
      opts.setBranches((prev) => [...prev, res.value]);
      await opts.refreshBoard(board);
      emitGraphChanged();
      toast.success('Branch created');
    })();
  };

  const handleDeleteBranch = (id: string): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    void (async () => {
      const res = await api.canvasDeleteBranch(id);
      if (!res.isOk()) {
        toast.error(`Branch delete failed: ${res.error.message}`);
        return;
      }
      if (opts.activeBranchId() === id) {
        opts.setActiveBranchId(null);
      }
      await opts.refreshBoard(board);
      emitGraphChanged();
      toast.success('Branch deleted');
    })();
  };

  const handleMergeBranch = (id: string): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    const others = opts.branches().filter((item) => item.id !== id);
    const winner = others.find((item) => item.name.toLowerCase() === 'main') ?? others[0];
    if (winner === undefined) {
      toast.error('No merge target branch');
      return;
    }
    void (async () => {
      const res = await api.canvasThinkMerge(winner.id, id, `merge ${id} into ${winner.id}`);
      if (!res.isOk()) {
        toast.error(`Merge failed: ${res.error.message}`);
        return;
      }
      await opts.refreshBoard(board);
      emitGraphChanged();
      toast.success('Branch merged');
    })();
  };

  const convertThoughtKind = async (thoughtId: string, nextKind: string): Promise<void> => {
    const current = opts.thoughts().find((item) => item.id === thoughtId);
    if (current === undefined) {
      return;
    }
    const res = await api.canvasUpdateThought(thoughtId, {
      BranchID: current.branch_id ?? '',
      Kind: nextKind,
      Title: current.title,
      Body: current.body,
      FileRefsJSON: current.file_refs_json,
      MetaJSON: current.meta_json,
    });
    if (!res.isOk()) {
      toast.error(`Stage update failed: ${res.error.message}`);
      return;
    }
    opts.setThoughts((prev) => prev.map((item) => (item.id === thoughtId ? res.value : item)));
    emitGraphChanged();
    toast.success(`Node stage → ${nextKind}`);
  };

  const openSplitForThought = (thoughtId: string): void => {
    opts.setSelectedId(thoughtId);
    opts.setSelectedIds(new Set([thoughtId]));
    opts.setActivePanelTab('node');
    opts.setSplitOpen(true);
  };

  const materializeThought = (thoughtId: string): void => {
    const board = opts.activeBoard();
    if (board === '') {
      return;
    }
    void api.canvasMaterializeThought(board, thoughtId).then((res) => {
      if (!res.isOk()) {
        toast.error(`Materialize failed: ${res.error.message}`);
        return;
      }
      const taskCount = (res.value.tasks ?? []).length;
      const suffix = taskCount > 0 ? ` + ${taskCount} tasks` : '';
      toast.success(`Synced issue ${res.value.parent_issue_id}${suffix}`);
      void opts.refreshBoard(board, true);
      emitGraphChanged();
    });
  };

  const updateThought = (thoughtId: string, title: string, body: string): void => {
    const current = opts.thoughts().find((item) => item.id === thoughtId);
    if (current === undefined) {
      return;
    }
    void (async () => {
      const res = await api.canvasUpdateThought(thoughtId, {
        BranchID: current.branch_id ?? '',
        Kind: current.kind,
        Title: title,
        Body: body,
        FileRefsJSON: current.file_refs_json,
        MetaJSON: current.meta_json,
      });
      if (!res.isOk()) {
        toast.error(`Update failed: ${res.error.message}`);
        return;
      }
      opts.setThoughts((prev) => prev.map((item) => (item.id === thoughtId ? res.value : item)));
      emitGraphChanged();
      toast.success('Node updated');
    })();
  };

  const openRollup = (id: string): void => {
    opts.setRollupId(id);
    opts.setRollupText('');
    const sid = findSessionFor(opts.sessions(), id);
    if (sid === null) {
      opts.setRollupTranscript([]);
      return;
    }
    void (async () => {
      const res = await api.canvasChatHistory(sid, 100);
      if (res.isOk()) {
        opts.setRollupTranscript(
          res.value.map((message, index) => ({
            role: `${message.role}-${String(index)}`,
            body: message.body,
          })),
        );
      }
    })();
  };

  const submitRollup = async (): Promise<void> => {
    const rollupId = opts.rollupId();
    if (rollupId === null || opts.rollupText().trim() === '') {
      return;
    }
    opts.setRolling(true);
    const targetId =
      opts.edges().find((edge) => edge.to_id === rollupId && edge.from_id !== rollupId)?.from_id ??
      opts.thoughts().find((thought) => thought.id !== rollupId)?.id ??
      null;
    if (targetId === null) {
      opts.setRolling(false);
      toast.error('Roll-up needs a parent thought as target');
      return;
    }
    const fallbackTitle = opts.selectedThought()?.title ?? opts.thoughts()[0]?.title ?? 'Outcome';
    const res = await api.canvasSchedulerRollup({
      boardID: opts.activeBoard(),
      discussThoughtID: rollupId,
      targetThoughtID: targetId,
      summary: opts.rollupText().trim(),
      sessionID: '',
      persistMemory: opts.rollupMemory(),
      memoryTitle: fallbackTitle,
    });
    opts.setRolling(false);
    if (res.isOk()) {
      opts.setRollupId(null);
      toast('Outcome rolled up');
      await opts.refreshBoard(opts.activeBoard());
      emitGraphChanged();
    } else {
      toast.error(`Roll-up failed: ${res.error.message}`);
    }
  };

  return {
    handleSelectBranch,
    handleCreateBranch,
    handleDeleteBranch,
    handleMergeBranch,
    convertThoughtKind,
    openSplitForThought,
    materializeThought,
    updateThought,
    openRollup,
    submitRollup,
  };
}
