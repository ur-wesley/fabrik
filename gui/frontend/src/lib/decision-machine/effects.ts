import { fromThrowable } from '@ur-wesley/ts-prelude/result';
import { assertNever } from '@ur-wesley/ts-prelude/types';
import { computeRetryDelayMs, shouldRetryAttempt, systemScheduler } from './resilience';
import type {
  DelayEffect,
  DebounceEffect,
  EffectScope,
  InvokeEffect,
  MachineEffect,
  MachineEvent,
  MachineFault,
  MachineSnapshot,
  Scheduler,
} from './types';
import { errorMessageOf } from './types';

type TimerHandle = ReturnType<typeof setTimeout>;

interface ActiveInvoke {
  readonly id: string;
  readonly generation: number;
  readonly scope: EffectScope;
  readonly controller: AbortController;
  timeoutTimer?: TimerHandle;
  retryTimer?: TimerHandle;
  cancelledExplicitly: boolean;
}

interface ActiveTimer {
  readonly id: string;
  readonly generation: number;
  readonly scope: EffectScope;
  readonly timer: TimerHandle;
}

export interface EffectRunnerOptions<TState extends string, TContext, TEvent extends MachineEvent> {
  readonly scheduler?: Scheduler;
  readonly random?: () => number;
  readonly getGeneration: () => number;
  readonly dispatch: (event: TEvent) => void;
  readonly onPersist: (snapshot: MachineSnapshot<TState, TContext>) => void;
  readonly onFault: (fault: MachineFault) => void;
  readonly onPendingChange?: (pendingCount: number) => void;
}

export interface EffectRunner<TState extends string, TContext, TEvent extends MachineEvent> {
  readonly run: (
    effect: MachineEffect<TContext, TEvent>,
    snapshot: MachineSnapshot<TState, TContext>,
    generation: number,
  ) => void;
  readonly cancelById: (id: string) => void;
  readonly cancelStateScoped: (activeGeneration: number) => void;
  readonly dispose: () => void;
  readonly pendingCount: () => number;
}

export function createEffectRunner<TState extends string, TContext, TEvent extends MachineEvent>(
  options: EffectRunnerOptions<TState, TContext, TEvent>,
): EffectRunner<TState, TContext, TEvent> {
  const scheduler = options.scheduler ?? systemScheduler;
  const random = options.random ?? Math.random;
  const activeInvokes = new Map<string, ActiveInvoke>();
  const activeDelays = new Map<string, ActiveTimer>();
  const activeDebounces = new Map<string, ActiveTimer>();
  let disposed = false;

  const notifyPending = (): void => {
    options.onPendingChange?.(activeInvokes.size);
  };

  const clearInvokeTimers = (entry: ActiveInvoke): void => {
    if (entry.timeoutTimer !== undefined) {
      scheduler.clearTimeout(entry.timeoutTimer);
      entry.timeoutTimer = undefined;
    }
    if (entry.retryTimer !== undefined) {
      scheduler.clearTimeout(entry.retryTimer);
      entry.retryTimer = undefined;
    }
  };

  const stopInvoke = (id: string, explicit: boolean): void => {
    const entry = activeInvokes.get(id);
    if (entry === undefined) {
      return;
    }
    entry.cancelledExplicitly = explicit;
    clearInvokeTimers(entry);
    activeInvokes.delete(id);
    entry.controller.abort();
    notifyPending();
  };

  const stopTimer = (map: Map<string, ActiveTimer>, id: string): void => {
    const entry = map.get(id);
    if (entry === undefined) {
      return;
    }
    scheduler.clearTimeout(entry.timer);
    map.delete(id);
  };

  const cancelById = (id: string): void => {
    stopInvoke(id, true);
    stopTimer(activeDelays, id);
    stopTimer(activeDebounces, id);
  };

  const isStillValid = (scope: EffectScope, generation: number): boolean => {
    if (disposed) {
      return false;
    }
    if (scope === 'machine') {
      return true;
    }
    return options.getGeneration() === generation;
  };

  const runInvokeAttempt = async (params: {
    readonly effect: InvokeEffect<TContext, TEvent>;
    readonly entry: ActiveInvoke;
    readonly ctx: TContext;
    readonly attempt: number;
  }): Promise<void> => {
    const { effect, entry, ctx, attempt } = params;
    if (!isStillValid(entry.scope, entry.generation) || entry.controller.signal.aborted) {
      return;
    }

    let timedOut = false;
    const attemptController = new AbortController();
    const onParentAbort = (): void => {
      attemptController.abort();
    };
    entry.controller.signal.addEventListener('abort', onParentAbort, { once: true });

    if (effect.timeoutMs !== undefined && effect.timeoutMs > 0) {
      entry.timeoutTimer = scheduler.setTimeout(() => {
        timedOut = true;
        attemptController.abort();
      }, effect.timeoutMs);
    }

    const outcome = await effect.run(ctx, attemptController.signal, attempt);
    entry.controller.signal.removeEventListener('abort', onParentAbort);
    if (entry.timeoutTimer !== undefined) {
      scheduler.clearTimeout(entry.timeoutTimer);
      entry.timeoutTimer = undefined;
    }

    if (disposed || entry.controller.signal.aborted) {
      if (entry.cancelledExplicitly && outcome.kind === 'aborted' && outcome.event !== null) {
        if (isStillValid(entry.scope, entry.generation)) {
          options.dispatch(outcome.event);
        }
      }
      return;
    }

    if (!isStillValid(entry.scope, entry.generation)) {
      stopInvoke(effect.id, false);
      return;
    }

    if (timedOut) {
      const timeoutErr = new Error(`Effect "${effect.id}" timed out after ${effect.timeoutMs}ms`);
      if (shouldRetryAttempt(effect.retry, timeoutErr, attempt)) {
        scheduleRetry({ effect, entry, ctx, attempt, error: timeoutErr });
        return;
      }
      activeInvokes.delete(effect.id);
      notifyPending();
      const timeoutEvent = effect.onTimeout ? effect.onTimeout(ctx) : null;
      if (timeoutEvent !== null) {
        options.dispatch(timeoutEvent);
      }
      return;
    }

    if (outcome.kind === 'err' && shouldRetryAttempt(effect.retry, outcome.error, attempt)) {
      scheduleRetry({ effect, entry, ctx, attempt, error: outcome.error });
      return;
    }

    if (activeInvokes.get(effect.id) === entry) {
      activeInvokes.delete(effect.id);
      notifyPending();
    }

    if (outcome.event !== null) {
      options.dispatch(outcome.event);
    }
  };

  const scheduleRetry = (params: {
    readonly effect: InvokeEffect<TContext, TEvent>;
    readonly entry: ActiveInvoke;
    readonly ctx: TContext;
    readonly attempt: number;
    readonly error: unknown;
  }): void => {
    const { effect, entry, ctx, attempt } = params;
    if (effect.retry === undefined) {
      return;
    }
    const delayMs = computeRetryDelayMs(effect.retry, attempt, random());
    entry.retryTimer = scheduler.setTimeout(() => {
      entry.retryTimer = undefined;
      if (!isStillValid(entry.scope, entry.generation) || entry.controller.signal.aborted) {
        return;
      }
      void runInvokeAttempt({ effect, entry, ctx, attempt: attempt + 1 });
    }, delayMs);
  };

  const startInvoke = (
    effect: InvokeEffect<TContext, TEvent>,
    ctx: TContext,
    generation: number,
  ): void => {
    if (effect.cancelPrevious !== false) {
      stopInvoke(effect.id, false);
    }
    const scope = effect.scope ?? 'state';
    const entry: ActiveInvoke = {
      id: effect.id,
      generation,
      scope,
      controller: new AbortController(),
      cancelledExplicitly: false,
    };
    activeInvokes.set(effect.id, entry);
    notifyPending();
    void runInvokeAttempt({ effect, entry, ctx, attempt: 1 });
  };

  const startDelay = (effect: DelayEffect<TEvent>, generation: number): void => {
    stopTimer(activeDelays, effect.id);
    const scope = effect.scope ?? 'state';
    const timer = scheduler.setTimeout(
      () => {
        activeDelays.delete(effect.id);
        if (isStillValid(scope, generation)) {
          options.dispatch(effect.event);
        }
      },
      Math.max(0, effect.ms),
    );
    activeDelays.set(effect.id, { id: effect.id, generation, scope, timer });
  };

  const startDebounce = (effect: DebounceEffect<TEvent>, generation: number): void => {
    const existing = activeDebounces.get(effect.id);
    const scope = effect.scope ?? 'state';
    if (effect.leading) {
      if (existing !== undefined) {
        return;
      }
      if (isStillValid(scope, generation)) {
        options.dispatch(effect.event);
      }
      const timer = scheduler.setTimeout(
        () => {
          activeDebounces.delete(effect.id);
        },
        Math.max(0, effect.ms),
      );
      activeDebounces.set(effect.id, { id: effect.id, generation, scope, timer });
      return;
    }

    stopTimer(activeDebounces, effect.id);
    const timer = scheduler.setTimeout(
      () => {
        activeDebounces.delete(effect.id);
        if (isStillValid(scope, generation)) {
          options.dispatch(effect.event);
        }
      },
      Math.max(0, effect.ms),
    );
    activeDebounces.set(effect.id, { id: effect.id, generation, scope, timer });
  };

  const run = (
    effect: MachineEffect<TContext, TEvent>,
    snapshot: MachineSnapshot<TState, TContext>,
    generation: number,
  ): void => {
    if (disposed) {
      return;
    }
    switch (effect.kind) {
      case 'invoke':
        startInvoke(effect, snapshot.context, generation);
        return;
      case 'delay':
        startDelay(effect, generation);
        return;
      case 'debounce':
        startDebounce(effect, generation);
        return;
      case 'cancel':
        cancelById(effect.id);
        return;
      case 'persist':
        options.onPersist(snapshot);
        return;
      case 'notify': {
        const res = fromThrowable(
          () => effect.run(snapshot.context),
          (error): MachineFault => ({
            kind: 'effect_throw',
            effectId: effect.id ?? 'notify',
            message: errorMessageOf(error),
          }),
        )();
        if (res.isErr()) {
          options.onFault(res.error);
        }
        return;
      }
      case 'emit':
        options.dispatch(effect.event);
        return;
      default:
        assertNever(effect);
    }
  };

  const cancelStateScoped = (activeGeneration: number): void => {
    for (const [id, entry] of activeInvokes.entries()) {
      if (entry.scope === 'state' && entry.generation !== activeGeneration) {
        stopInvoke(id, false);
      }
    }
    for (const [id, entry] of activeDelays.entries()) {
      if (entry.scope === 'state' && entry.generation !== activeGeneration) {
        stopTimer(activeDelays, id);
      }
    }
    for (const [id, entry] of activeDebounces.entries()) {
      if (entry.scope === 'state' && entry.generation !== activeGeneration) {
        stopTimer(activeDebounces, id);
      }
    }
  };

  const dispose = (): void => {
    if (disposed) {
      return;
    }
    disposed = true;
    for (const id of activeInvokes.keys()) {
      stopInvoke(id, false);
    }
    for (const id of activeDelays.keys()) {
      stopTimer(activeDelays, id);
    }
    for (const id of activeDebounces.keys()) {
      stopTimer(activeDebounces, id);
    }
  };

  return {
    run,
    cancelById,
    cancelStateScoped,
    dispose,
    pendingCount: () => activeInvokes.size,
  };
}
