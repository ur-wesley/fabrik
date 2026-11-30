import {
  createDecisionMachine,
  type CreateDecisionMachineOptions,
  type DecisionMachineInstance,
} from './create-decision-machine';
import type { AsyncTaskReturn } from './types';
import { cancelEffect, debounceEffect, errorMessageOf, invokeTask } from './types';

export type DebouncedSearchState = 'idle' | 'debouncing' | 'loading' | 'ready' | 'error';

export interface DebouncedSearchContext<TInput, TResult> {
  readonly input: TInput | null;
  readonly data: TResult;
  readonly error: string | null;
}

export type DebouncedSearchEvent<TInput, TResult> =
  | { readonly type: 'SEARCH'; readonly input: TInput }
  | { readonly type: 'CLEAR' }
  | { readonly type: '$RUN'; readonly input: TInput }
  | { readonly type: '$OK'; readonly data: TResult }
  | { readonly type: '$ERR'; readonly error: string };

export interface DebouncedSearchPresetOptions<TInput, TResult> extends Omit<
  CreateDecisionMachineOptions<
    DebouncedSearchState,
    DebouncedSearchContext<TInput, TResult>,
    DebouncedSearchEvent<TInput, TResult>
  >,
  'buildSystemEvent'
> {
  readonly id: string;
  readonly debounceMs?: number;
  readonly initialData: TResult;
  readonly run: (input: TInput, signal: AbortSignal) => AsyncTaskReturn<TResult>;
}

export interface DebouncedSearchHandle<TInput, TResult> {
  readonly machine: DecisionMachineInstance<
    DebouncedSearchState,
    DebouncedSearchContext<TInput, TResult>,
    DebouncedSearchEvent<TInput, TResult>
  >;
  readonly data: () => TResult;
  readonly loading: () => boolean;
  readonly error: () => string | null;
  readonly search: (input: TInput) => void;
  readonly clear: () => void;
}

export function createDebouncedSearchPreset<TInput, TResult>(
  options: DebouncedSearchPresetOptions<TInput, TResult>,
): DebouncedSearchHandle<TInput, TResult> {
  const debounceId = `${options.id}:debounce`;
  const invokeId = `${options.id}:invoke`;
  const debounceMs = Math.max(0, options.debounceMs ?? 120);

  const invokeSearch = (input: TInput) =>
    invokeTask<
      DebouncedSearchContext<TInput, TResult>,
      DebouncedSearchEvent<TInput, TResult>,
      TResult
    >({
      id: invokeId,
      cancelPrevious: true,
      run: (_ctx, signal) => options.run(input, signal),
      onOk: (data) => ({ type: '$OK', data }),
      onErr: (err) => ({ type: '$ERR', error: errorMessageOf(err) }),
    });

  const scheduleOrRun = (prev: DebouncedSearchContext<TInput, TResult>, input: TInput) => {
    if (debounceMs === 0) {
      return {
        target: 'loading' as const,
        reenter: true,
        context: { ...prev, input, error: null },
        effects: [cancelEffect(debounceId), invokeSearch(input)],
      };
    }
    return {
      target: 'debouncing' as const,
      reenter: true,
      context: { ...prev, input, error: null },
      effects: [
        cancelEffect(invokeId),
        debounceEffect<DebouncedSearchEvent<TInput, TResult>>({
          id: debounceId,
          ms: debounceMs,
          event: { type: '$RUN', input },
        }),
      ],
    };
  };

  const machine = createDecisionMachine<
    DebouncedSearchState,
    DebouncedSearchContext<TInput, TResult>,
    DebouncedSearchEvent<TInput, TResult>
  >(
    {
      id: options.id,
      initial: 'idle',
      initialContext: () => ({
        input: null,
        data: options.initialData,
        error: null,
      }),
      states: {
        idle: {
          on: {
            SEARCH: {
              reduce: (snap, ev) => scheduleOrRun(snap.context, ev.input),
            },
          },
        },
        debouncing: {
          on: {
            SEARCH: {
              reduce: (snap, ev) => scheduleOrRun(snap.context, ev.input),
            },
            $RUN: {
              target: 'loading',
              reduce: (snap, ev) => ({
                context: { ...snap.context, input: ev.input, error: null },
                effects: [invokeSearch(ev.input)],
              }),
            },
          },
        },
        loading: {
          on: {
            SEARCH: {
              reduce: (snap, ev) => scheduleOrRun(snap.context, ev.input),
            },
            $OK: {
              target: 'ready',
              reduce: (snap, ev) => ({
                context: { ...snap.context, data: ev.data, error: null },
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
        ready: {
          on: {
            SEARCH: {
              reduce: (snap, ev) => scheduleOrRun(snap.context, ev.input),
            },
          },
        },
        error: {
          on: {
            SEARCH: {
              reduce: (snap, ev) => scheduleOrRun(snap.context, ev.input),
            },
          },
        },
      },
      onAny: {
        CLEAR: {
          target: 'idle',
          reenter: true,
          reduce: () => ({
            context: { input: null, data: options.initialData, error: null },
            effects: [cancelEffect(debounceId), cancelEffect(invokeId)],
          }),
        },
      },
    },
    options,
  );

  return {
    machine,
    data: () => machine.context().data,
    loading: () => machine.status() === 'loading',
    error: () => machine.context().error,
    search: (input: TInput) => {
      machine.send({ type: 'SEARCH', input });
    },
    clear: () => {
      machine.send({ type: 'CLEAR' });
    },
  };
}
