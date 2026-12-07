import { createEffect, createMemo, createSignal, onCleanup, onMount, untrack } from 'solid-js';
import { Events } from '@wailsio/runtime';
import { toast } from 'solid-sonner';
import type { NextAlert } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { api, snoozeUntilForPreset } from '../../lib/api';
import { useAppContext } from '../../context/app-context';
import { trackSignals } from '../../lib/utils';
import { FABRIK_ISSUES_CHANGED } from '../../lib/issue-events';
import { FABRIK_REPO_INITIALIZED } from '../../lib/repo-events';
import { FABRIK_DROP_CHANGED, sharedTriageSuggestionsForBoard } from '../../stores/drop-store';
import {
  fabrikKeys,
  fetchCanvasDecision,
  fetchCanvasOutcomes,
  fetchCanvasThoughts,
  fetchDropItems,
  fetchImproveItems,
  fetchIssues,
  fetchQueueJobs,
  fetchReadyIssueIds,
} from '../../lib/queries';
import { queryClient } from '../../lib/query-client';
import {
  CANVAS_EVENT_CHAT_BOARD_CHANGED,
  CANVAS_EVENT_QUEUE_UPDATED,
  type CanvasDecideClassifyOut,
} from '../../types/canvas';
import type {
  CanvasDropItem,
  CanvasImproveItem,
  CanvasOutcome,
  CanvasQueueJob,
  CanvasTriageSuggestion,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { Issue, IssueDetail } from '../../types/issue';
import { createNextIssueDetailMachine } from './next-machines';
import {
  buildTriageEntries,
  resolveBoardContext,
  triageRowId,
  type BoardContext,
  type TriageDecisionEntry,
  type TriageSelection,
} from './triage-model';
import { createNextTriageActions } from './use-next-triage-actions';

export interface NextControllerOptions {
  readonly projectId?: string;
  readonly boardId?: string;
  readonly repoPath?: string;
}

export function useNextController(opts?: NextControllerOptions) {
  const [state] = useAppContext();
  const [boardCtx, setBoardCtx] = createSignal<BoardContext | null>(null);
  const [outcomes, setOutcomes] = createSignal<readonly CanvasOutcome[]>([]);
  const [decisions, setDecisions] = createSignal<readonly TriageDecisionEntry[]>([]);
  const [decisionClassifications, setDecisionClassifications] = createSignal<
    Readonly<Record<string, CanvasDecideClassifyOut>>
  >({});
  const [dismissedDecisionIds, setDismissedDecisionIds] = createSignal<ReadonlySet<string>>(
    new Set<string>(),
  );
  const [jobs, setJobs] = createSignal<readonly CanvasQueueJob[]>([]);
  const [alerts, setAlerts] = createSignal<readonly NextAlert[]>([]);
  const [dismissedAlertKeys, setDismissedAlertKeys] = createSignal<ReadonlySet<string>>(
    new Set<string>(),
  );
  const [issues, setIssues] = createSignal<readonly Issue[]>([]);
  const [readyIds, setReadyIds] = createSignal<ReadonlySet<string>>(new Set<string>());
  const [improveItems, setImproveItems] = createSignal<readonly CanvasImproveItem[]>([]);
  const [drops, setDrops] = createSignal<readonly CanvasDropItem[]>([]);
  const [dismissedIds, setDismissedIds] = createSignal<ReadonlySet<string>>(new Set<string>());
  const [selectedId, setSelectedId] = createSignal<string | null>(null);
  const issueDetailMachine = createNextIssueDetailMachine();
  const issueDetail = (): IssueDetail | null => issueDetailMachine.context().data;
  const detailLoading = (): boolean =>
    issueDetailMachine.status() === 'loading' || issueDetailMachine.status() === 'revalidating';
  const [loading, setLoading] = createSignal(false);
  const [triaging, setTriaging] = createSignal(false);
  const [previewBusy, setPreviewBusy] = createSignal(false);
  const [loadError, setLoadError] = createSignal<string | null>(null);

  const repo = (): string | null => opts?.repoPath ?? state.currentRepo;
  let fetchAllSeq = 0;

  const seedFromCache = (currentRepo: string, boardId: string, projectId: string): boolean => {
    let seeded = false;
    if (state.repoInitialized) {
      const cachedIssues = queryClient.getQueryData<readonly Issue[]>(
        fabrikKeys.issues(currentRepo),
      );
      const cachedReady = queryClient.getQueryData<readonly string[]>(
        fabrikKeys.readyIssues(currentRepo),
      );
      if (cachedIssues !== undefined) {
        setIssues(cachedIssues);
        seeded = true;
      }
      if (cachedReady !== undefined) {
        setReadyIds(new Set(cachedReady));
      }
    }
    if (boardId !== '') {
      const cachedOutcomes = queryClient.getQueryData<readonly CanvasOutcome[]>(
        fabrikKeys.canvas.outcomes(boardId),
      );
      const cachedJobs = queryClient.getQueryData<readonly CanvasQueueJob[]>(
        fabrikKeys.canvas.queue(boardId),
      );
      const cachedImprove = queryClient.getQueryData<readonly CanvasImproveItem[]>(
        fabrikKeys.canvas.improve(boardId),
      );
      const cachedDrops =
        projectId !== ''
          ? queryClient.getQueryData<readonly CanvasDropItem[]>(fabrikKeys.canvas.drops(projectId))
          : undefined;
      if (cachedOutcomes !== undefined) {
        setOutcomes(cachedOutcomes);
        seeded = true;
      }
      if (cachedJobs !== undefined) {
        setJobs(cachedJobs);
        seeded = true;
      }
      if (cachedImprove !== undefined) {
        setImproveItems(cachedImprove);
      }
      if (cachedDrops !== undefined) {
        setDrops(cachedDrops);
        seeded = true;
      }
    }
    return seeded;
  };

  const fetchAll = async (): Promise<void> => {
    const token = ++fetchAllSeq;
    const current = repo();
    if (current === null || current === '') {
      setOutcomes([]);
      setDecisions([]);
      setJobs([]);
      setAlerts([]);
      setIssues([]);
      setReadyIds(new Set<string>());
      setImproveItems([]);
      setDrops([]);
      setBoardCtx(null);
      setSelectedId(null);
      return;
    }
    const explicitBoardId = (opts?.boardId ?? state.canvas.boardId ?? '').trim();
    const explicitProjectId = (opts?.projectId ?? '').trim();
    const hasSeeded = seedFromCache(current, explicitBoardId, explicitProjectId);
    setLoading(!hasSeeded);
    setLoadError(null);

    const issuesPromise = state.repoInitialized
      ? Promise.all([fetchIssues(current), fetchReadyIssueIds(current)])
          .then(([issueList, readyList]) => ({ ok: true as const, issueList, readyList }))
          .catch((err: unknown) => ({
            ok: false as const,
            message: err instanceof Error ? err.message : String(err),
          }))
      : Promise.resolve({
          ok: true as const,
          issueList: [] as readonly Issue[],
          readyList: [] as readonly string[],
        });

    const boardPromise =
      explicitBoardId !== '' && explicitProjectId !== ''
        ? Promise.resolve<BoardContext | null>({
            boardId: explicitBoardId,
            projectId: explicitProjectId,
          })
        : resolveBoardContext(explicitBoardId || state.canvas.boardId, current);

    const [ctx, issueOutcome] = await Promise.all([boardPromise, issuesPromise]);
    if (token !== fetchAllSeq || repo() !== current) return;

    const alertsRes = await api.listNextAlerts(current);
    if (token !== fetchAllSeq || repo() !== current) return;
    setAlerts(alertsRes.isOk() ? [...alertsRes.value] : []);

    if (issueOutcome.ok) {
      setIssues(issueOutcome.issueList);
      setReadyIds(new Set(issueOutcome.readyList));
    } else {
      setLoadError(issueOutcome.message);
    }

    setBoardCtx(ctx);
    const boardId = ctx?.boardId ?? '';
    const projectId = ctx?.projectId ?? '';
    if (boardId !== '') {
      const [outList, thoughtList, jobList, improveList, dropList] = await Promise.all([
        fetchCanvasOutcomes(boardId),
        fetchCanvasThoughts(boardId),
        fetchQueueJobs(boardId),
        fetchImproveItems(boardId).catch((): readonly CanvasImproveItem[] => []),
        fetchDropItems(projectId),
      ]);
      const decisionThoughts = thoughtList.filter(
        (t) => t.kind === 'decision' && t.archived_at === '',
      );
      const decisionEntries = await Promise.all(
        decisionThoughts.map(async (thought): Promise<TriageDecisionEntry> => {
          const decision = await fetchCanvasDecision(thought.id).catch(() => null);
          return {
            thought,
            decision,
          };
        }),
      );
      if (token !== fetchAllSeq || repo() !== current) return;
      setOutcomes(outList);
      setDecisions(decisionEntries);
      setJobs(jobList);
      setImproveItems(improveList);
      setDrops(dropList);
    } else {
      setOutcomes([]);
      setDecisions([]);
      setJobs([]);
      setImproveItems([]);
      setDrops([]);
    }
    if (token !== fetchAllSeq) return;
    setLoading(false);
  };

  let dirty = false;

  const markDirtyOrRefresh = (): void => {
    if (state.screen === 'next') {
      dirty = false;
      void fetchAll();
    } else {
      dirty = true;
    }
  };

  onMount(() => {
    window.addEventListener('fabrik:graph-changed', markDirtyOrRefresh);
    window.addEventListener(FABRIK_ISSUES_CHANGED, markDirtyOrRefresh);
    window.addEventListener(FABRIK_DROP_CHANGED, markDirtyOrRefresh);
    window.addEventListener(FABRIK_REPO_INITIALIZED, markDirtyOrRefresh);
    const offs: (() => void)[] = [];
    try {
      offs.push(
        Events.On(CANVAS_EVENT_QUEUE_UPDATED, markDirtyOrRefresh),
        Events.On(CANVAS_EVENT_CHAT_BOARD_CHANGED, markDirtyOrRefresh),
        Events.On('canvas-drop-updated', markDirtyOrRefresh),
        Events.On('canvas-improve-updated', markDirtyOrRefresh),
        Events.On('canvas-outcome-ready', markDirtyOrRefresh),
      );
    } catch {
      /* vite dev / test: no Wails event bus */
    }
    onCleanup(() => {
      window.removeEventListener('fabrik:graph-changed', markDirtyOrRefresh);
      window.removeEventListener(FABRIK_ISSUES_CHANGED, markDirtyOrRefresh);
      window.removeEventListener(FABRIK_DROP_CHANGED, markDirtyOrRefresh);
      window.removeEventListener(FABRIK_REPO_INITIALIZED, markDirtyOrRefresh);
      for (const off of offs) {
        off();
      }
    });
  });

  createEffect(() => {
    if (state.screen === 'next' && dirty) {
      dirty = false;
      void fetchAll();
    }
  });

  createEffect(() => {
    const current = state.currentRepo;
    setSelectedId(null);
    issueDetailMachine.send({ type: 'RESET' });
    setDismissedIds(new Set<string>());
    setDismissedAlertKeys(new Set<string>());
    trackSignals(current);
    if (untrack(() => state.screen) !== 'next') {
      dirty = true;
      return;
    }
    dirty = false;
    void fetchAll();
  });

  createEffect(() => {
    const outcomeId = state.navTarget.outcomeId;
    if (outcomeId !== null && outcomeId !== '') {
      setSelectedId(triageRowId('outcome', outcomeId));
    }
  });

  const rows = createMemo(() =>
    buildTriageEntries({
      outcomes: outcomes(),
      decisions: decisions(),
      alerts: alerts(),
      jobs: jobs(),
      issues: issues(),
      readyIds: readyIds(),
      improveItems: improveItems(),
      drops: drops(),
      dismissedIssueIds: dismissedIds(),
      dismissedDecisionIds: dismissedDecisionIds(),
      dismissedAlertKeys: dismissedAlertKeys(),
    }),
  );

  createEffect(() => {
    if (selectedId() === null) {
      const first = rows()[0];
      if (first !== undefined) {
        setSelectedId(first.id);
      }
    }
  });

  const selected = createMemo((): TriageSelection | null => {
    const id = selectedId();
    if (id === null) return null;
    return rows().find((row) => row.id === id)?.selection ?? null;
  });

  createEffect(() => {
    if (state.screen !== 'next') {
      return;
    }
    const sel = selected();
    if (sel?.kind !== 'issue') {
      issueDetailMachine.send({ type: 'RESET' });
      return;
    }
    const id = sel.issue.id;
    const current = repo();
    if (current === null || current === '') {
      issueDetailMachine.send({ type: 'RESET' });
      return;
    }
    issueDetailMachine.send({ type: 'LOAD', input: { repo: current, issueId: id } });
  });

  const suggestions = (): readonly CanvasTriageSuggestion[] =>
    sharedTriageSuggestionsForBoard(boardCtx()?.boardId ?? '');

  const selectedSuggestion = createMemo((): CanvasTriageSuggestion | null => {
    const sel = selected();
    if (sel?.kind !== 'drop') return null;
    return suggestions().find((s) => s.drop_item_id === sel.drop.id) ?? null;
  });

  const selectedDecisionClassification = createMemo((): CanvasDecideClassifyOut | null => {
    const sel = selected();
    if (sel?.kind !== 'decision') return null;
    return decisionClassifications()[sel.thought.id] ?? null;
  });

  const triageActions = createNextTriageActions({
    repo,
    boardCtx,
    outcomes,
    setOutcomes,
    jobs,
    setJobs,
    drops,
    setDrops,
    setImproveItems,
    setSelectedId,
    setTriaging,
    setPreviewBusy,
    setDismissedIds,
    setDismissedDecisionIds,
    setDecisionClassifications,
    fetchAll,
  });

  const refreshAlerts = async (): Promise<void> => {
    const current = repo();
    if (current === null || current === '') return;
    const res = await api.listNextAlerts(current);
    if (res.isOk()) setAlerts([...res.value]);
  };

  const unsnoozeAlert = async (key: string): Promise<void> => {
    const current = repo();
    if (current === null || current === '') return;
    setPreviewBusy(true);
    const res = await api.unsnoozeTriageItem(current, key);
    setPreviewBusy(false);
    if (res.isErr()) {
      toast.error('Unsnooze failed: '.concat(res.error.message));
      return;
    }
    await refreshAlerts();
  };

  const snoozeAlert = async (key: string, preset: string): Promise<void> => {
    const current = repo();
    if (current === null || current === '') {
      toast.error('Repo required to snooze.');
      return;
    }
    setPreviewBusy(true);
    const res = await api.snoozeTriageItem(current, key, snoozeUntilForPreset(preset));
    setPreviewBusy(false);
    if (res.isErr()) {
      toast.error('Snooze failed: '.concat(res.error.message));
      return;
    }
    setAlerts((prev) => prev.filter((alert) => alert.key !== key));
    setSelectedId(null);
    toast.success('Snoozed', {
      action: {
        label: 'Undo',
        onClick: () => void unsnoozeAlert(key),
      },
    });
  };

  const retryAlertRun = async (alert: NextAlert): Promise<void> => {
    if (alert.job_id.trim() === '') {
      toast.error('Alert has no run to retry.');
      return;
    }
    setPreviewBusy(true);
    const res = await api.retryIssueRun(alert.job_id, false);
    setPreviewBusy(false);
    if (res.isErr()) {
      toast.error('Retry failed: '.concat(res.error.message));
      return;
    }
    toast.success('Retry queued');
    await refreshAlerts();
  };

  const handleDismissSelection = (selection: TriageSelection): void => {
    if (selection.kind === 'alert') {
      setDismissedAlertKeys((prev) => new Set(prev).add(selection.alert.key));
      setSelectedId(null);
      toast.success('Alert hidden from inbox');
      return;
    }
    triageActions.handleDismiss(selection);
  };

  const handleResetAllDismissed = (): void => {
    setDismissedAlertKeys(new Set<string>());
    triageActions.handleResetDismissed();
  };

  return {
    screen: () => state.screen,
    repo,
    boardCtx,
    selectedId,
    setSelectedId,
    issueDetail,
    detailLoading,
    loading,
    triaging,
    previewBusy,
    loadError,
    rows,
    selected,
    selectedSuggestion,
    selectedDecisionClassification,
    total: () => rows().length,
    dismissedTotal: () =>
      dismissedIds().size + dismissedDecisionIds().size + dismissedAlertKeys().size,
    fetchAll,
    ...triageActions,
    handleDismiss: handleDismissSelection,
    handleResetDismissed: handleResetAllDismissed,
    snoozeAlert,
    unsnoozeAlert,
    retryAlertRun,
  };
}
