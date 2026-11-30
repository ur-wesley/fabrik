import { describe, expect, it } from 'bun:test';
import { createWikiPageCache } from './wiki-page-cache';

describe('createWikiPageCache', () => {
  it('stores and returns values per repo and slug', () => {
    const cache = createWikiPageCache<string>();
    cache.set('repo-a', 'index', 'A');
    cache.set('repo-b', 'index', 'B');
    expect(cache.get('repo-a', 'index')).toBe('A');
    expect(cache.get('repo-b', 'index')).toBe('B');
    expect(cache.get('repo-a', 'other')).toBeUndefined();
  });

  it('evicts the least recently used entry past the cap', () => {
    const cache = createWikiPageCache<string>(3);
    cache.set('r', 'a', 'A');
    cache.set('r', 'b', 'B');
    cache.set('r', 'c', 'C');
    expect(cache.get('r', 'a')).toBe('A');
    cache.set('r', 'd', 'D');
    expect(cache.get('r', 'b')).toBeUndefined();
    expect(cache.get('r', 'a')).toBe('A');
    expect(cache.size()).toBe(3);
  });

  it('defaults to a cap of 64', () => {
    const cache = createWikiPageCache<number>();
    for (let i = 0; i < 70; i += 1) {
      cache.set('r', `s${i}`, i);
    }
    expect(cache.size()).toBe(64);
    expect(cache.get('r', 's0')).toBeUndefined();
    expect(cache.get('r', 's69')).toBe(69);
  });

  it('clear drops every entry', () => {
    const cache = createWikiPageCache<string>();
    cache.set('r', 'a', 'A');
    cache.clear();
    expect(cache.get('r', 'a')).toBeUndefined();
  });

  it('shares one in-flight load per key and caches the result', async () => {
    const cache = createWikiPageCache<string>();
    let calls = 0;
    const load = async (): Promise<string> => {
      calls += 1;
      return 'body';
    };
    const [one, two] = await Promise.all([cache.load('r', 'a', load), cache.load('r', 'a', load)]);
    expect(one).toBe('body');
    expect(two).toBe('body');
    expect(calls).toBe(1);
    expect(await cache.load('r', 'a', load)).toBe('body');
    expect(calls).toBe(1);
  });

  it('does not cache a failed load and lets the next call retry', async () => {
    const cache = createWikiPageCache<string>();
    let calls = 0;
    const load = async (): Promise<string> => {
      calls += 1;
      throw new Error('boom');
    };
    const first = await cache.load('r', 'a', load).catch((e: unknown) => e);
    const second = await cache.load('r', 'a', load).catch((e: unknown) => e);
    expect(first).toBeInstanceOf(Error);
    expect(second).toBeInstanceOf(Error);
    expect(calls).toBe(2);
  });

  it('drops a load that finished after a clear', async () => {
    const cache = createWikiPageCache<string>();
    let resolveLoad!: (value: string) => void;
    const pending = cache.load(
      'r',
      'a',
      () =>
        new Promise<string>((resolve) => {
          resolveLoad = resolve;
        }),
    );
    cache.clear();
    resolveLoad('old');
    expect(await pending).toBe('old');
    expect(cache.get('r', 'a')).toBeUndefined();
  });

  it('clears when the manifest generated_at changes, not on the first sighting', () => {
    const cache = createWikiPageCache<string>();
    cache.noteGeneratedAt('r', 't1');
    cache.set('r', 'a', 'A');
    cache.noteGeneratedAt('r', 't1');
    expect(cache.get('r', 'a')).toBe('A');
    cache.noteGeneratedAt('r', 't2');
    expect(cache.get('r', 'a')).toBeUndefined();
  });
});
