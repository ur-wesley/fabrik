import type { Accessor } from 'solid-js';
import type { Option } from '@ur-wesley/ts-prelude/option';
import type { Result, ResultAsync } from '@ur-wesley/ts-prelude/result';
import type { PersistenceConfig, RehydrateOutcome } from './persistence';
import type {
  Clock,
  MachineEvent,
  MachineFault,
  MachineSnapshot,
  Scheduler,
  SendResult,
  SYSTEM_EVENT_OFFLINE,
  SYSTEM_EVENT_ONLINE,
  SYSTEM_EVENT_REHYDRATED,
  TransitionTraceEntry,
  WaitForFailure,
} from './types';

export interface CreateDecisionMachineOptions<
  TState extends string,
  TContext,
  TEvent extends MachineEvent,
> {
  readonly clock?: Clock;
  readonly scheduler?: Scheduler;
  readonly random?: () => number;
  readonly initialOnline?: boolean;
  readonly persistence?: PersistenceConfig<TState, TContext>;
  readonly traceLimit?: number;
  readonly onFault?: (fault: MachineFault) => void;
  readonly onTransition?: (
    entry: TransitionTraceEntry,
    snapshot: MachineSnapshot<TState, TContext>,
  ) => void;
  readonly buildSystemEvent?: (
    kind: typeof SYSTEM_EVENT_ONLINE | typeof SYSTEM_EVENT_OFFLINE | typeof SYSTEM_EVENT_REHYDRATED,
  ) => TEvent | null;
}

export interface DecisionMachineInstance<
  TState extends string,
  TContext,
  TEvent extends MachineEvent,
> {
  readonly status: Accessor<TState>;
  readonly context: Accessor<TContext>;
  readonly snapshot: Accessor<MachineSnapshot<TState, TContext>>;
  readonly isPending: Accessor<boolean>;
  readonly online: Accessor<boolean>;
  readonly lastFault: Accessor<MachineFault | null>;
  readonly rehydrateOutcome: Accessor<RehydrateOutcome | 'none'>;
  readonly trace: Accessor<readonly TransitionTraceEntry[]>;
  readonly send: (event: TEvent) => SendResult;
  readonly canSend: (event: TEvent) => boolean;
  readonly matches: (...states: readonly TState[]) => boolean;
  readonly reset: (nextContext?: TContext) => void;
  readonly clearPersisted: () => void;
  readonly waitFor: (
    predicate: (snapshot: MachineSnapshot<TState, TContext>) => boolean,
    timeoutMs?: number,
  ) => Promise<MachineSnapshot<TState, TContext>>;
  /** Non-throwing `ResultAsync` variant of `waitFor` returning `WaitForFailure` on disposal/timeout. */
  readonly waitForResult: (
    predicate: (snapshot: MachineSnapshot<TState, TContext>) => boolean,
    timeoutMs?: number,
  ) => ResultAsync<MachineSnapshot<TState, TContext>, WaitForFailure>;
  /** Waits like `waitFor`, resolving to `none` instead of rejecting if the machine is disposed. */
  readonly tryWaitFor: (
    predicate: (snapshot: MachineSnapshot<TState, TContext>) => boolean,
    timeoutMs?: number,
  ) => Promise<Option<MachineSnapshot<TState, TContext>>>;
  readonly dispose: () => void;
}

export interface Waiter<TState extends string, TContext> {
  readonly predicate: (snapshot: MachineSnapshot<TState, TContext>) => boolean;
  readonly settle: (result: Result<MachineSnapshot<TState, TContext>, WaitForFailure>) => void;
  readonly timer?: ReturnType<typeof setTimeout>;
}

export function readNavigatorOnline(fallback: boolean): boolean {
  if (typeof navigator !== 'undefined' && typeof navigator.onLine === 'boolean') {
    return navigator.onLine;
  }
  return fallback;
}

export function attachBrowserListeners(params: {
  readonly onOnline: () => void;
  readonly onOffline: () => void;
  readonly onStorage?: (ev: StorageEvent) => void;
}): () => void {
  if (typeof window === 'undefined' || typeof window.addEventListener !== 'function') {
    return () => undefined;
  }
  window.addEventListener('online', params.onOnline);
  window.addEventListener('offline', params.onOffline);
  if (params.onStorage !== undefined) {
    window.addEventListener('storage', params.onStorage);
  }
  return () => {
    window.removeEventListener('online', params.onOnline);
    window.removeEventListener('offline', params.onOffline);
    if (params.onStorage !== undefined) {
      window.removeEventListener('storage', params.onStorage);
    }
  };
}
