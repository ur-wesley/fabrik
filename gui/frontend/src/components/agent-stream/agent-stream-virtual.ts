import { createSignal } from 'solid-js';
import { buildPrefixOffsets, computeVirtualWindow } from '../../lib/virtual-list';

export const STREAM_VIRTUAL_THRESHOLD = 16;
export const DEFAULT_STREAM_ROW_HEIGHT = 96;
export const DEFAULT_VIRTUAL_VIEWPORT_HEIGHT = 720;
export const STREAM_VIRTUAL_OVERSCAN_PX = 480;

export interface StreamVirtualSlice<T> {
  readonly items: readonly T[];
  readonly topSpacerPx: number;
  readonly bottomSpacerPx: number;
  readonly virtualized: boolean;
}

export interface ComputeStreamSliceInput {
  readonly scrollTop: number;
  readonly viewportHeight: number;
  readonly pinnedToBottom: boolean;
  readonly gapPx: number;
}

export interface StreamVirtualizer {
  readonly measure: (id: string, heightPx: number) => void;
  readonly reset: () => void;
  readonly getHeight: (id: string) => number;
  readonly getOffsets: (items: readonly { readonly id: string }[], gapPx: number) => Float64Array;
  readonly computeSlice: <T extends { readonly id: string }>(
    items: readonly T[],
    input: ComputeStreamSliceInput,
  ) => StreamVirtualSlice<T>;
}

/**
 * Prefix-sum windowing helper for long `AgentStreamConsole` lists.
 * Below `STREAM_VIRTUAL_THRESHOLD`, returns the full list unmodified so small
 * conversations incur zero spacer overhead.
 *
 * Measured heights are exposed through a reactive revision signal so the owner
 * memo recomputes after a row's `ResizeObserver` reports a real size change.
 */
export function createStreamVirtualizer(): StreamVirtualizer {
  const heights = new Map<string, number>();
  const [measureRev, setMeasureRev] = createSignal(0);
  let measureRafId = 0;

  const scheduleMeasureRev = (): void => {
    if (typeof window === 'undefined' || typeof window.requestAnimationFrame !== 'function') {
      setMeasureRev((value) => value + 1);
      return;
    }
    if (measureRafId !== 0) {
      return;
    }
    measureRafId = window.requestAnimationFrame(() => {
      measureRafId = 0;
      setMeasureRev((value) => value + 1);
    });
  };

  const measure = (id: string, heightPx: number): void => {
    if (!Number.isFinite(heightPx) || heightPx <= 0) {
      return;
    }
    const prev = heights.get(id) ?? DEFAULT_STREAM_ROW_HEIGHT;
    if (Math.abs(heightPx - prev) < 1) {
      return;
    }
    heights.set(id, heightPx);
    scheduleMeasureRev();
  };

  const reset = (): void => {
    heights.clear();
  };

  const getHeight = (id: string): number => heights.get(id) ?? DEFAULT_STREAM_ROW_HEIGHT;

  const getOffsets = (items: readonly { readonly id: string }[], gapPx: number): Float64Array =>
    buildPrefixOffsets(
      items.map((item) => getHeight(item.id)),
      gapPx,
    );

  const computeSlice = <T extends { readonly id: string }>(
    items: readonly T[],
    input: ComputeStreamSliceInput,
  ): StreamVirtualSlice<T> => {
    // Subscribe the caller's memo to measured-height updates.
    void measureRev();

    if (items.length < STREAM_VIRTUAL_THRESHOLD) {
      return {
        items,
        topSpacerPx: 0,
        bottomSpacerPx: 0,
        virtualized: false,
      };
    }

    const rowHeights = items.map((item) => getHeight(item.id));
    const offsets = buildPrefixOffsets(rowHeights, input.gapPx);
    const totalHeight = offsets[items.length] ?? 0;
    const viewportHeight =
      input.viewportHeight > 0 ? input.viewportHeight : DEFAULT_VIRTUAL_VIEWPORT_HEIGHT;
    const effectiveScrollTop =
      input.pinnedToBottom && input.scrollTop <= 0
        ? Math.max(0, totalHeight - viewportHeight)
        : Math.max(0, input.scrollTop);

    const win = computeVirtualWindow(
      offsets,
      effectiveScrollTop,
      viewportHeight,
      STREAM_VIRTUAL_OVERSCAN_PX,
    );

    return {
      items: win.endIndex >= win.startIndex ? items.slice(win.startIndex, win.endIndex + 1) : [],
      topSpacerPx: win.topSpacerPx,
      bottomSpacerPx: win.bottomSpacerPx,
      virtualized: true,
    };
  };

  return { measure, reset, getHeight, getOffsets, computeSlice };
}
