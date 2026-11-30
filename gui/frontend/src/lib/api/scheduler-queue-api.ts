/**
 * Queue, subtree build, Gantt, and improve-backlog API methods.
 */

import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { SchedulerService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type {
  CanvasBoardQueueState,
  CanvasFeatureGanttSnap,
  CanvasImproveInput,
  CanvasImproveItem,
  CanvasQueueJob,
  CanvasQueueJobInput,
  CanvasQueueJobPreview,
  CanvasQueueUpdate,
  CanvasThought,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type {
  SubtreeBuildInput,
  SubtreeBuildResult,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { normalizeQueueJobInput, normalizeQueueJobUpdate } from '../../types/queue';
import { withIssuesChanged } from './issues-memory';
import { SCHEDULER_MOCK_HANDLERS } from './mock/mock-scheduler';
import { callBackend, callResult, requireNonNull, voidMock } from './runtime';

export const schedulerQueueApi = {
  canvasListQueueJobs(boardID: string): ResultAsync<readonly CanvasQueueJob[], Error> {
    return callResult<readonly CanvasQueueJob[]>(
      async () => (await SchedulerService.ListQueueJobs(boardID)) ?? [],
      'CanvasListQueueJobs',
      SCHEDULER_MOCK_HANDLERS.CanvasListQueueJobs,
    );
  },

  canvasGetQueueJob(id: string): ResultAsync<CanvasQueueJob, Error> {
    return callResult<CanvasQueueJob>(
      async () => requireNonNull(await SchedulerService.GetQueueJob(id), 'CanvasGetQueueJob'),
      'CanvasGetQueueJob',
      () => SCHEDULER_MOCK_HANDLERS.CanvasGetQueueJob([id]),
    );
  },

  canvasCreateQueueJob(
    boardID: string,
    input: Partial<CanvasQueueJobInput>,
  ): ResultAsync<CanvasQueueJob, Error> {
    const payload = normalizeQueueJobInput(input);
    return callResult<CanvasQueueJob>(
      async () =>
        requireNonNull(
          await SchedulerService.CreateQueueJob(boardID, payload),
          'CanvasCreateQueueJob',
        ),
      'CanvasCreateQueueJob',
      () => SCHEDULER_MOCK_HANDLERS.CanvasCreateQueueJob([boardID, payload]),
    );
  },

  canvasUpdateQueueJob(
    id: string,
    input: Partial<CanvasQueueUpdate>,
  ): ResultAsync<CanvasQueueJob, Error> {
    const payload = normalizeQueueJobUpdate(input);
    return callResult<CanvasQueueJob>(
      async () =>
        requireNonNull(await SchedulerService.UpdateQueueJob(id, payload), 'CanvasUpdateQueueJob'),
      'CanvasUpdateQueueJob',
      () => SCHEDULER_MOCK_HANDLERS.CanvasUpdateQueueJob([id, payload]),
    );
  },

  canvasDeleteQueueJob(id: string): ResultAsync<void, Error> {
    return callResult<void>(() => SchedulerService.DeleteQueueJob(id), 'CanvasDeleteQueueJob');
  },

  canvasReorderQueueJobs(
    boardID: string,
    orderedIDs: readonly string[],
  ): ResultAsync<readonly CanvasQueueJob[], Error> {
    return callResult<readonly CanvasQueueJob[]>(
      async () => (await SchedulerService.ReorderQueueJobs(boardID, [...orderedIDs])) ?? [],
      'CanvasReorderQueueJobs',
      SCHEDULER_MOCK_HANDLERS.CanvasReorderQueueJobs,
    );
  },

  canvasListImproveItems(boardID: string): ResultAsync<readonly CanvasImproveItem[], Error> {
    return callResult<readonly CanvasImproveItem[]>(
      async () => (await SchedulerService.ListImproveItems(boardID)) ?? [],
      'CanvasListImproveItems',
      SCHEDULER_MOCK_HANDLERS.CanvasListImproveItems,
    );
  },

  canvasGetImproveItem(id: string): ResultAsync<CanvasImproveItem, Error> {
    return callResult<CanvasImproveItem>(
      async () => requireNonNull(await SchedulerService.GetImproveItem(id), 'CanvasGetImproveItem'),
      'CanvasGetImproveItem',
      () => SCHEDULER_MOCK_HANDLERS.CanvasGetImproveItem([id]),
    );
  },

  canvasCreateImproveItem(
    boardID: string,
    input: CanvasImproveInput,
  ): ResultAsync<CanvasImproveItem, Error> {
    return callResult<CanvasImproveItem>(
      async () =>
        requireNonNull(
          await SchedulerService.CreateImproveItem(boardID, input),
          'CanvasCreateImproveItem',
        ),
      'CanvasCreateImproveItem',
      () => SCHEDULER_MOCK_HANDLERS.CanvasCreateImproveItem([boardID, input]),
    );
  },

  canvasUpdateImproveItem(
    id: string,
    input: CanvasImproveInput,
  ): ResultAsync<CanvasImproveItem, Error> {
    return callResult<CanvasImproveItem>(
      async () =>
        requireNonNull(
          await SchedulerService.UpdateImproveItem(id, input),
          'CanvasUpdateImproveItem',
        ),
      'CanvasUpdateImproveItem',
      () => SCHEDULER_MOCK_HANDLERS.CanvasUpdateImproveItem([id, input]),
    );
  },

  canvasDeleteImproveItem(id: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => SchedulerService.DeleteImproveItem(id),
      'CanvasDeleteImproveItem',
    );
  },

  canvasSchedulerEnqueue(
    boardID: string,
    input: Partial<CanvasQueueJobInput>,
  ): ResultAsync<CanvasQueueJob, Error> {
    const payload = normalizeQueueJobInput(input);
    return callResult<CanvasQueueJob>(
      async () =>
        requireNonNull(await SchedulerService.Enqueue(boardID, payload), 'CanvasSchedulerEnqueue'),
      'CanvasSchedulerEnqueue',
      () => SCHEDULER_MOCK_HANDLERS.CanvasSchedulerEnqueue([boardID, payload]),
    );
  },

  canvasSchedulerEnqueueSubtreeBuild(
    boardID: string,
    input: SubtreeBuildInput,
  ): ResultAsync<SubtreeBuildResult, Error> {
    return callResult<SubtreeBuildResult>(
      async () =>
        requireNonNull(
          await SchedulerService.EnqueueSubtreeBuild(boardID, input),
          'CanvasSchedulerEnqueueSubtreeBuild',
        ),
      'CanvasSchedulerEnqueueSubtreeBuild',
      () => SCHEDULER_MOCK_HANDLERS.CanvasSchedulerEnqueueSubtreeBuild([boardID, input]),
    );
  },

  canvasSchedulerStartBoard(boardID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => SchedulerService.StartBoard(boardID),
      'CanvasSchedulerStartBoard',
      voidMock,
    );
  },

  canvasSchedulerPauseBoard(
    boardID: string,
    cancelActive = false,
  ): ResultAsync<CanvasBoardQueueState, Error> {
    return callResult<CanvasBoardQueueState>(
      async () =>
        requireNonNull(
          await SchedulerService.PauseBoard(boardID, cancelActive),
          'CanvasSchedulerPauseBoard',
        ),
      'CanvasSchedulerPauseBoard',
    );
  },

  canvasSchedulerResumeBoard(boardID: string): ResultAsync<CanvasBoardQueueState, Error> {
    return callResult<CanvasBoardQueueState>(
      async () =>
        requireNonNull(await SchedulerService.ResumeBoard(boardID), 'CanvasSchedulerResumeBoard'),
      'CanvasSchedulerResumeBoard',
    );
  },

  canvasSchedulerGetBoardState(boardID: string): ResultAsync<CanvasBoardQueueState, Error> {
    return callResult<CanvasBoardQueueState>(
      async () =>
        requireNonNull(
          await SchedulerService.GetBoardState(boardID),
          'CanvasSchedulerGetBoardState',
        ),
      'CanvasSchedulerGetBoardState',
    );
  },

  canvasSchedulerRetryRun(boardID: string, runID: string): ResultAsync<SubtreeBuildResult, Error> {
    return callResult<SubtreeBuildResult>(
      async () =>
        requireNonNull(await SchedulerService.RetryRun(boardID, runID), 'CanvasSchedulerRetryRun'),
      'CanvasSchedulerRetryRun',
      () => SCHEDULER_MOCK_HANDLERS.CanvasSchedulerRetryRun([boardID, runID]),
    );
  },

  canvasSchedulerRetryFromJob(
    boardID: string,
    jobID: string,
    skipSelf: boolean,
  ): ResultAsync<SubtreeBuildResult, Error> {
    return callResult<SubtreeBuildResult>(
      async () =>
        requireNonNull(
          await SchedulerService.RetryFromJob(boardID, jobID, skipSelf),
          'CanvasSchedulerRetryFromJob',
        ),
      'CanvasSchedulerRetryFromJob',
      () => SCHEDULER_MOCK_HANDLERS.CanvasSchedulerRetryFromJob([boardID, jobID, skipSelf]),
    );
  },

  canvasSchedulerProcessBoard(boardID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => SchedulerService.ProcessBoard(boardID),
      'CanvasSchedulerProcessBoard',
      voidMock,
    );
  },

  canvasFeatureGantt(
    boardID: string,
    rootThoughtID: string,
  ): ResultAsync<CanvasFeatureGanttSnap, Error> {
    return callResult<CanvasFeatureGanttSnap>(
      async () =>
        requireNonNull(
          await SchedulerService.FeatureGantt(boardID, rootThoughtID),
          'CanvasFeatureGantt',
        ),
      'CanvasFeatureGantt',
      () => SCHEDULER_MOCK_HANDLERS.CanvasFeatureGantt([boardID, rootThoughtID]),
    );
  },

  canvasSchedulerPreviewJob(jobID: string): ResultAsync<CanvasQueueJobPreview, Error> {
    return callResult<CanvasQueueJobPreview>(
      async () =>
        requireNonNull(await SchedulerService.PreviewJob(jobID), 'CanvasSchedulerPreviewJob'),
      'CanvasSchedulerPreviewJob',
      () => SCHEDULER_MOCK_HANDLERS.CanvasSchedulerPreviewJob([jobID]),
    );
  },

  canvasSchedulerCancelJob(jobID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => SchedulerService.CancelJob(jobID),
      'CanvasSchedulerCancelJob',
      voidMock,
    );
  },

  canvasSchedulerScanImprove(
    boardID: string,
    repoPath: string,
  ): ResultAsync<readonly CanvasImproveItem[], Error> {
    return callResult<readonly CanvasImproveItem[]>(
      async () => (await SchedulerService.ScanImprove(boardID, repoPath)) ?? [],
      'CanvasSchedulerScanImprove',
      SCHEDULER_MOCK_HANDLERS.CanvasSchedulerScanImprove,
    );
  },

  canvasSchedulerDeepScanImprove(
    boardID: string,
    repoPath: string,
    provider = '',
    model = '',
  ): ResultAsync<readonly CanvasImproveItem[], Error> {
    return callResult<readonly CanvasImproveItem[]>(
      async () =>
        (await SchedulerService.DeepScanImprove(boardID, repoPath, provider, model)) ?? [],
      'CanvasSchedulerDeepScanImprove',
      SCHEDULER_MOCK_HANDLERS.CanvasSchedulerDeepScanImprove,
    );
  },

  canvasSchedulerImportImprove(
    boardID: string,
    improveID: string,
    createIssue: boolean,
    repoPath: string,
  ): ResultAsync<CanvasThought, Error> {
    const mock = () => SCHEDULER_MOCK_HANDLERS.CanvasSchedulerImportImprove([boardID]);
    if (createIssue) {
      return withIssuesChanged(repoPath, () =>
        callBackend<CanvasThought>(
          async () =>
            requireNonNull(
              await SchedulerService.ImportImprove(boardID, improveID, createIssue, repoPath),
              'CanvasSchedulerImportImprove',
            ),
          'CanvasSchedulerImportImprove',
          mock,
        ),
      );
    }
    return callResult<CanvasThought>(
      async () =>
        requireNonNull(
          await SchedulerService.ImportImprove(boardID, improveID, createIssue, repoPath),
          'CanvasSchedulerImportImprove',
        ),
      'CanvasSchedulerImportImprove',
      mock,
    );
  },
};
