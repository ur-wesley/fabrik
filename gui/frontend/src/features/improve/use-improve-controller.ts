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
import { fabrikKeys, invalidateImproveQueries, queryImproveItems } from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import { useWorkbenchStore } from '../../stores/workbench-prefs';
import type { CanvasImproveItem } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  IMPROVE_FILTERS,
  IMPROVE_SORT_OPTIONS,
  IMPROVE_STATUS_FILTERS,
  dismissInput,
  improveCategoryLabel,
  nextSelectedIdAfterRemoval,
  openInput,
  rangeLabel,
  restoreInput,
  sortImproveItems,
  type ImproveFilter,
  type ImproveSort,
  type ImproveStatusFilter,
} from './improve-helpers';

export {
  IMPROVE_FILTERS,
  IMPROVE_SORT_OPTIONS,
  IMPROVE_STATUS_FILTERS,
  improveCategoryLabel,
  rangeLabel,
  type ImproveFilter,
  type ImproveSort,
  type ImproveStatusFilter,
};

type ImproveOpState = 'idle' | 'scanning' | 'deep-scanning' | 'acting';
type ImproveOpEvent =
  | { readonly type: 'SCAN'; readonly task: (signal: AbortSignal) => Promise<void> }
  | { readonly type: 'DEEP_SCAN'; readonly task: (signal: AbortSignal) => Promise<void> }
  | {
      readonly type: 'ACT';
      readonly itemId: string;
      readonly task: (signal: AbortSignal) => Promise<void>;
    }
  | { readonly type: 'RESET' }
  | { readonly type: '$DONE' };

function updateImproveCache(
  bid: string,
  updater: (prev: readonly CanvasImproveItem[]) => readonly CanvasImproveItem[],
): void {
  queryClient.setQueryData<readonly CanvasImproveItem[]>(fabrikKeys.canvas.improve(bid), (prev) =>
    updater(prev ?? []),
  );
}

export function useImproveController(props: {
  readonly boardId?: string;
  readonly repoPath?: string;
}) {
  const [state, actions] = useAppContext();
  const [autoBoardId, setAutoBoardId] = createSignal<string | null>(null);
  const [filter, setFilter] = createSignal<ImproveFilter>('all');
  const [statusFilter, setStatusFilter] = createSignal<ImproveStatusFilter>('open');
  const [sortBy, setSortBy] = createSignal<ImproveSort>('priority');
  const [search, setSearch] = createSignal('');
  const [selectedId, setSelectedId] = createSignal<string | null>(null);

  const runOpEffect = (task: (signal: AbortSignal) => Promise<void>) => [
    invokeTask<{ readonly actingId: string | null }, ImproveOpEvent, void>({
      id: 'improve-view:op',
      cancelPrevious: true,
      run: (_ctx, signal) => task(signal),
      onOk: () => ({ type: '$DONE' }),
      onErr: () => ({ type: '$DONE' }),
    }),
  ];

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
              effects: runOpEffect(ev.task),
            }),
          },
          DEEP_SCAN: {
            target: 'deep-scanning',
            reduce: (_snap, ev) => ({
              context: { actingId: null },
              effects: runOpEffect(ev.task),
            }),
          },
          ACT: {
            target: 'acting',
            reduce: (_snap, ev) => ({
              context: { actingId: ev.itemId },
              effects: runOpEffect(ev.task),
            }),
          },
        },
      },
      scanning: {
        on: { $DONE: { target: 'idle', reduce: () => ({ context: { actingId: null } }) } },
      },
      'deep-scanning': {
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
  const deepScanning = (): boolean => opMachine.status() === 'deep-scanning';
  const busyScanning = (): boolean => scanning() || deepScanning();
  const acting = (): string | null => opMachine.context().actingId;
  const boardId = (): string | null => props.boardId ?? state.canvas.boardId ?? autoBoardId();
  const repo = (): string => props.repoPath ?? state.currentRepo ?? '';

  const improveQuery = createQuery(() => {
    const bid = boardId() ?? '';
    return {
      queryKey: fabrikKeys.canvas.improve(bid),
      enabled: bid !== '' && state.screen === 'improve',
      queryFn: () => queryImproveItems(boardId() ?? ''),
    };
  });

  const items = (): readonly CanvasImproveItem[] => improveQuery.data ?? [];

  const filtered = createMemo(() => {
    const status = statusFilter();
    const active = filter();
    const query = search().trim().toLowerCase();
    const matched = items().filter((item) => {
      if (status !== 'all' && item.status !== status) return false;
      if (active !== 'all' && item.category !== active) return false;
      if (query !== '') {
        const haystack = `${item.title} ${item.rationale} ${item.file_path}`.toLowerCase();
        if (!haystack.includes(query)) return false;
      }
      return true;
    });
    return sortImproveItems(matched, sortBy());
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

  const hasActiveFilters = (): boolean => filter() !== 'all' || search().trim() !== '';

  const resetFilters = (): void => {
    setFilter('all');
    setSearch('');
  };

  const refresh = async (): Promise<void> => {
    const bid = boardId();
    if (bid === null || bid === '') return;
    invalidateImproveQueries(bid);
    const result = await improveQuery.refetch();
    if (result.isError) {
      toast.error(`Improve load failed: ${String(result.error)}`);
    }
  };

  let resolveSeq = 0;

  const resolveBoard = async (): Promise<void> => {
    const explicit = props.boardId ?? state.canvas.boardId ?? null;
    if (explicit !== null && explicit !== '') return;
    const seq = ++resolveSeq;
    const currentRepo = repo();
    const resolved = await ensureProjectBoardForRepo(currentRepo, explicit);
    if (seq !== resolveSeq || repo() !== currentRepo) return;
    setAutoBoardId(resolved === null ? null : resolved.boardId);
  };

  const handleOpenInGraph = (thoughtId: string): void => {
    const bid = boardId();
    if (bid === null || bid === '' || thoughtId === '') return;
    actions.navigateCanvas({ sub: 'viewport', boardId: bid, thoughtId });
    actions.setScreen('graph');
  };

  const handleOpenWorkbenchFiles = (): void => {
    workbenchStore.openTabForScreen('improve', 'files');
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
          await refresh();
          const count = res.value.length;
          toast.success(
            count > 0
              ? `Found ${count} new improve suggestion${count === 1 ? '' : 's'}`
              : 'Scan complete — no new suggestions',
          );
        } else {
          toast.error(`Scan failed: ${res.error.message}`);
        }
      },
    });
  };

  const handleDeepScan = (): void => {
    const bid = boardId();
    if (bid === null || bid === '') {
      toast.error('Pick a canvas board first');
      return;
    }
    opMachine.send({
      type: 'DEEP_SCAN',
      task: async (signal) => {
        const res = await api.canvasSchedulerDeepScanImprove(bid, repo());
        if (signal.aborted) return;
        if (res.isOk()) {
          await refresh();
          const count = res.value.length;
          toast.success(
            count > 0
              ? `AI deep scan found ${count} new suggestion${count === 1 ? '' : 's'}`
              : 'AI deep scan complete — no new suggestions',
          );
        } else {
          toast.error(`AI deep scan failed: ${res.error.message}`);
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
    const nextId = nextSelectedIdAfterRemoval(filtered(), item.id);
    opMachine.send({
      type: 'ACT',
      itemId: item.id,
      task: async (signal) => {
        const res = await api.canvasSchedulerImportImprove(bid, item.id, createIssue, repo());
        if (signal.aborted) return;
        if (res.isOk()) {
          const createdThoughtId = res.value.id;
          updateImproveCache(bid, (prev) =>
            prev.map((candidate) =>
              candidate.id === item.id
                ? {
                    ...candidate,
                    status: 'imported',
                    root_thought_id: createdThoughtId,
                    issue_id: res.value.issue_id ?? candidate.issue_id,
                  }
                : candidate,
            ),
          );
          if (statusFilter() === 'open') {
            setSelectedId(nextId);
          }
          invalidateImproveQueries(bid);
          toast.success(
            createIssue ? 'Adopted as Fabrik issue + root node' : 'Adopted as root node',
            {
              action: {
                label: 'Open in Graph',
                onClick: () => handleOpenInGraph(createdThoughtId),
              },
            },
          );
        } else {
          toast.error(`Adopt failed: ${res.error.message}`);
        }
      },
    });
  };

  const handleUndoDismiss = async (item: CanvasImproveItem): Promise<void> => {
    const bid = boardId();
    const res = await api.canvasUpdateImproveItem(item.id, openInput(item));
    if (res.isOk()) {
      if (bid !== null && bid !== '') {
        updateImproveCache(bid, (prev) =>
          prev.map((candidate) => (candidate.id === item.id ? res.value : candidate)),
        );
        invalidateImproveQueries(bid);
      }
      toast.success('Suggestion restored');
    } else {
      toast.error(`Restore failed: ${res.error.message}`);
    }
  };

  const handleDismiss = async (item: CanvasImproveItem): Promise<void> => {
    const bid = boardId();
    if (bid === null || bid === '') return;
    const previous = items();
    const nextId = nextSelectedIdAfterRemoval(filtered(), item.id);
    updateImproveCache(bid, (prev) =>
      prev.map((candidate) =>
        candidate.id === item.id ? { ...candidate, status: 'dismissed' } : candidate,
      ),
    );
    if (statusFilter() === 'open' && selected()?.id === item.id) {
      setSelectedId(nextId);
    }
    toast('Suggestion dismissed', {
      description: item.title.length > 80 ? `${item.title.slice(0, 80)}…` : item.title,
      duration: 6000,
      action: { label: 'Undo', onClick: () => void handleUndoDismiss(item) },
    });
    const res = await api.canvasUpdateImproveItem(item.id, dismissInput(item));
    if (res.isOk()) {
      invalidateImproveQueries(bid);
    } else {
      updateImproveCache(bid, () => previous);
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
    const bid = boardId();
    const nextId = nextSelectedIdAfterRemoval(filtered(), item.id);
    opMachine.send({
      type: 'ACT',
      itemId: item.id,
      task: async (signal) => {
        const res = await api.canvasDeleteImproveItem(item.id);
        if (signal.aborted) return;
        if (res.isOk()) {
          if (bid !== null && bid !== '') {
            updateImproveCache(bid, (prev) => prev.filter((candidate) => candidate.id !== item.id));
            invalidateImproveQueries(bid);
          }
          if (selected()?.id === item.id) {
            setSelectedId(nextId);
          }
          toast('Suggestion deleted', {
            description: item.title.length > 80 ? `${item.title.slice(0, 80)}…` : item.title,
            duration: 6000,
            action: {
              label: 'Undo',
              onClick: () => void handleRestoreDeleted(snapshot, bid),
            },
          });
        } else {
          toast.error(`Delete failed: ${res.error.message}`);
        }
      },
    });
  };

  const moveSelection = (delta: number): void => {
    const list = filtered();
    if (list.length === 0) return;
    const currentId = selected()?.id ?? null;
    const idx = currentId === null ? -1 : list.findIndex((item) => item.id === currentId);
    let nextIdx: number;
    if (idx < 0) {
      nextIdx = delta > 0 ? 0 : list.length - 1;
    } else {
      nextIdx = (idx + delta + list.length) % list.length;
    }
    const target = list[nextIdx];
    if (target === undefined) return;
    setSelectedId(target.id);
    const rowEl = document.getElementById(`improve-row-${target.id}`);
    rowEl?.scrollIntoView({ block: 'nearest' });
  };

  onMount(() => {
    const bid = boardId();
    if (bid === null || bid === '') void resolveBoard();
  });

  const workbenchStore = useWorkbenchStore();
  let previousBoardKey = '';
  let dirty = false;

  createEffect(() => {
    const explicitBid = (props.boardId ?? state.canvas.boardId ?? '').trim();
    const r = repo();
    const visible = state.screen === 'improve';
    const key = `${explicitBid}::${r}`;
    if (previousBoardKey !== '' && key !== previousBoardKey) {
      opMachine.send({ type: 'RESET' });
      setSelectedId(null);
      setFilter('all');
      setStatusFilter('open');
      setSearch('');
      setAutoBoardId(null);
      dirty = true;
    }
    if (key !== '::') {
      previousBoardKey = key;
    }
    if (visible && dirty) {
      dirty = false;
      void resolveBoard();
    }
  });

  return {
    workbenchStore,
    boardId,
    items,
    filter,
    setFilter,
    statusFilter,
    setStatusFilter,
    sortBy,
    setSortBy,
    search,
    setSearch,
    setSelectedId,
    scanning,
    deepScanning,
    busyScanning,
    acting,
    loading: () => improveQuery.isLoading && items().length === 0,
    filtered,
    selected,
    counts,
    statusCounts,
    statusCountFor,
    hasActiveFilters,
    resetFilters,
    moveSelection,
    handleScan,
    handleDeepScan,
    handleImport,
    handleOpenInGraph,
    handleOpenWorkbenchFiles,
    handleUndoDismiss,
    handleDismiss,
    handleDelete,
  };
}
