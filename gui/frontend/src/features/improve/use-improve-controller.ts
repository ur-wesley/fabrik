import { createEffect, createMemo, createSignal, onMount } from 'solid-js';
import { createQuery } from '@tanstack/solid-query';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import {
  cancelEffect,
  createDecisionMachine,
  invokeTask,
  notifyEffect,
} from '../../lib/decision-machine';
import { fabrikKeys, queryImproveItems } from '../../lib/queries';
import { useWorkbenchStore } from '../../stores/workbench-prefs';
import type { CanvasImproveItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  IMPROVE_FILTERS,
  IMPROVE_STATUS_FILTERS,
  dismissInput,
  openInput,
  rangeLabel,
  restoreInput,
  type ImproveFilter,
  type ImproveStatusFilter,
} from './improve-helpers';

export {
  IMPROVE_FILTERS,
  IMPROVE_STATUS_FILTERS,
  rangeLabel,
  type ImproveFilter,
  type ImproveStatusFilter,
};

type ImproveOpState = 'idle' | 'scanning' | 'acting';
type ImproveOpEvent =
  | { readonly type: 'SCAN'; readonly task: (signal: AbortSignal) => Promise<void> }
  | {
      readonly type: 'ACT';
      readonly itemId: string;
      readonly task: (signal: AbortSignal) => Promise<void>;
    }
  | { readonly type: 'RESET' }
  | { readonly type: '$DONE' };

export function useImproveController(props: {
  readonly boardId?: string;
  readonly repoPath?: string;
}) {
  const [state, actions] = useAppContext();
  const [items, setItems] = createSignal<readonly CanvasImproveItem[]>([]);
  const [autoBoardId, setAutoBoardId] = createSignal<string | null>(null);
  const [filter, setFilter] = createSignal<ImproveFilter>('all');
  const [statusFilter, setStatusFilter] = createSignal<ImproveStatusFilter>('open');
  const [search, setSearch] = createSignal('');
  const [selectedId, setSelectedId] = createSignal<string | null>(null);

  const opMachine = createDecisionMachine<
    ImproveOpState,
    { readonly actingId: string | null },
    ImproveOpEvent
  >({
    id: 'improve-view:ops',
    initial: 'idle',
    initialContext: () => ({ actingId: null }),
    states: {
      idle: {
        on: {
          SCAN: {
            target: 'scanning',
            reduce: (_snap, ev) => ({
              context: { actingId: null },
              effects: [
                invokeTask<{ readonly actingId: string | null }, ImproveOpEvent, void>({
                  id: 'improve-view:op',
                  cancelPrevious: true,
                  run: (_ctx, signal) => ev.task(signal),
                  onOk: () => ({ type: '$DONE' }),
                  onErr: () => ({ type: '$DONE' }),
                }),
              ],
            }),
          },
          ACT: {
            target: 'acting',
            reduce: (_snap, ev) => ({
              context: { actingId: ev.itemId },
              effects: [
                invokeTask<{ readonly actingId: string | null }, ImproveOpEvent, void>({
                  id: 'improve-view:op',
                  cancelPrevious: true,
                  run: (_ctx, signal) => ev.task(signal),
                  onOk: () => ({ type: '$DONE' }),
                  onErr: () => ({ type: '$DONE' }),
                }),
              ],
            }),
          },
        },
      },
      scanning: {
        on: { $DONE: { target: 'idle', reduce: () => ({ context: { actingId: null } }) } },
      },
      acting: {
        on: { $DONE: { target: 'idle', reduce: () => ({ context: { actingId: null } }) } },
      },
    },
    onAny: {
      RESET: {
        target: 'idle',
        reenter: true,
        reduce: () => ({
          context: { actingId: null },
          effects: [
            cancelEffect('improve-view:op'),
            notifyEffect(() => undefined, 'improve:reset'),
          ],
        }),
      },
    },
  });

  const scanning = (): boolean => opMachine.status() === 'scanning';
  const acting = (): string | null => opMachine.context().actingId;
  const boardId = (): string | null => props.boardId ?? state.canvas.boardId ?? autoBoardId();
  const repo = (): string => props.repoPath ?? state.currentRepo ?? '';

  const filtered = createMemo(() => {
    const status = statusFilter();
    const active = filter();
    const query = search().trim().toLowerCase();
    return items().filter((item) => {
      if (status !== 'all' && item.status !== status) return false;
      if (active !== 'all' && item.category !== active) return false;
      if (query !== '') {
        const haystack = `${item.title} ${item.rationale} ${item.file_path}`.toLowerCase();
        if (!haystack.includes(query)) return false;
      }
      return true;
    });
  });

  const selected = createMemo(
    () => filtered().find((item) => item.id === selectedId()) ?? filtered()[0] ?? null,
  );

  const counts = createMemo(() => {
    const status = statusFilter();
    const scoped = status === 'all' ? items() : items().filter((item) => item.status === status);
    const byCategory = new Map<string, number>();
    for (const item of scoped) {
      byCategory.set(item.category, (byCategory.get(item.category) ?? 0) + 1);
    }
    return { total: scoped.length, byCategory };
  });

  const statusCounts = createMemo(() => {
    let open = 0;
    let dismissed = 0;
    let imported = 0;
    for (const item of items()) {
      if (item.status === 'open') open += 1;
      else if (item.status === 'dismissed') dismissed += 1;
      else if (item.status === 'imported') imported += 1;
    }
    return { open, dismissed, imported, all: items().length };
  });

  const statusCountFor = (status: ImproveStatusFilter): number => {
    const all = statusCounts();
    if (status === 'open') return all.open;
    if (status === 'dismissed') return all.dismissed;
    if (status === 'imported') return all.imported;
    return all.all;
  };

  const improveQuery = createQuery(() => {
    const bid = boardId() ?? '';
    return {
      queryKey: fabrikKeys.canvas.improve(bid),
      enabled: bid !== '',
      queryFn: () => queryImproveItems(boardId() ?? ''),
    };
  });

  createEffect(() => {
    const data = improveQuery.data;
    if (data !== undefined) setItems(data);
  });

  const clearImproveForBoardSwitch = (): void => {
    opMachine.send({ type: 'RESET' });
    setSelectedId(null);
    setItems([]);
    setFilter('all');
    setStatusFilter('open');
    setSearch('');
    if ((props.boardId ?? '').trim() === '') setAutoBoardId(null);
  };

  const refresh = async (): Promise<void> => {
    const bid = boardId();
    if (bid === null || bid === '') return;
    void improveQuery.refetch().then((result) => {
      if (result.isError) toast.error(`Improve load failed: ${String(result.error)}`);
      return undefined;
    });
  };

  const resolveBoard = async (): Promise<void> => {
    const explicit = props.boardId ?? state.canvas.boardId ?? null;
    if (explicit !== null && explicit !== '') return;
    const resolved = await ensureProjectBoardForRepo(repo(), explicit);
    if (resolved === null) {
      setAutoBoardId(null);
      setItems([]);
      return;
    }
    setAutoBoardId(resolved.boardId);
  };

  const handleScan = (): void => {
    const bid = boardId();
    if (bid === null || bid === '') {
      toast.error('Pick a canvas board first');
      return;
    }
    opMachine.send({
      type: 'SCAN',
      task: async (signal) => {
        const res = await api.canvasSchedulerScanImprove(bid, repo());
        if (signal.aborted) return;
        if (res.isOk()) {
          setItems(res.value);
          toast.success(`Found ${res.value.length} improve suggestions`);
        } else {
          toast.error(`Scan failed: ${res.error.message}`);
        }
      },
    });
  };

  const handleImport = (item: CanvasImproveItem, createIssue: boolean): void => {
    const bid = boardId();
    if (bid === null || bid === '') {
      toast.error('Pick a canvas board first');
      return;
    }
    opMachine.send({
      type: 'ACT',
      itemId: item.id,
      task: async (signal) => {
        const res = await api.canvasSchedulerImportImprove(bid, item.id, createIssue, repo());
        if (signal.aborted) return;
        if (res.isOk()) {
          toast.success(
            createIssue ? 'Adopted as Fabrik issue + root node' : 'Adopted as root node',
          );
          await refresh();
          actions.setScreen('graph');
        } else {
          toast.error(`Adopt failed: ${res.error.message}`);
        }
      },
    });
  };

  const handleUndoDismiss = async (item: CanvasImproveItem): Promise<void> => {
    const res = await api.canvasUpdateImproveItem(item.id, openInput(item));
    if (res.isOk()) {
      toast.success('Suggestion restored');
      await refresh();
    } else {
      toast.error(`Restore failed: ${res.error.message}`);
    }
  };

  const handleDismiss = async (item: CanvasImproveItem): Promise<void> => {
    const previous = items();
    setItems(previous.filter((candidate) => candidate.id !== item.id));
    if (selectedId() === item.id) setSelectedId(null);
    toast('Suggestion dismissed', {
      description: item.title.length > 80 ? `${item.title.slice(0, 80)}…` : item.title,
      duration: 6000,
      action: { label: 'Undo', onClick: () => void handleUndoDismiss(item) },
    });
    const res = await api.canvasUpdateImproveItem(item.id, dismissInput(item));
    if (res.isOk()) {
      await refresh();
    } else {
      setItems(previous);
      toast.error(`Dismiss failed: ${res.error.message}`);
    }
  };

  const handleRestoreDeleted = async (
    item: CanvasImproveItem,
    board: string | null,
  ): Promise<void> => {
    if (board === null || board === '') {
      toast.error('Pick a canvas board first');
      return;
    }
    const res = await api.canvasCreateImproveItem(board, restoreInput(item));
    if (res.isOk()) {
      toast.success('Suggestion restored');
      await refresh();
    } else {
      toast.error(`Restore failed: ${res.error.message}`);
    }
  };

  const handleDelete = (item: CanvasImproveItem): void => {
    const snapshot = item;
    const board = boardId();
    opMachine.send({
      type: 'ACT',
      itemId: item.id,
      task: async (signal) => {
        const res = await api.canvasDeleteImproveItem(item.id);
        if (signal.aborted) return;
        if (res.isOk()) {
          setItems((prev) => prev.filter((candidate) => candidate.id !== item.id));
          if (selectedId() === item.id) setSelectedId(null);
          toast('Suggestion deleted', {
            description: item.title.length > 80 ? `${item.title.slice(0, 80)}…` : item.title,
            duration: 6000,
            action: {
              label: 'Undo',
              onClick: () => void handleRestoreDeleted(snapshot, board),
            },
          });
        } else {
          toast.error(`Delete failed: ${res.error.message}`);
        }
      },
    });
  };

  onMount(() => {
    const bid = boardId();
    if (bid === null || bid === '') void resolveBoard();
  });

  const workbenchStore = useWorkbenchStore();
  let lastImproveBoardKey = '';

  createEffect(() => {
    const key = `${boardId() ?? ''}::${repo()}`;
    if (key === lastImproveBoardKey) return;
    lastImproveBoardKey = key;
    clearImproveForBoardSwitch();
  });

  return {
    workbenchStore,
    boardId,
    filter,
    setFilter,
    statusFilter,
    setStatusFilter,
    search,
    setSearch,
    setSelectedId,
    scanning,
    acting,
    loading: () => improveQuery.isFetching,
    filtered,
    selected,
    counts,
    statusCounts,
    statusCountFor,
    handleScan,
    handleImport,
    handleUndoDismiss,
    handleDismiss,
    handleDelete,
  };
}
