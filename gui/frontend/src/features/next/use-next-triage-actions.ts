import { type Accessor, type Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import { useAppContext } from '../../context/app-context';
import { api } from '../../lib/api';
import { writeClipboardText } from '../../lib/clipboard';
import { FABRIK_ISSUES_CHANGED } from '../../lib/issue-events';
import { invalidateImproveQueries } from '../../lib/queries';
import { removeSharedTriageSuggestion, setSharedTriageSuggestions } from '../../stores/drop-store';
import { readPreferredBuildModel } from '../../lib/use-acp-model-selection';
import type { CanvasDecideClassifyOut } from '../../types/canvas';
import type {
  CanvasDropItem,
  CanvasImproveInput,
  CanvasImproveItem,
  CanvasOutcome,
  CanvasQueueJob,
  CanvasTriageSuggestion,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import {
  restoreDropWithRollback,
  restoreOutcomeWithRollback,
  restoreQueueJobWithRollback,
} from './next-machines';
import type { BoardContext, TriageSelection } from './triage-model';

export interface NextTriageActionsDeps {
  readonly repo: Accessor<string | null>;
  readonly boardCtx: Accessor<BoardContext | null>;
  readonly outcomes: Accessor<readonly CanvasOutcome[]>;
  readonly setOutcomes: Setter<readonly CanvasOutcome[]>;
  readonly jobs: Accessor<readonly CanvasQueueJob[]>;
  readonly setJobs: Setter<readonly CanvasQueueJob[]>;
  readonly drops: Accessor<readonly CanvasDropItem[]>;
  readonly setDrops: Setter<readonly CanvasDropItem[]>;
  readonly setImproveItems: Setter<readonly CanvasImproveItem[]>;
  readonly setSelectedId: Setter<string | null>;
  readonly setTriaging: Setter<boolean>;
  readonly setPreviewBusy: Setter<boolean>;
  readonly setDismissedIds: Setter<ReadonlySet<string>>;
  readonly setDismissedDecisionIds: Setter<ReadonlySet<string>>;
  readonly setDecisionClassifications: Setter<Readonly<Record<string, CanvasDecideClassifyOut>>>;
  readonly fetchAll: () => Promise<void>;
}

function handleCopyLogs(job: CanvasQueueJob): void {
  void writeClipboardText(job.log_text)
    .then(() => {
      toast.success('Logs copied');
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}

function toImproveInput(item: CanvasImproveItem, status: string): CanvasImproveInput {
  return {
    RepoPath: item.repo_path,
    Category: item.category,
    Title: item.title,
    Rationale: item.rationale,
    FilePath: item.file_path,
    LineStart: item.line_start,
    LineEnd: item.line_end,
    CodeSnippet: item.code_snippet,
    Status: status,
    RootThoughtID: item.root_thought_id ?? '',
    IssueID: item.issue_id ?? '',
  };
}

export function createNextTriageActions(deps: NextTriageActionsDeps) {
  const [, actions] = useAppContext();

  const requireBoard = (): BoardContext | null => {
    const ctx = deps.boardCtx();
    if (ctx === null) {
      toast.error('No canvas board found — create a board first.');
    }
    return ctx;
  };

  const handleTriage = async (): Promise<void> => {
    const ctx = requireBoard();
    if (ctx === null) return;
    deps.setTriaging(true);
    const res = await api.canvasSchedulerTriage(ctx.boardId);
    deps.setTriaging(false);
    if (res.isOk()) {
      setSharedTriageSuggestions(ctx.boardId, res.value);
      toast.success(res.value.length.toString().concat(' triage suggestions'));
    } else {
      toast.error('AI triage failed: '.concat(res.error.message));
    }
  };

  const handleRollupOutcome = async (
    outcome: CanvasOutcome,
    persistMemory = true,
  ): Promise<void> => {
    const ctx = requireBoard();
    if (ctx === null) return;
    const thoughtId = outcome.thought_id ?? '';
    const targetId = outcome.target_thought_id ?? '';
    if (thoughtId === '' || targetId === '') {
      toast.error('Outcome has no roll-up target.');
      return;
    }
    deps.setPreviewBusy(true);
    const res = await api.canvasSchedulerRollup({
      boardID: ctx.boardId,
      discussThoughtID: thoughtId,
      targetThoughtID: targetId,
      summary: outcome.summary,
      sessionID: outcome.session_id ?? '',
      persistMemory,
      memoryTitle: persistMemory ? outcome.summary.trim().slice(0, 80) : '',
    });
    deps.setPreviewBusy(false);
    if (res.isOk()) {
      deps.setOutcomes((prev) => prev.filter((o) => o.id !== outcome.id));
      deps.setSelectedId(null);
      toast.success('Rolled up and continued');
    } else {
      toast.error('Roll-up failed: '.concat(res.error.message));
    }
  };

  const handleApplySuggestion = async (suggestion: CanvasTriageSuggestion): Promise<void> => {
    const ctx = requireBoard();
    if (ctx === null) return;
    deps.setPreviewBusy(true);
    const res = await api.canvasSchedulerApplyTriage(ctx.boardId, [suggestion]);
    deps.setPreviewBusy(false);
    if (res.isOk()) {
      deps.setDrops((prev) => prev.filter((d) => d.id !== suggestion.drop_item_id));
      removeSharedTriageSuggestion(suggestion.drop_item_id);
      deps.setSelectedId(null);
      toast.success('Sorted into graph');
      await deps.fetchAll();
    } else {
      toast.error('Sort failed: '.concat(res.error.message));
    }
  };

  const openIssueAsRoot = async (issueId: string): Promise<void> => {
    const ctx = requireBoard();
    const current = deps.repo();
    if (ctx === null || current === null || current === '') {
      toast.error('Repo + board required.');
      return;
    }
    deps.setPreviewBusy(true);
    const res = await api.canvasSchedulerOpenIssueAsRoot(ctx.boardId, current, issueId);
    deps.setPreviewBusy(false);
    if (res.isOk()) {
      toast.success(issueId.concat(' opened as root node'));
      actions.navigateCanvas({ sub: 'viewport', boardId: ctx.boardId, thoughtId: res.value.id });
      actions.setScreen('graph');
    } else {
      toast.error('Open as root failed: '.concat(res.error.message));
    }
  };

  const handleClaimIssue = async (issueId: string): Promise<void> => {
    const current = deps.repo();
    if (current === null || current === '') return;
    deps.setPreviewBusy(true);
    const res = await api.claimIssue(current, issueId);
    deps.setPreviewBusy(false);
    if (res.isOk()) {
      toast.success(issueId.concat(' claimed'));
      await deps.fetchAll();
    } else {
      toast.error('Claim failed: '.concat(res.error.message));
    }
  };

  const handleEnqueueIssue = async (issueId: string): Promise<void> => {
    const ctx = requireBoard();
    const current = deps.repo();
    if (ctx === null || current === null || current === '') {
      toast.error('Repo + board required.');
      return;
    }
    deps.setPreviewBusy(true);
    const pref = readPreferredBuildModel();
    const res = await api.canvasSchedulerEnqueue(ctx.boardId, {
      RepoPath: current,
      ThoughtID: '',
      IssueID: issueId,
      Title: '',
      Kind: 'build',
      Lane: 'sequential',
      Provider: pref.provider,
      Model: pref.model,
      Status: 'queued',
      Position: deps.jobs().length,
      RunID: '',
      DependsOnJobID: '',
      StepIndex: 0,
    });
    deps.setPreviewBusy(false);
    if (res.isOk()) {
      deps.setJobs((prev) => [...prev, res.value]);
      toast.success(issueId.concat(' enqueued'));
    } else {
      toast.error('Enqueue failed: '.concat(res.error.message));
    }
  };

  const restoreOutcome = async (ctx: BoardContext, snapshot: CanvasOutcome): Promise<void> => {
    await restoreOutcomeWithRollback({
      ctx,
      snapshot,
      getList: deps.outcomes,
      setList: deps.setOutcomes,
      onError: (msg) => toast.error('Undo failed: '.concat(msg)),
    });
  };

  const restoreDrop = async (snapshot: CanvasDropItem): Promise<void> => {
    await restoreDropWithRollback({
      snapshot,
      getList: deps.drops,
      setList: deps.setDrops,
      onError: (msg) => toast.error('Undo failed: '.concat(msg)),
    });
  };

  const restoreQueueJob = async (ctx: BoardContext, snapshot: CanvasQueueJob): Promise<void> => {
    await restoreQueueJobWithRollback({
      ctx,
      snapshot,
      getList: deps.jobs,
      setList: deps.setJobs,
      onError: (msg) => toast.error('Undo failed: '.concat(msg)),
    });
  };

  const handleClassifyDecision = async (thoughtId: string): Promise<void> => {
    deps.setPreviewBusy(true);
    const res = await api.canvasDecideClassifyWithModel(thoughtId, '');
    deps.setPreviewBusy(false);
    if (res.isErr()) {
      toast.error('Classification failed: '.concat(res.error.message));
      return;
    }
    deps.setDecisionClassifications((prev) => ({ ...prev, [thoughtId]: res.value }));
    const modelUsed = res.value.classification.signals?.model_used;
    const label = typeof modelUsed === 'string' && modelUsed !== '' ? modelUsed : 'local';
    toast.success(
      `Classified ${res.value.classification.reversibility} (${res.value.classification.confidence}%) via ${label}`,
    );
  };

  const handleOpenDecisionInGraph = (thoughtId: string): void => {
    const ctx = requireBoard();
    if (ctx === null) return;
    actions.navigateCanvas({ sub: 'viewport', boardId: ctx.boardId, thoughtId });
    actions.setScreen('graph');
  };

  const handleDismiss = (selection: TriageSelection): void => {
    if (selection.kind === 'alert') {
      toast.success('Alert hidden from inbox');
      return;
    }
    if (selection.kind === 'decision') {
      const id = selection.thought.id;
      deps.setDismissedDecisionIds((prev) => new Set(prev).add(id));
      deps.setSelectedId(null);
      toast.success('Decision hidden from inbox', {
        action: {
          label: 'Undo',
          onClick: () => {
            deps.setDismissedDecisionIds((prev) => {
              const next = new Set(prev);
              next.delete(id);
              return next;
            });
          },
        },
      });
      return;
    }
    if (selection.kind === 'issue') {
      const id = selection.issue.id;
      deps.setDismissedIds((prev) => new Set(prev).add(id));
      deps.setSelectedId(null);
      toast.success(id.concat(' removed from inbox'), {
        description: 'Hidden only — the Fabrik issue stays.',
        action: {
          label: 'Undo',
          onClick: () => {
            deps.setDismissedIds((prev) => {
              const next = new Set(prev);
              next.delete(id);
              return next;
            });
          },
        },
      });
      return;
    }
    const ctx = requireBoard();
    if (ctx === null) return;
    if (selection.kind === 'outcome') {
      const snapshot = selection.outcome;
      deps.setOutcomes((prev) => prev.filter((o) => o.id !== snapshot.id));
      deps.setSelectedId(null);
      void api.canvasDeleteOutcome(snapshot.id).then((res) => {
        if (res.isErr()) {
          deps.setOutcomes((prev) => [...prev, snapshot]);
          toast.error('Dismiss failed: '.concat(res.error.message));
          return;
        }
        toast.success('Outcome dismissed', {
          action: { label: 'Undo', onClick: () => void restoreOutcome(ctx, snapshot) },
        });
      });
      return;
    }
    if (selection.kind === 'queue') {
      const snapshot = selection.job;
      deps.setJobs((prev) => prev.filter((j) => j.id !== snapshot.id));
      deps.setSelectedId(null);
      void api.canvasDeleteQueueJob(snapshot.id).then((res) => {
        if (res.isErr()) {
          deps.setJobs((prev) => [...prev, snapshot]);
          toast.error('Dismiss failed: '.concat(res.error.message));
          return;
        }
        toast.success('Gate dismissed', {
          action: { label: 'Undo', onClick: () => void restoreQueueJob(ctx, snapshot) },
        });
      });
      return;
    }
    if (selection.kind === 'improve') {
      const snapshot = selection.item;
      deps.setImproveItems((prev) => prev.filter((item) => item.id !== snapshot.id));
      deps.setSelectedId(null);
      void api
        .canvasUpdateImproveItem(snapshot.id, toImproveInput(snapshot, 'dismissed'))
        .then((res) => {
          if (res.isErr()) {
            deps.setImproveItems((prev) => [...prev, snapshot]);
            toast.error('Dismiss failed: '.concat(res.error.message));
            return;
          }
          invalidateImproveQueries(ctx.boardId);
          toast.success('Improve suggestion dismissed', {
            action: {
              label: 'Undo',
              onClick: () => {
                void api
                  .canvasUpdateImproveItem(snapshot.id, toImproveInput(snapshot, 'open'))
                  .then((undoRes) => {
                    if (undoRes.isErr()) {
                      toast.error('Undo failed: '.concat(undoRes.error.message));
                      return;
                    }
                    deps.setImproveItems((prev) => [...prev, undoRes.value]);
                    invalidateImproveQueries(ctx.boardId);
                  });
              },
            },
          });
        });
      return;
    }
    const snapshot = selection.drop;
    deps.setDrops((prev) => prev.filter((d) => d.id !== snapshot.id));
    removeSharedTriageSuggestion(snapshot.id);
    deps.setSelectedId(null);
    void api.canvasDeleteDropItem(snapshot.id).then((res) => {
      if (res.isErr()) {
        deps.setDrops((prev) => [...prev, snapshot]);
        toast.error('Dismiss failed: '.concat(res.error.message));
        return;
      }
      toast.success('Drop dismissed', {
        action: { label: 'Undo', onClick: () => void restoreDrop(snapshot) },
      });
    });
  };

  const handleResetDismissed = (): void => {
    deps.setDismissedIds(new Set<string>());
    deps.setDismissedDecisionIds(new Set<string>());
    toast.success('Dismissed items restored');
  };

  const handleSendDropToGraph = (drop: CanvasDropItem): void => {
    const ctx = requireBoard();
    if (ctx === null) return;
    deps.setPreviewBusy(true);
    const suggestion: CanvasTriageSuggestion = {
      drop_item_id: drop.id,
      action: 'create',
      target_thought_id: '',
      target_branch_id: '',
      group_with: [],
      rationale: 'Manual send to graph',
      confidence: 1,
    };
    void api.canvasSchedulerApplyTriage(ctx.boardId, [suggestion]).then((res) => {
      deps.setPreviewBusy(false);
      if (res.isOk()) {
        deps.setDrops((prev) => prev.filter((d) => d.id !== drop.id));
        removeSharedTriageSuggestion(drop.id);
        deps.setSelectedId(null);
        toast.success('Drop sent to graph');
        void deps.fetchAll();
      } else {
        toast.error('Send to graph failed: '.concat(res.error.message));
      }
    });
  };

  const handleRunVerify = async (job: CanvasQueueJob): Promise<void> => {
    const ctx = requireBoard();
    const current = deps.repo() ?? job.repo_path;
    if (ctx === null || current === '') {
      toast.error('Repo + board required.');
      return;
    }
    deps.setPreviewBusy(true);
    const pref = readPreferredBuildModel();
    const res = await api.canvasSchedulerEnqueue(ctx.boardId, {
      RepoPath: current,
      ThoughtID: job.thought_id ?? '',
      IssueID: job.issue_id ?? '',
      Title: `Verify: ${job.title || job.issue_id || job.thought_id || job.id}`,
      Kind: 'verify',
      Lane: 'sequential',
      Provider: job.provider || pref.provider,
      Model: job.model || pref.model,
      Status: 'queued',
      Position: deps.jobs().length,
      RunID: job.run_id ?? '',
      DependsOnJobID: job.id,
      StepIndex: job.step_index + 1,
    });
    if (res.isOk()) {
      deps.setJobs((prev) => [...prev, res.value]);
      void api.canvasSchedulerStartBoard(ctx.boardId);
      toast.success('Verify gate queued');
    } else {
      toast.error('Run Verify failed: '.concat(res.error.message));
    }
    deps.setPreviewBusy(false);
  };

  const handleInspectDiff = (job: CanvasQueueJob): void => {
    const hasDiff = job.diff_text.trim() !== '';
    actions.openDiffReview?.({
      title: job.title !== '' ? `Diff Review · ${job.title}` : `Diff Review · ${job.id}`,
      diff: job.diff_text,
      repoPath: deps.repo() ?? (job.repo_path || undefined),
      defaultScope: hasDiff ? 'job' : 'working',
      hasJob: hasDiff,
    });
  };

  const handleAdoptImprove = async (
    item: CanvasImproveItem,
    createIssue: boolean,
  ): Promise<void> => {
    const ctx = requireBoard();
    const current = deps.repo() ?? item.repo_path;
    if (ctx === null) return;
    deps.setPreviewBusy(true);
    const res = await api.canvasSchedulerImportImprove(ctx.boardId, item.id, createIssue, current);
    deps.setPreviewBusy(false);
    if (res.isErr()) {
      toast.error('Adopt failed: '.concat(res.error.message));
      return;
    }
    deps.setImproveItems((prev) => prev.filter((entry) => entry.id !== item.id));
    deps.setSelectedId(null);
    invalidateImproveQueries(ctx.boardId);
    if (createIssue) {
      window.dispatchEvent(new CustomEvent(FABRIK_ISSUES_CHANGED));
    }
    toast.success(createIssue ? 'Created issue & graph root' : 'Adopted into graph');
    const thoughtId = res.value.id;
    if (thoughtId !== '') {
      actions.navigateCanvas({ sub: 'viewport', boardId: ctx.boardId, thoughtId });
      actions.setScreen('graph');
    }
  };

  return {
    handleTriage,
    handleRollupOutcome,
    handleApplySuggestion,
    openIssueAsRoot,
    handleClaimIssue,
    handleEnqueueIssue,
    handleRunVerify,
    handleInspectDiff,
    handleAdoptImprove,
    handleOpenImprove: () => actions.setScreen('improve'),
    handleClassifyDecision,
    handleOpenDecisionInGraph,
    handleDismiss,
    handleResetDismissed,
    handleSendDropToGraph,
    handleCopyLogs,
    handleOpenTracker: () => actions.setScreen('tracker'),
  };
}
