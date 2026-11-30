import { createEffect, createMemo, createSignal, onCleanup, onMount } from 'solid-js';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { trackSignals } from '../../lib/utils';
import { FABRIK_ISSUES_CHANGED } from '../../lib/issue-events';
import { FABRIK_REPO_INITIALIZED } from '../../lib/repo-events';
import { FABRIK_DROP_CHANGED, sharedTriageSuggestionsForBoard } from '../../stores/drop-store';
import {
  fetchCanvasOutcomes,
  fetchCanvasThoughts,
  fetchDropItems,
  fetchIssues,
  fetchQueueJobs,
  fetchReadyIssueIds,
} from '../../lib/queries';
import type { CanvasDecideClassifyOut } from '../../types/canvas';
import type {
  CanvasDropItem,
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

export function useNextController() {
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
  const [issues, setIssues] = createSignal<readonly Issue[]>([]);
  const [readyIds, setReadyIds] = createSignal<ReadonlySet<string>>(new Set<string>());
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

  const repo = (): string | null => state.currentRepo;
  let fetchAllSeq = 0;

  const fetchAll = async (): Promise<void> => {
    const token = ++fetchAllSeq;
    const current = repo();
    if (current === null || current === '') {
      setOutcomes([]);
      setDecisions([]);
      setJobs([]);
      setIssues([]);
      setReadyIds(new Set<string>());
      setDrops([]);
      setBoardCtx(null);
      setSelectedId(null);
      return;
    }
    setLoading(true);
    setLoadError(null);
    const ctx = await resolveBoardContext(state.canvas.boardId, current);
    if (token !== fetchAllSeq || repo() !== current) return;
    setBoardCtx(ctx);
    const boardId = ctx?.boardId ?? '';
    const projectId = ctx?.projectId ?? '';
    if (boardId !== '') {
      const [outList, thoughtList, jobList, dropList] = await Promise.all([
        fetchCanvasOutcomes(boardId),
        fetchCanvasThoughts(boardId),
        fetchQueueJobs(boardId),
        fetchDropItems(projectId),
      ]);
      const decisionThoughts = thoughtList.filter(
        (t) => t.kind === 'decision' && t.archived_at === '',
      );
      const decisionEntries = await Promise.all(
        decisionThoughts.map(async (thought): Promise<TriageDecisionEntry> => {
          const decRes = await api.canvasGetDecision(thought.id);
          return {
            thought,
            decision: decRes.isOk() ? decRes.value : null,
          };
        }),
      );
      if (token !== fetchAllSeq || repo() !== current) return;
      setOutcomes(outList);
      setDecisions(decisionEntries);
      setJobs(jobList);
      setDrops(dropList);
    } else {
      setOutcomes([]);
      setDecisions([]);
      setJobs([]);
      setDrops([]);
    }
    if (state.repoInitialized) {
      try {
        const [issueList, readyList] = await Promise.all([
          fetchIssues(current),
          fetchReadyIssueIds(current),
        ]);
        if (token !== fetchAllSeq || repo() !== current) return;
        setIssues(issueList);
        setReadyIds(new Set(readyList));
      } catch (err) {
        if (token !== fetchAllSeq || repo() !== current) return;
        setLoadError(err instanceof Error ? err.message : String(err));
      }
    } else {
      setIssues([]);
      setReadyIds(new Set<string>());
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
    onCleanup(() => {
      window.removeEventListener('fabrik:graph-changed', markDirtyOrRefresh);
      window.removeEventListener(FABRIK_ISSUES_CHANGED, markDirtyOrRefresh);
      window.removeEventListener(FABRIK_DROP_CHANGED, markDirtyOrRefresh);
      window.removeEventListener(FABRIK_REPO_INITIALIZED, markDirtyOrRefresh);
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
    dirty = false;
    setSelectedId(null);
    issueDetailMachine.send({ type: 'RESET' });
    setDismissedIds(new Set<string>());
    void fetchAll();
    trackSignals(current);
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
      jobs: jobs(),
      issues: issues(),
      readyIds: readyIds(),
      drops: drops(),
      dismissedIssueIds: dismissedIds(),
      dismissedDecisionIds: dismissedDecisionIds(),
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
    setDrops,
    setSelectedId,
    setTriaging,
    setPreviewBusy,
    setDismissedIds,
    setDismissedDecisionIds,
    setDecisionClassifications,
    fetchAll,
  });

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
    dismissedTotal: () => dismissedIds().size + dismissedDecisionIds().size,
    fetchAll,
    ...triageActions,
  };
}
