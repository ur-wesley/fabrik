import { createEffect, createMemo, createSignal, For, Show, untrack, type JSX } from 'solid-js';
import { Button } from '../../../components/ui/button';
import { GraphBackground } from '../../graph/graph-background';
import { cn } from '../../../lib/utils';
import type { IdeaLink, IdeaPosition, IdeaSnapshot } from '../../../types/ideas';
import { findNodeAtPoint } from './culling';
import { IdeaMapEdges, type LinkPreview } from './idea-map-edges';
import { IdeaNode, type IdeaNodeCallbacks } from './idea-node';
import { IslandLayer } from './island-layer';
import { LinkPopover } from './link-popover';
import { linkGeometry } from './link-geometry';
import { boundsOf, ideaNeighbours, ideaPairKey, zoomLevel, type MapPoint } from './map-model';
import { buildIdeaLayout, visibleScene } from './scene';
import { createIdeaPositions } from './use-idea-positions';
import { createMapView } from './use-map-view';

export interface IdeaMapProps {
  readonly snapshot: IdeaSnapshot;
  readonly selectedId: string | null;
  readonly activeTags: readonly string[];
  readonly query: string;
  readonly focusIds: readonly string[];
  readonly onSelect: (id: string | null) => void;
  readonly onOpenSheet: (id: string) => void;
  readonly onMove: (positions: readonly IdeaPosition[]) => void;
  readonly onLink: (aId: string, bId: string) => void;
  readonly onUnlink: (aId: string, bId: string) => void;
  readonly onTogglePrivate: (id: string) => void;
  readonly onDelete: (id: string) => void;
}

interface ConnectDrag {
  readonly fromId: string;
  readonly startX: number;
  readonly startY: number;
  readonly originX: number;
  readonly originY: number;
  moved: boolean;
}

function capturePointer(event: PointerEvent): void {
  const element = event.currentTarget instanceof Element ? event.currentTarget : null;
  try {
    element?.setPointerCapture(event.pointerId);
  } catch {
    // Synthetic pointer events in tests have no active pointer id.
  }
}

/** The Ideas map: DOM nodes over an SVG edge layer with pan, zoom and drag. */
export function IdeaMap(props: IdeaMapProps): JSX.Element {
  const nowMs = Date.now();
  const [hoveredId, setHoveredId] = createSignal<string | null>(null);
  const [focusedId, setFocusedId] = createSignal<string | null>(null);
  const [connectFromId, setConnectFromId] = createSignal<string | null>(null);
  const [connectPreview, setConnectPreview] = createSignal<LinkPreview | null>(null);
  const [selectedLinkKey, setSelectedLinkKey] = createSignal<string | null>(null);
  let connectDrag: ConnectDrag | null = null;
  let suppressHandleClick = false;
  let lastFocusKey = '';

  const activateNode = (id: string): void => {
    const from = connectFromId();
    if (from === null) {
      props.onSelect(id);
      return;
    }
    if (id !== from) {
      props.onLink(from, id);
      props.onSelect(id);
    }
    setConnectFromId(null);
  };

  const view = createMapView({
    onBackgroundClick: () => props.onSelect(null),
    onBackgroundPointerDown: () => setConnectFromId(null),
  });

  const positions = createIdeaPositions({
    snapshot: () => props.snapshot,
    zoom: view.zoom,
    dragEnabled: () => connectFromId() === null,
    onNodeClick: activateNode,
    onMove: (list) => props.onMove(list),
  });

  const layout = createMemo(() =>
    buildIdeaLayout({
      snapshot: positions.snapshot(),
      positions: positions.displayPositions(),
      activeTags: props.activeTags,
      query: props.query,
      nowMs,
    }),
  );
  const scene = createMemo(() => visibleScene(layout(), view.viewportWorld()));

  const neighbourIds = createMemo<ReadonlySet<string>>(() => {
    const selected = props.selectedId;
    if (selected === null) {
      return new Set<string>();
    }
    return new Set(ideaNeighbours(selected, positions.snapshot().links));
  });

  const selectedLink = createMemo<IdeaLink | null>(() => {
    const key = selectedLinkKey();
    if (key === null) {
      return null;
    }
    return layout().links.find((link) => ideaPairKey(link.a_id, link.b_id) === key) ?? null;
  });

  const selectedLinkAnchor = createMemo<MapPoint | null>(() => {
    const link = selectedLink();
    if (link === null) {
      return null;
    }
    const a = layout().boxes.get(link.a_id);
    const b = layout().boxes.get(link.b_id);
    if (a === undefined || b === undefined) {
      return null;
    }
    const mid = linkGeometry(a, b).mid;
    return { x: mid.x * view.zoom() + view.pan().x, y: mid.y * view.zoom() + view.pan().y };
  });

  // Until the user touches the map it always shows everything, also after a resize.
  let userMoved = false;
  const markMoved = (): void => {
    userMoved = true;
  };
  createEffect(() => {
    view.viewportPixels();
    const area = boundsOf([...layout().boxes.values()]);
    if (!userMoved && area !== null) {
      untrack(() => view.fit(area));
    }
  });

  createEffect(() => {
    const key = props.focusIds.join('\u0000');
    if (key === '') {
      lastFocusKey = '';
      return;
    }
    if (key === lastFocusKey) {
      return;
    }
    const boxes = layout().boxes;
    const wanted = props.focusIds.flatMap((id) => boxes.get(id) ?? []);
    const area = boundsOf(wanted);
    if (area === null) {
      return;
    }
    lastFocusKey = key;
    markMoved();
    untrack(() => view.fit(area));
  });

  const handleNodeKeyDown = (id: string, event: KeyboardEvent): void => {
    if (event.key === 'Escape' && connectFromId() !== null) {
      event.stopPropagation();
      setConnectFromId(null);
      return;
    }
    if (event.key === 'Enter') {
      event.preventDefault();
      if (connectFromId() !== null) {
        activateNode(id);
        return;
      }
      if (props.selectedId === id) {
        props.onOpenSheet(id);
        return;
      }
      props.onSelect(id);
      return;
    }
    if (event.key === ' ') {
      event.preventDefault();
      activateNode(id);
    }
  };

  const handleConnectStart = (id: string, event: PointerEvent): void => {
    if (event.button !== 0) {
      return;
    }
    event.stopPropagation();
    event.preventDefault();
    suppressHandleClick = false;
    const box = layout().boxes.get(id);
    const pos = positions.displayPositions().get(id);
    if (box === undefined || pos === undefined) {
      return;
    }
    capturePointer(event);
    connectDrag = {
      fromId: id,
      startX: event.clientX,
      startY: event.clientY,
      originX: pos.x + box.width / 2,
      originY: pos.y + box.height / 2,
      moved: false,
    };
    setConnectPreview(null);
  };

  const handleConnectMove = (event: PointerEvent): void => {
    if (connectDrag === null) {
      return;
    }
    const dx = event.clientX - connectDrag.startX;
    const dy = event.clientY - connectDrag.startY;
    if (!connectDrag.moved && Math.hypot(dx, dy) < 4) {
      return;
    }
    if (!connectDrag.moved) {
      connectDrag.moved = true;
      suppressHandleClick = true;
    }
    event.stopPropagation();
    const scale = view.zoom() > 0 ? view.zoom() : 1;
    setConnectPreview({
      from: { x: connectDrag.originX, y: connectDrag.originY },
      to: { x: connectDrag.originX + dx / scale, y: connectDrag.originY + dy / scale },
    });
  };

  const handleConnectEnd = (event: PointerEvent): void => {
    if (connectDrag === null) {
      return;
    }
    const drag = connectDrag;
    connectDrag = null;
    event.stopPropagation();
    setConnectPreview(null);
    if (!drag.moved) {
      return;
    }
    const scale = view.zoom() > 0 ? view.zoom() : 1;
    const point = {
      x: drag.originX + (event.clientX - drag.startX) / scale,
      y: drag.originY + (event.clientY - drag.startY) / scale,
    };
    const target = findNodeAtPoint(layout().boxes, point);
    if (target !== undefined && target.id !== drag.fromId) {
      props.onLink(drag.fromId, target.id);
    }
  };

  const handleConnectCancel = (): void => {
    connectDrag = null;
    suppressHandleClick = false;
    setConnectPreview(null);
  };

  const handleConnectClick = (id: string): void => {
    if (suppressHandleClick) {
      suppressHandleClick = false;
      return;
    }
    setConnectFromId(id);
  };

  const handleViewportKeyDown = (event: KeyboardEvent): void => {
    if (event.key !== 'Escape') {
      return;
    }
    if (connectFromId() !== null) {
      event.stopPropagation();
      setConnectFromId(null);
      return;
    }
    if (selectedLinkKey() !== null) {
      setSelectedLinkKey(null);
    }
  };

  const handleKeepLink = (link: IdeaLink): void => {
    props.onLink(link.a_id, link.b_id);
    setSelectedLinkKey(null);
  };

  const handleRemoveLink = (link: IdeaLink): void => {
    props.onUnlink(link.a_id, link.b_id);
    setSelectedLinkKey(null);
  };

  const nodeCallbacks: IdeaNodeCallbacks = {
    onPointerDown: positions.handleNodePointerDown,
    onPointerMove: positions.handleNodePointerMove,
    onPointerUp: positions.handleNodePointerUp,
    onPointerCancel: positions.handleNodePointerCancel,
    onKeyDown: handleNodeKeyDown,
    onFocus: (id) => {
      setFocusedId(id);
      if (connectFromId() === null) {
        props.onSelect(id);
      }
    },
    onBlur: (id) => {
      if (focusedId() === id) {
        setFocusedId(null);
      }
    },
    onHover: setHoveredId,
    onConnectStart: handleConnectStart,
    onConnectMove: handleConnectMove,
    onConnectEnd: handleConnectEnd,
    onConnectCancel: handleConnectCancel,
    onConnectClick: handleConnectClick,
    onConnectPick: setConnectFromId,
    onOpenSheet: (id) => props.onOpenSheet(id),
    onTogglePrivate: (id) => props.onTogglePrivate(id),
    onDelete: (id) => props.onDelete(id),
  };

  const showHandleFor = (id: string): boolean =>
    props.selectedId === id || hoveredId() === id || focusedId() === id || connectFromId() === id;

  const isDimmed = (id: string): boolean => {
    const selected = props.selectedId;
    return selected !== null && selected !== id && !neighbourIds().has(id);
  };

  return (
    <div
      ref={(el) => {
        view.bindViewport(el);
        for (const type of ['pointerdown', 'wheel', 'keydown', 'focusin']) {
          el.addEventListener(type, markMoved, { capture: true, passive: true });
        }
      }}
      role="application"
      aria-label="Ideas map"
      class={cn(
        'relative min-h-0 flex-1 touch-none overflow-clip bg-surface',
        view.isPanning() ? 'cursor-grabbing' : 'cursor-grab',
      )}
      onPointerDown={view.handlePointerDown}
      onPointerMove={view.handlePointerMove}
      onPointerUp={view.handlePointerUp}
      onPointerCancel={view.handlePointerCancel}
      onWheel={view.handleWheel}
      onKeyDown={handleViewportKeyDown}
    >
      <GraphBackground
        pattern="dots"
        spacing={24}
        intensity="subtle"
        pan={view.pan()}
        zoom={view.zoom()}
      />
      <IslandLayer
        islands={layout().islands}
        pan={view.pan()}
        zoom={view.zoom()}
        level={zoomLevel(view.zoom())}
      />
      <div
        data-map-world="true"
        class="absolute left-0 top-0"
        style={{
          transform: `translate3d(${String(view.pan().x)}px, ${String(view.pan().y)}px, 0) scale(${String(view.zoom())})`,
          'transform-origin': '0 0',
        }}
      >
        <IdeaMapEdges
          edges={scene().edges}
          boxes={layout().boxes}
          selectedId={props.selectedId}
          selectedLinkKey={selectedLinkKey()}
          zoom={view.zoom()}
          preview={connectPreview()}
          onSelectLink={(link) => setSelectedLinkKey(ideaPairKey(link.a_id, link.b_id))}
        />
        <For each={scene().nodeIds}>
          {(id) => (
            <Show when={layout().nodes.get(id)}>
              {(node) => (
                <IdeaNode
                  node={node()}
                  selected={props.selectedId === id}
                  dimmed={isDimmed(id)}
                  connectSource={connectFromId() === id}
                  showHandle={showHandleFor(id)}
                  callbacks={nodeCallbacks}
                />
              )}
            </Show>
          )}
        </For>
      </div>
      <Show when={connectFromId() !== null}>
        <div
          data-map-overlay="true"
          role="status"
          class="absolute left-1/2 top-3 z-30 flex -translate-x-1/2 items-center gap-2 rounded-pill border border-line bg-card px-3 py-1 text-body-strong text-fg"
        >
          <span class="i-mdi-link-variant size-4" aria-hidden="true" />
          Pick an idea to connect
          <Button
            size="sm"
            variant="ghost"
            class="h-control-sm rounded-pill px-2 text-meta"
            onClick={() => setConnectFromId(null)}
          >
            Cancel
          </Button>
        </div>
      </Show>
      <LinkPopover
        link={selectedLink()}
        anchor={selectedLinkAnchor()}
        onKeep={handleKeepLink}
        onRemove={handleRemoveLink}
        onClose={() => setSelectedLinkKey(null)}
      />
    </div>
  );
}
