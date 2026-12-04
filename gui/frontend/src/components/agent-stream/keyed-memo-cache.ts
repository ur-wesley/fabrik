import { ok, type Result } from '@ur-wesley/ts-prelude/result';

type Request<T> = Promise<Result<T, Error>>;

export interface KeyedMemoCacheOptions<T> {
  /** Only values accepted here are memoized; failures and rejected values settle for the caller. */
  readonly shouldMemoize?: (value: T) => boolean;
}

/**
 * Per-key memo with in-flight dedupe and generation-guarded invalidation.
 *
 * Every key carries a generation: an invalidate bumps it, drops the memo and the in-flight
 * entry, and notifies the subscribers of that key, so a mounted consumer re-reads and a read
 * that started before the invalidate can no longer write stale data back.
 */
export interface KeyedMemoCache<T> {
  /** The key's value from the memo when warm, else one shared in-flight request. */
  load(key: string, fetchValue: () => Request<T>): Request<T>;
  /** Drop one key's memo and in-flight entry, bump its generation, tell its subscribers. */
  invalidate(key: string): void;
  /** Invalidate every key matching the predicate (for prefix-scoped invalidations). */
  invalidateMatching(matches: (key: string) => boolean): void;
  /** Re-read the key whenever it is invalidated. Returns the unsubscribe function. */
  subscribe(key: string, listener: () => void): () => void;
}

export function createKeyedMemoCache<T>(options: KeyedMemoCacheOptions<T> = {}): KeyedMemoCache<T> {
  const shouldMemoize = options.shouldMemoize ?? ((): boolean => true);
  const results = new Map<string, T>();
  const inflight = new Map<string, { readonly generation: number; readonly request: Request<T> }>();
  const generations = new Map<string, number>();
  const listeners = new Map<string, Set<() => void>>();

  const generationOf = (key: string): number => generations.get(key) ?? 0;

  const bump = (key: string): void => {
    generations.set(key, generationOf(key) + 1);
    results.delete(key);
    inflight.delete(key);
    // A listener may unsubscribe while it runs; deleting from a Set mid-iteration is safe.
    for (const listener of listeners.get(key) ?? []) {
      listener();
    }
  };

  const load = (key: string, fetchValue: () => Request<T>): Request<T> => {
    const cached = results.get(key);
    if (cached !== undefined) {
      return Promise.resolve(ok<T, Error>(cached));
    }
    const pending = inflight.get(key);
    if (pending !== undefined) {
      return pending.request;
    }
    const generation = generationOf(key);
    const request: Request<T> = (async (): Promise<Result<T, Error>> => {
      try {
        const res = await fetchValue();
        // A read that an invalidate superseded settles for its caller but is not memoized.
        if (res.isOk() && shouldMemoize(res.value) && generationOf(key) === generation) {
          results.set(key, res.value);
        }
        return res;
      } finally {
        // ...and it leaves the newer in-flight entry alone.
        if (generationOf(key) === generation) {
          inflight.delete(key);
        }
      }
    })();
    inflight.set(key, { generation, request });
    return request;
  };

  const invalidateMatching = (matches: (key: string) => boolean): void => {
    const keys = new Set([
      ...results.keys(),
      ...inflight.keys(),
      ...generations.keys(),
      ...listeners.keys(),
    ]);
    for (const key of keys) {
      if (matches(key)) {
        bump(key);
      }
    }
  };

  const subscribe = (key: string, listener: () => void): (() => void) => {
    const set = listeners.get(key) ?? new Set<() => void>();
    set.add(listener);
    listeners.set(key, set);
    return () => {
      set.delete(listener);
      if (set.size === 0 && listeners.get(key) === set) {
        listeners.delete(key);
      }
    };
  };

  return { load, invalidate: bump, invalidateMatching, subscribe };
}
