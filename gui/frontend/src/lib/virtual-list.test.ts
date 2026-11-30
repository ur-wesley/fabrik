import { describe, expect, test } from 'bun:test';
import {
  anchorScrollDelta,
  buildPrefixOffsets,
  computeVirtualWindow,
  offsetForIndex,
} from './virtual-list';

describe('virtual-list helpers', () => {
  test('buildPrefixOffsets and offsetForIndex accumulate variable heights and gaps', () => {
    const offsets = buildPrefixOffsets([40, 60, 80], 4);
    expect(offsets.length).toBe(4);
    expect(offsetForIndex(offsets, 0)).toBe(0);
    expect(offsetForIndex(offsets, 1)).toBe(44);
    expect(offsetForIndex(offsets, 2)).toBe(108);
    expect(offsetForIndex(offsets, 3)).toBe(188);
  });

  test('computeVirtualWindow handles empty lists and oversized viewports cleanly', () => {
    const empty = buildPrefixOffsets([]);
    expect(computeVirtualWindow(empty, 0, 400, 100)).toEqual({
      startIndex: 0,
      endIndex: -1,
      topSpacerPx: 0,
      bottomSpacerPx: 0,
      totalHeightPx: 0,
    });

    const small = buildPrefixOffsets([50, 50]);
    expect(computeVirtualWindow(small, 0, 500, 100)).toEqual({
      startIndex: 0,
      endIndex: 1,
      topSpacerPx: 0,
      bottomSpacerPx: 0,
      totalHeightPx: 100,
    });
  });

  test('computeVirtualWindow slices large lists with exact top/bottom spacers', () => {
    // 100 items x 40px = 4000px total
    const heights = Array.from({ length: 100 }, () => 40);
    const offsets = buildPrefixOffsets(heights);
    const win = computeVirtualWindow(offsets, 1000, 400, 80);
    // windowTop = 920 -> index 23 (920..960), windowBottom = 1480 -> index 36 (1440..1480)
    expect(win.startIndex).toBe(23);
    expect(win.endIndex).toBe(36);
    expect(win.topSpacerPx).toBe(920);
    expect(win.totalHeightPx).toBe(4000);
    expect(win.bottomSpacerPx).toBe(4000 - 37 * 40);
  });

  test('anchorScrollDelta only adjusts when measured item is above viewport', () => {
    const offsets = buildPrefixOffsets([100, 200, 150]);
    // item 0 ends at 100 <= scrollTop 180 -> returns +40
    expect(anchorScrollDelta(offsets, 180, { index: 0, prevHeight: 100, nextHeight: 140 })).toBe(
      40,
    );
    // item 1 ends at 300 > scrollTop 180 -> returns 0
    expect(anchorScrollDelta(offsets, 180, { index: 1, prevHeight: 200, nextHeight: 250 })).toBe(0);
  });
});
