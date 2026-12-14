import type { ResultAsync } from '@ur-wesley/ts-prelude/result';
import { ChatService } from './services.gen';
import type {
  CanvasChatQueueEvent,
  CanvasChatQueueItem,
} from '../../../bindings/github.com/ur-wesley/fabrik/gui/models';
import type { SteerOutcome } from '../../../bindings/github.com/ur-wesley/fabrik/cli/canvasapi/models.js';
import { CANVAS_CHAT_MOCK_HANDLERS } from './mock/mock-canvas-chat';
import { callResult, requireNonNull } from './runtime';

/** The queue as a window shows it: a queue event carries more, the chips need only these fields. */
export type CanvasChatQueueState = Pick<CanvasChatQueueEvent, 'items' | 'paused' | 'can_steer'>;

/** One chat session's pending messages: enqueue, edit, drop, steer, and resume. */
export const canvasChatQueueApi = {
  canvasChatEnqueue(
    sessionID: string,
    message: string,
    attachmentsJSON: string,
  ): ResultAsync<CanvasChatQueueItem, Error> {
    return callResult<CanvasChatQueueItem>(
      async () =>
        requireNonNull(
          await ChatService.Enqueue(sessionID, message, attachmentsJSON),
          'CanvasChatEnqueue',
        ),
      'CanvasChatEnqueue',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatEnqueue([sessionID, message, attachmentsJSON]),
    );
  },

  canvasChatListQueue(sessionID: string): ResultAsync<CanvasChatQueueState, Error> {
    return callResult<CanvasChatQueueState>(
      async () => {
        const event = requireNonNull(await ChatService.ListQueue(sessionID), 'CanvasChatListQueue');
        return { items: event.items ?? [], paused: event.paused, can_steer: event.can_steer };
      },
      'CanvasChatListQueue',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatListQueue([sessionID]),
    );
  },

  canvasChatEditQueued(
    sessionID: string,
    queueID: string,
    message: string,
  ): ResultAsync<CanvasChatQueueItem, Error> {
    return callResult<CanvasChatQueueItem>(
      async () =>
        requireNonNull(
          await ChatService.EditQueued(sessionID, queueID, message),
          'CanvasChatEditQueued',
        ),
      'CanvasChatEditQueued',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatEditQueued([sessionID, queueID, message]),
    );
  },

  canvasChatRemoveQueued(sessionID: string, queueID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.RemoveQueued(sessionID, queueID),
      'CanvasChatRemoveQueued',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatRemoveQueued([sessionID, queueID]),
    );
  },

  canvasChatSteer(sessionID: string, queueID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.Steer(sessionID, queueID),
      'CanvasChatSteer',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSteer([sessionID, queueID]),
    );
  },

  canvasChatSteerDirect(
    sessionID: string,
    message: string,
    attachmentsJSON: string,
  ): ResultAsync<SteerOutcome, Error> {
    return callResult<SteerOutcome>(
      async () =>
        requireNonNull(
          await ChatService.SteerDirect(sessionID, message, attachmentsJSON),
          'CanvasChatSteerDirect',
        ),
      'CanvasChatSteerDirect',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatSteerDirect([sessionID, message, attachmentsJSON]),
    );
  },

  canvasChatReorderQueued(
    sessionID: string,
    queueID: string,
    beforeQueueID: string,
  ): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.ReorderQueued(sessionID, queueID, beforeQueueID),
      'CanvasChatReorderQueued',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatReorderQueued([sessionID, queueID, beforeQueueID]),
    );
  },

  canvasChatResumeQueue(sessionID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.ResumeQueue(sessionID),
      'CanvasChatResumeQueue',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatResumeQueue([sessionID]),
    );
  },

  canvasChatResumeAutoContinue(sessionID: string): ResultAsync<void, Error> {
    return callResult<void>(
      () => ChatService.ResumeAutoContinue(sessionID),
      'CanvasChatResumeAutoContinue',
      () => CANVAS_CHAT_MOCK_HANDLERS.CanvasChatResumeAutoContinue([sessionID]),
    );
  },
};
