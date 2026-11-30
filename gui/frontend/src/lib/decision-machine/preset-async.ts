import {
  createDecisionMachine,
  type CreateDecisionMachineOptions,
  type DecisionMachineInstance,
} from './create-decision-machine';
import type { AsyncTaskReturn, MachineDefinition, RetryPolicy } from './types';
import {
  cancelEffect,
  errorMessageOf,
  invokeTask,
  SYSTEM_EVENT_OFFLINE,
  SYSTEM_EVENT_ONLINE,
} from './types';

export type AsyncDecisionState =
  | 'idle'
  | 'loading'
  | 'ready'
  | 'revalidating'
  | 'degraded'
  | 'error';

export interface AsyncDecisionContext<TInput, TData> {
  readonly input: TInput | null;
  readonly data: TData | null;
  readonly error: string | null;
  readonly offline: boolean;
  readonly lastLoadedAt: number | null;
}

export type AsyncDecisionEvent<TInput, TData> =
  | { readonly type: 'LOAD'; readonly input: TInput; readonly force?: boolean }
  | { readonly type: 'RETRY' }
  | { readonly type: 'CANCEL' }
  | { readonly type: 'RESET' }
  | { readonly type: 'ONLINE' }
  | { readonly type: 'OFFLINE' }
  | { readonly type: '$OK'; readonly data: TData }
  | { readonly type: '$ERR'; readonly error: string }
  | { readonly type: '$TIMEOUT' };

export interface AsyncDecisionPresetOptions<TInput, TData> extends Omit<
  CreateDecisionMachineOptions<
    AsyncDecisionState,
    AsyncDecisionContext<TInput, TData>,
    AsyncDecisionEvent<TInput, TData>
  >,
  'buildSystemEvent'
> {
  readonly id: string;
  readonly run: (input: TInput, signal: AbortSignal, attempt: number) => AsyncTaskReturn<TData>;
  readonly initialData?: TData | null;
  readonly retry?: RetryPolicy;
  readonly timeoutMs?: number;
  readonly cooldownMs?: number;
  readonly autoRetryOnOnline?: boolean;
  readonly offlineFallback?: (input: TInput, prevData: TData | null) => TData | null;
}

export function createAsyncDecisionPreset<TInput, TData>(
  options: AsyncDecisionPresetOptions<TInput, TData>,
): DecisionMachineInstance<
  AsyncDecisionState,
  AsyncDecisionContext<TInput, TData>,
  AsyncDecisionEvent<TInput, TData>
> {
  const invokeId = `${options.id}:async`;

  const makeLoadEffect = () =>
    invokeTask<AsyncDecisionContext<TInput, TData>, AsyncDecisionEvent<TInput, TData>, TData>({
      id: invokeId,
      cancelPrevious: true,
      timeoutMs: options.timeoutMs,
      retry: options.retry,
      run: (ctx, signal, attempt) => {
        if (ctx.input === null) {
          throw new Error('Missing input for async decision');
        }
        return options.run(ctx.input, signal, attempt);
      },
      onOk: (data) => ({ type: '$OK', data }),
      onErr: (err) => ({ type: '$ERR', error: errorMessageOf(err) }),
      onTimeout: () => ({ type: '$TIMEOUT' }),
    });

  const startLoad = (prev: AsyncDecisionContext<TInput, TData>, input: TInput, online: boolean) => {
    if (!online) {
      const fallback = options.offlineFallback
        ? options.offlineFallback(input, prev.data)
        : prev.data;
      if (fallback !== null) {
        return {
          target: 'degraded' as const,
          reenter: true,
          context: {
            ...prev,
            input,
            data: fallback,
            error: 'Offline: showing fallback data',
            offline: true,
          },
        };
      }
      return {
        target: 'error' as const,
        reenter: true,
        context: { ...prev, input, error: 'Offline: network unavailable', offline: true },
      };
    }
    const target: AsyncDecisionState = prev.data !== null ? 'revalidating' : 'loading';
    return {
      target,
      reenter: true,
      context: { ...prev, input, error: null, offline: false },
      effects: [makeLoadEffect()],
    };
  };

  const retryFromContext = (prev: AsyncDecisionContext<TInput, TData>, online: boolean) => {
    if (prev.input === null) {
      return {};
    }
    return startLoad(prev, prev.input, online);
  };

  const activeHandlers = {
    LOAD: {
      cooldownMs: options.cooldownMs,
      reduce: (
        snap: { readonly context: AsyncDecisionContext<TInput, TData> },
        ev: Extract<AsyncDecisionEvent<TInput, TData>, { readonly type: 'LOAD' }>,
        meta: { readonly online: boolean },
      ) => startLoad(snap.context, ev.input, meta.online),
    },
    CANCEL: {
      reduce: (snap: { readonly context: AsyncDecisionContext<TInput, TData> }) => ({
        target: (snap.context.data !== null ? 'ready' : 'idle') as AsyncDecisionState,
        context: { ...snap.context, error: null },
        effects: [cancelEffect(invokeId)],
      }),
    },
    $OK: {
      target: 'ready' as const,
      reduce: (
        snap: { readonly context: AsyncDecisionContext<TInput, TData> },
        ev: Extract<AsyncDecisionEvent<TInput, TData>, { readonly type: '$OK' }>,
        meta: { readonly now: number },
      ) => ({
        context: {
          ...snap.context,
          data: ev.data,
          error: null,
          offline: false,
          lastLoadedAt: meta.now,
        },
      }),
    },
    $ERR: {
      reduce: (
        snap: { readonly context: AsyncDecisionContext<TInput, TData> },
        ev: Extract<AsyncDecisionEvent<TInput, TData>, { readonly type: '$ERR' }>,
      ) => ({
        target: (snap.context.data !== null ? 'degraded' : 'error') as AsyncDecisionState,
        context: { ...snap.context, error: ev.error },
      }),
    },
    $TIMEOUT: {
      reduce: (snap: { readonly context: AsyncDecisionContext<TInput, TData> }) => ({
        target: (snap.context.data !== null ? 'degraded' : 'error') as AsyncDecisionState,
        context: { ...snap.context, error: 'Request timed out' },
      }),
    },
  };

  const definition: MachineDefinition<
    AsyncDecisionState,
    AsyncDecisionContext<TInput, TData>,
    AsyncDecisionEvent<TInput, TData>
  > = {
    id: options.id,
    initial: 'idle',
    initialContext: () => ({
      input: null,
      data: options.initialData ?? null,
      error: null,
      offline: false,
      lastLoadedAt: null,
    }),
    states: {
      idle: {
        on: {
          LOAD: activeHandlers.LOAD,
        },
      },
      loading: { on: activeHandlers },
      revalidating: { on: activeHandlers },
      ready: {
        on: {
          LOAD: activeHandlers.LOAD,
          RETRY: {
            guard: (snap) => snap.context.input !== null,
            reduce: (snap, _ev, meta) => retryFromContext(snap.context, meta.online),
          },
        },
      },
      degraded: {
        on: {
          LOAD: activeHandlers.LOAD,
          RETRY: {
            guard: (snap) => snap.context.input !== null,
            reduce: (snap, _ev, meta) => retryFromContext(snap.context, meta.online),
          },
          ONLINE: {
            guard: (snap) => options.autoRetryOnOnline !== false && snap.context.input !== null,
            reduce: (snap, _ev, meta) => retryFromContext(snap.context, meta.online),
          },
        },
      },
      error: {
        on: {
          LOAD: activeHandlers.LOAD,
          RETRY: {
            guard: (snap) => snap.context.input !== null,
            reduce: (snap, _ev, meta) => retryFromContext(snap.context, meta.online),
          },
          ONLINE: {
            guard: (snap) => options.autoRetryOnOnline !== false && snap.context.input !== null,
            reduce: (snap, _ev, meta) => retryFromContext(snap.context, meta.online),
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
            input: null,
            data: options.initialData ?? null,
            error: null,
            offline: false,
            lastLoadedAt: null,
          },
          effects: [cancelEffect(invokeId)],
        }),
      },
      OFFLINE: {
        reduce: (snap) => ({
          context: { ...snap.context, offline: true },
        }),
      },
    },
  };

  return createDecisionMachine(definition, {
    ...options,
    buildSystemEvent: (kind) => {
      if (kind === SYSTEM_EVENT_ONLINE) {
        return { type: 'ONLINE' };
      }
      if (kind === SYSTEM_EVENT_OFFLINE) {
        return { type: 'OFFLINE' };
      }
      return null;
    },
  });
}
