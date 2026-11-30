import {
  createDecisionMachine,
  type CreateDecisionMachineOptions,
  type DecisionMachineInstance,
} from './create-decision-machine';
import {
  createOptimisticCheckpoint,
  rollbackOptimisticData,
  type OptimisticCheckpoint,
} from './resilience';
import type { AsyncTaskReturn, MachineDefinition, RetryPolicy } from './types';
import { cancelEffect, delayEffect, errorMessageOf, invokeTask } from './types';

export type ConfirmUndoState =
  | 'idle'
  | 'confirming'
  | 'undo_window'
  | 'committing'
  | 'committed'
  | 'rolled_back'
  | 'failed';

export interface ConfirmUndoContext<TPayload, TResult> {
  readonly payload: TPayload | null;
  readonly optimisticData: TResult | null;
  readonly checkpoint: OptimisticCheckpoint<TResult | null> | null;
  readonly result: TResult | null;
  readonly error: string | null;
}

export type ConfirmUndoEvent<TPayload, TResult> =
  | { readonly type: 'REQUEST'; readonly payload: TPayload }
  | { readonly type: 'CONFIRM' }
  | { readonly type: 'ABORT_CONFIRM' }
  | { readonly type: 'UNDO' }
  | { readonly type: 'COMMIT_NOW' }
  | { readonly type: 'RETRY' }
  | { readonly type: 'RESET' }
  | { readonly type: '$CONFIRM_EXPIRED' }
  | { readonly type: '$GRACE_EXPIRED' }
  | { readonly type: '$COMMIT_OK'; readonly result: TResult }
  | { readonly type: '$COMMIT_ERR'; readonly error: string };

export interface ConfirmUndoPresetOptions<TPayload, TResult> extends Omit<
  CreateDecisionMachineOptions<
    ConfirmUndoState,
    ConfirmUndoContext<TPayload, TResult>,
    ConfirmUndoEvent<TPayload, TResult>
  >,
  'buildSystemEvent'
> {
  readonly id: string;
  readonly commit: (payload: TPayload, signal: AbortSignal) => AsyncTaskReturn<TResult>;
  readonly getBaseline?: () => TResult | null;
  readonly buildOptimistic?: (payload: TPayload, baseline: TResult | null) => TResult | null;
  readonly onApplyOptimistic?: (value: TResult | null) => void;
  readonly onRollback?: (restored: TResult | null, payload: TPayload | null) => void;
  readonly requireConfirm?: boolean;
  readonly confirmTimeoutMs?: number;
  readonly undoWindowMs?: number;
  readonly retry?: RetryPolicy;
}

export function createConfirmUndoPreset<TPayload, TResult>(
  options: ConfirmUndoPresetOptions<TPayload, TResult>,
): DecisionMachineInstance<
  ConfirmUndoState,
  ConfirmUndoContext<TPayload, TResult>,
  ConfirmUndoEvent<TPayload, TResult>
> {
  const confirmTimerId = `${options.id}:confirm-timeout`;
  const graceTimerId = `${options.id}:undo-grace`;
  const commitInvokeId = `${options.id}:commit`;
  const requireConfirm = options.requireConfirm ?? true;
  const undoWindowMs = options.undoWindowMs ?? 0;

  const commitInvokeEffect = () =>
    invokeTask<ConfirmUndoContext<TPayload, TResult>, ConfirmUndoEvent<TPayload, TResult>, TResult>(
      {
        id: commitInvokeId,
        cancelPrevious: true,
        retry: options.retry,
        run: (ctx, signal) => {
          if (ctx.payload === null) {
            throw new Error('Missing payload for commit');
          }
          return options.commit(ctx.payload, signal);
        },
        onOk: (result) => ({ type: '$COMMIT_OK', result }),
        onErr: (err) => ({ type: '$COMMIT_ERR', error: errorMessageOf(err) }),
      },
    );

  const enterUndoOrCommit = (
    prev: ConfirmUndoContext<TPayload, TResult>,
    payload: TPayload,
    now: number,
  ) => {
    const baseline = options.getBaseline ? options.getBaseline() : null;
    const optimistic = options.buildOptimistic ? options.buildOptimistic(payload, baseline) : null;
    const checkpoint = createOptimisticCheckpoint<TResult | null>(baseline, optimistic, now);
    if (options.onApplyOptimistic && optimistic !== null) {
      options.onApplyOptimistic(optimistic);
    }
    if (undoWindowMs > 0) {
      return {
        target: 'undo_window' as const,
        reenter: true,
        context: {
          ...prev,
          payload,
          optimisticData: optimistic,
          checkpoint,
          error: null,
        },
        effects: [
          cancelEffect(confirmTimerId),
          delayEffect<ConfirmUndoEvent<TPayload, TResult>>(graceTimerId, undoWindowMs, {
            type: '$GRACE_EXPIRED',
          }),
        ],
      };
    }
    return {
      target: 'committing' as const,
      reenter: true,
      context: {
        ...prev,
        payload,
        optimisticData: optimistic,
        checkpoint,
        error: null,
      },
      effects: [cancelEffect(confirmTimerId), commitInvokeEffect()],
    };
  };

  const performRollback = (
    prev: ConfirmUndoContext<TPayload, TResult>,
    target: 'rolled_back' | 'failed',
    error: string | null,
  ) => {
    const restored = rollbackOptimisticData(prev.checkpoint, null);
    if (options.onRollback) {
      options.onRollback(restored, prev.payload);
    }
    return {
      target,
      reenter: true,
      context: {
        ...prev,
        optimisticData: restored,
        error,
      },
      effects: [cancelEffect(graceTimerId), cancelEffect(confirmTimerId)],
    };
  };

  const definition: MachineDefinition<
    ConfirmUndoState,
    ConfirmUndoContext<TPayload, TResult>,
    ConfirmUndoEvent<TPayload, TResult>
  > = {
    id: options.id,
    initial: 'idle',
    initialContext: () => ({
      payload: null,
      optimisticData: null,
      checkpoint: null,
      result: null,
      error: null,
    }),
    states: {
      idle: {
        on: {
          REQUEST: {
            reduce: (snap, ev, meta) => {
              if (!requireConfirm) {
                return enterUndoOrCommit(snap.context, ev.payload, meta.now);
              }
              const effects =
                options.confirmTimeoutMs !== undefined && options.confirmTimeoutMs > 0
                  ? [
                      delayEffect<ConfirmUndoEvent<TPayload, TResult>>(
                        confirmTimerId,
                        options.confirmTimeoutMs,
                        { type: '$CONFIRM_EXPIRED' },
                      ),
                    ]
                  : [];
              return {
                target: 'confirming',
                reenter: true,
                context: { ...snap.context, payload: ev.payload, error: null },
                effects,
              };
            },
          },
        },
      },
      confirming: {
        on: {
          CONFIRM: {
            guard: (snap) => snap.context.payload !== null,
            reduce: (snap, _ev, meta) => {
              const payload = snap.context.payload;
              if (payload === null) {
                return {};
              }
              return enterUndoOrCommit(snap.context, payload, meta.now);
            },
          },
          ABORT_CONFIRM: {
            target: 'idle',
            reduce: (snap) => ({
              context: { ...snap.context, payload: null, error: null },
              effects: [cancelEffect(confirmTimerId)],
            }),
          },
          $CONFIRM_EXPIRED: {
            target: 'idle',
            reduce: (snap) => ({
              context: { ...snap.context, payload: null, error: null },
            }),
          },
        },
      },
      undo_window: {
        on: {
          UNDO: {
            reduce: (snap) => performRollback(snap.context, 'rolled_back', null),
          },
          COMMIT_NOW: {
            target: 'committing',
            reduce: (snap) => ({
              context: snap.context,
              effects: [cancelEffect(graceTimerId), commitInvokeEffect()],
            }),
          },
          $GRACE_EXPIRED: {
            target: 'committing',
            reduce: (snap) => ({
              context: snap.context,
              effects: [commitInvokeEffect()],
            }),
          },
        },
      },
      committing: {
        on: {
          $COMMIT_OK: {
            target: 'committed',
            reduce: (snap, ev) => ({
              context: {
                ...snap.context,
                result: ev.result,
                checkpoint: null,
                error: null,
              },
            }),
          },
          $COMMIT_ERR: {
            reduce: (snap, ev) => performRollback(snap.context, 'failed', ev.error),
          },
        },
      },
      committed: {
        on: {
          REQUEST: {
            reduce: (snap, ev, meta) =>
              enterUndoOrCommit(
                { ...snap.context, result: null, error: null },
                ev.payload,
                meta.now,
              ),
          },
        },
      },
      rolled_back: {
        on: {
          REQUEST: {
            reduce: (snap, ev, meta) => {
              if (!requireConfirm) {
                return enterUndoOrCommit(snap.context, ev.payload, meta.now);
              }
              return {
                target: 'confirming',
                reenter: true,
                context: { ...snap.context, payload: ev.payload, error: null },
              };
            },
          },
        },
      },
      failed: {
        on: {
          RETRY: {
            guard: (snap) => snap.context.payload !== null,
            target: 'committing',
            reduce: (snap, _ev, meta) => {
              const payload = snap.context.payload;
              if (payload === null) {
                return {};
              }
              const baseline = options.getBaseline ? options.getBaseline() : null;
              const optimistic = options.buildOptimistic
                ? options.buildOptimistic(payload, baseline)
                : null;
              if (options.onApplyOptimistic && optimistic !== null) {
                options.onApplyOptimistic(optimistic);
              }
              return {
                context: {
                  ...snap.context,
                  optimisticData: optimistic,
                  checkpoint: createOptimisticCheckpoint<TResult | null>(
                    baseline,
                    optimistic,
                    meta.now,
                  ),
                  error: null,
                },
                effects: [commitInvokeEffect()],
              };
            },
          },
        },
      },
    },
    onAny: {
      RESET: {
        target: 'idle',
        reenter: true,
        reduce: () => ({
          context: {
            payload: null,
            optimisticData: null,
            checkpoint: null,
            result: null,
            error: null,
          },
          effects: [
            cancelEffect(confirmTimerId),
            cancelEffect(graceTimerId),
            cancelEffect(commitInvokeId),
          ],
        }),
      },
    },
  };

  return createDecisionMachine(definition, options);
}
