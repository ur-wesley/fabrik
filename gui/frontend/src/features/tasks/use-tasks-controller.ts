import { createEffect, createMemo, createSignal, onCleanup, onMount } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import { createQuery } from '@tanstack/solid-query';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { CANVAS_EVENT_QUEUE_UPDATED, type CanvasThought } from '../../types/canvas';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import {
  fabrikKeys,
  fetchCanvasThoughts,
  fetchQueueJobs,
  queryIssues,
  queryReadyIssueIds,
} from '../../lib/queries';
import type { Issue, IssueDetail } from '../../types/issue';
import { tierOfKind, type TierFilter } from '../board/board-model';
import { resolveBoardContext, type BoardContext, type TasksViewMode } from './task-model';
import type { TaskTableActions } from './task-table';
import type { StatusFilter } from './tasks-toolbar';
import {
  createTaskClaimMutations,
  extractEventBoardId,
  groupJobsByIssue,
  groupThoughtsByIssue,
  matchesQuery,
  matchesStatus,
  pickLatestJobs,
} from './tasks-mutations';
import { createTasksIssueOps } from './use-tasks-issue-ops';

export function useTasksController() {
  const [state, actions] = useAppContext();
  const [queuedIds, setQueuedIds] = createSignal<ReadonlySet<string>>(new Set<string>());
  const [boardJobs, setBoardJobs] = createSignal<readonly CanvasQueueJob[]>([]);
  const [boardThoughts, setBoardThoughts] = createSignal<readonly CanvasThought[]>([]);
  const [boardCtx, setBoardCtx] = createSignal<BoardContext | null>(null);
  const [view, setView] = createSignal<TasksViewMode>('table');
  const [statusFilter, setStatusFilter] = createSignal<StatusFilter>('all');
  const [tierFilter, setTierFilter] = createSignal<TierFilter>('all');
  const [selectedId, setSelectedId] = createSignal<string | null>(null);
  const [loading, setLoading] = createSignal(false);
  const [detail, setDetail] = createSignal<IssueDetail | null>(null);
  const [detailOpen, setDetailOpen] = createSignal(false);
  const [createOpen, setCreateOpen] = createSignal(false);

  const repo = (): string | null => state.currentRepo;
  const repoActive = (): boolean => {
    const current = repo();
    return current !== null && current !== '' && state.repoInitialized;
  };

  const issuesQuery = createQuery(() => {
    const current = repo() ?? '';
    return {
      queryKey: fabrikKeys.issues(current),
      enabled: current !== '' && state.repoInitialized,
      queryFn: () => queryIssues(current),
    };
  });

  const readyQuery = createQuery(() => {
    const current = repo() ?? '';
    return {
      queryKey: fabrikKeys.readyIssues(current),
      enabled: current !== '' && state.repoInitialized,
      queryFn: () => queryReadyIssueIds(current),
    };
  });

  const issues = createMemo((): readonly Issue[] => {
    if (!repoActive()) return [];
    return issuesQuery.data ?? [];
  });

  const readyIds = createMemo((): ReadonlySet<string> => {
    if (!repoActive()) return new Set<string>();
    return new Set(readyQuery.data ?? []);
  });

  const loadError = createMemo((): string | null => {
    const err = issuesQuery.error;
    if (err instanceof Error) return err.message;
    return err !== null && err !== undefined ? String(err) : null;
  });

  let fetchAllSeq = 0;

  const clearTasksForRepoSwitch = (): void => {
    setQueuedIds(new Set<string>());
    setBoardJobs([]);
    setBoardThoughts([]);
    setBoardCtx(null);
    setSelectedId(null);
    setDetail(null);
    setDetailOpen(false);
    setStatusFilter('all');
  };

  const fetchAll = async (force = false): Promise<void> => {
    const token = ++fetchAllSeq;
    const current = repo();
    if (current === null || current === '' || !state.repoInitialized) {
      setQueuedIds(new Set<string>());
      setBoardJobs([]);
      setBoardThoughts([]);
      setBoardCtx(null);
      return;
    }
    setLoading(issuesQuery.isFetching || readyQuery.isFetching);
    if (force) {
      await Promise.all([issuesQuery.refetch(), readyQuery.refetch()]);
    }
    if (token !== fetchAllSeq || repo() !== current) return;
    const ctx = await resolveBoardContext(state.canvas.boardId, current);
    if (token !== fetchAllSeq || repo() !== current) return;
    setBoardCtx(ctx);
    if (ctx !== null) {
      try {
        const [jobsList, thoughtsList] = await Promise.all([
          fetchQueueJobs(ctx.boardId),
          fetchCanvasThoughts(ctx.boardId),
        ]);
        if (token !== fetchAllSeq || repo() !== current) return;
        setBoardJobs(jobsList);
        const ids = jobsList.map((job) => job.issue_id ?? '').filter((id) => id !== '');
        setQueuedIds(new Set(ids));
        setBoardThoughts(thoughtsList);
      } catch {
        if (token !== fetchAllSeq || repo() !== current) return;
      }
    } else {
      setQueuedIds(new Set<string>());
      setBoardJobs([]);
      setBoardThoughts([]);
    }
    if (token !== fetchAllSeq) return;
    setLoading(false);
  };

  const refreshDetail = async (id: string): Promise<void> => {
    const current = repo() ?? '';
    const res = await api.showIssue(current, id);
    if (res.isOk()) setDetail(res.value);
  };

  const onQueueUpdate = (payload: { readonly data?: unknown }): void => {
    const activeBoard = boardCtx()?.boardId ?? '';
    const eventBoard = extractEventBoardId(payload.data);
    if (eventBoard !== '' && activeBoard !== '' && eventBoard !== activeBoard) return;
    void fetchAll(true);
    const activeDetail = detail();
    if (detailOpen() && activeDetail !== null) {
      void refreshDetail(activeDetail.id);
    }
  };

  onMount(() => {
    let offQueue: (() => void) | undefined;
    try {
      offQueue = Events.On(CANVAS_EVENT_QUEUE_UPDATED, onQueueUpdate);
    } catch {
      /* vite dev: no Wails event bus */
    }
    onCleanup(() => {
      try {
        offQueue?.();
      } catch {
        /* ignore */
      }
    });
  });

  const jobsByIssueId = createMemo(() => groupJobsByIssue(boardJobs()));
  const latestJobByIssueId = createMemo(() => pickLatestJobs(jobsByIssueId()));
  const thoughtsByIssueId = createMemo(() => groupThoughtsByIssue(boardThoughts()));

  createEffect(() => {
    const current = state.currentRepo;
    clearTasksForRepoSwitch();
    if (current !== null && current !== '' && state.repoInitialized) {
      void fetchAll(false);
    }
  });

  const filtered = createMemo(() => {
    const query = state.searchQuery;
    const filter = statusFilter();
    const tier = tierFilter();
    const ready = readyIds();
    return issues().filter(
      (issue) =>
        (tier === 'all' || tierOfKind(issue.kind) === tier) &&
        matchesStatus(issue, filter, ready.has(issue.id)) &&
        matchesQuery(issue, query),
    );
  });

  createEffect(() => {
    if (selectedId() === null) {
      const first = filtered()[0];
      if (first !== undefined) setSelectedId(first.id);
    }
  });

  const handleSelectIssue = async (id: string): Promise<void> => {
    setSelectedId(id);
    const current = repo() ?? '';
    const res = await api.showIssue(current, id);
    if (res.isOk()) {
      setCreateOpen(false);
      setDetail(res.value);
      setDetailOpen(true);
    } else {
      toast.error('Failed to load issue: '.concat(res.error.message));
    }
  };

  createEffect(() => {
    const id = state.navTarget.issueId;
    if (id !== null && id !== '') {
      void handleSelectIssue(id);
    }
  });

  const { claimMutation, unclaimMutation } = createTaskClaimMutations(repo, refreshDetail);
  const handleClaim = async (id: string): Promise<void> => {
    await claimMutation.mutateAsync(id);
  };
  const handleUnclaim = async (id: string): Promise<void> => {
    await unclaimMutation.mutateAsync(id);
  };

  const issueOps = createTasksIssueOps({
    repo,
    boardCtx,
    issues,
    fetchAll,
    refreshDetail,
    navigateToRoot: (boardId, thoughtId) => {
      actions.navigateCanvas({ sub: 'viewport', boardId, thoughtId });
      actions.setScreen('graph');
    },
  });

  const tableActions: TaskTableActions = {
    onClaim: (id) => void handleClaim(id),
    onUnclaim: (id) => void handleUnclaim(id),
    onEnqueue: (id) => void issueOps.handleEnqueue(id),
    onOpenRoot: (id) => void issueOps.handleOpenRoot(id),
    onTransition: (id, status) => void issueOps.handleTransition(id, status).catch(() => {}),
    onClose: (id) => void issueOps.handleCloseIssue(id, 'Done'),
  };

  const detailLinkedJobs = createMemo(() => {
    const d = detail();
    return d === null ? [] : (jobsByIssueId().get(d.id) ?? []);
  });

  const detailLinkedThoughts = createMemo(() => {
    const d = detail();
    return d === null ? [] : (thoughtsByIssueId().get(d.id) ?? []);
  });

  return {
    actions,
    searchQuery: () => state.searchQuery,
    queuedIds,
    boardCtx,
    view,
    setView,
    statusFilter,
    setStatusFilter,
    tierFilter,
    setTierFilter,
    selectedId,
    loading,
    detail,
    detailOpen,
    setDetailOpen,
    createOpen,
    setCreateOpen,
    repo,
    issues,
    readyIds,
    loadError,
    latestJobByIssueId,
    thoughtsByIssueId,
    filtered,
    fetchAll,
    handleSelectIssue,
    handleHighlight: (id: string) => setSelectedId(id),
    handleClaim,
    handleUnclaim,
    ...issueOps,
    tableActions,
    detailLinkedJobs,
    detailLinkedThoughts,
  };
}
