import { afterEach, describe, expect, test } from 'bun:test';
import { createRoot, createSignal } from 'solid-js';
import { createInfiniteScroll } from './memory-infinite-scroll';

interface RecordedObserver {
  readonly root: Element | Document | null;
}

function flush(): Promise<void> {
  return new Promise<void>((r) => setTimeout(r, 0));
}

describe('createInfiniteScroll', () => {
  const OriginalIO = globalThis.IntersectionObserver;

  afterEach(() => {
    Reflect.set(globalThis, 'IntersectionObserver', OriginalIO);
  });

  test('reloads from page 0 when source changes and wires scroll root', async () => {
    const observers: RecordedObserver[] = [];
    class FakeIO {
      readonly root: Element | Document | null;
      readonly rootMargin = '0px';
      readonly thresholds = [0];

      constructor(_cb: IntersectionObserverCallback, init?: IntersectionObserverInit) {
        this.root = init?.root ?? null;
        observers.push({ root: this.root });
      }
      observe(): void {}
      unobserve(): void {}
      disconnect(): void {}
      takeRecords(): IntersectionObserverEntry[] {
        return [];
      }
    }
    Reflect.set(globalThis, 'IntersectionObserver', FakeIO);

    const calls: string[] = [];
    const rootEl = document.createElement('div');

    await new Promise<void>((resolve, reject) => {
      void createRoot(async (dispose) => {
        try {
          const [rev, setRev] = createSignal(0);
          const [query, setQuery] = createSignal('');
          const [pages] = createInfiniteScroll(
            async (page) => {
              calls.push(`${query()}:${rev()}:${page}`);
              return [`${query()}-${rev()}-p${page}`];
            },
            {
              source: () => [query(), rev()] as const,
              root: () => rootEl,
            },
          );

          await Promise.resolve();
          await Promise.resolve();
          expect(observers.some((o) => o.root === rootEl)).toBe(true);
          expect(pages().flatMap((p) => p.content())).toEqual(['-0-p0']);

          setQuery('auth');
          await Promise.resolve();
          await Promise.resolve();
          expect(pages().flatMap((p) => p.content())).toEqual(['auth-0-p0']);

          setRev(1);
          await Promise.resolve();
          await Promise.resolve();
          expect(pages().flatMap((p) => p.content())).toEqual(['auth-1-p0']);
          expect(calls).toEqual([':0:0', 'auth:0:0', 'auth:1:0']);
          dispose();
          resolve();
        } catch (err) {
          dispose();
          reject(err instanceof Error ? err : new Error(String(err)));
        }
      });
    });
  });

  test('recovers cleanly via retry() after fetch error', async () => {
    let fail = true;
    await new Promise<void>((resolve, reject) => {
      void createRoot(async (dispose) => {
        try {
          const [pages, , { end, error, retry }] = createInfiniteScroll(async (page) => {
            if (fail) {
              throw new Error('network hiccup');
            }
            return page === 0 ? ['ok-0'] : [];
          });

          await flush();
          expect(error()).toBe('network hiccup');
          expect(end()).toBe(false);
          expect(pages().length).toBe(0);

          fail = false;
          retry();
          await flush();
          expect(error()).toBeNull();
          expect(pages().flatMap((p) => p.content())).toEqual(['ok-0']);
          dispose();
          resolve();
        } catch (err) {
          dispose();
          reject(err instanceof Error ? err : new Error(String(err)));
        }
      });
    });
  });
});
