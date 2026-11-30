import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { SchedulerService } from '../../../bindings/github.com/ur-wesley/fabrik/gui/index.js';
import type {
  CanvasDropItem,
  CanvasDropItemInput,
  CanvasOutcome,
  CanvasOutcomeInput,
  CanvasThought,
  CanvasTriageSuggestion,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type {
  SubtreeBuildInput,
  SubtreeBuildResult,
} from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models';
import { SCHEDULER_MOCK_HANDLERS } from './mock/mock-scheduler';
import { callResult, requireNonNull, voidMock } from './runtime';
import { schedulerQueueApi } from './scheduler-queue-api';

export type { SubtreeBuildInput, SubtreeBuildResult };

export interface SchedulerRollupInput {
  readonly boardID: string;
  readonly discussThoughtID: string;
  readonly targetThoughtID: string;
  readonly summary: string;
  readonly sessionID: string;
  readonly persistMemory: boolean;
  readonly memoryTitle: string;
}

export const schedulerApi = {
  ...schedulerQueueApi,

  canvasListDropItems(projectID: string): ResultAsync<readonly CanvasDropItem[], Error> {
    return callResult<readonly CanvasDropItem[]>(
      async () => (await SchedulerService.ListDropItems(projectID)) ?? [],
      'CanvasListDropItems',
      SCHEDULER_MOCK_HANDLERS.CanvasListDropItems,
    );
  },

  canvasListDropItemsByBoard(boardID: string): ResultAsync<readonly CanvasDropItem[], Error> {
    return callResult<readonly CanvasDropItem[]>(
      async () => (await SchedulerService.ListDropItemsByBoard(boardID)) ?? [],
      'CanvasListDropItemsByBoard',
      SCHEDULER_MOCK_HANDLERS.CanvasListDropItemsByBoard,
    );
  },

  canvasGetDropItem(id: string): ResultAsync<CanvasDropItem, Error> {
    return callResult<CanvasDropItem>(
      async () => requireNonNull(await SchedulerService.GetDropItem(id), 'CanvasGetDropItem'),
      'CanvasGetDropItem',
      () => SCHEDULER_MOCK_HANDLERS.CanvasGetDropItem([id]),
    );
  },

  canvasCreateDropItem(
    projectID: string,
    input: CanvasDropItemInput,
  ): ResultAsync<CanvasDropItem, Error> {
    return callResult<CanvasDropItem>(
      async () =>
        requireNonNull(
          await SchedulerService.CreateDropItem(projectID, input),
          'CanvasCreateDropItem',
        ),
      'CanvasCreateDropItem',
      () => SCHEDULER_MOCK_HANDLERS.CanvasCreateDropItem([projectID, input]),
    );
  },

  canvasUpdateDropItem(id: string, input: CanvasDropItemInput): ResultAsync<CanvasDropItem, Error> {
    return callResult<CanvasDropItem>(
      async () =>
        requireNonNull(await SchedulerService.UpdateDropItem(id, input), 'CanvasUpdateDropItem'),
      'CanvasUpdateDropItem',
      () => SCHEDULER_MOCK_HANDLERS.CanvasUpdateDropItem([id, input]),
    );
  },

  canvasDeleteDropItem(id: string): ResultAsync<void, Error> {
    return callResult<void>(() => SchedulerService.DeleteDropItem(id), 'CanvasDeleteDropItem');
  },

  canvasListOutcomes(boardID: string): ResultAsync<readonly CanvasOutcome[], Error> {
    return callResult<readonly CanvasOutcome[]>(
      async () => (await SchedulerService.ListOutcomes(boardID)) ?? [],
      'CanvasListOutcomes',
      SCHEDULER_MOCK_HANDLERS.CanvasListOutcomes,
    );
  },

  canvasGetOutcome(id: string): ResultAsync<CanvasOutcome, Error> {
    return callResult<CanvasOutcome>(
      async () => requireNonNull(await SchedulerService.GetOutcome(id), 'CanvasGetOutcome'),
      'CanvasGetOutcome',
      () => SCHEDULER_MOCK_HANDLERS.CanvasGetOutcome([id]),
    );
  },

  canvasCreateOutcome(
    boardID: string,
    input: CanvasOutcomeInput,
  ): ResultAsync<CanvasOutcome, Error> {
    return callResult<CanvasOutcome>(
      async () =>
        requireNonNull(await SchedulerService.CreateOutcome(boardID, input), 'CanvasCreateOutcome'),
      'CanvasCreateOutcome',
      () => SCHEDULER_MOCK_HANDLERS.CanvasCreateOutcome([boardID, input]),
    );
  },

  canvasUpdateOutcome(id: string, input: CanvasOutcomeInput): ResultAsync<CanvasOutcome, Error> {
    return callResult<CanvasOutcome>(
      async () =>
        requireNonNull(await SchedulerService.UpdateOutcome(id, input), 'CanvasUpdateOutcome'),
      'CanvasUpdateOutcome',
      () => SCHEDULER_MOCK_HANDLERS.CanvasUpdateOutcome([id, input]),
    );
  },

  canvasDeleteOutcome(id: string): ResultAsync<void, Error> {
    return callResult<void>(() => SchedulerService.DeleteOutcome(id), 'CanvasDeleteOutcome');
  },

  canvasSchedulerRollup(input: SchedulerRollupInput): ResultAsync<CanvasOutcome, Error> {
    return callResult<CanvasOutcome>(
      async () =>
        requireNonNull(
          await SchedulerService.Rollup(
            input.boardID,
            input.discussThoughtID,
            input.targetThoughtID,
            input.summary,
            input.sessionID,
            input.persistMemory,
            input.memoryTitle,
          ),
          'CanvasSchedulerRollup',
        ),
      'CanvasSchedulerRollup',
      () =>
        SCHEDULER_MOCK_HANDLERS.CanvasSchedulerRollup([
          input.boardID,
          input.discussThoughtID,
          input.targetThoughtID,
          input.summary,
          input.sessionID,
          input.persistMemory,
          input.memoryTitle,
        ]),
    );
  },

  canvasSchedulerTriage(boardID: string): ResultAsync<readonly CanvasTriageSuggestion[], Error> {
    return callResult<readonly CanvasTriageSuggestion[]>(
      async () => (await SchedulerService.Triage(boardID)) ?? [],
      'CanvasSchedulerTriage',
      SCHEDULER_MOCK_HANDLERS.CanvasSchedulerTriage,
    );
  },

  canvasSchedulerApplyTriage(
    boardID: string,
    suggestions: readonly CanvasTriageSuggestion[],
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => SchedulerService.ApplyTriage(boardID, [...suggestions]),
      'CanvasSchedulerApplyTriage',
      voidMock,
    );
  },

  canvasSchedulerOpenIssueAsRoot(
    boardID: string,
    repoPath: string,
    issueID: string,
  ): ResultAsync<CanvasThought, Error> {
    return callResult<CanvasThought>(
      async () =>
        requireNonNull(
          await SchedulerService.OpenIssueAsRoot(boardID, repoPath, issueID),
          'CanvasSchedulerOpenIssueAsRoot',
        ),
      'CanvasSchedulerOpenIssueAsRoot',
      () => SCHEDULER_MOCK_HANDLERS.CanvasSchedulerOpenIssueAsRoot([boardID, repoPath, issueID]),
    );
  },
};
