import {
  createEffect,
  createSignal,
  onCleanup,
  onMount,
  untrack,
  type Accessor,
  type Setter,
} from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { createAsyncDecisionPreset, createDebouncedSearchPreset } from '../../lib/decision-machine';
import { fetchMemoryDetail, fetchMemoryTimeline, invalidateMemoryQueries } from '../../lib/queries';
import { repoPathKey, shortName } from '../../lib/repo';
import { FABRIK_REPO_INITIALIZED } from '../../lib/repo-events';
import type {
  CreateMemoryInput,
  MemCheck,
  MemKindCount,
  MemStats,
  MemTimeline,
  Observation,
  ObservationKind,
  UpdateMemoryInput,
} from '../../types/memory';

function toKindInput(kind: string): ObservationKind {
  if (kind === 'decision' || kind === 'bugfix' || kind === 'pattern') {
    return kind;
  }
  if (kind === 'discovery' || kind === 'handoff') {
    return kind;
  }
  return 'discovery';
}

export interface MemoryPageMeta {
  readonly total: number;
  readonly sessionCount: number;
  readonly kinds: readonly MemKindCount[];
}

export interface MemoryListStateMeta {
  readonly loadedCount: number;
  readonly searching: boolean;
  readonly observations: readonly Observation[];
}

export interface MemoryController {
  readonly searchQuery: Accessor<string>;
  readonly setSearchQuery: (q: string) => void;
  readonly memFilterProject: Accessor<boolean>;
  readonly setMemFilterProject: (next: boolean) => void;
  readonly debouncedQuery: Accessor<string>;
  readonly kindFilter: Accessor<string | null>;
  readonly setKindFilter: Setter<string | null>;
  readonly listRevision: Accessor<number>;
  readonly scrollRoot: Accessor<HTMLDivElement | null>;
  readonly setScrollRoot: Setter<HTMLDivElement | null>;
  readonly totalCount: Accessor<number>;
  readonly sessionCount: Accessor<number>;
  readonly kindCounts: Accessor<readonly MemKindCount[]>;
  readonly loadedCount: Accessor<number>;
  readonly listSearching: Accessor<boolean>;
  readonly selectedId: Accessor<string | null>;
  readonly detail: Accessor<Observation | null>;
  readonly detailLoading: Accessor<boolean>;
  readonly timeline: Accessor<MemTimeline | null>;
  readonly timelineGap: Accessor<boolean>;
  readonly stats: Accessor<MemStats | null>;
  readonly check: Accessor<MemCheck | null>;
  readonly diagnosticsOpen: Accessor<boolean>;
  readonly diagnosticsLoading: Accessor<boolean>;
  readonly deleteConfirm: Accessor<string | null>;
  readonly setDeleteConfirm: Setter<string | null>;
  readonly writeBusy: Accessor<boolean>;
  readonly writeError: Accessor<string | null>;
  readonly editing: Accessor<Observation | null>;
  readonly setEditing: Setter<Observation | null>;
  readonly repo: Accessor<string>;
  readonly projectLabel: Accessor<string>;
  readonly isFabrikRepo: Accessor<boolean>;
  readonly projectScope: Accessor<string>;
  readonly kindScope: Accessor<string>;
  readonly searchActive: Accessor<boolean>;
  readonly clearSearch: () => void;
  readonly selectObservation: (obs: Observation) => void;
  readonly toggleDiagnostics: () => void;
  readonly closeDetail: () => void;
  readonly handleCreate: (input: CreateMemoryInput) => Promise<void>;
  readonly handleUpdate: (id: string, input: UpdateMemoryInput) => Promise<void>;
  readonly handleDelete: (id: string) => Promise<void>;
  readonly timelineFallback: () => readonly Observation[];
  readonly handlePageMeta: (meta: MemoryPageMeta) => void;
  readonly handleListState: (listState: MemoryListStateMeta) => void;
}

export function useMemoryController(): MemoryController {
  const [state, actions] = useAppContext();
  const queryDebouncer = createDebouncedSearchPreset<string, string>({
    id: 'memory-query-debounce',
    debounceMs: 200,
    initialData: state.searchQuery,
    run: async (q) => q,
  });
  const debouncedQuery = (): string => queryDebouncer.data();
  const navDetailMachine = createAsyncDecisionPreset<
    { readonly repoPath: string; readonly observationId: string },
    Observation | null
  >({
    id: 'memory-nav-detail',
    initialData: null,
    run: ({ repoPath, observationId }) => api.memDetail(repoPath, observationId),
  });
  const [kindFilter, setKindFilter] = createSignal<string | null>(null);
  const [listRevision, setListRevision] = createSignal(0);
  const [scrollRoot, setScrollRoot] = createSignal<HTMLDivElement | null>(null);
  const [totalCount, setTotalCount] = createSignal(0);
  const [sessionCount, setSessionCount] = createSignal(0);
  const [kindCounts, setKindCounts] = createSignal<readonly MemKindCount[]>([]);
  const [loadedCount, setLoadedCount] = createSignal(0);
  const [listSearching, setListSearching] = createSignal(false);
  const [loadedObservations, setLoadedObservations] = createSignal<readonly Observation[]>([]);
  const [selectedId, setSelectedId] = createSignal<string | null>(null);
  const [detail, setDetail] = createSignal<Observation | null>(null);
  const [detailLoading, setDetailLoading] = createSignal(false);
  const [timeline, setTimeline] = createSignal<MemTimeline | null>(null);
  const [timelineGap, setTimelineGap] = createSignal(false);
  const [stats, setStats] = createSignal<MemStats | null>(null);
  const [check, setCheck] = createSignal<MemCheck | null>(null);
  const [diagnosticsOpen, setDiagnosticsOpen] = createSignal(false);
  const [diagnosticsLoading, setDiagnosticsLoading] = createSignal(false);
  const [deleteConfirm, setDeleteConfirm] = createSignal<string | null>(null);
  const [writeBusy, setWriteBusy] = createSignal(false);
  const [writeError, setWriteError] = createSignal<string | null>(null);
  const [editing, setEditing] = createSignal<Observation | null>(null);

  const repo = (): string => state.currentRepo ?? '';
  const projectLabel = (): string => (repo() ? shortName(repo()) : 'no repo');
  const isFabrikRepo = (): boolean => state.repoInitialized;
  const projectScope = (): string =>
    state.memFilterProject && isFabrikRepo() && repo() ? repo() : '';
  const kindScope = (): string => kindFilter() ?? '';
  const searchActive = (): boolean => debouncedQuery().trim().length > 0;

  let dirty = false;
  let detailSeq = 0;
  let diagnosticsSeq = 0;

  createEffect(() => {
    const current = state.currentRepo ?? '';
    detailSeq += 1;
    diagnosticsSeq += 1;
    setKindFilter(null);
    setSelectedId(null);
    setDetail(null);
    setTimeline(null);
    setEditing(null);
    setDeleteConfirm(null);
    setWriteError(null);
    setDetailLoading(false);
    setDiagnosticsLoading(false);
    setCheck(null);
    setStats(null);
    if (untrack(() => state.screen) !== 'memory') {
      dirty = true;
    }
    if (current === '') return;
  });

  createEffect(() => {
    // Only the Memory search bar drives the debouncer; other screens reuse `searchQuery`.
    if (state.screen !== 'memory') return;
    queryDebouncer.search(state.searchQuery);
  });

  const selectObservation = (obs: Observation): void => {
    setSelectedId(obs.id);
    setDetail(obs);
    setDeleteConfirm(null);
    setWriteError(null);
    const detailRepo = repo();
    if (detailRepo === '') {
      setDetailLoading(false);
      return;
    }
    const seq = ++detailSeq;
    setDetailLoading(true);
    setTimeline(null);
    setTimelineGap(false);
    void (async () => {
      try {
        const [detailValue, timelineValue] = await Promise.all([
          fetchMemoryDetail(detailRepo, obs.id).catch(() => null),
          fetchMemoryTimeline(detailRepo, obs.id, { window: 5 }).catch(() => null),
        ]);
        if (seq !== detailSeq || obs.id !== selectedId() || repo() !== detailRepo) {
          return;
        }
        if (detailValue !== null) {
          setDetail(detailValue);
        }
        if (
          timelineValue !== null &&
          (timelineValue.before.length > 0 || timelineValue.after.length > 0)
        ) {
          setTimeline(timelineValue);
          setTimelineGap(false);
        } else {
          setTimelineGap(true);
        }
      } finally {
        if (seq === detailSeq) {
          setDetailLoading(false);
        }
      }
    })();
  };

  createEffect(() => {
    const observationId = state.navTarget.observationId;
    const currentRepo = repo();
    if (observationId === null || observationId === '' || currentRepo === '') {
      navDetailMachine.send({ type: 'RESET' });
      return;
    }
    const cached = loadedObservations().find((o) => o.id === observationId);
    if (cached !== undefined) {
      selectObservation(cached);
      return;
    }
    navDetailMachine.send({
      type: 'LOAD',
      input: { repoPath: currentRepo, observationId },
    });
  });

  createEffect(() => {
    const loaded = navDetailMachine.context().data;
    if (loaded !== null && loaded.id === state.navTarget.observationId) {
      selectObservation(loaded);
    }
  });

  const refreshDiagnostics = async (): Promise<void> => {
    const current = repo();
    if (current === '') {
      setDiagnosticsLoading(false);
      return;
    }
    const seq = ++diagnosticsSeq;
    setDiagnosticsLoading(true);
    try {
      const [checkRes, statsRes] = await Promise.all([
        api.memCheck(current),
        api.memStats(current),
      ]);
      if (seq !== diagnosticsSeq || repo() !== current) {
        return;
      }
      if (checkRes.isOk()) {
        setCheck(checkRes.value);
      }
      if (statsRes.isOk()) {
        setStats(statsRes.value);
      }
    } finally {
      if (seq === diagnosticsSeq) {
        setDiagnosticsLoading(false);
      }
    }
  };

  const toggleDiagnostics = (): void => {
    const next = !diagnosticsOpen();
    setDiagnosticsOpen(next);
    if (next && check() === null && stats() === null) {
      void refreshDiagnostics();
    }
  };

  const closeDetail = (): void => {
    detailSeq += 1;
    setSelectedId(null);
    setDetail(null);
    setTimeline(null);
    setDetailLoading(false);
  };

  const bumpList = (): void => {
    const current = repo();
    if (current !== '') {
      invalidateMemoryQueries(current);
    }
    setListRevision((prev: number): number => prev + 1);
  };

  createEffect(() => {
    if (state.screen === 'memory' && dirty) {
      dirty = false;
      bumpList();
    }
  });

  const handleRepoInitialized = (event: Event): void => {
    const eventRepo: unknown = Reflect.get(event, 'detail');
    const current = repo();
    if (current === '') {
      return;
    }
    if (
      typeof eventRepo === 'string' &&
      eventRepo !== '' &&
      repoPathKey(eventRepo) !== repoPathKey(current)
    ) {
      return;
    }
    if (untrack(() => state.screen) !== 'memory') {
      dirty = true;
      return;
    }
    bumpList();
    if (diagnosticsOpen()) {
      void refreshDiagnostics();
    }
  };

  onMount(() => {
    window.addEventListener(FABRIK_REPO_INITIALIZED, handleRepoInitialized);
    onCleanup(() => {
      window.removeEventListener(FABRIK_REPO_INITIALIZED, handleRepoInitialized);
    });
  });

  const handleCreate = async (input: CreateMemoryInput): Promise<void> => {
    if (repo() === '') {
      toast.error('No repo selected');
      return;
    }
    const res = await api.saveMemory(repo(), input);
    if (res.isOk()) {
      toast.success('Observation saved');
      bumpList();
    } else {
      toast.error('Save failed: '.concat(res.error.message));
      throw new Error(res.error.message);
    }
  };

  const handleUpdate = async (id: string, input: UpdateMemoryInput): Promise<void> => {
    if (repo() === '') {
      toast.error('No repo selected');
      return;
    }
    const res = await api.updateMemory(repo(), id, input);
    if (res.isOk()) {
      toast.success('Observation updated');
      setEditing(null);
      setDetail(res.value);
      bumpList();
    } else {
      toast.error('Update failed: '.concat(res.error.message));
      throw new Error(res.error.message);
    }
  };

  const handleDelete = async (id: string): Promise<void> => {
    const targetRepo = repo();
    if (targetRepo === '') {
      return;
    }
    const snapshot =
      detail()?.id === id ? detail() : (loadedObservations().find((o) => o.id === id) ?? null);
    setWriteBusy(true);
    setWriteError(null);
    const res = await api.deleteMemory(targetRepo, id);
    setWriteBusy(false);
    if (res.isOk()) {
      setDeleteConfirm(null);
      if (selectedId() === id) {
        closeDetail();
      }
      bumpList();
      const restore = snapshot;
      toast.success('Deleted observation '.concat(id), {
        action: {
          label: 'Undo',
          onClick: () => {
            if (restore === null) {
              return;
            }
            void api
              .saveMemory(targetRepo, {
                title: restore.title,
                body: restore.body,
                kind: toKindInput(restore.kind),
                topic_key: restore.topic_key ?? '',
                symbol_id: restore.symbol_id ?? '',
              })
              .then((saved) => {
                if (saved.isOk()) {
                  toast.success('Observation restored');
                  bumpList();
                } else {
                  toast.error('Restore failed: '.concat(saved.error.message));
                }
              });
          },
        },
      });
    } else {
      setWriteError(res.error.message);
      toast.error('Delete failed: '.concat(res.error.message));
    }
  };

  const timelineFallback = (): readonly Observation[] => {
    const sel = selectedId();
    return loadedObservations()
      .filter((o) => o.id !== sel)
      .slice(0, 5);
  };

  return {
    searchQuery: () => state.searchQuery,
    setSearchQuery: actions.setSearchQuery,
    memFilterProject: () => state.memFilterProject,
    setMemFilterProject: actions.setMemFilterProject,
    debouncedQuery,
    kindFilter,
    setKindFilter,
    listRevision,
    scrollRoot,
    setScrollRoot,
    totalCount,
    sessionCount,
    kindCounts,
    loadedCount,
    listSearching,
    selectedId,
    detail,
    detailLoading,
    timeline,
    timelineGap,
    stats,
    check,
    diagnosticsOpen,
    diagnosticsLoading,
    deleteConfirm,
    setDeleteConfirm,
    writeBusy,
    writeError,
    editing,
    setEditing,
    repo,
    projectLabel,
    isFabrikRepo,
    projectScope,
    kindScope,
    searchActive,
    clearSearch: () => actions.setSearchQuery(''),
    selectObservation,
    toggleDiagnostics,
    closeDetail,
    handleCreate,
    handleUpdate,
    handleDelete,
    timelineFallback,
    handlePageMeta: (meta) => {
      setTotalCount(meta.total);
      setSessionCount(meta.sessionCount);
      setKindCounts(meta.kinds);
    },
    handleListState: (listState) => {
      setLoadedCount(listState.loadedCount);
      setListSearching(listState.searching);
      setLoadedObservations(listState.observations);
    },
  };
}
