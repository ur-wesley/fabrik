import { match } from '@ur-wesley/ts-prelude/match';
import {
  fromPromise,
  matchResult,
  type Result,
  type ResultAsync,
} from '@ur-wesley/ts-prelude/result';

/** Error raised when `waitFor` is pending on or invoked after machine disposal. */
export class MachineDisposedError extends Error {
  readonly machineId: string;

  constructor(machineId: string, alreadyDisposed = false) {
    super(
      alreadyDisposed
        ? `Machine "${machineId}" is already disposed`
        : `Machine "${machineId}" disposed`,
    );
    this.name = 'MachineDisposedError';
    this.machineId = machineId;
  }
}

/** Type guard for `MachineDisposedError`. */
export function isMachineDisposedError(error: unknown): error is MachineDisposedError {
  return error instanceof MachineDisposedError;
}

/** Typed failure returned by `waitForResult` when waiting does not resolve to a snapshot. */
export type WaitForFailure =
  | { readonly kind: 'disposed'; readonly machineId: string; readonly alreadyDisposed: boolean }
  | { readonly kind: 'timeout'; readonly machineId: string; readonly timeoutMs: number }
  | { readonly kind: 'predicate_error'; readonly machineId: string; readonly error: unknown };

export function waitFailureToError(failure: WaitForFailure): Error {
  return match(failure)
    .with({ kind: 'disposed' }, (f) => new MachineDisposedError(f.machineId, f.alreadyDisposed))
    .with({ kind: 'timeout' }, (f) => new Error(`waitFor timed out after ${f.timeoutMs}ms`))
    .with({ kind: 'predicate_error' }, (f) =>
      f.error instanceof Error ? f.error : new Error(String(f.error)),
    )
    .exhaustive();
}

export interface MachineEvent {
  readonly type: string;
}

export interface Clock {
  now(): number;
}

export interface Scheduler {
  setTimeout(fn: () => void, ms: number): ReturnType<typeof setTimeout>;
  clearTimeout(id: ReturnType<typeof setTimeout>): void;
}

export type EffectScope = 'state' | 'machine';

export interface RetryPolicy {
  readonly maxAttempts: number;
  readonly baseDelayMs: number;
  readonly maxDelayMs?: number;
  readonly backoffFactor?: number;
  readonly jitterRatio?: number;
  readonly retryIf?: (error: unknown, attempt: number) => boolean;
}

export type InvokeOutcome<TEvent extends MachineEvent> =
  | { readonly kind: 'ok'; readonly event: TEvent | null }
  | { readonly kind: 'err'; readonly event: TEvent | null; readonly error: unknown }
  | { readonly kind: 'aborted'; readonly event: TEvent | null };

export interface InvokeEffect<TContext, TEvent extends MachineEvent> {
  readonly kind: 'invoke';
  readonly id: string;
  readonly scope?: EffectScope;
  readonly cancelPrevious?: boolean;
  readonly timeoutMs?: number;
  readonly retry?: RetryPolicy;
  readonly run: (
    ctx: TContext,
    signal: AbortSignal,
    attempt: number,
  ) => Promise<InvokeOutcome<TEvent>>;
  readonly onTimeout?: (ctx: TContext) => TEvent | null;
}

export interface DelayEffect<TEvent extends MachineEvent> {
  readonly kind: 'delay';
  readonly id: string;
  readonly ms: number;
  readonly scope?: EffectScope;
  readonly event: TEvent;
}

export interface DebounceEffect<TEvent extends MachineEvent> {
  readonly kind: 'debounce';
  readonly id: string;
  readonly ms: number;
  readonly leading?: boolean;
  readonly scope?: EffectScope;
  readonly event: TEvent;
}

export interface CancelEffect {
  readonly kind: 'cancel';
  readonly id: string;
}

export interface EmitEffect<TEvent extends MachineEvent> {
  readonly kind: 'emit';
  readonly event: TEvent;
}

export interface PersistEffect {
  readonly kind: 'persist';
}

export interface NotifyEffect<TContext> {
  readonly kind: 'notify';
  readonly id?: string;
  readonly run: (ctx: TContext) => void;
}

export type MachineEffect<TContext, TEvent extends MachineEvent> =
  | InvokeEffect<TContext, TEvent>
  | DelayEffect<TEvent>
  | DebounceEffect<TEvent>
  | CancelEffect
  | EmitEffect<TEvent>
  | PersistEffect
  | NotifyEffect<TContext>;

export type AsyncTaskReturn<TResult> =
  | PromiseLike<TResult>
  | ResultAsync<TResult, unknown>
  | PromiseLike<Result<TResult, unknown>>;

export interface InvokeTaskSpec<TContext, TEvent extends MachineEvent, TResult> {
  readonly id: string;
  readonly scope?: EffectScope;
  readonly cancelPrevious?: boolean;
  readonly timeoutMs?: number;
  readonly retry?: RetryPolicy;
  readonly run: (
    ctx: NoInfer<TContext>,
    signal: AbortSignal,
    attempt: number,
  ) => AsyncTaskReturn<TResult>;
  readonly onOk: (value: TResult, ctx: NoInfer<TContext>) => NoInfer<TEvent> | null;
  readonly onErr?: (error: unknown, ctx: NoInfer<TContext>) => NoInfer<TEvent> | null;
  readonly onTimeout?: (ctx: NoInfer<TContext>) => NoInfer<TEvent> | null;
  readonly onAbort?: (ctx: NoInfer<TContext>) => NoInfer<TEvent> | null;
}

export interface MachineSnapshot<TState extends string, TContext> {
  readonly status: TState;
  readonly context: TContext;
  readonly generation: number;
  readonly updatedAt: number;
}

export interface TransitionMeta {
  readonly now: number;
  readonly online: boolean;
}

export interface TransitionReduction<TState extends string, TContext, TEvent extends MachineEvent> {
  readonly target?: TState;
  readonly reenter?: boolean;
  readonly context?: TContext;
  readonly effects?: readonly MachineEffect<TContext, TEvent>[];
}

export interface TransitionRule<
  TState extends string,
  TContext,
  TEvent extends MachineEvent,
  TSpecific extends TEvent = TEvent,
> {
  readonly target?: TState;
  readonly reenter?: boolean;
  readonly cooldownMs?: number;
  readonly cooldownKey?: string;
  guard?(
    snapshot: MachineSnapshot<TState, TContext>,
    event: TSpecific,
    meta: TransitionMeta,
  ): boolean;
  reduce?(
    snapshot: MachineSnapshot<TState, TContext>,
    event: TSpecific,
    meta: TransitionMeta,
  ): TransitionReduction<TState, TContext, TEvent>;
  readonly effects?: readonly MachineEffect<TContext, TEvent>[];
}

export type TransitionEntry<
  TState extends string,
  TContext,
  TEvent extends MachineEvent,
  TSpecific extends TEvent = TEvent,
> =
  | TransitionRule<TState, TContext, TEvent, TSpecific>
  | readonly TransitionRule<TState, TContext, TEvent, TSpecific>[];

export type EventTransitionMap<TState extends string, TContext, TEvent extends MachineEvent> = {
  readonly [K in TEvent['type']]?: TransitionEntry<
    TState,
    TContext,
    TEvent,
    Extract<TEvent, { readonly type: K }>
  >;
};

export interface StateNodeConfig<TState extends string, TContext, TEvent extends MachineEvent> {
  readonly on?: EventTransitionMap<TState, TContext, TEvent>;
  readonly onEnter?: (
    snapshot: MachineSnapshot<TState, TContext>,
    meta: TransitionMeta,
  ) => readonly MachineEffect<TContext, TEvent>[] | void;
  readonly onExit?: (
    snapshot: MachineSnapshot<TState, TContext>,
    meta: TransitionMeta,
  ) => readonly MachineEffect<TContext, TEvent>[] | void;
}

export type UnhandledEventPolicy = 'ignore' | 'fault';

export interface MachineDefinition<TState extends string, TContext, TEvent extends MachineEvent> {
  readonly id: string;
  readonly initial: TState;
  readonly initialContext: () => TContext;
  readonly states: Readonly<Record<TState, StateNodeConfig<TState, TContext, TEvent>>>;
  readonly onAny?: EventTransitionMap<TState, TContext, TEvent>;
  readonly invariant?: (context: TContext, status: TState) => boolean;
  readonly maxStepsPerDispatch?: number;
  readonly onUnhandled?: UnhandledEventPolicy;
  readonly persistOnTransition?: boolean;
}

export type MachineFault =
  | { readonly kind: 'guard_throw'; readonly eventType: string; readonly message: string }
  | { readonly kind: 'reducer_throw'; readonly eventType: string; readonly message: string }
  | { readonly kind: 'hook_throw'; readonly eventType: string; readonly message: string }
  | { readonly kind: 'invariant_violation'; readonly status: string; readonly eventType: string }
  | {
      readonly kind: 'loop_limit_exceeded';
      readonly maxSteps: number;
      readonly lastEventType: string;
    }
  | { readonly kind: 'effect_throw'; readonly effectId: string; readonly message: string }
  | { readonly kind: 'rehydrate_corrupt'; readonly reason: string }
  | { readonly kind: 'unhandled_event'; readonly status: string; readonly eventType: string };

export interface TransitionTraceEntry {
  readonly from: string;
  readonly to: string;
  readonly eventType: string;
  readonly generation: number;
  readonly timestamp: number;
  readonly changed: boolean;
}

export type SendResult =
  | { readonly accepted: true; readonly steps: number }
  | {
      readonly accepted: false;
      readonly reason: 'disposed' | 'unhandled' | 'guarded' | 'cooldown' | 'fault' | 'loop_limit';
      readonly fault?: MachineFault;
    };

export interface StepOutcome<TState extends string, TContext, TEvent extends MachineEvent> {
  readonly accepted: boolean;
  readonly reason?: 'unhandled' | 'guarded' | 'cooldown' | 'fault';
  readonly snapshot: MachineSnapshot<TState, TContext>;
  readonly stateChanged: boolean;
  readonly exitedState: TState | null;
  readonly enteredState: TState | null;
  readonly effects: readonly MachineEffect<TContext, TEvent>[];
  readonly emittedEvents: readonly TEvent[];
  readonly fault?: MachineFault;
}

export const SYSTEM_EVENT_ONLINE = '$machine/online' as const;
export const SYSTEM_EVENT_OFFLINE = '$machine/offline' as const;
export const SYSTEM_EVENT_REHYDRATED = '$machine/rehydrated' as const;

export function errorMessageOf(error: unknown): string {
  if (error instanceof Error) {
    return error.message;
  }
  return String(error);
}

function isResultLike<TResult>(
  value: TResult | Result<TResult, unknown>,
): value is Result<TResult, unknown> {
  if (typeof value !== 'object' || value === null) {
    return false;
  }
  const candidate = value as { readonly isOk?: unknown; readonly isErr?: unknown };
  return typeof candidate.isOk === 'function' && typeof candidate.isErr === 'function';
}

export function invokeTask<TContext, TEvent extends MachineEvent, TResult>(
  spec: InvokeTaskSpec<TContext, TEvent, TResult>,
): InvokeEffect<TContext, TEvent> {
  return {
    kind: 'invoke',
    id: spec.id,
    scope: spec.scope,
    cancelPrevious: spec.cancelPrevious,
    timeoutMs: spec.timeoutMs,
    retry: spec.retry,
    onTimeout: spec.onTimeout,
    run: async (ctx, signal, attempt): Promise<InvokeOutcome<TEvent>> => {
      const settled = await fromPromise(
        (async () => await spec.run(ctx, signal, attempt))(),
        (err) => err,
      );
      if (signal.aborted) {
        return { kind: 'aborted', event: spec.onAbort ? spec.onAbort(ctx) : null };
      }
      return matchResult(settled, {
        ok: (raw) => {
          if (isResultLike(raw)) {
            return matchResult(raw, {
              ok: (val): InvokeOutcome<TEvent> => ({
                kind: 'ok',
                event: spec.onOk(val, ctx),
              }),
              err: (err): InvokeOutcome<TEvent> => ({
                kind: 'err',
                error: err,
                event: spec.onErr ? spec.onErr(err, ctx) : null,
              }),
            });
          }
          return { kind: 'ok', event: spec.onOk(raw, ctx) };
        },
        err: (err) => ({
          kind: 'err',
          error: err,
          event: spec.onErr ? spec.onErr(err, ctx) : null,
        }),
      });
    },
  };
}

export function delayEffect<TEvent extends MachineEvent>(
  id: string,
  ms: number,
  event: TEvent,
  scope: EffectScope = 'state',
): DelayEffect<TEvent> {
  return { kind: 'delay', id, ms, event, scope };
}

export function debounceEffect<TEvent extends MachineEvent>(options: {
  readonly id: string;
  readonly ms: number;
  readonly event: TEvent;
  readonly leading?: boolean;
  readonly scope?: EffectScope;
}): DebounceEffect<TEvent> {
  return {
    kind: 'debounce',
    id: options.id,
    ms: options.ms,
    event: options.event,
    leading: options.leading,
    scope: options.scope ?? 'state',
  };
}

export function cancelEffect(id: string): CancelEffect {
  return { kind: 'cancel', id };
}

export function emitEffect<TEvent extends MachineEvent>(event: TEvent): EmitEffect<TEvent> {
  return { kind: 'emit', event };
}

export function persistEffect(): PersistEffect {
  return { kind: 'persist' };
}

export function notifyEffect<TContext>(
  run: (ctx: TContext) => void,
  id?: string,
): NotifyEffect<TContext> {
  return { kind: 'notify', id, run };
}
