/**
 * Request coordination for the flow store loaders.
 *
 * Two guarantees:
 * - identical in-flight loads (same key/args) share one promise, so mounted consumers
 *   cannot double-fire the same canvas RPC;
 * - a load a newer request has superseded never commits, so rapid workflow/repo
 *   switches (`A -> B`) cannot write stale `A` payloads over `B`.
 */
export interface FlowLoadGuard {
  readonly run: (key: string, task: (isStale: () => boolean) => Promise<void>) => Promise<void>;
}

export function createFlowLoadGuard(): FlowLoadGuard {
  const inFlight = new Map<string, Promise<void>>();
  let seq = 0;
  let latest = 0;

  const run = (key: string, task: (isStale: () => boolean) => Promise<void>): Promise<void> => {
    const existing = inFlight.get(key);
    if (existing !== undefined) {
      return existing;
    }
    seq += 1;
    const token = seq;
    latest = token;
    const isStale = (): boolean => token !== latest;
    // Defer by one microtask so the in-flight entry exists before the task settles;
    // a loader that returns without awaiting would otherwise leave a stale entry.
    const promise: Promise<void> = Promise.resolve()
      .then(() => task(isStale))
      .finally(() => {
        if (inFlight.get(key) === promise) {
          inFlight.delete(key);
        }
      });
    inFlight.set(key, promise);
    return promise;
  };

  return { run };
}
