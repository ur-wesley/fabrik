import { createSignal, onCleanup } from 'solid-js';

/** Countdowns and pace labels refresh at this interval. */
export const QUOTA_CLOCK_TICK_MS = 30_000;

const [nowMs, setNowMs] = createSignal(Date.now());
let timer: ReturnType<typeof setInterval> | undefined;
let subscribers = 0;

/**
 * Shared "now" signal for quota countdowns. One interval runs while any component
 * subscribes; it stops when the last subscriber unmounts. Call inside a component.
 */
export function useQuotaNow(): () => number {
  subscribers += 1;
  setNowMs(Date.now());
  if (timer === undefined) {
    timer = setInterval(() => setNowMs(Date.now()), QUOTA_CLOCK_TICK_MS);
  }
  onCleanup(() => {
    subscribers -= 1;
    if (subscribers === 0 && timer !== undefined) {
      clearInterval(timer);
      timer = undefined;
    }
  });
  return nowMs;
}
