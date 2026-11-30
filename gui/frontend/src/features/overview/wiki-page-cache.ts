// Pure in-memory page cache for the wiki reader: LRU keyed by repo + slug, with one shared
// in-flight promise per key so a hover prefetch and a click never fetch the same page twice.

export const WIKI_PAGE_CACHE_CAP = 64;

export interface WikiPageCache<T> {
  readonly get: (repo: string, slug: string) => T | undefined;
  readonly set: (repo: string, slug: string, value: T) => void;
  // Returns the cached value, joins an in-flight load, or starts one. Failures are not cached.
  readonly load: (repo: string, slug: string, loader: () => Promise<T>) => Promise<T>;
  readonly clear: () => void;
  // Clears the cache when the wiki of `repo` was regenerated since the last call.
  readonly noteGeneratedAt: (repo: string, generatedAt: string) => void;
  readonly size: () => number;
}

function cacheKey(repo: string, slug: string): string {
  return `${repo}\u0000${slug}`;
}

export function createWikiPageCache<T>(cap: number = WIKI_PAGE_CACHE_CAP): WikiPageCache<T> {
  const entries = new Map<string, T>();
  const inflight = new Map<string, Promise<T>>();
  const generated = new Map<string, string>();
  // Bumped by clear(); a load that started before it must not repopulate the cache.
  let generation = 0;

  const get = (repo: string, slug: string): T | undefined => {
    const key = cacheKey(repo, slug);
    const value = entries.get(key);
    if (value === undefined) {
      return undefined;
    }
    entries.delete(key);
    entries.set(key, value);
    return value;
  };

  const set = (repo: string, slug: string, value: T): void => {
    const key = cacheKey(repo, slug);
    entries.delete(key);
    entries.set(key, value);
    while (entries.size > cap) {
      const oldest = entries.keys().next();
      if (oldest.done === true) {
        break;
      }
      entries.delete(oldest.value);
    }
  };

  const load = (repo: string, slug: string, loader: () => Promise<T>): Promise<T> => {
    const hit = get(repo, slug);
    if (hit !== undefined) {
      return Promise.resolve(hit);
    }
    const key = cacheKey(repo, slug);
    const running = inflight.get(key);
    if (running !== undefined) {
      return running;
    }
    const startedIn = generation;
    const promise = loader().then(
      (value) => {
        if (inflight.get(key) === promise) {
          inflight.delete(key);
        }
        if (startedIn === generation) {
          set(repo, slug, value);
        }
        return value;
      },
      (error: unknown) => {
        if (inflight.get(key) === promise) {
          inflight.delete(key);
        }
        throw error;
      },
    );
    inflight.set(key, promise);
    return promise;
  };

  const clear = (): void => {
    generation += 1;
    entries.clear();
    inflight.clear();
  };

  const noteGeneratedAt = (repo: string, generatedAt: string): void => {
    const previous = generated.get(repo);
    generated.set(repo, generatedAt);
    if (previous !== undefined && previous !== generatedAt) {
      clear();
    }
  };

  return { get, set, load, clear, noteGeneratedAt, size: () => entries.size };
}
