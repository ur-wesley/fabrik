import { Virtualizer } from '@pierre/diffs';
import {
  createEffect,
  createMemo,
  createSignal,
  onCleanup,
  type Accessor,
  type Setter,
} from 'solid-js';
import {
  anchorScrollDelta,
  buildPrefixOffsets,
  computeVirtualWindow,
  offsetForIndex,
} from '../../lib/virtual-list';
import type { DiffLayoutMode } from '../../stores/diff-prefs';
import { estimateFileDiffHeight, type DiffDocumentFile } from './diff-model';
import type { LoadedFilePair } from './pierre-file-diff';

const DIFF_OVERSCAN_PX = 900;

export interface UseDiffVirtualizerOptions {
  readonly visibleDocs: Accessor<readonly DiffDocumentFile[]>;
  readonly collapsedPaths: Accessor<ReadonlySet<string>>;
  readonly setCollapsedPaths: Setter<ReadonlySet<string>>;
  readonly loadedPairs: Accessor<Readonly<Record<string, LoadedFilePair>>>;
  readonly activePath: Accessor<string | null>;
  readonly setActivePath: Setter<string | null>;
  readonly mode: () => DiffLayoutMode;
  readonly wrap: () => boolean;
  readonly totalsHunks: () => number;
  readonly searchMatches: () => readonly { readonly path: string }[];
  readonly hunkCursor: Accessor<number>;
  readonly setHunkCursor: Setter<number>;
  readonly searchIndex: Accessor<number>;
  readonly setSearchIndex: Setter<number>;
  readonly activeRawDiff: Accessor<string>;
}

/**
 * Height-cached virtualizer window, active-file scroll tracking, and jump navigation for diffs.
 */
export function useDiffVirtualizer(opts: UseDiffVirtualizerOptions) {
  const [scrollEl, setScrollEl] = createSignal<HTMLDivElement | null>(null);
  const [scrollTop, setScrollTop] = createSignal(0);
  const [viewportHeight, setViewportHeight] = createSignal(600);
  const [activeVirtualizer, setActiveVirtualizer] = createSignal<Virtualizer | undefined>(
    undefined,
  );
  const [measureRev, setMeasureRev] = createSignal(0);

  let scrollHostRef: HTMLDivElement | undefined;
  let contentHostRef: HTMLDivElement | undefined;
  let measureRafId = 0;
  let scrollJumpToken = 0;
  const fileElMap = new Map<string, HTMLElement>();
  const measuredHeights = new Map<string, number>();

  createEffect(() => {
    void opts.activeRawDiff();
    measuredHeights.clear();
  });

  const heightKey = (doc: DiffDocumentFile, collapsed: boolean, hasPair: boolean): string =>
    `${doc.path}|${doc.rawPatch.length}|${opts.mode()}|${opts.wrap() ? 1 : 0}|${collapsed ? 1 : 0}|${hasPair ? 1 : 0}`;

  const fileHeights = createMemo(() => {
    void measureRev();
    const docs = opts.visibleDocs();
    const collapsed = opts.collapsedPaths();
    const pairs = opts.loadedPairs();
    return docs.map((doc) => {
      const isCollapsed = collapsed.has(doc.path);
      const hasPair = pairs[doc.path] !== undefined;
      const measured = measuredHeights.get(heightKey(doc, isCollapsed, hasPair));
      return measured ?? estimateFileDiffHeight(doc, isCollapsed);
    });
  });

  const fileOffsets = createMemo(() => buildPrefixOffsets(fileHeights()));

  const fileWindow = createMemo(() =>
    computeVirtualWindow(fileOffsets(), scrollTop(), viewportHeight(), DIFF_OVERSCAN_PX),
  );

  const windowedDocs = createMemo(() => {
    const win = fileWindow();
    if (win.endIndex < win.startIndex) {
      return [];
    }
    return opts.visibleDocs().slice(win.startIndex, win.endIndex + 1);
  });

  createEffect(() => {
    const root = scrollEl();
    if (root === null) {
      setActiveVirtualizer(undefined);
      return;
    }
    setViewportHeight(Math.max(1, root.clientHeight));
    setScrollTop(root.scrollTop);

    const v = new Virtualizer({
      overscrollSize: 700,
      intersectionObserverMargin: 1600,
    });
    v.setup(root, contentHostRef);
    setActiveVirtualizer(v);

    let scrollRaf = 0;
    const handleScroll = (): void => {
      if (scrollRaf !== 0) {
        return;
      }
      scrollRaf = window.requestAnimationFrame(() => {
        scrollRaf = 0;
        const curTop = root.scrollTop;
        setScrollTop(curTop);
        const docs = opts.visibleDocs();
        if (docs.length > 0) {
          const offs = fileOffsets();
          const midY = curTop + root.clientHeight * 0.25;
          const win = computeVirtualWindow(offs, midY, 1, 0);
          const curDoc = docs[win.startIndex];
          if (curDoc !== undefined && curDoc.path !== opts.activePath()) {
            opts.setActivePath(curDoc.path);
          }
        }
      });
    };

    const ro = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry !== undefined) {
        setViewportHeight(Math.max(1, entry.contentRect.height));
      }
    });
    ro.observe(root);
    root.addEventListener('scroll', handleScroll, { passive: true });
    onCleanup(() => {
      if (scrollRaf !== 0) {
        window.cancelAnimationFrame(scrollRaf);
      }
      if (measureRafId !== 0) {
        window.cancelAnimationFrame(measureRafId);
        measureRafId = 0;
      }
      root.removeEventListener('scroll', handleScroll);
      ro.disconnect();
      v.cleanUp();
      setActiveVirtualizer(undefined);
    });
  });

  const scrollToFile = (path: string): void => {
    opts.setActivePath(path);
    if (opts.collapsedPaths().has(path)) {
      opts.setCollapsedPaths((prev) => {
        const next = new Set(prev);
        next.delete(path);
        return next;
      });
    }
    const idx = opts.visibleDocs().findIndex((d) => d.path === path);
    if (idx < 0 || scrollHostRef === undefined) {
      return;
    }
    const token = ++scrollJumpToken;
    const targetTop = offsetForIndex(fileOffsets(), idx);
    scrollHostRef.scrollTop = targetTop;
    setScrollTop(targetTop);
    window.requestAnimationFrame(() => {
      if (token !== scrollJumpToken) {
        return;
      }
      const target = fileElMap.get(path);
      if (target !== undefined) {
        target.scrollIntoView({ behavior: 'auto', block: 'start' });
      }
    });
  };

  const stepHunk = (delta: -1 | 1): void => {
    const total = opts.totalsHunks();
    if (total === 0) {
      return;
    }
    const next = (opts.hunkCursor() + delta + total) % total;
    opts.setHunkCursor(next);
    let running = 0;
    for (const doc of opts.visibleDocs()) {
      if (next < running + doc.hunkCount) {
        scrollToFile(doc.path);
        return;
      }
      running += doc.hunkCount;
    }
  };

  const stepSearchMatch = (delta: -1 | 1): void => {
    const matches = opts.searchMatches();
    if (matches.length === 0) {
      return;
    }
    const next = (opts.searchIndex() + delta + matches.length) % matches.length;
    opts.setSearchIndex(next);
    const match = matches[next];
    if (match !== undefined) {
      scrollToFile(match.path);
    }
  };

  const attachSectionMeasure = (el: HTMLElement, doc: DiffDocumentFile): void => {
    fileElMap.set(doc.path, el);
    const ro = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry === undefined) {
        return;
      }
      const nextHeight = Math.round(entry.contentRect.height);
      if (nextHeight <= 0) {
        return;
      }
      const collapsed = opts.collapsedPaths().has(doc.path);
      const hasPair = opts.loadedPairs()[doc.path] !== undefined;
      const key = heightKey(doc, collapsed, hasPair);
      const prevHeight = measuredHeights.get(key) ?? estimateFileDiffHeight(doc, collapsed);
      if (Math.abs(nextHeight - prevHeight) < 2) {
        return;
      }
      measuredHeights.set(key, nextHeight);
      const root = scrollHostRef;
      if (root !== undefined) {
        const idx = opts.visibleDocs().findIndex((d) => d.path === doc.path);
        const delta = anchorScrollDelta(fileOffsets(), root.scrollTop, {
          index: idx,
          prevHeight,
          nextHeight,
        });
        if (delta !== 0) {
          root.scrollTop += delta;
        }
      }
      if (measureRafId === 0) {
        measureRafId = window.requestAnimationFrame(() => {
          measureRafId = 0;
          setMeasureRev((v) => v + 1);
        });
      }
    });
    ro.observe(el);
    onCleanup(() => {
      ro.disconnect();
      if (fileElMap.get(doc.path) === el) {
        fileElMap.delete(doc.path);
      }
    });
  };

  return {
    activeVirtualizer,
    fileWindow,
    windowedDocs,
    scrollToFile,
    stepHunk,
    stepSearchMatch,
    attachSectionMeasure,
    setScrollHostRef: (el: HTMLDivElement) => {
      scrollHostRef = el;
      setScrollEl(el);
    },
    setContentHostRef: (el: HTMLDivElement) => {
      contentHostRef = el;
    },
    clearViewportRefs: () => {
      scrollHostRef = undefined;
      contentHostRef = undefined;
      setScrollEl(null);
    },
  };
}
