import type { Accessor, Setter } from 'solid-js';
import { toast } from 'solid-sonner';
import type { AgentStreamEvent } from '../../components/agent-stream/agent-stream-console';
import type {
  BuildOrchestratorId,
  BuildSubagentId,
  SubagentModelMap,
} from '../../lib/build-orchestration';
import type { useQueueStore } from '../../stores/queue-store';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { EnqueueKind } from './tracker-controls-bar';
import {
  compareRunBatchJobs,
  compareStandaloneJobs,
  type groupSequentialRuns,
} from './tracker-model';
import {
  applyStandaloneReorderAction,
  cancelQueueJobAction,
  clearFinishedJobsAction,
  continueAfterJobAction,
  deleteQueueJobAction,
  enqueueKindAction,
  pauseBoardAction,
  retryJobAction,
  retryRunAction,
  runOrResumeBoardAction,
  updateQueueJobModelAction,
  updateQueueJobOrchestrationAction,
} from './tracker-queue-actions';

type GroupedSequentialRuns = ReturnType<typeof groupSequentialRuns>;

export interface TrackerActionsDeps {
  readonly boardId: Accessor<string | null>;
  readonly repo: Accessor<string>;
  readonly paused: Accessor<boolean>;
  readonly selectedId: Accessor<string | null>;
  readonly setSelectedId: Setter<string | null>;
  readonly setBusy: Setter<boolean>;
  readonly dependsOnId: Accessor<string>;
  readonly setDependsOnId: Setter<string>;
  readonly worktreeMode: Accessor<boolean>;
  readonly groupedSequential: Accessor<GroupedSequentialRuns>;
  readonly jobsById: Accessor<ReadonlyMap<string, CanvasQueueJob>>;
  readonly allFinished: Accessor<readonly CanvasQueueJob[]>;
  readonly selectedJob: Accessor<CanvasQueueJob | null>;
  readonly streamEvents: Accessor<readonly AgentStreamEvent[]>;
  readonly queueStore: ReturnType<typeof useQueueStore>;
  readonly provider: Accessor<string>;
  readonly model: Accessor<string>;
  readonly agent: Accessor<BuildOrchestratorId>;
  readonly allowedSubagents: Accessor<readonly BuildSubagentId[]>;
  readonly subagentModels: Accessor<SubagentModelMap>;
  readonly allProvidersDisabled: Accessor<boolean>;
  readonly refresh: () => Promise<void>;
  readonly navigateCanvas: (target: {
    readonly sub: 'gantt';
    readonly boardId: string;
    readonly thoughtId: string;
  }) => void;
  readonly setScreen: (screen: 'graph') => void;
}

export function createTrackerActions(deps: TrackerActionsDeps) {
  const resolveQueuedPeers = (jobId: string): readonly CanvasQueueJob[] => {
    const grouped = deps.groupedSequential();
    const batch = grouped.runs.find((r) => r.jobs.some((j) => j.id === jobId));
    if (batch !== undefined) {
      return batch.jobs.filter((j) => j.status === 'queued').toSorted(compareRunBatchJobs);
    }
    return grouped.standalone.filter((j) => j.status === 'queued').toSorted(compareStandaloneJobs);
  };

  const handleMoveStandalone = (id: string, delta: -1 | 1): void => {
    const queuedPeers = resolveQueuedPeers(id);
    const index = queuedPeers.findIndex((job) => job.id === id);
    const target = index + delta;
    if (index >= 0 && target >= 0 && target < queuedPeers.length) {
      void applyStandaloneReorderAction({
        boardId: deps.boardId(),
        sourceId: id,
        targetQueuedIndex: target,
        queuedStandalone: queuedPeers,
        jobsById: deps.jobsById(),
        queueStore: deps.queueStore,
        refresh: deps.refresh,
      });
    }
  };

  const handleDropStandalone = (sourceId: string, targetId: string): void => {
    const queuedPeers = resolveQueuedPeers(targetId);
    const sourceIndex = queuedPeers.findIndex((job) => job.id === sourceId);
    const targetIndex = queuedPeers.findIndex((job) => job.id === targetId);
    if (sourceIndex >= 0 && targetIndex >= 0) {
      void applyStandaloneReorderAction({
        boardId: deps.boardId(),
        sourceId,
        targetQueuedIndex: targetIndex,
        queuedStandalone: queuedPeers,
        jobsById: deps.jobsById(),
        queueStore: deps.queueStore,
        refresh: deps.refresh,
      });
    }
  };

  const handleCopyLogs = async (): Promise<void> => {
    const current = deps.selectedJob();
    let text = '';
    if (current !== null) {
      text =
        current.log_text.trim() !== ''
          ? current.log_text
          : deps
              .streamEvents()
              .map((ev) => ev.body)
              .filter((b) => b.trim() !== '')
              .join('\n');
    }
    try {
      await navigator.clipboard.writeText(text);
      toast.success('Logs copied');
    } catch {
      toast.error('Copy failed');
    }
  };

  const handleOpenGantt = (thoughtId: string): void => {
    const bid = deps.boardId();
    if (bid === null || bid === '' || thoughtId.trim() === '') return;
    deps.navigateCanvas({ sub: 'gantt', boardId: bid, thoughtId });
    deps.setScreen('graph');
  };

  return {
    handleMoveStandalone,
    handleDropStandalone,
    handleRunQueue: () =>
      runOrResumeBoardAction(deps.boardId(), deps.paused(), deps.queueStore, deps.refresh),
    handlePauseQueue: () => pauseBoardAction(deps.boardId(), deps.queueStore),
    handleCancel: (id: string) => cancelQueueJobAction(id, deps.refresh),
    handleUpdateJobModel: (jobId: string, provider: string, model: string) =>
      updateQueueJobModelAction({ jobId, provider, model, queueStore: deps.queueStore }),
    handleUpdateJobOrchestration: (
      jobId: string,
      agent: BuildOrchestratorId,
      allowedSubagents: readonly BuildSubagentId[],
      subagentModels: SubagentModelMap,
    ) =>
      updateQueueJobOrchestrationAction({
        jobId,
        agent,
        allowedSubagents,
        subagentModels,
        queueStore: deps.queueStore,
      }),
    handleDeleteJob: (jobId: string) =>
      deleteQueueJobAction({
        jobId,
        selectedId: deps.selectedId(),
        setSelectedId: deps.setSelectedId,
        queueStore: deps.queueStore,
        refresh: deps.refresh,
      }),
    handleClearFinished: () =>
      clearFinishedJobsAction({
        finished: deps.allFinished(),
        selectedId: deps.selectedId(),
        setSelectedId: deps.setSelectedId,
        setBusy: deps.setBusy,
        refresh: deps.refresh,
      }),
    handleCopyLogs,
    handleRetryRun: (runId: string) =>
      retryRunAction({
        boardId: deps.boardId(),
        runId,
        paused: deps.paused(),
        queueStore: deps.queueStore,
        setBusy: deps.setBusy,
        setSelectedId: deps.setSelectedId,
        refresh: deps.refresh,
      }),
    handleRetryJob: (job: CanvasQueueJob) =>
      retryJobAction({
        boardId: deps.boardId(),
        job,
        paused: deps.paused(),
        queueStore: deps.queueStore,
        setBusy: deps.setBusy,
        setSelectedId: deps.setSelectedId,
        refresh: deps.refresh,
      }),
    handleContinueAfterJob: (job: CanvasQueueJob) =>
      continueAfterJobAction({
        boardId: deps.boardId(),
        job,
        paused: deps.paused(),
        queueStore: deps.queueStore,
        setBusy: deps.setBusy,
        setSelectedId: deps.setSelectedId,
        refresh: deps.refresh,
      }),
    enqueueKindPayload: (kind: EnqueueKind) =>
      enqueueKindAction({
        boardId: deps.boardId(),
        repoPath: deps.repo(),
        kind,
        dependsOnId: deps.dependsOnId(),
        worktreeMode: deps.worktreeMode(),
        provider: deps.provider(),
        model: deps.model(),
        agent: deps.agent(),
        allowedSubagents: deps.allowedSubagents(),
        subagentModels: deps.subagentModels(),
        allProvidersDisabled: deps.allProvidersDisabled(),
        setBusy: deps.setBusy,
        setSelectedId: deps.setSelectedId,
        clearDependsOnId: () => deps.setDependsOnId(''),
        refresh: deps.refresh,
      }),
    handleOpenGantt,
  };
}
