import { createEffect, createMemo, createSignal, on, onCleanup, onMount, untrack } from 'solid-js';
import { toast } from 'solid-sonner';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import type { SelectFieldOption } from '../../components/ui/select';
import { useAppContext } from '../../context/app-context';
import { ensureProjectBoardForRepo } from '../../lib/canvas-project';
import { createBuildOrchestrationSelection } from '../../lib/build-orchestration';
import { createAsyncDecisionPreset } from '../../lib/decision-machine';
import { repoPathKey } from '../../lib/repo';
import { createACPModelSelection } from '../../lib/use-acp-model-selection';
import { useQueueStore } from '../../stores/queue-store';
import { fetchQueueJobs } from '../../lib/queries';
import { useWorkbenchStore } from '../../stores/workbench-prefs';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  computeQueueProgress,
  formatElapsedFromStart,
  logToStreamEvents,
  resolveQueueJobTitle,
} from './queue-progress';
import type { EnqueueKind } from './tracker-controls-bar';
import {
  groupSequentialRuns,
  matchesStatusFilter,
  resolveJobDependencyState,
  type TrackerStatusFilter,
} from './tracker-model';
import { createTrackerActions } from './use-tracker-actions';

export interface TrackerControllerInput {
  readonly boardId?: string;
  readonly repoPath?: string;
}

export function createTrackerController(local: TrackerControllerInput) {
  const [state, actions] = useAppContext();
  const queueStore = useQueueStore();
  const workbenchStore = useWorkbenchStore();
  const modelSelection = createACPModelSelection();
  const orchestration = createBuildOrchestrationSelection();

  const jobs = queueStore.state.jobs;
  const loading = queueStore.state.loading;
  const paused = queueStore.state.paused;
  const liveStreams = queueStore.state.liveStreams;
  const livePhases = queueStore.state.livePhases;
  const liveDiffs = queueStore.state.liveDiffs;
  const liveTokens = queueStore.state.liveTokens;
  const sequential = queueStore.state.sequential;
  const parallel = queueStore.state.parallel;
  const runningJobs = queueStore.state.runningJobs;
  const runningParallel = queueStore.state.runningParallel;
  const activeJob = queueStore.state.activeJob;

  const [busy, setBusy] = createSignal(false);
  const [autoBoardId, setAutoBoardId] = createSignal<string | null>(null);
  const [selectedId, setSelectedId] = createSignal<string | null>(null);
  const [enqueueKind, setEnqueueKind] = createSignal<EnqueueKind>('build');
  const [dependsOnId, setDependsOnId] = createSignal<string>('');
  const [worktreeMode, setWorktreeMode] = createSignal(false);
  const [statusFilter, setStatusFilter] = createSignal<TrackerStatusFilter>('all');
  const [nowMs, setNowMs] = createSignal(Date.now());
  let lastResolvedBoardId: string | null = null;
  let lastQueueLoadedBoardId: string | null = null;

  const boardId = (): string | null => local.boardId ?? state.canvas.boardId ?? autoBoardId();
  const repo = (): string => local.repoPath ?? state.currentRepo ?? '';

  const jobsById = createMemo(
    () => new Map<string, CanvasQueueJob>(jobs().map((job) => [job.id, job] as const)),
  );
  const groupedSequential = createMemo(() => groupSequentialRuns(jobs(), statusFilter()));
  const filteredParallel = createMemo(() =>
    parallel().filter((job) => matchesStatusFilter(job, statusFilter())),
  );
  const allFinished = createMemo(() =>
    jobs().filter((job) => job.status !== 'running' && job.status !== 'queued'),
  );
  const totalQueuedCount = createMemo(() => jobs().filter((job) => job.status === 'queued').length);
  const queueSummary = createMemo(() => computeQueueProgress(sequential()));

  const selectedJob = createMemo(() => {
    const found = jobs().find((job) => job.id === selectedId());
    if (found !== undefined) return found;
    return activeJob() ?? jobs()[0] ?? null;
  });

  const selectedDepState = createMemo(() => {
    const job = selectedJob();
    return job === null ? null : resolveJobDependencyState(job, jobsById());
  });

  const dependsOnOptions = createMemo((): readonly SelectFieldOption[] => {
    const opts: SelectFieldOption[] = [{ value: '', label: 'No blocker' }];
    for (const j of sequential()) {
      if (j.status === 'queued' || j.status === 'running') {
        opts.push({ value: j.id, label: `After: ${resolveQueueJobTitle(j)}` });
      }
    }
    return opts;
  });

  const liveTotalTokens = (
    job: Pick<CanvasQueueJob, 'id' | 'tokens_in' | 'tokens_out'>,
  ): number => {
    const live = liveTokens()[job.id];
    return Math.max(job.tokens_in, live?.in ?? 0) + Math.max(job.tokens_out, live?.out ?? 0);
  };

  const totalQueueTokens = createMemo(() =>
    jobs().reduce((sum, job) => sum + liveTotalTokens(job), 0),
  );
  const selectedTokens = createMemo(() => {
    const job = selectedJob();
    return job === null ? 0 : liveTotalTokens(job);
  });

  const streamEvents = createMemo((): readonly AgentStreamEvent[] => {
    // Hidden screen: background queue chunks would otherwise re-run log parsing per chunk.
    if (state.screen !== 'tracker') return [];
    const job = selectedJob();
    if (job === null) return [];
    const live = liveStreams()[job.id];
    return live !== undefined && live.length > 0 ? live : logToStreamEvents(job);
  });

  const activeDiffText = createMemo((): string => {
    if (state.screen !== 'tracker') return '';
    const job = selectedJob();
    if (job === null) return '';
    const streamed = liveDiffs()[job.id];
    return streamed !== undefined && streamed !== '' ? streamed : job.diff_text;
  });

  createEffect(() => {
    if (state.screen !== 'tracker') {
      workbenchStore.setLiveJobContext(null);
      return;
    }
    const job = selectedJob();
    if (job === null) {
      workbenchStore.setLiveJobContext(null);
      return;
    }
    workbenchStore.setLiveJobContext({
      repoPath: repo(),
      jobId: job.id,
      jobTitle: resolveQueueJobTitle(job),
      jobStatus: job.status,
      jobDiff: activeDiffText(),
    });
  });

  onCleanup(() => {
    workbenchStore.setLiveJobContext(null);
  });

  const showPreRunPreview = createMemo((): boolean => {
    const job = selectedJob();
    if (job === null || job.status !== 'queued') return false;
    const live = liveStreams()[job.id];
    return (live === undefined || live.length === 0) && job.log_text.trim() === '';
  });

  // While Tracker is hidden the elapsed labels are not visible, so the 1s clock stops and
  // refreshes once on return.
  createEffect(() => {
    if (state.screen !== 'tracker') return;
    if (runningJobs().length === 0) return;
    setNowMs(Date.now());
    const timer = window.setInterval(() => {
      setNowMs(Date.now());
    }, 1000);
    onCleanup(() => {
      window.clearInterval(timer);
    });
  });

  const refresh = async (): Promise<void> => {
    const bid = boardId();
    if (bid === null || bid === '') return;
    try {
      await queueStore.actions.refresh(bid, untrack(repo));
    } catch (err) {
      toast.error(`Queue load failed: ${String(err)}`);
    }
  };

  const ensureBoardQueueLoaded = async (bid: string): Promise<void> => {
    if (bid === '') return;
    const sameBoard = queueStore.state.boardId() === bid;
    if (sameBoard && queueStore.state.jobs().length > 0) {
      // Reuse already-hydrated shell jobs; refresh only if TanStack Query cache is stale.
      void fetchQueueJobs(bid).catch(() => undefined);
      return;
    }
    await refresh();
  };

  const boardResolveMachine = createAsyncDecisionPreset<
    string,
    { readonly repo: string; readonly boardId: string | null }
  >({
    id: 'tracker:resolve-board',
    run: async (targetRepo) => {
      const resolved = await ensureProjectBoardForRepo(targetRepo, null);
      return { repo: targetRepo, boardId: resolved?.boardId ?? null };
    },
    onTransition: (entry, snap) => {
      if (entry.eventType === '$OK') {
        const resolved = snap.context.data;
        if (resolved == null || repoPathKey(resolved.repo) !== repoPathKey(repo())) {
          return;
        }
        const bid = resolved.boardId;
        if (bid === null || bid === '') {
          setAutoBoardId(null);
          queueStore.actions.setBoardId(null);
          queueStore.actions.setJobs([]);
        } else {
          setAutoBoardId(bid);
          queueStore.actions.setBoardId(bid);
        }
      }
    },
  });

  const resolveBoard = async (): Promise<void> => {
    const explicit = local.boardId ?? state.canvas.boardId ?? null;
    if (explicit !== null && explicit !== '') {
      boardResolveMachine.send({ type: 'RESET' });
      queueStore.actions.setBoardId(explicit);
      return;
    }
    boardResolveMachine.send({ type: 'LOAD', input: repo(), force: true });
    await boardResolveMachine.tryWaitFor(
      (snap) => snap.status !== 'loading' && snap.status !== 'revalidating',
    );
  };

  onMount(() => {
    void resolveBoard();
  });

  let lastRepoKey: string | null = null;
  let repoSwitchPending = false;

  const applyRepoSwitch = (explicit: string): void => {
    setSelectedId(null);
    queueStore.actions.clearLiveForBoardSwitch();
    workbenchStore.setLiveJobContext(null);
    if (explicit === '') {
      setAutoBoardId(null);
      queueStore.actions.setBoardId(null);
      queueStore.actions.setJobs([]);
      void resolveBoard();
    }
  };

  // Hidden screen: a repo switch only marks the queue dirty; the flush runs on return so a
  // background repo change cannot clear the board the next visible Tracker will show.
  createEffect(() => {
    const currentRepo = repo();
    const explicit = (local.boardId ?? state.canvas.boardId ?? '').trim();
    const visible = state.screen === 'tracker';
    const nextRepoKey = repoPathKey(currentRepo);
    if (lastRepoKey !== null && nextRepoKey !== lastRepoKey) {
      lastRepoKey = nextRepoKey;
      if (visible) {
        applyRepoSwitch(explicit);
      } else {
        repoSwitchPending = true;
      }
      return;
    }
    lastRepoKey = nextRepoKey;
    if (visible && repoSwitchPending) {
      repoSwitchPending = false;
      applyRepoSwitch(explicit);
    }
  });

  const loadBoardQueueIfNeeded = (bid: string | null): void => {
    if (bid === null || bid === '' || lastQueueLoadedBoardId === bid) return;
    lastQueueLoadedBoardId = bid;
    void untrack(() => ensureBoardQueueLoaded(bid));
  };

  createEffect(
    on(boardId, (bid) => {
      const prev = lastResolvedBoardId;
      lastResolvedBoardId = bid;
      if (prev !== null && prev !== '' && bid !== prev) {
        setSelectedId(null);
        queueStore.actions.clearLiveForBoardSwitch();
        workbenchStore.setLiveJobContext(null);
        lastQueueLoadedBoardId = null;
      }
      if (bid !== null && bid !== '') {
        const sameBoard = untrack(() => queueStore.state.boardId()) === bid;
        if (!sameBoard) {
          queueStore.actions.setBoardId(bid);
        }
      } else {
        lastQueueLoadedBoardId = null;
      }
      // Hidden screen: the queue load stays deferred so a background board change costs nothing.
      if (state.screen === 'tracker') {
        loadBoardQueueIfNeeded(bid);
      }
    }),
  );

  // `on(...)` untracks its callback, so returning to Tracker needs its own listener to hydrate
  // the queue that was skipped while hidden.
  createEffect(() => {
    if (state.screen !== 'tracker') return;
    loadBoardQueueIfNeeded(boardId());
  });

  createEffect(() => {
    const jobId = state.navTarget.jobId;
    if (jobId !== null && jobId !== '') {
      setSelectedId(jobId);
    }
  });

  const activeElapsedLabel = (): string => {
    const active = runningJobs()[0];
    return active === undefined ? '' : formatElapsedFromStart(active.started_at, nowMs());
  };

  const activeHeaderPhase = (): string => {
    const active = runningJobs()[0];
    return active === undefined ? '' : (livePhases()[active.id] ?? 'running');
  };

  const trackerActions = createTrackerActions({
    boardId,
    repo,
    paused,
    selectedId,
    setSelectedId,
    setBusy,
    dependsOnId,
    setDependsOnId,
    worktreeMode,
    groupedSequential,
    jobsById,
    allFinished,
    selectedJob,
    streamEvents,
    queueStore,
    provider: modelSelection.provider,
    model: modelSelection.model,
    agent: orchestration.agent,
    allowedSubagents: orchestration.allowedSubagents,
    subagentModels: orchestration.subagentModels,
    allProvidersDisabled: modelSelection.allProvidersDisabled,
    refresh,
    navigateCanvas: actions.navigateCanvas,
    setScreen: actions.setScreen,
  });

  return {
    actions,
    workbenchStore,
    modelSelection,
    orchestration,
    boardId,
    jobs,
    loading,
    paused,
    busy,
    selectedId,
    setSelectedId,
    enqueueKind,
    setEnqueueKind,
    dependsOnId,
    setDependsOnId,
    worktreeMode,
    setWorktreeMode,
    statusFilter,
    setStatusFilter,
    nowMs,
    jobsById,
    sequential,
    groupedSequential,
    filteredParallel,
    allFinished,
    totalQueuedCount,
    runningJobs,
    runningParallel,
    activeJob,
    queueSummary,
    selectedJob,
    selectedDepState,
    dependsOnOptions,
    totalQueueTokens,
    selectedTokens,
    streamEvents,
    showPreRunPreview,
    livePhases,
    liveTokens,
    activeElapsedLabel,
    activeHeaderPhase,
    ...trackerActions,
  };
}
