import { createEffect, createMemo, createSignal, on, onCleanup, untrack } from 'solid-js';
import { skipNeedsConfirm, type FlowView, type GateId } from './flow-gates';

export type AutopilotResolution = 'auto' | 'skip';

export interface AutopilotTarget {
  readonly gate: GateId;
  readonly resolution: AutopilotResolution;
}

/** A target bound to the thread it was computed for; a switch of thread makes it a different target. */
export interface ScopedAutopilotTarget extends AutopilotTarget {
  readonly sessionId: string | null;
}

export interface AutopilotOptions {
  readonly view: () => FlowView;
  /** The thread the view belongs to. A change of thread cancels the countdown and clears suppression. */
  readonly sessionId: () => string | null;
  /** False until the thread's prefs and the current gate's verdict are in; nothing runs before that. */
  readonly ready: () => boolean;
  readonly sending: () => boolean;
  readonly countdownSec: () => number;
  readonly run: (gate: GateId, resolution: AutopilotResolution) => Promise<void>;
}

export interface AutopilotPending {
  readonly gate: GateId;
  readonly resolution: AutopilotResolution;
  readonly secondsLeft: number;
}

export interface AutopilotState {
  readonly pending: () => AutopilotPending | null;
  readonly cancel: () => void;
}

// Shape and plan are satisfied by the thread's data, so an auto resolution there runs nothing.
const DATA_ONLY_GATES: ReadonlySet<GateId> = new Set<GateId>(['shape', 'plan']);

// Next actions that always need the user: a failed build to retry, builds still running, or a
// pinned gate the user sent back to (its continue must not re-run the gate's action).
const USER_ONLY_ACTIONS: ReadonlySet<string> = new Set<string>([
  'retry_run',
  'open_tracker',
  'continue',
]);

/**
 * What autopilot should count down to: the current gate when its resolution is auto or skip,
 * the thread is ready (`ready`), nothing is sending, the gate's next action is not one that
 * needs the user, and the gate is not suppressed (cancelled, or already run until the view moves
 * on). Null otherwise.
 */
export function autopilotTarget(
  view: FlowView,
  sending: boolean,
  suppressedGate: GateId | null,
  ready: boolean,
): AutopilotTarget | null {
  const current = view.current;
  if (!ready || sending || current === null) {
    return null;
  }
  const resolution = view.gates.find((g) => g.id === current)?.resolution ?? null;
  if (resolution !== 'auto' && resolution !== 'skip') {
    return null;
  }
  if (resolution === 'auto' && DATA_ONLY_GATES.has(current)) {
    return null;
  }
  // A skip of verify waits for the user unless the verdict is a confirmed Type-2.
  if (resolution === 'skip') {
    const reversibility = view.gates.find((g) => g.id === current)?.verdict?.reversibility;
    if (skipNeedsConfirm(current, reversibility)) {
      return null;
    }
  }
  if (view.next !== null && USER_ONLY_ACTIONS.has(view.next.action)) {
    return null;
  }
  if (suppressedGate === current) {
    return null;
  }
  return { gate: current, resolution };
}

/** Equal when the gate, resolution and thread all match, so a thread switch restarts the countdown. */
export function sameAutopilotTarget(
  a: ScopedAutopilotTarget | null,
  b: ScopedAutopilotTarget | null,
): boolean {
  if (a === null || b === null) {
    return a === b;
  }
  return a.gate === b.gate && a.resolution === b.resolution && a.sessionId === b.sessionId;
}

/**
 * Runs the autopilot countdown for the current gate. A gate runs once: after its run completes
 * it is suppressed, like a cancel, until the current gate changes. Must be called inside a
 * reactive owner.
 */
export function useFlowAutopilot(opts: AutopilotOptions): AutopilotState {
  // Cancelled or already-run gate; held until the current gate changes.
  const [suppressed, setSuppressed] = createSignal<GateId | null>(null);
  const [secondsLeft, setSecondsLeft] = createSignal(0);
  const [inFlight, setInFlight] = createSignal(false);

  const target = createMemo<ScopedAutopilotTarget | null>(
    () => {
      const t = autopilotTarget(
        opts.view(),
        opts.sending() || inFlight(),
        suppressed(),
        opts.ready(),
      );
      return t === null ? null : { ...t, sessionId: opts.sessionId() };
    },
    null,
    { equals: sameAutopilotTarget },
  );

  let timer: ReturnType<typeof setInterval> | undefined;
  const stop = (): void => {
    if (timer !== undefined) {
      clearInterval(timer);
      timer = undefined;
    }
  };

  const fire = (t: ScopedAutopilotTarget): void => {
    stop();
    setInFlight(true);
    void (async () => {
      try {
        await opts.run(t.gate, t.resolution);
      } finally {
        // Suppress the gate until the view moves on, in case the refresh has not landed yet.
        // Only on the thread the run started on: another thread's view is not this gate's.
        if (opts.sessionId() === t.sessionId && opts.view().current === t.gate) {
          setSuppressed(t.gate);
        }
        setInFlight(false);
      }
    })();
  };

  // A thread switch cancels any countdown and clears suppression carried from the previous thread.
  createEffect(
    on(
      () => opts.sessionId(),
      () => {
        stop();
        setSecondsLeft(0);
        setSuppressed(null);
      },
      { defer: true },
    ),
  );

  createEffect(() => {
    const t = target();
    stop();
    if (t === null) {
      setSecondsLeft(0);
      return;
    }
    const seconds = untrack(() => opts.countdownSec());
    setSecondsLeft(Math.max(0, seconds));
    if (seconds <= 0) {
      fire(t);
      return;
    }
    let left = seconds;
    timer = setInterval(() => {
      left -= 1;
      if (left <= 0) {
        fire(t);
        return;
      }
      setSecondsLeft(left);
    }, 1000);
  });

  // Suppression holds only until the current gate changes.
  createEffect(
    on(
      () => opts.view().current,
      () => setSuppressed(null),
      { defer: true },
    ),
  );

  onCleanup(stop);

  const pending = (): AutopilotPending | null => {
    const t = target();
    if (t === null || inFlight()) {
      return null;
    }
    return { gate: t.gate, resolution: t.resolution, secondsLeft: secondsLeft() };
  };

  const cancel = (): void => {
    stop();
    setSecondsLeft(0);
    setSuppressed(opts.view().current);
  };

  return { pending, cancel };
}
