import { Events } from '@wailsio/runtime';
import { createEffect, createMemo, createSignal, onCleanup } from 'solid-js';
import { toast } from 'solid-sonner';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  createDecisionMachine,
  errorMessageOf,
  invokeTask,
  type MachineSnapshot,
} from '../../../lib/decision-machine';
import type { SelectFieldOption } from '../../../components/ui/select';
import { useAppContext } from '../../../context/app-context';
import { api } from '../../../lib/api';
import { FABRIK_ISSUES_CHANGED } from '../../../lib/issue-events';
import { fabrikKeys, fetchFeatureGantt } from '../../../lib/queries';
import { queryClient } from '../../../lib/query-client';
import { readPreferredBuildModel } from '../../../lib/use-acp-model-selection';
import {
  CANVAS_EVENT_QUEUE_STREAM,
  CANVAS_EVENT_QUEUE_UPDATED,
  type FeatureGanttSnapshot,
} from '../../../types/canvas';
import type { LiveTokenMap } from '../graph-build-links';
import type { GanttSelection } from './gantt-inspector';
import {
  buildGanttLanes,
  computeGanttStats,
  computeTimeWindow,
  formatTimeShort,
  parseIsoMs,
  parseQueueEventPayload,
  type GanttGroupMode,
  type GanttStats,
  type GanttZoomPreset,
} from './gantt-model';

export interface UseFeatureGanttOptions {
  readonly boardId: () => string;
  readonly rootThoughtId: () => string;
  readonly repoPath: () => string | undefined;
}

type GanttLoadState = 'idle' | 'loading' | 'ready';

interface GanttLoadContext {
  readonly boardId: string;
  readonly rootId: string;
  readonly snapshot: FeatureGanttSnapshot | null;
  readonly loading: boolean;
  readonly error: string | null;
}

type GanttLoadEvent =
  | {
      readonly type: 'LOAD';
      readonly boardId: string;
      readonly rootId: string;
      readonly silent: boolean;
    }
  | { readonly type: 'CLEAR' }
  | { readonly type: '$OK'; readonly data: FeatureGanttSnapshot }
  | { readonly type: '$ERR'; readonly error: string };

function createGanttLoadMachine() {
  const loadRule = {
    target: 'loading' as const,
    reenter: true,
    reduce: (
      snap: MachineSnapshot<GanttLoadState, GanttLoadContext>,
      ev: Extract<GanttLoadEvent, { readonly type: 'LOAD' }>,
    ) => ({
      context: {
        ...snap.context,
        boardId: ev.boardId,
        rootId: ev.rootId,
        loading: ev.silent ? snap.context.loading : true,
        error: null,
      },
      effects: [
        invokeTask<GanttLoadContext, GanttLoadEvent, FeatureGanttSnapshot>({
          id: 'feature-gantt:load',
          cancelPrevious: true,
          run: async (ctx) => {
            await queryClient.invalidateQueries({
              queryKey: fabrikKeys.canvas.gantt(ctx.boardId, ctx.rootId),
            });
            return fetchFeatureGantt(ctx.boardId, ctx.rootId, { fresh: true });
          },
          onOk: (data) => ({ type: '$OK', data }),
          onErr: (err) => ({ type: '$ERR', error: errorMessageOf(err) }),
        }),
      ],
    }),
  };

  return createDecisionMachine<GanttLoadState, GanttLoadContext, GanttLoadEvent>({
    id: 'feature-gantt',
    initial: 'idle',
    initialContext: () => ({
      boardId: '',
      rootId: '',
      snapshot: null,
      loading: true,
      error: null,
    }),
    states: {
      idle: { on: { LOAD: loadRule } },
      loading: {
        on: {
          LOAD: loadRule,
          $OK: {
            target: 'ready',
            reduce: (
              snap: MachineSnapshot<GanttLoadState, GanttLoadContext>,
              ev: Extract<GanttLoadEvent, { readonly type: '$OK' }>,
            ) => ({
              context: { ...snap.context, snapshot: ev.data, loading: false, error: null },
            }),
          },
          $ERR: {
            target: 'ready',
            reduce: (
              snap: MachineSnapshot<GanttLoadState, GanttLoadContext>,
              ev: Extract<GanttLoadEvent, { readonly type: '$ERR' }>,
            ) => ({
              context: { ...snap.context, loading: false, error: ev.error },
            }),
          },
        },
      },
      ready: { on: { LOAD: loadRule } },
    },
    onAny: {
      CLEAR: {
        target: 'idle',
        reenter: true,
        reduce: () => ({
          context: { boardId: '', rootId: '', snapshot: null, loading: false, error: null },
        }),
      },
    },
  });
}

export function useFeatureGantt(opts: UseFeatureGanttOptions) {
  const [appState, appActions] = useAppContext();
  const loadMachine = createGanttLoadMachine();
  const snapshot = (): FeatureGanttSnapshot | null => loadMachine.context().snapshot;
  const loading = (): boolean => loadMachine.context().loading;
  const error = (): string | null => loadMachine.context().error;
  const [busy, setBusy] = createSignal(false);
  const [groupMode, setGroupMode] = createSignal<GanttGroupMode>('task');
  const [zoomPreset, setZoomPreset] = createSignal<GanttZoomPreset>('fit');
  const [zoomFactor, setZoomFactor] = createSignal(1);
  const [showMilestones, setShowMilestones] = createSignal(true);
  const [showPlanned, setShowPlanned] = createSignal(true);
  const [showArchived, setShowArchived] = createSignal(true);
  const [selection, setSelection] = createSignal<GanttSelection | null>(null);
  const [diffJob, setDiffJob] = createSignal<CanvasQueueJob | null>(null);
  const [liveTokens, setLiveTokens] = createSignal<LiveTokenMap>({});
  const [livePhases, setLivePhases] = createSignal<Readonly<Record<string, string>>>({});
  const [nowMs, setNowMs] = createSignal(Date.now());
  const [scrollNowTrigger, setScrollNowTrigger] = createSignal(0);

  const loadSnapshot = async (bid: string, rootId: string, silent = false): Promise<void> => {
    const cleanBoard = bid.trim();
    if (cleanBoard === '') {
      loadMachine.send({ type: 'CLEAR' });
      return;
    }
    loadMachine.send({ type: 'LOAD', boardId: cleanBoard, rootId, silent });
    await loadMachine.tryWaitFor((s) => s.status !== 'loading');
  };

  createEffect(() => {
    const bid = opts.boardId();
    const rid = opts.rootThoughtId();
    setSelection(null);
    void loadSnapshot(bid, rid, false);
  });

  createEffect(() => {
    const snap = snapshot();
    const needsTick = snap !== null && (snap.bars ?? []).some((b) => b.is_live || b.is_projected);
    if (!needsTick) {
      return;
    }
    setNowMs(Date.now());
    const timer = window.setInterval(() => setNowMs(Date.now()), 1000);
    onCleanup(() => window.clearInterval(timer));
  });

  const recordLiveTokens = (jobId: string, tokensIn: number, tokensOut: number): void => {
    if (jobId === '' || (tokensIn <= 0 && tokensOut <= 0)) {
      return;
    }
    setLiveTokens((prev) => ({
      ...prev,
      [jobId]: {
        in: Math.max(prev[jobId]?.in ?? 0, tokensIn),
        out: Math.max(prev[jobId]?.out ?? 0, tokensOut),
      },
    }));
  };

  const handleEsc = (event: KeyboardEvent): void => {
    if (appState.screen !== 'graph') {
      return;
    }
    if (event.key === 'Escape' && selection() !== null) {
      setSelection(null);
    }
  };

  createEffect(() => {
    const bid = opts.boardId();
    const rid = opts.rootThoughtId();
    const refreshSilent = (): void => {
      void loadSnapshot(bid, rid, true);
    };
    window.addEventListener('fabrik:graph-changed', refreshSilent);
    window.addEventListener(FABRIK_ISSUES_CHANGED, refreshSilent);
    window.addEventListener('keydown', handleEsc);

    let offUpdated: (() => void) | undefined;
    let offStream: (() => void) | undefined;
    try {
      offUpdated = Events.On(CANVAS_EVENT_QUEUE_UPDATED, (payload: { readonly data?: unknown }) => {
        const parsed = parseQueueEventPayload(payload.data);
        if (parsed === null || (parsed.boardId !== '' && parsed.boardId !== bid)) {
          return;
        }
        recordLiveTokens(parsed.jobId, parsed.tokensIn, parsed.tokensOut);
        refreshSilent();
      });
      offStream = Events.On(CANVAS_EVENT_QUEUE_STREAM, (payload: { readonly data?: unknown }) => {
        const parsed = parseQueueEventPayload(payload.data);
        if (parsed === null || parsed.jobId === '') {
          return;
        }
        if (parsed.boardId !== '' && parsed.boardId !== bid) {
          return;
        }
        recordLiveTokens(parsed.jobId, parsed.tokensIn, parsed.tokensOut);
        if (parsed.phase !== '') {
          const p = parsed.phase;
          const jid = parsed.jobId;
          setLivePhases((prev) => ({ ...prev, [jid]: p }));
        }
      });
    } catch {
      /* non-Wails dev mode */
    }

    onCleanup(() => {
      offUpdated?.();
      offStream?.();
      window.removeEventListener('fabrik:graph-changed', refreshSilent);
      window.removeEventListener(FABRIK_ISSUES_CHANGED, refreshSilent);
      window.removeEventListener('keydown', handleEsc);
    });
  });

  const lanes = createMemo(() => {
    const snap = snapshot();
    if (snap === null) {
      return [];
    }
    return buildGanttLanes(snap, groupMode(), {
      showMilestones: showMilestones(),
      showPlanned: showPlanned(),
      showArchived: showArchived(),
    });
  });

  const visibleBars = createMemo(() => lanes().flatMap((l) => l.bars));
  const visibleMilestones = createMemo(() => lanes().flatMap((l) => l.milestones));

  const timeWindow = createMemo(() =>
    computeTimeWindow({
      bars: visibleBars(),
      milestones: visibleMilestones(),
      nowMs: nowMs(),
      preset: zoomPreset(),
      zoomFactor: zoomFactor(),
    }),
  );

  const rootOptions = createMemo((): readonly SelectFieldOption[] =>
    (snapshot()?.available_roots ?? []).map((r) => ({
      value: r.id,
      label: `${r.title}${r.archived_at ? ' (archived)' : ''}`,
    })),
  );

  const stats = createMemo((): GanttStats =>
    computeGanttStats({
      bars: snapshot()?.bars ?? [],
      runCount: (snapshot()?.runs ?? []).filter((r) => r.run_id !== 'planned').length,
      nowMs: nowMs(),
      liveTokens: liveTokens(),
    }),
  );

  const selectedId = createMemo(() => {
    const sel = selection();
    if (sel === null) {
      return null;
    }
    return sel.type === 'bar' ? sel.bar.id : sel.milestone.id;
  });

  const handleBuildSubtree = (thoughtId: string): void => {
    const bid = opts.boardId().trim();
    if (bid === '' || busy()) {
      return;
    }
    const pref = readPreferredBuildModel();
    setBusy(true);
    void api
      .canvasSchedulerEnqueueSubtreeBuild(bid, {
        repo_path: opts.repoPath() ?? '',
        thought_id: thoughtId,
        provider: pref.provider !== '' ? pref.provider : 'opencode',
        model: pref.model,
      })
      .then((res) => {
        setBusy(false);
        if (res.isOk()) {
          toast.success(`Build batch enqueued (${(res.value.jobs ?? []).length} steps)`);
          void api.canvasSchedulerStartBoard(bid);
          void loadSnapshot(bid, opts.rootThoughtId(), true);
        } else {
          toast.error(`Enqueue failed: ${res.error.message}`);
        }
      });
  };

  const handleRetryRun = (runId: string): void => {
    const bid = opts.boardId().trim();
    if (bid === '' || busy()) {
      return;
    }
    setBusy(true);
    void api.canvasSchedulerRetryRun(bid, runId).then((res) => {
      setBusy(false);
      if (res.isOk()) {
        toast.success('Failed run re-queued');
        void api.canvasSchedulerResumeBoard(bid).then(() => api.canvasSchedulerStartBoard(bid));
        void loadSnapshot(bid, opts.rootThoughtId(), true);
      } else {
        toast.error(`Retry failed: ${res.error.message}`);
      }
    });
  };

  const handleCancelJob = (jobId: string): void => {
    if (busy()) {
      return;
    }
    setBusy(true);
    void api.canvasSchedulerCancelJob(jobId).then((res) => {
      setBusy(false);
      if (res.isOk()) {
        toast.success('Job cancelled');
        void loadSnapshot(opts.boardId(), opts.rootThoughtId(), true);
      } else {
        toast.error(`Cancel failed: ${res.error.message}`);
      }
    });
  };

  const handleInspectDiff = (jobId: string): void => {
    void api.canvasGetQueueJob(jobId).then((res) => {
      if (res.isOk()) {
        setDiffJob(res.value);
      } else {
        toast.error(`Load diff failed: ${res.error.message}`);
      }
    });
  };

  const activeRootId = (): string => snapshot()?.root_thought.id || opts.rootThoughtId();

  const latestFailedRunId = createMemo((): string | null => {
    const snap = snapshot();
    const runs = snap?.runs ?? [];
    const bars = snap?.bars ?? [];
    for (let i = runs.length - 1; i >= 0; i--) {
      const r = runs[i];
      if (
        r !== undefined &&
        r.run_id !== 'planned' &&
        r.run_id !== 'adhoc' &&
        r.status === 'failed'
      ) {
        const failedBars = bars.filter(
          (b) =>
            b.run_id === r.run_id &&
            (b.status === 'failed' || b.status === 'cancelled' || b.status === 'blocked_instant'),
        );
        const superseded =
          failedBars.length > 0 &&
          failedBars.every((fb) =>
            bars.some(
              (other) =>
                other.id !== fb.id &&
                other.run_id !== 'planned' &&
                other.lane_id === fb.lane_id &&
                other.kind === fb.kind &&
                (other.status === 'queued' ||
                  other.status === 'running' ||
                  other.status === 'done') &&
                other.start_at >= fb.start_at,
            ),
          );
        if (!superseded) {
          return r.run_id;
        }
      }
    }
    return null;
  });

  const projectedFinishLabel = createMemo(() => {
    const iso = snapshot()?.projected_finish_at ?? '';
    const ms = parseIsoMs(iso);
    return ms !== null ? formatTimeShort(ms, true) : '—';
  });

  return {
    appActions,
    snapshot,
    loading,
    error,
    busy,
    groupMode,
    setGroupMode,
    zoomPreset,
    setZoomPreset,
    zoomFactor,
    setZoomFactor,
    showMilestones,
    setShowMilestones,
    showPlanned,
    setShowPlanned,
    showArchived,
    setShowArchived,
    selection,
    setSelection,
    diffJob,
    setDiffJob,
    liveTokens,
    livePhases,
    nowMs,
    scrollNowTrigger,
    setScrollNowTrigger,
    loadSnapshot,
    lanes,
    timeWindow,
    rootOptions,
    stats,
    selectedId,
    activeRootId,
    latestFailedRunId,
    projectedFinishLabel,
    handleBuildSubtree,
    handleRetryRun,
    handleCancelJob,
    handleInspectDiff,
  };
}
