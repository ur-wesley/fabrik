import {
  cancelEffect,
  createDecisionMachine,
  debounceEffect,
  errorMessageOf,
  invokeTask,
  notifyEffect,
  type DecisionMachineInstance,
} from '../lib/decision-machine';
import type { CanvasQueueJob } from '../../bindings/github.com/ur-wesley/fabrik/gui/models';

export type QueueRefreshState = 'idle' | 'debouncing' | 'loading' | 'ready' | 'error';

export interface QueueRefreshCtx {
  readonly boardId: string | null;
  readonly error: string | null;
}

export interface QueueBoardStateSnap {
  readonly paused: boolean;
}

export type QueueRefreshEvent =
  | { readonly type: 'REFRESH'; readonly boardId: string }
  | { readonly type: 'SCHEDULE_REFRESH'; readonly boardId: string }
  | { readonly type: 'CANCEL' }
  | { readonly type: '$RUN'; readonly boardId: string }
  | {
      readonly type: '$OK';
      readonly jobs: readonly CanvasQueueJob[];
      readonly boardState: QueueBoardStateSnap | null;
    }
  | { readonly type: '$ERR'; readonly error: string };

const DEBOUNCE_ID = 'queue-store:debounce';
const INVOKE_ID = 'queue-store:invoke';

export function createQueueRefreshMachine(params: {
  readonly loadJobs: (boardID: string) => Promise<readonly CanvasQueueJob[]>;
  readonly loadBoardState: (boardID: string) => Promise<QueueBoardStateSnap | null>;
  readonly applyResult: (
    jobs: readonly CanvasQueueJob[],
    boardState: QueueBoardStateSnap | null,
  ) => void;
  readonly onClearMutationError: () => void;
}): DecisionMachineInstance<QueueRefreshState, QueueRefreshCtx, QueueRefreshEvent> {
  const invokeQueueRefresh = (targetBoardId: string) =>
    invokeTask<
      QueueRefreshCtx,
      QueueRefreshEvent,
      {
        readonly jobs: readonly CanvasQueueJob[];
        readonly boardState: QueueBoardStateSnap | null;
      }
    >({
      id: INVOKE_ID,
      cancelPrevious: true,
      run: async () => {
        const [nextJobs, boardState] = await Promise.all([
          params.loadJobs(targetBoardId),
          params.loadBoardState(targetBoardId).catch(() => null),
        ]);
        return { jobs: nextJobs, boardState };
      },
      onOk: (res) => ({ type: '$OK', jobs: res.jobs, boardState: res.boardState }),
      onErr: (err) => ({ type: '$ERR', error: errorMessageOf(err) }),
    });

  return createDecisionMachine<QueueRefreshState, QueueRefreshCtx, QueueRefreshEvent>(
    {
      id: 'queue-store:refresh',
      initial: 'idle',
      initialContext: () => ({ boardId: null, error: null }),
      states: {
        idle: { on: {} },
        debouncing: {
          on: {
            $RUN: {
              target: 'loading',
              reduce: (_snap, ev) => ({
                context: { boardId: ev.boardId, error: null },
                effects: [invokeQueueRefresh(ev.boardId)],
              }),
            },
          },
        },
        loading: {
          on: {
            $OK: {
              target: 'ready',
              reduce: (snap, ev) => ({
                context: { ...snap.context, error: null },
                effects: [
                  notifyEffect(
                    () => params.applyResult(ev.jobs, ev.boardState),
                    'queue-store:apply-refresh',
                  ),
                ],
              }),
            },
            $ERR: {
              target: 'error',
              reduce: (snap, ev) => ({
                context: { ...snap.context, error: ev.error },
              }),
            },
          },
        },
        ready: { on: {} },
        error: { on: {} },
      },
      onAny: {
        REFRESH: {
          target: 'loading',
          reenter: true,
          reduce: (_snap, ev) => ({
            context: { boardId: ev.boardId, error: null },
            effects: [cancelEffect(DEBOUNCE_ID), invokeQueueRefresh(ev.boardId)],
          }),
        },
        SCHEDULE_REFRESH: {
          target: 'debouncing',
          reenter: true,
          reduce: (snap, ev) => ({
            context: { ...snap.context, boardId: ev.boardId, error: null },
            effects: [
              cancelEffect(INVOKE_ID),
              debounceEffect<QueueRefreshEvent>({
                id: DEBOUNCE_ID,
                ms: 40,
                event: { type: '$RUN', boardId: ev.boardId },
              }),
            ],
          }),
        },
        CANCEL: {
          target: 'idle',
          reenter: true,
          reduce: () => ({
            context: { boardId: null, error: null },
            effects: [cancelEffect(DEBOUNCE_ID), cancelEffect(INVOKE_ID)],
          }),
        },
      },
    },
    {
      onTransition: (entry) => {
        if (entry.eventType === 'REFRESH' || entry.eventType === 'CANCEL') {
          params.onClearMutationError();
        }
      },
    },
  );
}
