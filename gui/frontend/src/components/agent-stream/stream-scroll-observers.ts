import type { ConversationTurn } from './chat-turn-rail';
import { gapToBottom } from './smooth-auto-scroll';

export interface TurnViewportState {
  readonly activeTurn: number;
  readonly visibleIndices: ReadonlySet<number>;
}

export interface MeasureTurnViewportOptions {
  readonly root: HTMLElement | undefined;
  readonly anchorToIndex: ReadonlyMap<string, number>;
  readonly totalTurns: number;
  readonly pinnedToBottom?: boolean;
}

interface TurnSpan {
  top: number;
  bottom: number;
}

const AT_BOTTOM_THRESHOLD_PX = 4;

function readingLineFor(viewTop: number, viewHeight: number): number {
  const offset = viewHeight > 0 ? Math.min(96, Math.max(24, viewHeight * 0.35)) : 96;
  return viewTop + offset;
}

function collectTurnSpans(
  root: HTMLElement,
  anchorToIndex: ReadonlyMap<string, number>,
): Map<number, TurnSpan> {
  const spans = new Map<number, TurnSpan>();
  for (const node of root.querySelectorAll<HTMLElement>('[data-turn-anchor]')) {
    const anchorId = node.getAttribute('data-turn-anchor') ?? '';
    const index = anchorToIndex.get(anchorId);
    if (index === undefined) {
      continue;
    }
    const rect = node.getBoundingClientRect();
    const prev = spans.get(index);
    if (prev === undefined) {
      spans.set(index, { top: rect.top, bottom: rect.bottom });
    } else {
      prev.top = Math.min(prev.top, rect.top);
      prev.bottom = Math.max(prev.bottom, rect.bottom);
    }
  }
  return spans;
}

function spanDistanceToLine(span: TurnSpan, line: number): number {
  if (line < span.top) {
    return span.top - line;
  }
  if (line > span.bottom) {
    return line - span.bottom;
  }
  return 0;
}

/**
 * Computes which turns are currently visible in the scroll viewport and which turn is active.
 */
export function measureTurnViewportState(options: MeasureTurnViewportOptions): TurnViewportState {
  if (options.totalTurns <= 0) {
    return { activeTurn: 1, visibleIndices: new Set() };
  }
  const root = options.root;
  if (root === undefined) {
    const fallback = options.pinnedToBottom !== false ? options.totalTurns : 1;
    return { activeTurn: fallback, visibleIndices: new Set([fallback]) };
  }
  const rootRect = root.getBoundingClientRect();
  const viewHeight = rootRect.height > 0 ? rootRect.height : root.clientHeight;
  const spans = collectTurnSpans(root, options.anchorToIndex);
  const atBottom = gapToBottom(root) <= AT_BOTTOM_THRESHOLD_PX;

  if (viewHeight <= 0 || spans.size === 0) {
    const fallback = atBottom || options.pinnedToBottom !== false ? options.totalTurns : 1;
    return { activeTurn: fallback, visibleIndices: new Set([fallback]) };
  }

  let anyNonZeroSpan = false;
  for (const span of spans.values()) {
    if (span.top !== 0 || span.bottom !== 0) {
      anyNonZeroSpan = true;
      break;
    }
  }
  if (!anyNonZeroSpan) {
    const fallback = atBottom || options.pinnedToBottom !== false ? options.totalTurns : 1;
    return { activeTurn: fallback, visibleIndices: new Set([fallback]) };
  }

  const viewTop = rootRect.top;
  const viewBottom = rootRect.height > 0 ? rootRect.bottom : viewTop + viewHeight;
  const visible = new Set<number>();
  for (const [index, span] of spans) {
    const overlaps =
      span.bottom > span.top
        ? span.bottom > viewTop + 1 && span.top < viewBottom - 1
        : span.top >= viewTop && span.top <= viewBottom;
    if (overlaps) {
      visible.add(index);
    }
  }

  if (atBottom && visible.size > 0) {
    let latest = 1;
    for (const idx of visible) {
      if (idx > latest) {
        latest = idx;
      }
    }
    return { activeTurn: latest, visibleIndices: visible };
  }

  const readingLine = readingLineFor(viewTop, viewHeight);
  const candidates = visible.size > 0 ? visible : new Set(spans.keys());
  let bestIndex = 1;
  let bestDistance = Number.POSITIVE_INFINITY;
  let bestTop = Number.NEGATIVE_INFINITY;

  for (const idx of candidates) {
    const span = spans.get(idx);
    if (span === undefined) {
      continue;
    }
    const distance = spanDistanceToLine(span, readingLine);
    if (
      distance < bestDistance - 0.5 ||
      (Math.abs(distance - bestDistance) <= 0.5 && span.top > bestTop)
    ) {
      bestDistance = distance;
      bestIndex = idx;
      bestTop = span.top;
    }
  }

  const nextVisible = visible.size > 0 ? visible : new Set([bestIndex]);
  return { activeTurn: bestIndex, visibleIndices: nextVisible };
}

export function pickOutlineAnchorByProximity(
  root: HTMLElement | undefined,
  anchorToCanonicalTurn?: ReadonlyMap<string, string>,
): string | null {
  if (root === undefined) {
    return null;
  }
  const rootRect = root.getBoundingClientRect();
  const viewHeight = rootRect.height > 0 ? rootRect.height : root.clientHeight;
  const readingLine = readingLineFor(rootRect.top, viewHeight);
  const headings = root.querySelectorAll<HTMLElement>('[data-outline-anchor]');
  let bestHeading: string | null = null;
  let bestHeadingTop = Number.NEGATIVE_INFINITY;
  let bestHeadingDelta = Number.POSITIVE_INFINITY;
  for (const node of headings) {
    const top = node.getBoundingClientRect().top;
    if (top <= readingLine + 24) {
      const delta = Math.abs(readingLine - top);
      if (delta < bestHeadingDelta) {
        bestHeadingDelta = delta;
        bestHeading = node.getAttribute('data-outline-anchor');
        bestHeadingTop = top;
      }
    }
  }
  const turnNodes = root.querySelectorAll<HTMLElement>('[data-turn-anchor]');
  let bestTurn: string | null = null;
  let bestTurnTop = Number.NEGATIVE_INFINITY;
  let bestTurnDelta = Number.POSITIVE_INFINITY;
  for (const node of turnNodes) {
    const rawId = node.getAttribute('data-turn-anchor');
    if (rawId === null || rawId === '') {
      continue;
    }
    const canonicalId = anchorToCanonicalTurn?.get(rawId) ?? rawId;
    const top = node.getBoundingClientRect().top;
    const delta = Math.abs(top - readingLine);
    if (delta < bestTurnDelta) {
      bestTurnDelta = delta;
      bestTurn = canonicalId;
      bestTurnTop = top;
    }
  }
  if (bestHeading !== null) {
    if (bestTurn !== null && bestTurnTop <= readingLine + 24 && bestTurnTop > bestHeadingTop) {
      return bestTurn;
    }
    return bestHeading;
  }
  return bestTurn;
}

export function findActiveTurnByProximity(
  root: HTMLElement | undefined,
  turns: readonly ConversationTurn[],
): number | null {
  if (root === undefined || turns.length === 0) {
    return null;
  }
  const top = root.getBoundingClientRect().top;
  const anchors = root.querySelectorAll('[data-turn-anchor]');
  let best = turns[0]?.index ?? 1;
  let bestDelta = Number.POSITIVE_INFINITY;
  anchors.forEach((node) => {
    if (node instanceof HTMLElement) {
      const delta = Math.abs(node.getBoundingClientRect().top - top - 96);
      if (delta < bestDelta) {
        bestDelta = delta;
        const dot = node.getAttribute('data-turn-anchor') ?? '';
        const match = turns.find((turn) => turn.anchorId === dot);
        if (match !== undefined) {
          best = match.index;
        }
      }
    }
  });
  return best;
}

export interface OutlineObserverHandle {
  readonly disconnect: () => void;
}

export function createOutlineIntersectionObserver(
  getRoot: () => HTMLElement | undefined,
  emitActiveOutline: (anchorId: string | null) => void,
  anchorToCanonicalTurn?: ReadonlyMap<string, string>,
): OutlineObserverHandle | null {
  const root = getRoot();
  if (root === undefined) {
    return null;
  }
  if (typeof IntersectionObserver === 'undefined') {
    emitActiveOutline(pickOutlineAnchorByProximity(root, anchorToCanonicalTurn));
    return null;
  }
  let rafId = 0;

  const flushOutline = (): void => {
    rafId = 0;
    const rootEl = getRoot();
    if (rootEl === undefined) {
      return;
    }
    emitActiveOutline(pickOutlineAnchorByProximity(rootEl, anchorToCanonicalTurn));
  };

  const observer = new IntersectionObserver(
    () => {
      if (rafId === 0) {
        rafId = window.requestAnimationFrame(flushOutline);
      }
    },
    { root, rootMargin: '0px 0px -35% 0px', threshold: [0, 1] },
  );

  for (const node of root.querySelectorAll('[data-outline-anchor], [data-turn-anchor]')) {
    observer.observe(node);
  }

  return {
    disconnect: () => {
      observer.disconnect();
      if (rafId !== 0) {
        window.cancelAnimationFrame(rafId);
        rafId = 0;
      }
    },
  };
}

export interface TurnObserverOptions {
  readonly getRoot: () => HTMLElement | undefined;
  readonly turns: readonly ConversationTurn[];
  readonly anchorToIndex?: ReadonlyMap<string, number>;
  readonly isPinnedToBottom?: () => boolean;
  readonly getActiveTurn: () => number;
  readonly getVisibleIndices: () => ReadonlySet<number>;
  readonly onActiveTurn: (index: number) => void;
  readonly onVisibleIndices: (indices: ReadonlySet<number>) => void;
}

export function sameNumberSet(a: ReadonlySet<number>, b: ReadonlySet<number>): boolean {
  if (a.size !== b.size) {
    return false;
  }
  for (const value of a) {
    if (!b.has(value)) {
      return false;
    }
  }
  return true;
}

export function createTurnIntersectionObserver(
  options: TurnObserverOptions,
): OutlineObserverHandle | null {
  const root = options.getRoot();
  if (root === undefined || typeof IntersectionObserver === 'undefined') {
    return null;
  }
  const anchorToIndex =
    options.anchorToIndex ??
    new Map<string, number>(options.turns.map((turn) => [turn.anchorId, turn.index]));
  let rafId = 0;

  const flushTurnVisibility = (): void => {
    rafId = 0;
    const rootEl = options.getRoot();
    if (rootEl === undefined) {
      return;
    }
    const next = measureTurnViewportState({
      root: rootEl,
      anchorToIndex,
      totalTurns: options.turns.length,
      pinnedToBottom: options.isPinnedToBottom?.(),
    });
    if (!sameNumberSet(options.getVisibleIndices(), next.visibleIndices)) {
      options.onVisibleIndices(next.visibleIndices);
    }
    if (next.activeTurn !== options.getActiveTurn()) {
      options.onActiveTurn(next.activeTurn);
    }
  };

  const observer = new IntersectionObserver(
    () => {
      if (rafId === 0) {
        rafId = window.requestAnimationFrame(flushTurnVisibility);
      }
    },
    { root, rootMargin: '0px 0px 0px 0px', threshold: [0, 1] },
  );

  for (const node of root.querySelectorAll('[data-turn-anchor]')) {
    observer.observe(node);
  }

  return {
    disconnect: () => {
      observer.disconnect();
      if (rafId !== 0) {
        window.cancelAnimationFrame(rafId);
        rafId = 0;
      }
    },
  };
}
