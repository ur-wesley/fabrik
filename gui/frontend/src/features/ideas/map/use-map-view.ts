import { createMemo, createSignal, onCleanup, onMount, type Accessor, type Setter } from 'solid-js';
import { clampZoom } from '../../graph/graph-view-helpers';
import { fitZoom, type MapPoint, type MapRect } from './map-model';

interface PanDrag {
  readonly startX: number;
  readonly startY: number;
  readonly originX: number;
  readonly originY: number;
  readonly button: number;
  moved: boolean;
}

export interface MapViewOptions {
  readonly onBackgroundClick: () => void;
  readonly onBackgroundPointerDown?: () => void;
}

export interface MapView {
  readonly pan: Accessor<MapPoint>;
  readonly zoom: Accessor<number>;
  readonly viewportPixels: Accessor<{ readonly w: number; readonly h: number }>;
  readonly viewportWorld: Accessor<MapRect>;
  readonly isPanning: Accessor<boolean>;
  readonly setPan: Setter<MapPoint>;
  readonly setZoom: Setter<number>;
  /** Shows the whole area, never larger than 100%. */
  readonly fit: (area: MapRect) => void;
  readonly bindViewport: (el: HTMLDivElement) => void;
  readonly handleWheel: (event: WheelEvent) => void;
  readonly handlePointerDown: (event: PointerEvent) => void;
  readonly handlePointerMove: (event: PointerEvent) => void;
  readonly handlePointerUp: (event: PointerEvent) => void;
  readonly handlePointerCancel: () => void;
}

function capturePointer(event: PointerEvent): void {
  const element = event.currentTarget instanceof Element ? event.currentTarget : null;
  try {
    element?.setPointerCapture(event.pointerId);
  } catch {
    // Synthetic pointer events in tests have no active pointer id.
  }
}

/** Pan, wheel zoom and viewport measurement of the Ideas map. */
export function createMapView(options: MapViewOptions): MapView {
  const [pan, setPan] = createSignal<MapPoint>({ x: 0, y: 0 });
  const [zoom, setZoom] = createSignal(1);
  const [isPanning, setIsPanning] = createSignal(false);
  const [viewportPixels, setViewportPixels] = createSignal<{
    readonly w: number;
    readonly h: number;
  }>({ w: 960, h: 640 });
  let viewportEl: HTMLDivElement | null = null;
  let panDrag: PanDrag | null = null;

  const viewportWorld = createMemo<MapRect>(() => {
    const pixels = viewportPixels();
    const point = pan();
    const scale = zoom();
    return {
      x: -point.x / scale,
      y: -point.y / scale,
      width: pixels.w / scale,
      height: pixels.h / scale,
    };
  });

  const applySize = (width: number, height: number): void => {
    const w = Math.round(width);
    const h = Math.round(height);
    if (w > 0 && h > 0) {
      setViewportPixels({ w, h });
    }
  };

  onMount(() => {
    if (viewportEl === null) {
      return;
    }
    applySize(viewportEl.clientWidth, viewportEl.clientHeight);
    if (typeof ResizeObserver !== 'function') {
      return;
    }
    const observer = new ResizeObserver((entries) => {
      const entry = entries[0];
      if (entry === undefined) {
        return;
      }
      applySize(entry.contentRect.width, entry.contentRect.height);
    });
    observer.observe(viewportEl);
    onCleanup(() => observer.disconnect());
  });

  const bindViewport = (el: HTMLDivElement): void => {
    viewportEl = el;
  };

  const fit = (area: MapRect): void => {
    const pixels = viewportPixels();
    const scale = clampZoom(fitZoom(area, pixels));
    setZoom(scale);
    setPan({
      x: pixels.w / 2 - (area.x + area.width / 2) * scale,
      y: pixels.h / 2 - (area.y + area.height / 2) * scale,
    });
  };

  const handleWheel = (event: WheelEvent): void => {
    event.preventDefault();
    const element = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    const rect = element?.getBoundingClientRect();
    const pixels = viewportPixels();
    let originX = pixels.w / 2;
    let originY = pixels.h / 2;
    if (rect !== undefined && rect.width > 0 && rect.height > 0) {
      originX = event.clientX - rect.left;
      originY = event.clientY - rect.top;
    }
    const previousZoom = zoom();
    const nextZoom = clampZoom(previousZoom * Math.exp(-event.deltaY * 0.0015));
    if (nextZoom === previousZoom) {
      return;
    }
    const previousPan = pan();
    const worldX = (originX - previousPan.x) / previousZoom;
    const worldY = (originY - previousPan.y) / previousZoom;
    setZoom(nextZoom);
    setPan({ x: originX - worldX * nextZoom, y: originY - worldY * nextZoom });
  };

  const handlePointerDown = (event: PointerEvent): void => {
    if (event.button !== 0 && event.button !== 1) {
      return;
    }
    const target = event.target instanceof Element ? event.target : null;
    if (
      target?.closest(
        '[data-idea-id], [data-link-key], [data-map-overlay], [data-connect-handle]',
      ) !== null
    ) {
      return;
    }
    options.onBackgroundPointerDown?.();
    capturePointer(event);
    panDrag = {
      startX: event.clientX,
      startY: event.clientY,
      originX: pan().x,
      originY: pan().y,
      button: event.button,
      moved: false,
    };
    setIsPanning(true);
  };

  const handlePointerMove = (event: PointerEvent): void => {
    if (panDrag === null) {
      return;
    }
    const dx = event.clientX - panDrag.startX;
    const dy = event.clientY - panDrag.startY;
    if (!panDrag.moved && Math.hypot(dx, dy) < 4) {
      return;
    }
    panDrag.moved = true;
    setPan({ x: panDrag.originX + dx, y: panDrag.originY + dy });
  };

  const finishPan = (event: PointerEvent | null): void => {
    const drag = panDrag;
    panDrag = null;
    setIsPanning(false);
    if (drag === null || drag.moved || event === null) {
      return;
    }
    if (drag.button === 0) {
      options.onBackgroundClick();
    }
  };

  return {
    pan,
    zoom,
    viewportPixels,
    viewportWorld,
    isPanning,
    setPan,
    setZoom,
    fit,
    bindViewport,
    handleWheel,
    handlePointerDown,
    handlePointerMove,
    handlePointerUp: finishPan,
    handlePointerCancel: () => finishPan(null),
  };
}
