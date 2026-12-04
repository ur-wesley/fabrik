import { describe, expect, test } from 'bun:test';
import { createMemo, createRoot, untrack } from 'solid-js';
import {
  createStreamVirtualizer,
  DEFAULT_STREAM_ROW_HEIGHT,
  STREAM_VIRTUAL_THRESHOLD,
} from './agent-stream-virtual';

function items(count: number): Array<{ readonly id: string }> {
  return Array.from({ length: count }, (_, i) => ({ id: `item-${i}` }));
}

describe('createStreamVirtualizer measurement', () => {
  test('getHeight falls back to the default and getOffsets applies measured heights plus gap', () => {
    const virtualizer = createStreamVirtualizer();
    expect(virtualizer.getHeight('missing')).toBe(DEFAULT_STREAM_ROW_HEIGHT);
    virtualizer.measure('a', 120);
    virtualizer.measure('b', 60);
    const offsets = virtualizer.getOffsets([{ id: 'a' }, { id: 'b' }, { id: 'c' }], 10);
    expect(Array.from(offsets)).toEqual([
      0,
      120 + 10,
      120 + 10 + 60 + 10,
      120 + 10 + 60 + 10 + DEFAULT_STREAM_ROW_HEIGHT,
    ]);
  });

  test('measure ignores sub-pixel changes below one pixel', () => {
    const virtualizer = createStreamVirtualizer();
    virtualizer.measure('a', DEFAULT_STREAM_ROW_HEIGHT + 0.4);
    expect(virtualizer.getHeight('a')).toBe(DEFAULT_STREAM_ROW_HEIGHT);
    virtualizer.measure('a', DEFAULT_STREAM_ROW_HEIGHT + 1);
    expect(virtualizer.getHeight('a')).toBe(DEFAULT_STREAM_ROW_HEIGHT + 1);
  });

  test('measure bumps a reactive revision so computed slices recompute', async () => {
    const list = items(STREAM_VIRTUAL_THRESHOLD + 4);
    let virtualizer!: ReturnType<typeof createStreamVirtualizer>;
    let slice!: () => { readonly topSpacerPx: number };
    const dispose = createRoot((rootDispose) => {
      virtualizer = createStreamVirtualizer();
      const memo = createMemo(() =>
        virtualizer.computeSlice(list, {
          scrollTop: 0,
          viewportHeight: 200,
          pinnedToBottom: true,
          gapPx: 0,
        }),
      );
      // Read once so the memo subscribes to `measureRev`.
      untrack(memo);
      slice = memo;
      return rootDispose;
    });
    try {
      const before = slice();
      virtualizer.measure('item-0', 400);
      await new Promise((resolve) => setTimeout(resolve, 20));
      const after = slice();
      expect(after).not.toBe(before);
      expect(after.topSpacerPx).toBeGreaterThan(before.topSpacerPx);
    } finally {
      dispose();
    }
  });
});
