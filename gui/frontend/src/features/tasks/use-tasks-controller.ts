import { createEffect, createMemo, createSignal, onCleanup, onMount, untrack } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import { createQuery } from '@tanstack/solid-query';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { CANVAS_EVENT_QUEUE_UPDATED, type CanvasThought } from '../../types/canvas';
import { useAppContext } from '../../context/app-context';
import { isChatAvailable } from '../../lib/embed';
import { api } from '../../lib/api';
import { routeChatOpen } from '../../lib/chat-open-route';
import {
  fabrikKeys,
  fetchCanvasThoughts,
  fetchIssueDetail,
  fetchQueueJobs,
  queryIssues,
  queryReadyIssueIds,
} from '../../lib/queries';
import type { Issue, IssueDetail, IssuePriority, UpdateIssueInput } from '../../types/issue';
import {
  loadTasksViewMode,
  resolveBoardContext,
  saveTasksViewMode,
  taskLaneOf,
  type BoardContext,
  type TaskLane,
  type TasksViewMode,
} from './task-model';
import {
  collectLabels,
  EMPTY_TASK_FILTERS,
  matchesTaskFilters,
  type TaskFilters,
} from './task-list-model';
import type { TaskTableActions } from './task-menu-model';
import {
  createTaskClaimMutations,
  extractEventBoardId,
  groupJobsByIssue,
  groupThoughtsByIssue,
  matchesQuery,
  pickLatestJobs,
} from './tasks-mutations';
import { createTasksIssueOps } from './use-tasks-issue-ops';

export interface TasksControllerOptions {
  readonly projectId?: string;
  readonly boardId?: string;
}

export function useTasksController(opts?: TasksControllerOptions) {
  const [state, actions] = useAppContext();
  const [queuedIds, setQueuedIds] = createSignal<ReadonlySet<string>>(new Set<string>());
  const [boardJobs, setBoardJobs] = createSignal<readonly CanvasQueueJob[]>([]);
  const [boardThoughts, setBoardThoughts] = createSignal<readonly CanvasThought[]>([]);
  const [boardCtx, setBoardCtx] = createSignal<BoardContext | null>(null);
  const [view, setViewSignal] = createSignal<TasksViewMode>(loadTasksViewMode());
  const setView = (next: TasksViewMode): void => {
    setViewSignal(next);
    saveTasksViewMode(next);
  };
  const [filters, setFiltersSignal] = createSignal<TaskFilters>(EMPTY_TASK_FILTERS);
  const setFilters = (next: TaskFilters): void => {
    setFiltersSignal(next);
  };
  const [selectedId, setSelectedId] = createSignal<string | null>(null);
  const [loading, setLoading] = createSignal(false);
  const [detail, setDetail] = createSignal<IssueDetail | null>(null);
  const [detailOpen, setDetailOpen] = createSignal(false);
  const [createOpen, setCreateOpen] = createSignal(false);
  const [boardLoadError, setBoardLoadError] = createSignal<string | null>(null);

  const repo = (): string | null => state.currentRepo;
  const repoActive = (): boolean => {
    const current = repo();
    return current !== null && current !== '' && state.repoInitialized;
  };

  const issuesQuery = createQuery(() => {
    const current = repo() ?? '';
    return {
      queryKey: fabrikKeys.issues(current),
      enabled: current !== '' && state.repoInitialized && state.screen === 'tasks',
      queryFn: () => queryIssues(current),
    };
  });

  const readyQuery = createQuery(() => {
    const current = repo() ?? '';
    return {
      queryKey: fabrikKeys.readyIssues(current),
      enabled: current !== '' && state.repoInitialized && state.screen === 'tasks',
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
    const aux = boardLoadError();
    if (aux !== null) return aux;
    const err = issuesQuery.error;
    if (err instanceof Error) return err.message;
    return err !== null && err !== undefined ? String(err) : null;
  });

  let fetchAllSeq = 0;
  let detailSeq = 0;
  let dirty = false;

  const clearTasksForRepoSwitch = (): void => {
    fetchAllSeq += 1;
    detailSeq += 1;
    setLoading(false);
    setQueuedIds(new Set<string>());
    setBoardJobs([]);
    setBoardThoughts([]);
    setBoardCtx(null);
    setBoardLoadError(null);
    setSelectedId(null);
    setDetail(null);
    setDetailOpen(false);
    setFilters(EMPTY_TASK_FILTERS);
  };

  const fetchAll = async (force = false): Promise<void> => {
    const token = ++fetchAllSeq;
    const current = repo();
    if (current === null || current === '' || !state.repoInitialized) {
      setQueuedIds(new Set<string>());
      setBoardJobs([]);
      setBoardThoughts([]);
      setBoardCtx(null);
      setBoardLoadError(null);
      return;
    }
    setLoading(issuesQuery.isLoading || readyQuery.isLoading);
    if (force) {
      await Promise.all([issuesQuery.refetch(), readyQuery.refetch()]);
    }
    if (token !== fetchAllSeq || repo() !== current) return;
    const explicitBoardId = (opts?.boardId ?? state.canvas.boardId ?? '').trim();
    const explicitProjectId = (opts?.projectId ?? '').trim();
    const ctx =
      !force && explicitBoardId !== '' && explicitProjectId !== ''
        ? { boardId: explicitBoardId, projectId: explicitProjectId }
        : await resolveBoardContext(explicitBoardId || state.canvas.boardId, current);
    if (token !== fetchAllSeq || repo() !== current) return;
    setBoardCtx(ctx);
    if (ctx !== null) {
      try {
        const [jobsList, thoughtsList] = await Promise.all([
          fetchQueueJobs(ctx.boardId),
          fetchCanvasThoughts(ctx.boardId),
        ]);
        if (token !== fetchAllSeq || repo() !== current) return;
        setBoardLoadError(null);
        setBoardJobs(jobsList);
        const ids = jobsList
          .filter((job) => job.status === 'queued' || job.status === 'running')
          .map((job) => job.issue_id ?? '')
          .filter((id) => id !== '');
        setQueuedIds(new Set(ids));
        setBoardThoughts(thoughtsList);
      } catch (err: unknown) {
        if (token !== fetchAllSeq || repo() !== current) return;
        setBoardLoadError(err instanceof Error ? err.message : String(err));
      }
    } else {
      setQueuedIds(new Set<string>());
      setBoardJobs([]);
      setBoardThoughts([]);
      setBoardLoadError(null);
    }
    if (token !== fetchAllSeq) return;
    setLoading(false);
  };

  const refreshDetail = async (id: string): Promise<void> => {
    const current = repo() ?? '';
    if (current === '') return;
    const seq = ++detailSeq;
    try {
      const value = await fetchIssueDetail(current, id, { fresh: true });
      if (seq !== detailSeq || repo() !== current) return;
      setDetail(value);
    } catch {
      /* keep the currently rendered detail */
    }
  };

  const onQueueUpdate = (payload: { readonly data?: unknown }): void => {
    const activeBoard = boardCtx()?.boardId ?? '';
    const eventBoard = extractEventBoardId(payload.data);
    if (eventBoard !== '' && activeBoard !== '' && eventBoard !== activeBoard) return;
    if (untrack(() => state.screen) !== 'tasks') {
      dirty = true;
      return;
    }
    void fetchAll(true);
    const activeDetail = detail();
    if (detailOpen() && activeDetail !== null) {
      void refreshDetail(activeDetail.id);
    }
  };

  onMount(() => {
    let offQueue: (() => void) | undefined;
    let offIssue: (() => void) | undefined;
    let offComment: (() => void) | undefined;
    try {
      offQueue = Events.On(CANVAS_EVENT_QUEUE_UPDATED, onQueueUpdate);
      offIssue = Events.On('issue-updated', onQueueUpdate);
      offComment = Events.On('issue-comment-added', onQueueUpdate);
    } catch {
      /* vite dev: no Wails event bus */
    }
    onCleanup(() => {
      try {
        offQueue?.();
        offIssue?.();
        offComment?.();
      } catch {
        /* ignore */
      }
    });
  });

  const jobsByIssueId = createMemo(() => groupJobsByIssue(boardJobs()));
  const latestJobByIssueId = createMemo(() => pickLatestJobs(jobsByIssueId()));
  const thoughtsByIssueId = createMemo(() => groupThoughtsByIssue(boardThoughts()));

  let lastRepoForTasks: string | null | undefined = undefined;
  let lastBoardForTasks = '';
  let lastRepoReadyForTasks = false;

  createEffect(() => {
    const current = state.currentRepo;
    const initialized = state.repoInitialized;
    const boardId = (state.canvas.boardId ?? '').trim();
    const repoChanged = current !== lastRepoForTasks;
    if (repoChanged) {
      lastRepoForTasks = current;
      lastBoardForTasks = boardId;
      clearTasksForRepoSwitch();
    }
    const boardChanged = boardId !== lastBoardForTasks;
    if (boardChanged) {
      lastBoardForTasks = boardId;
    }
    const ready = current !== null && current !== '' && initialized;
    const readyChanged = ready !== lastRepoReadyForTasks;
    lastRepoReadyForTasks = ready;
    if (!ready) return;
    if (untrack(() => state.screen) !== 'tasks') {
      dirty = true;
      return;
    }
    if (repoChanged || boardChanged || readyChanged) {
      void untrack(() => fetchAll(false));
    }
  });

  createEffect(() => {
    if (state.screen === 'tasks' && dirty) {
      dirty = false;
      void untrack(() => fetchAll(false));
    }
  });

  const laneOf = (issue: Issue): TaskLane =>
    taskLaneOf(issue.status, issue.assignee, queuedIds().has(issue.id), readyIds().has(issue.id));

  const allLabels = createMemo((): readonly string[] => collectLabels(issues()));

  const filtered = createMemo(() => {
    // Only the Tasks search bar drives this memo; other screens reuse `searchQuery`.
    const query = state.screen === 'tasks' ? state.searchQuery : '';
    const activeFilters = filters();
    return issues().filter(
      (issue) =>
        matchesTaskFilters(issue, laneOf(issue), activeFilters) && matchesQuery(issue, query),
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
    if (current === '') return;
    const seq = ++detailSeq;
    try {
      const value = await fetchIssueDetail(current, id);
      if (seq !== detailSeq || repo() !== current) return;
      setCreateOpen(false);
      setDetail(value);
      setDetailOpen(true);
    } catch (err: unknown) {
      if (seq !== detailSeq || repo() !== current) return;
      toast.error(
        'Failed to load issue: '.concat(err instanceof Error ? err.message : String(err)),
      );
    }
  };

  createEffect(() => {
    const id = state.navTarget.issueId;
    if (id !== null && id !== '') {
      void handleSelectIssue(id);
    }
  });

  const { claimMutation, unclaimMutation } = createTaskClaimMutations(repo, refreshDetail);
  const handleClaim = async (id: string, by?: string, force?: boolean): Promise<void> => {
    await claimMutation.mutateAsync({ id, by, force });
  };
  const handleUnclaim = async (id: string, by?: string, force?: boolean): Promise<void> => {
    await unclaimMutation.mutateAsync({ id, by, force });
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

  const handleSetPriority = (id: string, priority: IssuePriority): void => {
    const input: UpdateIssueInput = { priority };
    void issueOps.handleUpdateIssue(id, input).catch(() => {});
  };

  const tableActions: TaskTableActions = {
    onClaim: (id) => void handleClaim(id),
    onUnclaim: (id) => void handleUnclaim(id),
    onEnqueue: (id) => void issueOps.handleEnqueue(id),
    onOpenRoot: (id) => void issueOps.handleOpenRoot(id),
    onTransition: (id, status) => void issueOps.handleTransition(id, status).catch(() => {}),
    onClose: (id) => void issueOps.handleCloseIssue(id, 'Done'),
    onDiscuss: isChatAvailable() ? (id) => void handleDiscussInChat(id) : undefined,
  };

  const handleDiscussInChat = async (id: string): Promise<void> => {
    const current = repo() ?? '';
    if (current === '') return;
    const target = issues().find((item) => item.id === id);
    const res = await api.openOrCreateIssueChat(current, id, target?.assignee ?? '');
    if (res.isErr()) {
      toast.error('Chat failed: '.concat(res.error.message));
      return;
    }
    routeChatOpen({
      threadId: res.value.session_id,
      navigate: () => {
        actions.navigateCanvas({ sessionId: res.value.session_id, boardId: res.value.board_id });
        actions.setScreen('chats');
      },
    });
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
    filters,
    setFilters,
    laneOf,
    allLabels,
    handleSetPriority,
    selectedId,
    loading,
    repoActive,
    initialLoading: () => repoActive() && issuesQuery.isPending,
    issueLoadFailed: () => issuesQuery.isError,
    clearAllFilters: () => {
      setFilters(EMPTY_TASK_FILTERS);
      actions.setSearchQuery('');
    },
    detail,
    detailOpen,
    setDetailOpen,
    createOpen,
    setCreateOpen,
    repo,
    issues,
    readyIds,
    loadError,
    boardLoadError,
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
