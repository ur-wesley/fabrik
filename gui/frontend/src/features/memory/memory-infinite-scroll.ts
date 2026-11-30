import { type Accessor, createEffect, createSignal, onCleanup } from 'solid-js';

export interface InfiniteScrollPage<T> {
  content(): T[];
  fetching(): boolean;
}

export interface CreateInfiniteScrollOptions<S> {
  readonly source?: Accessor<S>;
  readonly root?: Accessor<Element | null>;
}

export function createInfiniteScroll<T, S = unknown>(
  fetcher: (page: number) => Promise<T[]>,
  options?: CreateInfiniteScrollOptions<S>,
): [
  pages: Accessor<InfiniteScrollPage<T>[]>,
  setLoader: (el: Element) => void,
  state: { end: Accessor<boolean>; error: Accessor<string | null>; retry: () => void },
] {
  const [pages, setPages] = createSignal<InfiniteScrollPage<T>[]>([]);
  const [end, setEnd] = createSignal(false);
  const [error, setError] = createSignal<string | null>(null);
  let nextIndex = 0;
  let inflight = false;
  let sentinelEl: Element | null = null;
  let io: IntersectionObserver | null = null;
  let resetSeq = 0;

  const reobserve = (): void => {
    const el = sentinelEl;
    if (el === null || io === null) {
      return;
    }
    io.unobserve(el);
    io.observe(el);
  };

  const appendPage = (index: number, seq: number): void => {
    inflight = true;
    setError(null);
    const [content, setContent] = createSignal<T[]>([]);
    const [fetching, setFetching] = createSignal(true);
    const page: InfiniteScrollPage<T> = { content, fetching };
    setPages((prev) => [...prev, page]);

    void fetcher(index)
      .then((value) => {
        if (seq !== resetSeq) {
          return;
        }
        setFetching(false);
        setContent(value);
        if (value.length === 0) {
          setEnd(true);
        } else {
          reobserve();
        }
      })
      .catch((err: unknown) => {
        if (seq !== resetSeq) {
          return;
        }
        // Drop the failed page and rewind nextIndex so scroll or retry() recovers cleanly.
        setPages((prev) => prev.filter((p) => p !== page));
        nextIndex = Math.min(nextIndex, index);
        setError(err instanceof Error ? err.message : String(err));
      })
      .finally(() => {
        if (seq === resetSeq) {
          inflight = false;
        }
      });
  };

  const loadNext = (): void => {
    if (end() || inflight) {
      return;
    }
    const ps = pages();
    if (ps.length > 0) {
      const last = ps[ps.length - 1];
      if (last === undefined || last.fetching() || last.content().length === 0) {
        return;
      }
    }
    const idx = nextIndex;
    nextIndex += 1;
    appendPage(idx, resetSeq);
  };

  const setupObserver = (rootEl: Element | null): void => {
    io?.disconnect();
    io = new IntersectionObserver(
      (entries) => {
        if (entries.length === 0 || !entries[0]?.isIntersecting) {
          return;
        }
        loadNext();
      },
      rootEl === null ? undefined : { root: rootEl },
    );
    if (sentinelEl !== null) {
      io.observe(sentinelEl);
    }
  };

  createEffect(() => {
    const rootEl = options?.root?.() ?? null;
    setupObserver(rootEl);
  });

  onCleanup(() => {
    io?.disconnect();
    io = null;
  });

  createEffect(() => {
    options?.source?.();
    resetSeq += 1;
    const seq = resetSeq;
    nextIndex = 1;
    inflight = false;
    setEnd(false);
    setError(null);
    setPages([]);
    appendPage(0, seq);
  });

  const setLoader = (el: Element): void => {
    if (sentinelEl !== null && io !== null) {
      io.unobserve(sentinelEl);
    }
    sentinelEl = el;
    if (io !== null) {
      io.observe(el);
    }
  };

  const retry = (): void => {
    if (inflight || end()) {
      return;
    }
    const idx = nextIndex;
    nextIndex += 1;
    appendPage(idx, resetSeq);
  };

  return [pages, setLoader, { end, error, retry }];
}
