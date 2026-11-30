import { toast } from 'solid-sonner';
import { api } from '../../lib/api';
import type {
  BuildOrchestratorId,
  BuildSubagentId,
  SubagentModelMap,
} from '../../lib/build-orchestration';
import type { QueueStore } from '../../stores/queue-store';
import type { CanvasQueueJob } from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import { shortModelLabel } from './queue-progress';
import type { EnqueueKind } from './tracker-controls-bar';
import { buildReorderPayload } from './tracker-model';

export interface ReorderActionInput {
  readonly boardId: string | null;
  readonly sourceId: string;
  readonly targetQueuedIndex: number;
  readonly queuedStandalone: readonly CanvasQueueJob[];
  readonly jobsById: ReadonlyMap<string, CanvasQueueJob>;
  readonly queueStore: QueueStore;
  readonly refresh: () => Promise<void>;
}

export async function applyStandaloneReorderAction(input: ReorderActionInput): Promise<void> {
  if (input.boardId === null || input.boardId === '') {
    toast.error('Pick a canvas board first');
    return;
  }
  const validation = buildReorderPayload(
    input.sourceId,
    input.targetQueuedIndex,
    input.queuedStandalone,
    input.jobsById,
  );
  if (!validation.ok) {
    toast.error(validation.reason);
    return;
  }
  const res = await api.canvasReorderQueueJobs(input.boardId, validation.orderedIds);
  if (res.isOk()) {
    if (res.value.length > 0) {
      input.queueStore.actions.setJobs(res.value);
    }
  } else {
    toast.error(`Reorder failed: ${res.error.message}`);
    await input.refresh();
  }
}

export async function runOrResumeBoardAction(
  boardId: string | null,
  paused: boolean,
  queueStore: QueueStore,
  refresh: () => Promise<void>,
): Promise<void> {
  if (boardId === null || boardId === '') {
    toast.error('Pick a canvas board first');
    return;
  }
  if (paused) {
    const ok = await queueStore.actions.resumeBoard(boardId);
    if (ok) {
      toast.success('Queue resumed');
    } else {
      toast.error('Failed to resume queue');
    }
    await refresh();
    return;
  }
  const res = await api.canvasSchedulerStartBoard(boardId);
  if (res.isErr()) {
    toast.error(`Start failed: ${res.error.message}`);
    return;
  }
  toast.success('Queue processing started');
  await refresh();
}

export async function pauseBoardAction(
  boardId: string | null,
  queueStore: QueueStore,
): Promise<void> {
  if (boardId === null || boardId === '') {
    return;
  }
  const ok = await queueStore.actions.pauseBoard(boardId, false);
  if (ok) {
    toast.success('Queue paused (active jobs finish cleanly)');
  } else {
    toast.error('Pause failed');
  }
}

export async function cancelQueueJobAction(
  jobId: string,
  refresh: () => Promise<void>,
): Promise<void> {
  const res = await api.canvasSchedulerCancelJob(jobId);
  if (res.isOk()) {
    toast.success('Job cancelled');
    await refresh();
  } else {
    toast.error(`Cancel failed: ${res.error.message}`);
  }
}

export async function updateQueueJobModelAction(input: {
  readonly jobId: string;
  readonly provider: string;
  readonly model: string;
  readonly queueStore: QueueStore;
}): Promise<void> {
  const res = await api.canvasUpdateQueueJob(input.jobId, {
    Provider: input.provider,
    Model: input.model,
  });
  if (res.isOk()) {
    input.queueStore.actions.patchJobInList(res.value);
    toast.success(`Model set to ${input.provider} · ${shortModelLabel(input.model)}`);
  } else {
    toast.error(`Model update failed: ${res.error.message}`);
  }
}

export async function updateQueueJobOrchestrationAction(input: {
  readonly jobId: string;
  readonly agent: BuildOrchestratorId;
  readonly allowedSubagents: readonly BuildSubagentId[];
  readonly subagentModels: SubagentModelMap;
  readonly queueStore: QueueStore;
}): Promise<void> {
  const res = await api.canvasUpdateQueueJob(input.jobId, {
    Agent: input.agent,
    HasAgent: true,
    AllowedSubagents: [...input.allowedSubagents],
    HasAllowedSubagents: true,
    SubagentModels: { ...input.subagentModels },
    HasSubagentModels: true,
  });
  if (res.isOk()) {
    input.queueStore.actions.patchJobInList(res.value);
    const customCount = Object.keys(input.subagentModels).length;
    const modelNote = customCount > 0 ? `, ${customCount} model overrides` : '';
    toast.success(
      `Orchestrator set to ${input.agent} (${input.allowedSubagents.length} subagents${modelNote})`,
    );
  } else {
    toast.error(`Orchestration update failed: ${res.error.message}`);
  }
}

export async function deleteQueueJobAction(input: {
  readonly jobId: string;
  readonly selectedId: string | null;
  readonly setSelectedId: (id: string | null) => void;
  readonly queueStore: QueueStore;
  readonly refresh: () => Promise<void>;
}): Promise<void> {
  const res = await api.canvasDeleteQueueJob(input.jobId);
  if (res.isOk()) {
    input.queueStore.actions.removeJobLocal(input.jobId);
    if (input.selectedId === input.jobId) {
      input.setSelectedId(null);
    }
    toast.success('Job removed');
    await input.refresh();
  } else {
    toast.error(`Remove failed: ${res.error.message}`);
  }
}

export async function clearFinishedJobsAction(input: {
  readonly finished: readonly CanvasQueueJob[];
  readonly selectedId: string | null;
  readonly setSelectedId: (id: string | null) => void;
  readonly setBusy: (busy: boolean) => void;
  readonly refresh: () => Promise<void>;
}): Promise<void> {
  if (input.finished.length === 0) {
    return;
  }
  input.setBusy(true);
  for (const job of input.finished) {
    const res = await api.canvasDeleteQueueJob(job.id);
    if (res.isErr()) {
      input.setBusy(false);
      toast.error(`Clear failed: ${res.error.message}`);
      await input.refresh();
      return;
    }
  }
  if (input.selectedId !== null && input.finished.some((job) => job.id === input.selectedId)) {
    input.setSelectedId(null);
  }
  input.setBusy(false);
  toast.success('Finished jobs cleared');
  await input.refresh();
}

async function resumeAndStartBoard(
  boardId: string,
  paused: boolean,
  queueStore?: QueueStore,
): Promise<void> {
  if (paused) {
    if (queueStore !== undefined) {
      await queueStore.actions.resumeBoard(boardId);
    } else {
      await api.canvasSchedulerResumeBoard(boardId);
    }
  }
  void api.canvasSchedulerStartBoard(boardId);
}

export async function retryRunAction(input: {
  readonly boardId: string | null;
  readonly runId: string;
  readonly paused?: boolean;
  readonly queueStore?: QueueStore;
  readonly setBusy: (busy: boolean) => void;
  readonly setSelectedId: (id: string | null) => void;
  readonly refresh: () => Promise<void>;
}): Promise<void> {
  if (input.boardId === null || input.boardId === '' || input.runId.trim() === '') {
    return;
  }
  input.setBusy(true);
  const res = await api.canvasSchedulerRetryRun(input.boardId, input.runId);
  input.setBusy(false);
  if (res.isOk()) {
    const first = (res.value.jobs ?? [])[0];
    toast.success('Failed steps re-queued');
    if (first !== undefined) {
      input.setSelectedId(first.id);
    }
    await resumeAndStartBoard(input.boardId, input.paused === true, input.queueStore);
    await input.refresh();
  } else {
    toast.error(`Retry failed: ${res.error.message}`);
  }
}

export async function retryJobAction(input: {
  readonly boardId: string | null;
  readonly job: CanvasQueueJob;
  readonly paused?: boolean;
  readonly queueStore?: QueueStore;
  readonly setBusy: (busy: boolean) => void;
  readonly setSelectedId: (id: string | null) => void;
  readonly refresh: () => Promise<void>;
}): Promise<void> {
  if (input.boardId === null || input.boardId === '') {
    toast.error('Pick a canvas board first');
    return;
  }
  input.setBusy(true);
  const res = await api.canvasSchedulerRetryFromJob(input.boardId, input.job.id, false);
  input.setBusy(false);
  if (res.isOk()) {
    const jobs = res.value.jobs ?? [];
    const first = jobs[0];
    toast.success(
      jobs.length > 1
        ? `Re-queued ${jobs.length} steps from ${input.job.title || input.job.id}`
        : 'Job re-queued',
    );
    if (first !== undefined) {
      input.setSelectedId(first.id);
    }
    await resumeAndStartBoard(input.boardId, input.paused === true, input.queueStore);
    await input.refresh();
  } else {
    toast.error(`Retry failed: ${res.error.message}`);
  }
}

export async function continueAfterJobAction(input: {
  readonly boardId: string | null;
  readonly job: CanvasQueueJob;
  readonly paused?: boolean;
  readonly queueStore?: QueueStore;
  readonly setBusy: (busy: boolean) => void;
  readonly setSelectedId: (id: string | null) => void;
  readonly refresh: () => Promise<void>;
}): Promise<void> {
  if (input.boardId === null || input.boardId === '') {
    toast.error('Pick a canvas board first');
    return;
  }
  input.setBusy(true);
  const res = await api.canvasSchedulerRetryFromJob(input.boardId, input.job.id, true);
  input.setBusy(false);
  if (res.isOk()) {
    const jobs = res.value.jobs ?? [];
    const first = jobs[0];
    toast.success(`Continuing downstream (${jobs.length} steps)`);
    if (first !== undefined) {
      input.setSelectedId(first.id);
    }
    await resumeAndStartBoard(input.boardId, input.paused === true, input.queueStore);
    await input.refresh();
  } else {
    toast.error(`Continue failed: ${res.error.message}`);
  }
}

export async function enqueueKindAction(input: {
  readonly boardId: string | null;
  readonly repoPath: string;
  readonly kind: EnqueueKind;
  readonly dependsOnId: string;
  readonly worktreeMode: boolean;
  readonly provider: string;
  readonly model: string;
  readonly agent: BuildOrchestratorId;
  readonly allowedSubagents: readonly BuildSubagentId[];
  readonly subagentModels: SubagentModelMap;
  readonly allProvidersDisabled: boolean;
  readonly setBusy: (busy: boolean) => void;
  readonly setSelectedId: (id: string | null) => void;
  readonly clearDependsOnId: () => void;
  readonly refresh: () => Promise<void>;
}): Promise<void> {
  if (input.boardId === null || input.boardId === '') {
    toast.error('Pick a canvas board first');
    return;
  }
  if (input.allProvidersDisabled) {
    toast.error('All ACP providers are disabled in Settings');
    return;
  }
  const isSeq = input.kind === 'build' || input.kind === 'verify';
  const dep = isSeq ? input.dependsOnId.trim() : '';
  const isolation = input.kind === 'build' && input.worktreeMode ? 'worktree' : 'shared';

  input.setBusy(true);
  const res = await api.canvasSchedulerEnqueue(input.boardId, {
    RepoPath: input.repoPath,
    Kind: input.kind,
    Lane: isSeq ? 'sequential' : 'parallel',
    Provider: input.provider,
    Model: input.model,
    Agent: input.kind === 'build' ? input.agent : '',
    AllowedSubagents: input.kind === 'build' ? [...input.allowedSubagents] : null,
    SubagentModels: input.kind === 'build' ? { ...input.subagentModels } : null,
    Status: 'queued',
    DependsOnJobID: dep,
    DependsOnJobIDs: dep !== '' ? [dep] : null,
    Isolation: isolation,
  });
  input.setBusy(false);
  if (res.isOk()) {
    toast.success(`${input.kind} enqueued (${res.value.id})`);
    input.setSelectedId(res.value.id);
    input.clearDependsOnId();
    await input.refresh();
  } else {
    toast.error(`Enqueue failed: ${res.error.message}`);
  }
}
