/**
 * Pure prefix-sum virtual window calculation helpers for large Diff & File lists.
 * Zero external dependencies (`ponytail` stdlib-first).
 */

export interface VirtualWindow {
  readonly startIndex: number;
  readonly endIndex: number;
  readonly topSpacerPx: number;
  readonly bottomSpacerPx: number;
  readonly totalHeightPx: number;
}

/**
 * Builds an inclusive prefix-sum table of length `heights.length + 1`.
 * Entry `i` stores the top pixel offset of item `i`; entry `n` stores total height.
 */
export function buildPrefixOffsets(heights: readonly number[], gap = 0): Float64Array {
  const n = heights.length;
  const offsets = new Float64Array(n + 1);
  let acc = 0;
  for (let i = 0; i < n; i += 1) {
    offsets[i] = acc;
    const h = heights[i] ?? 0;
    acc += Number.isFinite(h) && h > 0 ? h : 0;
    if (gap > 0 && i < n - 1) {
      acc += gap;
    }
  }
  offsets[n] = acc;
  return offsets;
}

export function offsetForIndex(offsets: Float64Array, index: number): number {
  if (offsets.length === 0) {
    return 0;
  }
  const clamped = Math.max(0, Math.min(offsets.length - 1, index));
  return offsets[clamped] ?? 0;
}

function lowerBoundBottom(offsets: Float64Array, count: number, targetTop: number): number {
  let lo = 0;
  let hi = count - 1;
  let ans = count;
  while (lo <= hi) {
    const mid = (lo + hi) >>> 1;
    const bottom = offsets[mid + 1] ?? 0;
    if (bottom > targetTop) {
      ans = mid;
      hi = mid - 1;
    } else {
      lo = mid + 1;
    }
  }
  return Math.min(count - 1, ans);
}

function upperBoundTop(offsets: Float64Array, count: number, targetBottom: number): number {
  let lo = 0;
  let hi = count - 1;
  let ans = 0;
  while (lo <= hi) {
    const mid = (lo + hi) >>> 1;
    const top = offsets[mid] ?? 0;
    if (top < targetBottom) {
      ans = mid;
      lo = mid + 1;
    } else {
      hi = mid - 1;
    }
  }
  return Math.max(0, ans);
}

/**
 * Computes the visible item slice `[startIndex, endIndex]` plus spacer heights
 * using binary search over `offsets`.
 */
export function computeVirtualWindow(
  offsets: Float64Array,
  scrollTop: number,
  viewportHeight: number,
  overscanPx = 400,
): VirtualWindow {
  const count = Math.max(0, offsets.length - 1);
  if (count === 0) {
    return {
      startIndex: 0,
      endIndex: -1,
      topSpacerPx: 0,
      bottomSpacerPx: 0,
      totalHeightPx: 0,
    };
  }
  const totalHeightPx = offsets[count] ?? 0;
  const safeTop = Math.max(0, scrollTop);
  const safeHeight = Math.max(1, viewportHeight);
  const windowTop = Math.max(0, safeTop - overscanPx);
  const windowBottom = Math.min(totalHeightPx, safeTop + safeHeight + overscanPx);

  const startIndex = lowerBoundBottom(offsets, count, windowTop);
  const endIndex = Math.max(startIndex, upperBoundTop(offsets, count, windowBottom));
  const topSpacerPx = offsets[startIndex] ?? 0;
  const renderedBottom = offsets[endIndex + 1] ?? totalHeightPx;
  const bottomSpacerPx = Math.max(0, totalHeightPx - renderedBottom);

  return {
    startIndex,
    endIndex,
    topSpacerPx,
    bottomSpacerPx,
    totalHeightPx,
  };
}

/**
 * Returns the scrollTop delta needed to keep on-screen content stationary when
 * an offscreen item above `scrollTop` changes measured height.
 */
export function anchorScrollDelta(
  offsets: Float64Array,
  scrollTop: number,
  change: { readonly index: number; readonly prevHeight: number; readonly nextHeight: number },
): number {
  const { index, prevHeight, nextHeight } = change;
  if (index < 0 || index >= offsets.length - 1) {
    return 0;
  }
  const itemTop = offsets[index] ?? 0;
  if (itemTop + prevHeight <= scrollTop) {
    return nextHeight - prevHeight;
  }
  return 0;
}
