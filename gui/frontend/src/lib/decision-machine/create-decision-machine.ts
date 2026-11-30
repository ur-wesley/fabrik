import { batch, createSignal, getOwner, onCleanup, untrack } from 'solid-js';
import { match, R } from '@ur-wesley/ts-prelude/match';
import { none, some, type Option } from '@ur-wesley/ts-prelude/option';
import {
  err,
  errAsync,
  fromThrowable,
  ok,
  okAsync,
  ResultAsync,
  type Result,
} from '@ur-wesley/ts-prelude/result';
import { createEffectRunner } from './effects';
import {
  attachBrowserListeners,
  readNavigatorOnline,
  type CreateDecisionMachineOptions,
  type DecisionMachineInstance,
  type Waiter,
} from './machine-runtime-helpers';
import {
  clearPersistedStorage,
  parsePersistedSnapshot,
  persistToStorage,
  rehydrateFromStorage,
  type RehydrateOutcome,
} from './persistence';
import { CooldownGate, systemClock, systemScheduler } from './resilience';
import { canTransition, runDispatchBatch } from './transitions';
import type {
  MachineDefinition,
  MachineEvent,
  MachineFault,
  MachineSnapshot,
  SendResult,
  TransitionTraceEntry,
} from './types';
import {
  SYSTEM_EVENT_OFFLINE,
  SYSTEM_EVENT_ONLINE,
  SYSTEM_EVENT_REHYDRATED,
  waitFailureToError,
  type WaitForFailure,
} from './types';
export type {
  CreateDecisionMachineOptions,
  DecisionMachineInstance,
} from './machine-runtime-helpers';
export { isMachineDisposedError, MachineDisposedError, type WaitForFailure } from './types';

export function createDecisionMachine<TState extends string, TContext, TEvent extends MachineEvent>(
  definition: MachineDefinition<TState, TContext, TEvent>,
  options: CreateDecisionMachineOptions<TState, TContext, TEvent> = {},
): DecisionMachineInstance<TState, TContext, TEvent> {
  const clock = options.clock ?? systemClock;
  const scheduler = options.scheduler ?? systemScheduler;
  const traceLimit = Math.max(1, options.traceLimit ?? 50);
  const cooldownGate = new CooldownGate();

  let initialSnapshot: MachineSnapshot<TState, TContext> = {
    status: definition.initial,
    context: definition.initialContext(),
    generation: 1,
    updatedAt: clock.now(),
  };
  let initialOutcome: RehydrateOutcome | 'none' = 'none';
  let initialFault: MachineFault | null = null;

  if (options.persistence !== undefined) {
    const rehydrated = rehydrateFromStorage(options.persistence, clock.now());
    initialOutcome = rehydrated.outcome;
    if (rehydrated.snapshot !== null) {
      initialSnapshot = rehydrated.snapshot;
    } else if (rehydrated.outcome === 'corrupt') {
      initialFault = {
        kind: 'rehydrate_corrupt',
        reason: rehydrated.reason ?? 'unknown persistence error',
      };
    }
  }

  const [snapshot, setSnapshot] = createSignal<MachineSnapshot<TState, TContext>>(initialSnapshot);
  const [pendingCount, setPendingCount] = createSignal(0);
  const [online, setOnline] = createSignal(options.initialOnline ?? readNavigatorOnline(true));
  const [lastFault, setLastFault] = createSignal<MachineFault | null>(initialFault);
  const [rehydrateOutcome, setRehydrateOutcome] = createSignal<RehydrateOutcome | 'none'>(
    initialOutcome,
  );
  const [trace, setTrace] = createSignal<readonly TransitionTraceEntry[]>([]);

  if (initialFault !== null) {
    options.onFault?.(initialFault);
  }

  let disposed = false;
  let draining = false;
  const externalQueue: TEvent[] = [];
  const waiters = new Set<Waiter<TState, TContext>>();

  const settleWaiter = (
    waiter: Waiter<TState, TContext>,
    result: Result<MachineSnapshot<TState, TContext>, WaitForFailure>,
  ): void => {
    waiters.delete(waiter);
    if (waiter.timer !== undefined) {
      scheduler.clearTimeout(waiter.timer);
    }
    waiter.settle(result);
  };

  const notifyWaiters = (nextSnap: MachineSnapshot<TState, TContext>): void => {
    for (const waiter of waiters) {
      const check = fromThrowable(
        () => waiter.predicate(nextSnap),
        (error): WaitForFailure => ({ kind: 'predicate_error', machineId: definition.id, error }),
      )();
      if (check.isErr()) {
        settleWaiter(waiter, err(check.error));
      } else if (check.value) {
        settleWaiter(waiter, ok(nextSnap));
      }
    }
  };

  const recordFault = (fault: MachineFault): void => {
    setLastFault(fault);
    options.onFault?.(fault);
  };

  const persistSnapshot = (snap: MachineSnapshot<TState, TContext>): void => {
    if (options.persistence !== undefined) {
      persistToStorage(options.persistence, snap, clock.now());
    }
  };

  const runner = createEffectRunner<TState, TContext, TEvent>({
    scheduler,
    random: options.random,
    getGeneration: () => snapshot().generation,
    dispatch: (event) => {
      void send(event);
    },
    onPersist: persistSnapshot,
    onFault: recordFault,
    onPendingChange: (count) => {
      setPendingCount(count);
    },
  });

  const processEvent = (event: TEvent): SendResult => {
    const prev = snapshot();
    const now = clock.now();
    const result = runDispatchBatch(definition, prev, event, {
      meta: { now, online: online() },
      cooldownGate,
    });

    for (const fault of result.faults) {
      recordFault(fault);
    }

    if (!result.accepted) {
      return {
        accepted: false,
        reason: result.reason ?? 'unhandled',
        fault: result.faults[0],
      };
    }

    const nextSnap = result.snapshot;
    const stateChanged = nextSnap.generation !== prev.generation || nextSnap.status !== prev.status;

    const entry: TransitionTraceEntry = {
      from: prev.status,
      to: nextSnap.status,
      eventType: event.type,
      generation: nextSnap.generation,
      timestamp: now,
      changed: stateChanged,
    };

    batch(() => {
      setSnapshot(() => nextSnap);
      setTrace((prevTrace) => {
        const nextTrace = [...prevTrace, entry];
        return nextTrace.length > traceLimit
          ? nextTrace.slice(nextTrace.length - traceLimit)
          : nextTrace;
      });
    });

    options.onTransition?.(entry, nextSnap);

    if (stateChanged) {
      runner.cancelStateScoped(nextSnap.generation);
    }

    if (definition.persistOnTransition) {
      persistSnapshot(nextSnap);
    }

    for (const scheduled of result.effects) {
      if (disposed) {
        break;
      }
      const isStateScoped =
        scheduled.effect.kind === 'invoke' ||
        scheduled.effect.kind === 'delay' ||
        scheduled.effect.kind === 'debounce';
      const scope = isStateScoped ? (scheduled.effect.scope ?? 'state') : 'machine';
      if (scope === 'state' && scheduled.generation !== nextSnap.generation) {
        continue;
      }
      runner.run(scheduled.effect, scheduled.snapshot, scheduled.generation);
    }

    notifyWaiters(nextSnap);

    if (result.reason === 'loop_limit') {
      return {
        accepted: false,
        reason: 'loop_limit',
        fault: result.faults.find((f) => f.kind === 'loop_limit_exceeded'),
      };
    }

    return { accepted: true, steps: result.steps };
  };

  const send = (event: TEvent): SendResult =>
    untrack(() => {
      if (disposed) {
        return { accepted: false, reason: 'disposed' };
      }
      if (draining) {
        externalQueue.push(event);
        return { accepted: true, steps: 0 };
      }
      draining = true;
      let firstResult: SendResult;
      try {
        firstResult = processEvent(event);
        while (externalQueue.length > 0) {
          if (disposed) {
            break;
          }
          const queued = externalQueue.shift();
          if (queued !== undefined) {
            processEvent(queued);
          }
        }
      } finally {
        draining = false;
      }
      return firstResult;
    });

  const canSend = (event: TEvent): boolean => {
    if (disposed) {
      return false;
    }
    return canTransition(definition, snapshot(), event, {
      meta: { now: clock.now(), online: online() },
      cooldownGate,
    });
  };

  const matches = (...states: readonly TState[]): boolean => states.includes(snapshot().status);

  const reset = (nextContext?: TContext): void => {
    untrack(() => {
      if (disposed) {
        return;
      }
      const currentGen = snapshot().generation;
      cooldownGate.clear();
      const nextSnap: MachineSnapshot<TState, TContext> = {
        status: definition.initial,
        context: nextContext ?? definition.initialContext(),
        generation: currentGen + 1,
        updatedAt: clock.now(),
      };
      runner.cancelStateScoped(nextSnap.generation);
      batch(() => {
        setSnapshot(() => nextSnap);
        setLastFault(null);
      });
      if (definition.persistOnTransition) {
        persistSnapshot(nextSnap);
      }
      notifyWaiters(nextSnap);
    });
  };

  const clearPersisted = (): void => {
    untrack(() => {
      if (options.persistence !== undefined) {
        clearPersistedStorage(options.persistence.storageKey);
        setRehydrateOutcome('missing');
      }
    });
  };

  const waitForResult = (
    predicate: (snap: MachineSnapshot<TState, TContext>) => boolean,
    timeoutMs?: number,
  ): ResultAsync<MachineSnapshot<TState, TContext>, WaitForFailure> =>
    untrack(() => {
      const current = snapshot();
      const check = fromThrowable(
        () => predicate(current),
        (error): WaitForFailure => ({ kind: 'predicate_error', machineId: definition.id, error }),
      )();
      if (check.isErr()) {
        return errAsync(check.error);
      }
      if (check.value) {
        return okAsync(current);
      }
      if (disposed) {
        return errAsync({ kind: 'disposed', machineId: definition.id, alreadyDisposed: true });
      }
      return new ResultAsync(
        new Promise<Result<MachineSnapshot<TState, TContext>, WaitForFailure>>((resolve) => {
          const waiter: Waiter<TState, TContext> = {
            predicate,
            settle: resolve,
            timer:
              timeoutMs !== undefined && timeoutMs > 0
                ? scheduler.setTimeout(() => {
                    waiters.delete(waiter);
                    resolve(err({ kind: 'timeout', machineId: definition.id, timeoutMs }));
                  }, timeoutMs)
                : undefined,
          };
          waiters.add(waiter);
        }),
      );
    });

  const waitFor = async (
    predicate: (snap: MachineSnapshot<TState, TContext>) => boolean,
    timeoutMs?: number,
  ): Promise<MachineSnapshot<TState, TContext>> =>
    match(await waitForResult(predicate, timeoutMs))
      .with(R.ok(), ({ value }) => value)
      .with(R.err(), ({ error }) => {
        throw waitFailureToError(error);
      })
      .exhaustive();

  const tryWaitFor = async (
    predicate: (snap: MachineSnapshot<TState, TContext>) => boolean,
    timeoutMs?: number,
  ): Promise<Option<MachineSnapshot<TState, TContext>>> =>
    match(await waitForResult(predicate, timeoutMs))
      .with(R.ok(), ({ value }) => some(value))
      .with(R.err(), ({ error }) => {
        if (error.kind === 'disposed') {
          return none();
        }
        throw waitFailureToError(error);
      })
      .exhaustive();

  const unbindBrowser = attachBrowserListeners({
    onOnline: () => {
      setOnline(true);
      const ev = options.buildSystemEvent?.(SYSTEM_EVENT_ONLINE);
      if (ev !== undefined && ev !== null) {
        send(ev);
      }
    },
    onOffline: () => {
      setOnline(false);
      const ev = options.buildSystemEvent?.(SYSTEM_EVENT_OFFLINE);
      if (ev !== undefined && ev !== null) {
        send(ev);
      }
    },
    onStorage: options.persistence?.syncCrossTab
      ? (ev: StorageEvent) => {
          const persistenceCfg = options.persistence;
          if (persistenceCfg === undefined || ev.key !== persistenceCfg.storageKey || disposed) {
            return;
          }
          const parsed = parsePersistedSnapshot(ev.newValue, persistenceCfg, clock.now());
          if (parsed.snapshot === null) {
            return;
          }
          const synced = parsed.snapshot;
          runner.cancelStateScoped(snapshot().generation + 1);
          batch(() => {
            setSnapshot((prev) => ({
              ...synced,
              generation: prev.generation + 1,
            }));
            setRehydrateOutcome(parsed.outcome);
          });
          const sysEv = options.buildSystemEvent?.(SYSTEM_EVENT_REHYDRATED);
          if (sysEv !== undefined && sysEv !== null) {
            send(sysEv);
          }
        }
      : undefined,
  });

  const dispose = (): void => {
    if (disposed) {
      return;
    }
    disposed = true;
    externalQueue.length = 0;
    runner.dispose();
    unbindBrowser();
    for (const waiter of waiters) {
      settleWaiter(
        waiter,
        err({ kind: 'disposed', machineId: definition.id, alreadyDisposed: false }),
      );
    }
  };

  if (getOwner() !== null) {
    onCleanup(dispose);
  }

  return {
    status: () => snapshot().status,
    context: () => snapshot().context,
    snapshot,
    isPending: () => pendingCount() > 0,
    online,
    lastFault,
    rehydrateOutcome,
    trace,
    send,
    canSend,
    matches,
    reset,
    clearPersisted,
    waitFor,
    waitForResult,
    tryWaitFor,
    dispose,
  };
}
