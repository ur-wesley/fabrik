/**
 * Tracker queue store: live status of parallel + sequential agents.
 * Reactive SolidJS store, `Result`-typed API boundary, zero `any`.
 * Hardened with board-scoped event filtering, sequence-guarded refreshes,
 * coalesced event refreshes, and board-level pause/resume state.
 */

import { createRoot, createSignal } from 'solid-js';
import type { AgentStreamEvent } from '../components/agent-stream/agent-stream-console';
import { api } from '../lib/api';
import { fetchQueueJobs } from '../lib/queries';
import { createQueueRefreshMachine } from './queue-refresh-machine';
import type { CanvasQueueStreamEnvelope } from '../types/canvas';
import { isSequential } from '../types/queue';
import type {
  CanvasQueueJob,
  CanvasQueueJobInput,
  CanvasQueueUpdate,
} from '../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { appendQueueLivePatch, type QueueUpdatedPayload } from './queue-live-events';
import { bindQueueCanvasListeners } from './queue-store-listeners';
import type { QueueCanvasListenersOptions, QueueStore } from './queue-store-types';

export type {
  QueueCanvasListenersOptions,
  QueueStore,
  QueueStoreActions,
  QueueStoreState,
} from './queue-store-types';

export function createIsolatedQueueStore(deps?: {
  readonly loadJobs?: (boardID: string) => Promise<readonly CanvasQueueJob[]>;
  readonly loadBoardState?: (boardID: string) => Promise<{ readonly paused: boolean } | null>;
}): QueueStore {
  const [boardId, setBoardIdSignal] = createSignal<string | null>(null);
  const [paused, setPaused] = createSignal(false);
  const [jobs, setJobs] = createSignal<readonly CanvasQueueJob[]>([]);
  const [mutationError, setMutationError] = createSignal<string | null>(null);
  const [liveStreams, setLiveStreams] = createSignal<
    Readonly<Record<string, readonly AgentStreamEvent[]>>
  >({});
  const [livePhases, setLivePhases] = createSignal<Readonly<Record<string, string>>>({});
  const [liveDiffs, setLiveDiffs] = createSignal<Readonly<Record<string, string>>>({});
  const [liveTokens, setLiveTokens] = createSignal<
    Readonly<Record<string, { readonly in: number; readonly out: number }>>
  >({});

  const loadJobsFn = deps?.loadJobs ?? ((bid: string) => fetchQueueJobs(bid, { fresh: true }));
  const loadBoardStateFn =
    deps?.loadBoardState ??
    (async (bid: string) => {
      const res = await api.canvasSchedulerGetBoardState(bid);
      return res.isOk() ? { paused: res.value.paused } : null;
    });

  const refreshMachine = createQueueRefreshMachine({
    loadJobs: loadJobsFn,
    loadBoardState: loadBoardStateFn,
    applyResult: (nextJobs, boardState) => {
      setJobs(nextJobs);
      if (boardState !== null) {
        setPaused(boardState.paused);
      }
    },
    onClearMutationError: () => setMutationError(null),
  });

  const loading = (): boolean => refreshMachine.status() === 'loading';
  const error = (): string | null => mutationError() ?? refreshMachine.context().error;

  const setBoardId = (next: string | null): void => {
    const clean = next !== null && next.trim() !== '' ? next.trim() : null;
    if (clean !== boardId()) {
      refreshMachine.send({ type: 'CANCEL' });
      setBoardIdSignal(clean);
      setPaused(false);
    }
  };

  const runningJobs = (): readonly CanvasQueueJob[] => jobs().filter((j) => j.status === 'running');

  const runningSequential = (): readonly CanvasQueueJob[] =>
    runningJobs().filter((j) => isSequential(j));

  const runningParallel = (): readonly CanvasQueueJob[] =>
    runningJobs().filter((j) => !isSequential(j));

  const activeJob = (): CanvasQueueJob | null => {
    const list = jobs();
    return (
      list.find((j) => j.status === 'running' && isSequential(j)) ??
      list.find((j) => j.status === 'running') ??
      list.find((j) => j.status === 'queued') ??
      null
    );
  };

  const sequential = (): readonly CanvasQueueJob[] => jobs().filter((j) => isSequential(j));

  const parallel = (): readonly CanvasQueueJob[] => jobs().filter((j) => !isSequential(j));

  const patchJobTokens = (jobId: string, tokensIn: number, tokensOut: number): void => {
    setLiveTokens((prev) => ({
      ...prev,
      [jobId]: {
        in: Math.max(prev[jobId]?.in ?? 0, tokensIn),
        out: Math.max(prev[jobId]?.out ?? 0, tokensOut),
      },
    }));
    setJobs((prev) =>
      prev.map((j) =>
        j.id === jobId
          ? {
              ...j,
              tokens_in: Math.max(j.tokens_in, tokensIn),
              tokens_out: Math.max(j.tokens_out, tokensOut),
            }
          : j,
      ),
    );
  };

  const isBoardMatch = (
    eventBoardId: string | undefined,
    activeBoardId: string | null,
  ): boolean => {
    const target = (activeBoardId ?? boardId() ?? '').trim();
    if (target === '') {
      return false;
    }
    const incoming = (eventBoardId ?? '').trim();
    if (incoming === '') {
      return false;
    }
    return incoming === target;
  };

  const handleQueueUpdatedEvent = (
    data: QueueUpdatedPayload,
    activeBoardId: string | null,
  ): boolean => {
    if (!isBoardMatch(data.board_id, activeBoardId)) {
      return false;
    }
    if (data.event === 'board_state' && typeof data.paused === 'boolean') {
      setPaused(data.paused);
      return true;
    }
    if (
      typeof data.job_id === 'string' &&
      data.job_id !== '' &&
      ((data.tokens_in ?? 0) > 0 || (data.tokens_out ?? 0) > 0)
    ) {
      patchJobTokens(data.job_id, data.tokens_in ?? 0, data.tokens_out ?? 0);
    }
    if (data.event === 'diff' && typeof data.job_id === 'string' && data.job_id !== '') {
      const jid = data.job_id;
      const diff = data.message ?? '';
      setLiveDiffs((prev) => ({ ...prev, [jid]: diff }));
      return true;
    }
    if (data.event === 'running' && typeof data.job_id === 'string' && data.job_id !== '') {
      const jid = data.job_id;
      setLiveStreams((prev) => ({ ...prev, [jid]: [] }));
      setLivePhases((prev) => ({ ...prev, [jid]: 'starting' }));
    }
    if (
      (data.status === 'done' || data.status === 'failed' || data.status === 'cancelled') &&
      typeof data.job_id === 'string' &&
      data.job_id !== ''
    ) {
      const jid = data.job_id;
      setLivePhases((prev) => {
        const next = { ...prev };
        delete next[jid];
        return next;
      });
    }
    return true;
  };

  const handleQueueStreamEvent = (
    data: CanvasQueueStreamEnvelope,
    activeBoardId: string | null,
  ): boolean => {
    if (data.job_id === '' || data.event === undefined) {
      return false;
    }
    if (!isBoardMatch(data.board_id, activeBoardId)) {
      return false;
    }
    const jobId = data.job_id;
    const patch = data.event;
    if ((data.tokens_in ?? 0) > 0 || (data.tokens_out ?? 0) > 0) {
      patchJobTokens(jobId, data.tokens_in ?? 0, data.tokens_out ?? 0);
    }
    if ((data.phase ?? '') !== '') {
      const phase = data.phase ?? '';
      setLivePhases((prev) => ({ ...prev, [jobId]: phase }));
    }
    setLiveStreams((prev) => ({
      ...prev,
      [jobId]: appendQueueLivePatch(prev[jobId] ?? [], jobId, data.index, patch),
    }));
    return true;
  };

  const refresh = async (boardID: string): Promise<void> => {
    const clean = boardID.trim();
    if (clean === '') {
      refreshMachine.send({ type: 'CANCEL' });
      setBoardIdSignal(null);
      setPaused(false);
      setJobs([]);
      return;
    }
    if (boardId() !== clean) {
      setBoardIdSignal(clean);
    }
    refreshMachine.send({ type: 'REFRESH', boardId: clean });
    await refreshMachine.tryWaitFor((snap) => snap.status !== 'loading');
  };

  const scheduleRefresh = (boardID: string): void => {
    const clean = boardID.trim();
    if (clean === '') {
      return;
    }
    refreshMachine.send({ type: 'SCHEDULE_REFRESH', boardId: clean });
  };

  const clearLiveForBoardSwitch = (): void => {
    refreshMachine.send({ type: 'CANCEL' });
    setLiveStreams({});
    setLivePhases({});
    setLiveDiffs({});
    setLiveTokens({});
    setPaused(false);
  };

  const enqueue = async (
    boardID: string,
    input: Partial<CanvasQueueJobInput>,
  ): Promise<boolean> => {
    const res = await api.canvasCreateQueueJob(boardID, input);
    if (res.isOk()) {
      setJobs((prev) => [...prev, res.value]);
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  const patch = async (id: string, update: Partial<CanvasQueueUpdate>): Promise<boolean> => {
    const res = await api.canvasUpdateQueueJob(id, update);
    if (res.isOk()) {
      const next = res.value;
      setJobs((prev) => prev.map((j) => (j.id === id ? next : j)));
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  const remove = async (id: string): Promise<boolean> => {
    const res = await api.canvasDeleteQueueJob(id);
    if (res.isOk()) {
      setJobs((prev) => prev.filter((j) => j.id !== id));
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  const reorder = async (boardID: string, orderedIDs: readonly string[]): Promise<boolean> => {
    const res = await api.canvasReorderQueueJobs(boardID, orderedIDs);
    if (res.isOk()) {
      setJobs(res.value);
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  const cancel = async (id: string): Promise<boolean> => {
    const res = await api.canvasSchedulerCancelJob(id);
    if (res.isOk()) {
      setJobs((prev) =>
        prev.map((j) =>
          j.id === id && (j.status === 'queued' || j.status === 'running')
            ? { ...j, status: 'cancelled', finished_at: new Date().toISOString() }
            : j,
        ),
      );
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  const pauseBoard = async (boardID: string, cancelActive = false): Promise<boolean> => {
    const res = await api.canvasSchedulerPauseBoard(boardID, cancelActive);
    if (res.isOk()) {
      setPaused(res.value.paused);
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  const resumeBoard = async (boardID: string): Promise<boolean> => {
    const res = await api.canvasSchedulerResumeBoard(boardID);
    if (res.isOk()) {
      setPaused(res.value.paused);
      return true;
    }
    setMutationError(res.error.message);
    return false;
  };

  const patchJobInList = (job: CanvasQueueJob): void => {
    setJobs((prev) => prev.map((j) => (j.id === job.id ? job : j)));
  };

  const mergeJobsOrder = (ordered: readonly CanvasQueueJob[]): void => {
    if (ordered.length === 0) {
      return;
    }
    const byId = new Map(ordered.map((job) => [job.id, job] as const));
    setJobs((prev) => prev.map((job) => byId.get(job.id) ?? job));
  };

  const removeJobLocal = (jobId: string): void => {
    setJobs((prev) => prev.filter((job) => job.id !== jobId));
  };

  return {
    state: {
      boardId,
      paused,
      jobs,
      loading,
      error,
      activeJob,
      runningJobs,
      runningSequential,
      runningParallel,
      sequential,
      parallel,
      liveStreams,
      livePhases,
      liveDiffs,
      liveTokens,
    },
    actions: {
      setBoardId,
      refresh,
      scheduleRefresh,
      clearLiveForBoardSwitch,
      enqueue,
      patch,
      remove,
      reorder,
      cancel,
      pauseBoard,
      resumeBoard,
      patchJobTokens,
      patchJobInList,
      setJobs,
      mergeJobsOrder,
      removeJobLocal,
      handleQueueUpdatedEvent,
      handleQueueStreamEvent,
    },
  };
}

export function mountQueueCanvasListeners(
  options: QueueCanvasListenersOptions,
): (() => void) | undefined {
  return bindQueueCanvasListeners(useQueueStore(), options);
}

let queueStoreSingleton: QueueStore | undefined;

export function useQueueStore(): QueueStore {
  if (queueStoreSingleton === undefined) {
    queueStoreSingleton = createRoot(() => createIsolatedQueueStore());
  }
  return queueStoreSingleton;
}

export function createQueueStore(): QueueStore {
  return useQueueStore();
}
