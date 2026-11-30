import { describe, expect, test } from 'bun:test';
import {
  MAX_RUNTIME_ERRORS,
  RUNTIME_ERROR_DEDUPE_MS,
  createRuntimeErrorStore,
} from './runtime-error-store';

describe('runtime-error-store', () => {
  test('records errors, increments unreadCount, and clears on inspector open', () => {
    const store = createRuntimeErrorStore();
    const res = store.recordError({
      source: 'promise',
      scope: 'async',
      err: new Error('network timeout'),
      now: 1_000,
    });

    expect(res.deduplicated).toBe(false);
    expect(res.entry.message).toBe('network timeout');
    expect(store.errors()).toHaveLength(1);
    expect(store.unreadCount()).toBe(1);

    store.setInspectorOpen(true);
    expect(store.unreadCount()).toBe(0);
  });

  test('deduplicates matching errors within dedupe window and splits after window', () => {
    const store = createRuntimeErrorStore();
    const first = store.recordError({
      source: 'window',
      scope: 'runtime',
      err: new Error('boom'),
      now: 10_000,
    });
    const second = store.recordError({
      source: 'window',
      scope: 'runtime',
      err: new Error('boom'),
      now: 10_000 + RUNTIME_ERROR_DEDUPE_MS - 100,
    });

    expect(first.deduplicated).toBe(false);
    expect(second.deduplicated).toBe(true);
    expect(second.entry.count).toBe(2);
    expect(store.errors()).toHaveLength(1);

    const third = store.recordError({
      source: 'window',
      scope: 'runtime',
      err: new Error('boom'),
      now: 10_000 + RUNTIME_ERROR_DEDUPE_MS * 2 + 100,
    });
    expect(third.deduplicated).toBe(false);
    expect(store.errors()).toHaveLength(2);
  });

  test('caps entries at MAX_RUNTIME_ERRORS and supports dismiss/clear', () => {
    const store = createRuntimeErrorStore();
    for (let i = 0; i < MAX_RUNTIME_ERRORS + 5; i += 1) {
      store.recordError({
        source: 'boundary',
        scope: `screen:${String(i)}`,
        err: new Error(`err-${String(i)}`),
        now: 1_000 + i,
      });
    }

    expect(store.errors()).toHaveLength(MAX_RUNTIME_ERRORS);
    const firstId = store.errors()[0]?.id;
    expect(firstId).toBeDefined();
    if (firstId !== undefined) {
      store.dismissError(firstId);
    }
    expect(store.errors()).toHaveLength(MAX_RUNTIME_ERRORS - 1);

    store.clearErrors();
    expect(store.errors()).toHaveLength(0);
    expect(store.unreadCount()).toBe(0);
  });
});
