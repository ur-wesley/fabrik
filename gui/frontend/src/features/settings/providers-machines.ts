import {
  createDecisionMachine,
  errorMessageOf,
  invokeTask,
  notifyEffect,
} from '../../lib/decision-machine';

export interface QueuedSaveItem {
  readonly run: () => Promise<void>;
  readonly resolve: (ok: boolean) => void;
}

type SaveQueueState = 'idle' | 'saving';

interface SaveQueueContext {
  readonly active: QueuedSaveItem | null;
  readonly pending: readonly QueuedSaveItem[];
  readonly error: string | null;
}

type SaveQueueEvent =
  | { readonly type: 'ENQUEUE'; readonly item: QueuedSaveItem }
  | { readonly type: 'SET_ERROR'; readonly error: string | null }
  | { readonly type: '$DONE' }
  | { readonly type: '$FAILED'; readonly error: string };

const INVOKE_ID = 'providers-save:invoke';

/**
 * Serializes settings save mutations in strict FIFO order without mutable
 * promise-chain closures, exposing reactive `saving()` and `error()` state.
 */
export function createSerializedSaveMachine(id: string) {
  const runItem = (item: QueuedSaveItem) =>
    invokeTask<SaveQueueContext, SaveQueueEvent, void>({
      id: INVOKE_ID,
      scope: 'machine',
      run: () => item.run(),
      onOk: () => ({ type: '$DONE' }),
      onErr: (err) => ({ type: '$FAILED', error: errorMessageOf(err) }),
    });

  const advanceOrIdle = (pending: readonly QueuedSaveItem[], error: string | null) => {
    const [next, ...rest] = pending;
    if (next === undefined) {
      return {
        target: 'idle' as const,
        context: { active: null, pending: [] as readonly QueuedSaveItem[], error },
      };
    }
    return {
      target: 'saving' as const,
      reenter: true,
      context: { active: next, pending: rest, error: null },
      effects: [runItem(next)],
    };
  };

  const machine = createDecisionMachine<SaveQueueState, SaveQueueContext, SaveQueueEvent>({
    id,
    initial: 'idle',
    initialContext: () => ({ active: null, pending: [], error: null }),
    states: {
      idle: {
        on: {
          ENQUEUE: {
            target: 'saving',
            reduce: (_snap, ev) => ({
              context: { active: ev.item, pending: [], error: null },
              effects: [runItem(ev.item)],
            }),
          },
        },
      },
      saving: {
        on: {
          ENQUEUE: {
            reduce: (snap, ev) => ({
              context: { ...snap.context, pending: [...snap.context.pending, ev.item] },
            }),
          },
          $DONE: {
            reduce: (snap) => {
              const finished = snap.context.active;
              const nextReduction = advanceOrIdle(snap.context.pending, null);
              return finished === null
                ? nextReduction
                : {
                    ...nextReduction,
                    effects: [
                      notifyEffect(() => finished.resolve(true), `${id}:resolve`),
                      ...(nextReduction.effects ?? []),
                    ],
                  };
            },
          },
          $FAILED: {
            reduce: (snap, ev) => {
              const finished = snap.context.active;
              const nextReduction = advanceOrIdle(snap.context.pending, ev.error);
              return finished === null
                ? nextReduction
                : {
                    ...nextReduction,
                    effects: [
                      notifyEffect(() => finished.resolve(false), `${id}:resolve-err`),
                      ...(nextReduction.effects ?? []),
                    ],
                  };
            },
          },
        },
      },
    },
    onAny: {
      SET_ERROR: {
        reduce: (snap, ev) => ({
          context: { ...snap.context, error: ev.error },
        }),
      },
    },
  });

  return {
    machine,
    saving: () => machine.status() === 'saving',
    error: () => machine.context().error,
    setError: (error: string | null) => {
      machine.send({ type: 'SET_ERROR', error });
    },
    enqueue: (run: () => Promise<void>): Promise<boolean> =>
      new Promise<boolean>((resolve) => {
        machine.send({ type: 'ENQUEUE', item: { run, resolve } });
      }),
  };
}
