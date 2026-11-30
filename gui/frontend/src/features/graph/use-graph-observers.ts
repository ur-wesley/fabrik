import type { Accessor, Setter } from 'solid-js';
import type { createNodeGeometryStore } from './node-geometry-store';

export interface GraphViewportObservers {
  readonly bindCardMeasure: (thoughtId: string, el: HTMLDivElement | undefined) => void;
  readonly bindViewportElement: (el: HTMLDivElement) => void;
  readonly getViewportEl: () => HTMLDivElement | undefined;
  readonly cleanupObservers: () => void;
}

/**
 * Shared ResizeObserver helpers for graph cards and the viewport container.
 */
export function createGraphObservers(
  nodeGeo: ReturnType<typeof createNodeGeometryStore>,
  setViewportPixels: Setter<{ readonly w: number; readonly h: number }>,
  setViewportEl?: Accessor<HTMLDivElement | undefined>,
): GraphViewportObservers {
  void setViewportEl;
  const cardResizeTargets = new WeakMap<Element, string>();
  const cardElementById = new Map<string, HTMLDivElement>();
  let sharedResizeObserver: ResizeObserver | null = null;
  let viewportResizeObserver: ResizeObserver | null = null;
  let viewportEl: HTMLDivElement | undefined;

  const ensureResizeObserver = (): ResizeObserver => {
    if (sharedResizeObserver !== null) {
      return sharedResizeObserver;
    }
    sharedResizeObserver = new ResizeObserver((entries) => {
      const updates: (readonly [string, { readonly w: number; readonly h: number }])[] = [];
      for (const entry of entries) {
        const thoughtId = cardResizeTargets.get(entry.target);
        if (thoughtId === undefined) {
          continue;
        }
        const box = entry.borderBoxSize?.[0];
        const w =
          box !== undefined ? Math.round(box.inlineSize) : Math.round(entry.contentRect.width);
        const h =
          box !== undefined ? Math.round(box.blockSize) : Math.round(entry.contentRect.height);
        if (w > 0 && h > 0) {
          updates.push([thoughtId, { w, h }]);
        }
      }
      nodeGeo.batchSetSizes(updates);
    });
    return sharedResizeObserver;
  };

  const bindCardMeasure = (thoughtId: string, el: HTMLDivElement | undefined): void => {
    const prev = cardElementById.get(thoughtId);
    if (prev !== undefined && prev !== el) {
      sharedResizeObserver?.unobserve(prev);
      cardResizeTargets.delete(prev);
      cardElementById.delete(thoughtId);
    }
    if (el === undefined || prev === el) {
      return;
    }
    cardElementById.set(thoughtId, el);
    cardResizeTargets.set(el, thoughtId);
    ensureResizeObserver().observe(el);
  };

  const bindViewportElement = (el: HTMLDivElement): void => {
    viewportEl = el;
    viewportResizeObserver?.disconnect();
    viewportResizeObserver = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry === undefined) {
        return;
      }
      const width = Math.round(entry.contentRect.width);
      const height = Math.round(entry.contentRect.height);
      if (width > 0 && height > 0) {
        setViewportPixels({ w: width, h: height });
      }
    });
    viewportResizeObserver.observe(el);
    const width = Math.round(el.clientWidth);
    const height = Math.round(el.clientHeight);
    if (width > 0 && height > 0) {
      setViewportPixels({ w: width, h: height });
    }
  };

  const cleanupObservers = (): void => {
    sharedResizeObserver?.disconnect();
    sharedResizeObserver = null;
    viewportResizeObserver?.disconnect();
    viewportResizeObserver = null;
    cardElementById.clear();
  };

  return {
    bindCardMeasure,
    bindViewportElement,
    getViewportEl: () => viewportEl,
    cleanupObservers,
  };
}
