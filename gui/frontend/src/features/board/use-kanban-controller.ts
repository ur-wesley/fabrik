import { createEffect, createMemo, createSignal, onCleanup, onMount } from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import type { Issue, IssueDetail, LaneKey, UpdateIssueInput } from '../../types/issue';
import {
  LANES,
  laneOfIssue,
  loadCollapsed,
  loadViewMode,
  saveCollapsed,
  saveViewMode,
  tierOfKind,
  type BoardViewMode,
  type TierFilter,
} from './board-model';
import { boardCardDomId } from './issue-card';
import type { TransitionOpts } from './issue-detail-modal';

export function useKanbanController() {
  const [state, actions] = useAppContext();
  const [issues, setIssues] = createSignal<readonly Issue[]>([]);
  const [readyIds, setReadyIds] = createSignal<ReadonlySet<string>>(new Set<string>());
  const [viewMode, setViewMode] = createSignal<BoardViewMode>(loadViewMode());
  const [collapsed, setCollapsed] = createSignal<readonly LaneKey[]>(loadCollapsed());
  const [tierFilter, setTierFilter] = createSignal<TierFilter>('all');
  const [quickBacklogTitle, setQuickBacklogTitle] = createSignal('');
  const [quickReadyTitle, setQuickReadyTitle] = createSignal('');
  const [quickBusy, setQuickBusy] = createSignal<LaneKey | null>(null);
  const [selectedId, setSelectedId] = createSignal<string | null>(null);
  const [loading, setLoading] = createSignal(false);
  const [stale, setStale] = createSignal(false);
  const [loadError, setLoadError] = createSignal<string | null>(null);
  const [selectedIssueDetail, setSelectedIssueDetail] = createSignal<IssueDetail | null>(null);
  const [detailModalOpen, setDetailModalOpen] = createSignal(false);

  const fetchIssues = async (): Promise<void> => {
    const repo = state.currentRepo;
    if (repo === null || repo === '' || !state.repoInitialized) {
      setIssues([]);
      setReadyIds(new Set<string>());
      return;
    }
    setLoading(true);
    setLoadError(null);
    try {
      const listRes = await api.listIssues(repo);
      if (listRes.isOk()) {
        setIssues(listRes.value);
        setStale(false);
      } else {
        setStale(true);
        setLoadError(listRes.error.message);
      }
      const readyRes = await api.readyIssues(repo);
      if (readyRes.isOk()) setReadyIds(new Set(readyRes.value));
    } catch (err) {
      setStale(true);
      setLoadError(err instanceof Error ? err.message : 'Refresh failed');
    } finally {
      setLoading(false);
    }
  };

  createEffect(() => {
    if (state.currentRepo !== null && state.currentRepo !== '' && state.repoInitialized) {
      void fetchIssues();
    } else {
      setIssues([]);
      setReadyIds(new Set<string>());
      setSelectedId(null);
    }
  });

  createEffect(() => {
    saveViewMode(viewMode());
  });

  createEffect(() => {
    saveCollapsed(collapsed());
  });

  const repoName = (): string => {
    const repo = state.currentRepo;
    if (repo === null || repo === '') return 'pick a fabrik repo';
    const parts = repo.split(/[/\\]/);
    return parts[parts.length - 1] ?? repo;
  };

  const toggleLane = (key: LaneKey): void => {
    setCollapsed((prev) => (prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]));
  };

  const laneOf = (issue: Issue): LaneKey => laneOfIssue(issue.status, readyIds().has(issue.id));

  const searchFiltered = createMemo(() => {
    const tier = tierFilter();
    const q = state.searchQuery.toLowerCase().trim();
    return issues().filter((issue) => {
      if (tier !== 'all' && tierOfKind(issue.kind) !== tier) return false;
      if (q === '') return true;
      return (
        issue.id.toLowerCase().includes(q) ||
        issue.title.toLowerCase().includes(q) ||
        (issue.description?.toLowerCase().includes(q) ?? false) ||
        (issue.labels?.some((l) => l.toLowerCase().includes(q)) ?? false)
      );
    });
  });

  const visibleList = createMemo(() => {
    const f = state.activeLaneFilter;
    return f === 'all' ? searchFiltered() : searchFiltered().filter((i) => laneOf(i) === f);
  });

  const getLaneIssues = (l: LaneKey) => searchFiltered().filter((i) => laneOf(i) === l);

  const kanbanLanes = () =>
    state.activeLaneFilter === 'all'
      ? LANES
      : LANES.filter((l) => l.key === state.activeLaneFilter);

  createEffect(() => {
    if (selectedId() === null) {
      const first = visibleList()[0];
      if (first !== undefined) setSelectedId(first.id);
    }
  });

  const selectByIndex = (delta: number): void => {
    const list = visibleList();
    if (list.length === 0) return;
    const current = list.findIndex((issue) => issue.id === selectedId());
    const fallback = delta > 0 ? 0 : list.length - 1;
    const wrapped = (current + delta + list.length) % list.length;
    const next = current < 0 ? fallback : wrapped;
    const item = list[next];
    if (item === undefined) return;
    setSelectedId(item.id);
    document.getElementById(boardCardDomId(item.id))?.scrollIntoView({ block: 'nearest' });
  };

  const handleSelectIssue = async (id: string): Promise<void> => {
    setSelectedId(id);
    const res = await api.showIssue(state.currentRepo ?? '', id);
    if (res.isOk()) {
      setSelectedIssueDetail(res.value);
      setDetailModalOpen(true);
    } else {
      toast.error(`Failed to load issue: ${res.error.message}`);
    }
  };

  const handleBoardKeyDown = (e: KeyboardEvent): void => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      selectByIndex(e.key === 'ArrowDown' ? 1 : -1);
    } else if (e.key === 'Enter') {
      const id = selectedId();
      if (id !== null) {
        e.preventDefault();
        void handleSelectIssue(id);
      }
    }
  };

  const onNavEvent = (evt: Event): void => {
    const key = evt instanceof CustomEvent && typeof evt.detail === 'string' ? evt.detail : null;
    if (key === 'ArrowDown' || key === 'ArrowUp') {
      selectByIndex(key === 'ArrowDown' ? 1 : -1);
    } else if (key === 'Enter') {
      const id = selectedId();
      if (id !== null) {
        void handleSelectIssue(id);
      }
    }
  };

  onMount(() => {
    window.addEventListener('fabrik:board-nav', onNavEvent);
    onCleanup(() => {
      window.removeEventListener('fabrik:board-nav', onNavEvent);
    });
  });

  const refreshDetail = async (id: string): Promise<void> => {
    const refreshed = await api.showIssue(state.currentRepo ?? '', id);
    if (refreshed.isOk()) setSelectedIssueDetail(refreshed.value);
  };

  const handleQuickCreate = async (lane: 'backlog' | 'ready'): Promise<void> => {
    const repo = state.currentRepo;
    if (repo === null || repo === '' || quickBusy() !== null) return;
    const rawTitle = lane === 'backlog' ? quickBacklogTitle() : quickReadyTitle();
    const title = rawTitle.trim();
    if (title === '') return;

    setQuickBusy(lane);
    const res = await api.createIssue(repo, {
      title,
      body: '',
      acceptance: '',
      kind: lane === 'backlog' ? 'feature' : 'task',
      status: lane === 'backlog' ? 'backlog' : 'open',
      priority: 2,
    });
    setQuickBusy(null);
    if (res.isOk()) {
      if (lane === 'backlog') {
        setQuickBacklogTitle('');
      } else {
        setQuickReadyTitle('');
      }
      toast.success(`Created ${res.value.id}`);
      await fetchIssues();
    } else {
      toast.error(`Quick add failed: ${res.error.message}`);
    }
  };

  const handleClaim = async (id: string, by = '', force = false): Promise<void> => {
    const res = await api.claimIssue(state.currentRepo ?? '', id, by, force);
    if (res.isOk()) {
      toast.success(`Claimed ${id}`);
      await fetchIssues();
      await refreshDetail(id);
    } else {
      toast.error(`Claim failed: ${res.error.message}`);
    }
  };

  const handleUnclaim = async (id: string, by = '', force = false): Promise<void> => {
    const res = await api.unclaimIssue(state.currentRepo ?? '', id, by, force);
    if (res.isOk()) {
      toast.success(`Unclaimed ${id}`);
      await fetchIssues();
      await refreshDetail(id);
    } else {
      toast.error(`Unclaim failed: ${res.error.message}`);
    }
  };

  const handleCloseIssue = async (
    id: string,
    reason: string,
    by = '',
    force = false,
  ): Promise<void> => {
    const res = await api.closeIssue(state.currentRepo ?? '', id, reason, { by, force });
    if (res.isOk()) {
      toast.success(`Closed ${id}`);
      await fetchIssues();
      await refreshDetail(id);
    } else {
      toast.error(`Close failed: ${res.error.message}`);
    }
  };

  const handleTransition = async (
    id: string,
    status: string,
    opts?: TransitionOpts,
  ): Promise<void> => {
    const res = await api.transitionIssue(state.currentRepo ?? '', id, status, opts);
    if (res.isOk()) {
      toast.success(`Moved ${id} to ${status}`);
      await fetchIssues();
      await refreshDetail(id);
    } else {
      toast.error(`Transition failed: ${res.error.message}`);
      throw new Error(res.error.message);
    }
  };

  const handleUpdateIssue = async (id: string, input: UpdateIssueInput): Promise<void> => {
    const res = await api.updateIssue(state.currentRepo ?? '', id, input);
    if (res.isOk()) {
      toast.success(`Updated ${id}`);
      await fetchIssues();
      await refreshDetail(id);
    } else {
      toast.error(`Update failed: ${res.error.message}`);
      throw new Error(res.error.message);
    }
  };

  const handleCreateSubtask = async (parentId: string, title: string): Promise<void> => {
    const repo = state.currentRepo ?? '';
    const res = await api.createIssue(repo, {
      title,
      body: '',
      acceptance: '',
      kind: 'task',
      status: 'open',
      priority: 2,
      parent_id: parentId,
    });
    if (res.isOk()) {
      toast.success(`Created subtask ${res.value.id}`);
      await fetchIssues();
      await refreshDetail(parentId);
    } else {
      toast.error(`Create subtask failed: ${res.error.message}`);
      throw new Error(res.error.message);
    }
  };

  const handleAddComment = async (id: string, body: string): Promise<void> => {
    const res = await api.addComment(state.currentRepo ?? '', id, body);
    if (res.isOk()) {
      toast.success('Note posted');
      await refreshDetail(id);
    } else {
      toast.error(`Failed to post note: ${res.error.message}`);
    }
  };

  const handleAddDep = async (blocked: string, blocker: string, kind = 'blocks'): Promise<void> => {
    const res = await api.addDependency(state.currentRepo ?? '', blocked, blocker, kind);
    if (res.isOk()) {
      toast.success(`Dependency added: ${blocker} -> ${blocked}`);
      await refreshDetail(blocked);
    } else {
      toast.error(`Add dep failed: ${res.error.message}`);
    }
  };

  const staleText = (): string => {
    const err = loadError();
    if (err === null) return 'Stale — showing cached issues.';
    return `Stale — showing cached issues: ${err}.`;
  };

  return {
    state,
    actions,
    issues,
    readyIds,
    viewMode,
    setViewMode,
    collapsed,
    tierFilter,
    setTierFilter,
    quickBacklogTitle,
    setQuickBacklogTitle,
    quickReadyTitle,
    setQuickReadyTitle,
    quickBusy,
    selectedId,
    loading,
    stale,
    selectedIssueDetail,
    detailModalOpen,
    setDetailModalOpen,
    fetchIssues,
    repoName,
    toggleLane,
    laneOf,
    searchFiltered,
    visibleList,
    getLaneIssues,
    kanbanLanes,
    handleSelectIssue,
    handleBoardKeyDown,
    handleQuickCreate,
    handleClaim,
    handleUnclaim,
    handleCloseIssue,
    handleTransition,
    handleUpdateIssue,
    handleCreateSubtask,
    handleAddComment,
    handleAddDep,
    staleText,
  };
}
