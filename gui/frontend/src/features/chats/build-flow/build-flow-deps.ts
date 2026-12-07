import { toast } from 'solid-sonner';
import { api } from '../../../lib/api';
import { readPreferredBuildOrchestration } from '../../../lib/build-orchestration';
import { notifyIssuesChangedIfAnyClosed } from '../../../lib/issue-events';
import { readPreferredBuildModel } from '../../../lib/use-acp-model-selection';
import type { CanvasQueueJob } from '../../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { AppActions } from '../../../context/app-context/types';
import type { BuildFlowDeps } from './build-flow-actions';

export interface CreateBuildFlowDepsInput {
  readonly boardId: () => string | null;
  readonly repoPath: () => string | null;
  readonly rootId: () => string | null;
  readonly latestRunId: () => string | null;
  // Thread jobs, used to resolve the Tracker target.
  readonly jobs: () => readonly CanvasQueueJob[];
  readonly appActions: Pick<AppActions, 'openEntity' | 'setScreen' | 'navigateCanvas'>;
  readonly sendPrompt: (prompt: string) => void;
  readonly acceptPlan: () => Promise<void>;
  /** Active chat provider, used when no explicit build model is configured. */
  readonly chatProvider?: () => string;
  /** Active chat model, used when no explicit build model is configured. */
  readonly chatModel?: () => string;
}

const RUN_ID_PREFIX = 'cqr-';

interface ResolvedBuildModel {
  readonly provider: string;
  readonly model: string;
}

/**
 * Model a build job should run on. An explicit build-queue model wins (this preserves the
 * cross-provider Plan-on-Claude -> Build-on-OpenCode split); otherwise fall back to the
 * active chat model before the OpenCode default.
 */
function resolveBuildModel(input: CreateBuildFlowDepsInput): ResolvedBuildModel {
  const pref = readPreferredBuildModel();
  if (pref.provider !== '' && pref.model !== '') {
    return { provider: pref.provider, model: pref.model };
  }
  const chatProvider = (input.chatProvider?.() ?? '').trim();
  const chatModel = (input.chatModel?.() ?? '').trim();
  return { provider: chatProvider !== '' ? chatProvider : 'opencode', model: chatModel };
}

function emitGraphChangedEvent(): void {
  window.dispatchEvent(new CustomEvent('fabrik:graph-changed'));
}

function newestJob(jobs: readonly CanvasQueueJob[]): CanvasQueueJob | null {
  let best: CanvasQueueJob | null = null;
  for (const job of jobs) {
    if (best === null || job.created_at > best.created_at) {
      best = job;
    }
  }
  return best;
}

/**
 * The job the Tracker should select: the newest running thread job; otherwise the newest job of
 * the given run (or the newest thread job when `runId` is null). Null when nothing matches.
 */
export function pickTrackerJob(
  jobs: readonly CanvasQueueJob[],
  runId: string | null,
): CanvasQueueJob | null {
  const running = newestJob(jobs.filter((job) => job.status === 'running'));
  if (running !== null) {
    return running;
  }
  return newestJob(runId === null ? jobs : jobs.filter((job) => job.run_id === runId));
}

/** Tells the user when the board is paused, since enqueued work then will not run. */
async function warnIfBoardPaused(boardId: string): Promise<void> {
  const state = await api.canvasSchedulerGetBoardState(boardId);
  if (state.isOk() && state.value.paused) {
    toast.warning('Board is paused — resume it in Tracker to run');
  }
}

async function retryRun(boardId: string, runId: string): Promise<string | null> {
  const res = await api.canvasSchedulerRetryRun(boardId, runId);
  if (!res.isOk()) {
    return `Retry failed: ${res.error.message}`;
  }
  void api.canvasSchedulerStartBoard(boardId);
  void warnIfBoardPaused(boardId);
  emitGraphChangedEvent();
  return null;
}

/**
 * Wires the chat build flow to the app: navigation, canvas scheduler calls and toasts.
 */
export function createBuildFlowDeps(input: CreateBuildFlowDepsInput): BuildFlowDeps {
  const { appActions } = input;

  const enqueueSubtreeBuild = async (boardId: string, rootId: string): Promise<string | null> => {
    const model = resolveBuildModel(input);
    const orch = readPreferredBuildOrchestration();
    const res = await api.canvasSchedulerEnqueueSubtreeBuild(boardId, {
      repo_path: input.repoPath() ?? '',
      thought_id: rootId,
      provider: model.provider,
      model: model.model,
      agent: orch.agent,
      allowed_subagents: [...orch.allowedSubagents],
      subagent_models: { ...orch.subagentModels },
    });
    if (!res.isOk()) {
      return `Enqueue failed: ${res.error.message}`;
    }
    void api.canvasSchedulerStartBoard(boardId);
    void warnIfBoardPaused(boardId);
    emitGraphChangedEvent();
    return null;
  };

  const enqueueVerify = async (boardId: string, rootId: string): Promise<string | null> => {
    const model = resolveBuildModel(input);
    // Best effort: the title and linked issue are only used to label and link the verify job.
    const thought = await api.canvasGetThought(rootId);
    const title = thought.isOk() ? thought.value.title : '';
    const linkedIssue = thought.isOk() ? (thought.value.issue_id ?? '') : '';
    const res = await api.canvasSchedulerEnqueue(boardId, {
      RepoPath: input.repoPath() ?? '',
      ThoughtID: rootId,
      IssueID: linkedIssue,
      Title: `Verify: ${title === '' ? rootId : title}`,
      Kind: 'verify',
      Lane: 'sequential',
      Provider: model.provider,
      Model: model.model,
      Status: 'queued',
      Position: 0,
      RunID: input.latestRunId() ?? '',
      DependsOnJobID: '',
      StepIndex: 0,
    });
    if (!res.isOk()) {
      return `Verify failed: ${res.error.message}`;
    }
    void api.canvasSchedulerStartBoard(boardId);
    void warnIfBoardPaused(boardId);
    emitGraphChangedEvent();
    return null;
  };

  const archiveTree = async (rootId: string): Promise<string | null> => {
    const res = await api.canvasArchiveThought({
      thought_id: rootId,
      include_subtree: true,
      archived: true,
      close_issues: true,
      // Ship keeps the chat the user is in; archiving it would close the thread under them.
      archive_chats: false,
      issue_reason: 'Archived on canvas',
    });
    if (!res.isOk()) {
      return `Archive failed: ${res.error.message}`;
    }
    notifyIssuesChangedIfAnyClosed(input.repoPath() ?? '', res.value.closed_issues);
    emitGraphChangedEvent();
    return null;
  };

  return {
    boardId: input.boardId,
    repoPath: input.repoPath,
    rootId: input.rootId,
    latestRunId: input.latestRunId,
    openThought: (thoughtId) => {
      void appActions.openEntity({ kind: 'thought', id: thoughtId });
    },
    openTracker: (jobOrRunId) => {
      if (jobOrRunId !== null && !jobOrRunId.startsWith(RUN_ID_PREFIX)) {
        void appActions.openEntity({ kind: 'queue', id: jobOrRunId });
        return;
      }
      // A run id (or no target) is not a job id: resolve the job to select.
      const runId = jobOrRunId;
      const job = pickTrackerJob(input.jobs(), runId);
      if (job !== null) {
        void appActions.openEntity({ kind: 'queue', id: job.id });
        return;
      }
      appActions.setScreen('tracker');
    },
    openGantt: (boardId, rootId) => {
      appActions.setScreen('graph');
      appActions.navigateCanvas({ sub: 'gantt', boardId, thoughtId: rootId });
    },
    acceptPlan: input.acceptPlan,
    sendPrompt: input.sendPrompt,
    enqueueSubtreeBuild,
    enqueueVerify,
    retryRun,
    archiveTree,
    notify: (kind, message) => {
      if (kind === 'success') {
        toast.success(message);
        return;
      }
      toast.error(message);
    },
  };
}
