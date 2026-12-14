import {
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  untrack,
  type Accessor,
} from 'solid-js';

/** Streaming memo refresh cadence for expensive sidebar derivations. */
export const STREAM_THROTTLE_MS = 250;

/**
 * Throttles a derived read while a stream is live: the returned memo re-reads
 * at most once per `intervalMs` instead of on every token event, then reads
 * immediately again as soon as the stream settles.
 */
export function createStreamThrottled<T>(
  read: () => T,
  streaming: () => boolean,
  intervalMs = STREAM_THROTTLE_MS,
): Accessor<T> {
  const [tick, setTick] = createSignal(0);
  createEffect(() => {
    if (!streaming()) {
      return;
    }
    if (typeof window === 'undefined' || typeof window.setInterval !== 'function') {
      return;
    }
    const id = window.setInterval(() => setTick((n) => n + 1), intervalMs);
    onCleanup(() => window.clearInterval(id));
  });
  return createMemo((): T => {
    if (streaming()) {
      tick();
      return untrack(read);
    }
    return read();
  });
}
