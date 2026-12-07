import { createEffect, createMemo, createSignal, onCleanup } from 'solid-js';
import { extractMarkdownHeadings } from '../../components/agent-stream/chat-outline';
import {
  buildClassicOverviewOutline,
  buildLatticeOverviewOutline,
  computeClassicVisibleOutline,
  overviewDocsOutlineScope,
  type ClassicOutlineHeadingBox,
  type ClassicOutlineSectionBox,
  type OverviewSectionAvailability,
} from './overview-outline-model';
import type { useOverviewLayoutStore, OverviewSectionId } from './overview-layout-store';
import type { OverviewController } from './use-overview-controller';

type OverviewLayout = ReturnType<typeof useOverviewLayoutStore>;

function escapeAttrValue(value: string): string {
  if (typeof globalThis.CSS?.escape === 'function') {
    return globalThis.CSS.escape(value);
  }
  return value.replaceAll(/([^a-zA-Z0-9_-])/gu, '\\$1');
}

function scrollBehavior(): ScrollBehavior {
  if (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  ) {
    return 'auto';
  }
  return 'smooth';
}

const CLASSIC_SCROLL_OFFSET_PX = 16;
const LATTICE_SCROLL_OFFSET_PX = 12;

function scrollTargetWithinContainer(
  container: HTMLElement,
  target: HTMLElement,
  offsetPx: number,
): void {
  const containerRect = container.getBoundingClientRect();
  const targetRect = target.getBoundingClientRect();
  const rawTop = container.scrollTop + (targetRect.top - containerRect.top) - offsetPx;
  const maxScrollTop = container.scrollHeight - container.clientHeight;
  const nextTop =
    maxScrollTop > 0 ? Math.max(0, Math.min(maxScrollTop, rawTop)) : Math.max(0, rawTop);
  if (typeof container.scrollTo === 'function') {
    container.scrollTo({ top: nextTop, behavior: scrollBehavior() });
  } else {
    container.scrollTop = nextTop;
  }
}

function findNearestScrollContainer(
  target: HTMLElement,
  boundary: HTMLElement,
): HTMLElement | null {
  let cur: HTMLElement | null = target.parentElement;
  while (cur !== null && cur !== boundary) {
    const overflowY = typeof getComputedStyle === 'function' ? getComputedStyle(cur).overflowY : '';
    if (
      overflowY === 'auto' ||
      overflowY === 'scroll' ||
      cur.classList.contains('overflow-y-auto')
    ) {
      return cur;
    }
    cur = cur.parentElement;
  }
  return null;
}

function toOverviewSectionId(value: string | null): OverviewSectionId | null {
  if (
    value === 'files' ||
    value === 'tasks' ||
    value === 'docs' ||
    value === 'about' ||
    value === 'languages' ||
    value === 'issues' ||
    value === 'graph' ||
    value === 'projects' ||
    value === 'activity' ||
    value === 'git'
  ) {
    return value;
  }
  return null;
}

function setsEqual<T>(a: ReadonlySet<T>, b: ReadonlySet<T>): boolean {
  if (a === b) {
    return true;
  }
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

export function useOverviewOutline(ctrl: OverviewController, layout: OverviewLayout) {
  const sectionAvailability = createMemo<OverviewSectionAvailability>(() => ({
    hasTasks: (ctrl.overview()?.tasks.length ?? 0) > 0,
    isGit: ctrl.overview()?.git.is_git === true,
    hasActivity:
      (ctrl.bundle()?.recentObservations.length ?? 0) > 0 ||
      (ctrl.bundle()?.memContext?.decisions.length ?? 0) > 0 ||
      (ctrl.overview()?.recent_files.length ?? 0) > 0,
  }));

  const docsHeadings = createMemo(() => {
    const doc = ctrl.markdownDoc();
    const path = ctrl.activeMdPath();
    if (doc === null || !doc.exists || doc.binary || path === '') {
      return [];
    }
    return extractMarkdownHeadings(doc.content, overviewDocsOutlineScope(path));
  });

  const activeDocLabel = (): string => {
    const p = ctrl.activeMdPath();
    return p === '' ? '' : (p.split('/').at(-1) ?? p);
  };

  const outlineModel = createMemo(() =>
    layout.mode() === 'classic'
      ? buildClassicOverviewOutline(layout.classicSections(), sectionAvailability(), docsHeadings())
      : buildLatticeOverviewOutline(layout.latticeState(), docsHeadings()),
  );

  const [activeSectionId, setActiveSectionId] = createSignal<OverviewSectionId | null>(null);
  const [activeHeadingId, setActiveHeadingId] = createSignal<string | null>(null);
  const [visibleSectionIds, setVisibleSectionIds] = createSignal<ReadonlySet<OverviewSectionId>>(
    new Set(),
  );
  const [visibleHeadingIds, setVisibleHeadingIds] = createSignal<ReadonlySet<string>>(new Set());
  const [highlightedSectionId, setHighlightedSectionId] = createSignal<OverviewSectionId | null>(
    null,
  );

  const [classicScrollEl, setClassicScrollEl] = createSignal<HTMLDivElement | undefined>(undefined);
  let latticeHostEl: HTMLDivElement | undefined;
  const setLatticeHostEl = (el: HTMLDivElement | undefined): void => {
    latticeHostEl = el;
  };

  let highlightTimer: number | undefined;
  let suppressSpyUntil = 0;

  const pulseHighlight = (id: OverviewSectionId): void => {
    setHighlightedSectionId(id);
    if (highlightTimer !== undefined) {
      window.clearTimeout(highlightTimer);
    }
    highlightTimer = window.setTimeout(() => {
      setHighlightedSectionId((cur) => (cur === id ? null : cur));
      highlightTimer = undefined;
    }, 900);
  };

  onCleanup(() => {
    if (highlightTimer !== undefined) {
      window.clearTimeout(highlightTimer);
    }
  });

  createEffect(() => {
    if (layout.mode() !== 'classic') {
      return;
    }
    const ids = outlineModel().groups.flatMap((group) => group.items.map((item) => item.id));
    if (ids.length === 0) {
      return;
    }
    const cur = activeSectionId();
    if (cur === null || !ids.includes(cur)) {
      const first = ids[0];
      if (first !== undefined) {
        setActiveSectionId(first);
      }
    }
  });

  const handleJumpSection = (id: OverviewSectionId): void => {
    setActiveHeadingId(null);
    if (layout.mode() === 'lattice') {
      layout.focusLatticeSection(id);
      setActiveSectionId(id);
      return;
    }
    setActiveSectionId(id);
    suppressSpyUntil = Date.now() + 450;
    const safeId = escapeAttrValue(id);
    const root = classicScrollEl();
    const target = root?.querySelector<HTMLElement>(`[data-overview-section="${safeId}"]`) ?? null;
    if (root !== undefined && target !== null) {
      scrollTargetWithinContainer(root, target, CLASSIC_SCROLL_OFFSET_PX);
    }
    pulseHighlight(id);
  };

  const handleJumpHeading = (anchorId: string): void => {
    if (layout.mode() === 'lattice') {
      layout.focusLatticeSection('docs');
      setActiveSectionId('docs');
      setActiveHeadingId(anchorId);
      requestAnimationFrame(() => {
        const host = latticeHostEl;
        if (host === undefined) {
          return;
        }
        const candidates = host.querySelectorAll<HTMLElement>('[data-outline-anchor]');
        for (const el of candidates) {
          if (el.getAttribute('data-outline-anchor') === anchorId) {
            const panelScroll = findNearestScrollContainer(el, host);
            if (panelScroll !== null) {
              scrollTargetWithinContainer(panelScroll, el, LATTICE_SCROLL_OFFSET_PX);
            }
            return;
          }
        }
      });
      return;
    }
    setActiveSectionId('docs');
    setActiveHeadingId(anchorId);
    suppressSpyUntil = Date.now() + 450;
    const root = classicScrollEl();
    if (root === undefined) {
      return;
    }
    const candidates = root.querySelectorAll<HTMLElement>('[data-outline-anchor]');
    for (const el of candidates) {
      if (el.getAttribute('data-outline-anchor') === anchorId) {
        scrollTargetWithinContainer(root, el, CLASSIC_SCROLL_OFFSET_PX);
        return;
      }
    }
    const fallback = root.querySelector<HTMLElement>(
      `[data-overview-section="${escapeAttrValue('docs')}"]`,
    );
    if (fallback !== null) {
      scrollTargetWithinContainer(root, fallback, CLASSIC_SCROLL_OFFSET_PX);
      pulseHighlight('docs');
    }
  };

  createEffect(() => {
    const root = classicScrollEl();
    const mode = layout.mode();
    const subroute = ctrl.state.overviewSubroute ?? 'code';
    const isOverviewScreen = ctrl.state.screen === 'overview';
    layout.classicSections();
    sectionAvailability();
    docsHeadings();
    const isClassicCode = isOverviewScreen && subroute === 'code' && mode === 'classic';
    if (!isClassicCode) {
      if (visibleSectionIds().size > 0) {
        setVisibleSectionIds(new Set<OverviewSectionId>());
      }
      if (visibleHeadingIds().size > 0) {
        setVisibleHeadingIds(new Set<string>());
      }
      return;
    }
    if (root === undefined) {
      return;
    }

    let frame: number | undefined;
    const flush = (): void => {
      frame = undefined;
      syncClassicSpy();
    };
    const schedule = (): void => {
      if (frame !== undefined) {
        return;
      }
      frame = requestAnimationFrame(flush);
    };
    const syncClassicSpy = (): void => {
      const rootRect = root.getBoundingClientRect();
      const sectionBoxes: ClassicOutlineSectionBox[] = [];
      for (const el of root.querySelectorAll<HTMLElement>('[data-overview-section]')) {
        const id = toOverviewSectionId(el.getAttribute('data-overview-section'));
        if (id === null) {
          continue;
        }
        const rect = el.getBoundingClientRect();
        sectionBoxes.push({ id, top: rect.top, bottom: rect.bottom });
      }
      const headingBoxes: ClassicOutlineHeadingBox[] = [];
      for (const el of root.querySelectorAll<HTMLElement>('[data-outline-anchor]')) {
        const anchorId = el.getAttribute('data-outline-anchor') ?? '';
        if (anchorId === '') {
          continue;
        }
        const rect = el.getBoundingClientRect();
        headingBoxes.push({ anchorId, top: rect.top, bottom: rect.bottom });
      }
      const next = computeClassicVisibleOutline({
        viewportTop: rootRect.top,
        viewportBottom: rootRect.bottom,
        sections: sectionBoxes,
        headings: headingBoxes,
      });
      if (next === null) {
        return;
      }
      const nextVisibleSections = new Set(next.visibleSectionIds);
      if (!setsEqual(visibleSectionIds(), nextVisibleSections)) {
        setVisibleSectionIds(nextVisibleSections);
      }
      const nextVisibleHeadings = new Set(next.visibleHeadingIds);
      if (!setsEqual(visibleHeadingIds(), nextVisibleHeadings)) {
        setVisibleHeadingIds(nextVisibleHeadings);
      }
      if (Date.now() < suppressSpyUntil) {
        return;
      }
      setActiveSectionId((cur) => (cur === next.activeSectionId ? cur : next.activeSectionId));
      setActiveHeadingId((cur) => (cur === next.activeHeadingId ? cur : next.activeHeadingId));
    };
    schedule();
    root.addEventListener('scroll', schedule, { passive: true });
    let resizeObserver: ResizeObserver | undefined;
    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver(schedule);
      resizeObserver.observe(root);
      const firstChild = root.firstElementChild;
      if (firstChild instanceof HTMLElement) {
        resizeObserver.observe(firstChild);
      }
    }
    onCleanup(() => {
      if (frame !== undefined) {
        cancelAnimationFrame(frame);
        frame = undefined;
      }
      root.removeEventListener('scroll', schedule);
      resizeObserver?.disconnect();
    });
  });

  return {
    sectionAvailability,
    docsHeadings,
    activeDocLabel,
    outlineModel,
    activeSectionId,
    activeHeadingId,
    visibleSectionIds,
    visibleHeadingIds,
    highlightedSectionId,
    classicScrollEl,
    setClassicScrollEl,
    setLatticeHostEl,
    handleJumpSection,
    handleJumpHeading,
  };
}

export type OverviewOutline = ReturnType<typeof useOverviewOutline>;
