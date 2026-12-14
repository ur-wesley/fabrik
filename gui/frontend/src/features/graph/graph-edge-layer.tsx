import { For, Show, createMemo, splitProps, type Accessor, type JSX } from 'solid-js';
import { FastTip, TruncateTooltip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { GlassSurface } from '../../components/ui/glass-surface';
import { cn } from '../../lib/utils';
import type { CanvasEdge, CanvasThought } from '../../types/canvas';
import { EDGE_BORDER_GAP, routeCanvasEdge, type CardRect, type EdgeRoute } from './edge-geometry';
import type { EdgeActivityState } from './graph-build-links';
import { createFacePortMemos, type NodeGeometryStore, type WorldPos } from './node-geometry-store';
import { useRemotePermissions } from '../environments/use-remote-permissions';
import { Capability } from '../../../bindings/github.com/ur-wesley/fabrik/gui/internal/remoteserver/models';

export interface GraphEdgeLayerProps {
  readonly edges: readonly CanvasEdge[];
  readonly nodeGeo: NodeGeometryStore;
  readonly fallbackPos: (id: string) => WorldPos | undefined;
  readonly curved: boolean;
  readonly edgeActivity: ReadonlyMap<string, EdgeActivityState>;
  readonly swarmLens?: boolean;
  readonly selectedEdgeId: string | null;
  readonly selectedEdge: CanvasEdge | null;
  readonly thoughtsById: ReadonlyMap<string, CanvasThought>;
  readonly interactive: boolean;
  readonly onSelectEdge: (edgeId: string) => void;
  readonly onDeselectEdge: () => void;
  readonly onDeleteEdge: (edgeId: string) => void;
}

const EDGE_ARROW_MARKER_ID = 'graph-canvas-edge-arrow';

function isSoftEdge(edge: CanvasEdge): boolean {
  return edge.auto_linked || edge.kind === 'relates';
}

function edgeDashFor(edge: CanvasEdge): string | undefined {
  if (edge.auto_linked || edge.kind === 'relates') {
    return '4 4';
  }
  if (edge.kind === 'context') {
    return '2 4';
  }
  if (edge.kind === 'blocks') {
    return '6 3';
  }
  return undefined;
}

function edgeClassFor(
  edge: CanvasEdge,
  activity: EdgeActivityState,
  isSelected: boolean,
  swarmLens: boolean,
): string {
  if (isSelected) {
    return 'stroke-danger';
  }
  if (activity === 'running') {
    return swarmLens
      ? 'stroke-success graph-edge-flow opacity-100'
      : 'stroke-success graph-edge-flow';
  }
  if (activity === 'chat') {
    return 'stroke-accent graph-edge-flow';
  }
  if (activity === 'queued') {
    return swarmLens
      ? 'stroke-warning graph-edge-flow-slow opacity-100'
      : 'stroke-warning graph-edge-flow-slow';
  }
  if (activity === 'failed') {
    return swarmLens ? 'stroke-danger opacity-100' : 'stroke-danger';
  }
  if (edge.kind === 'rollup') {
    return cn('stroke-accent', swarmLens && activity === 'idle' && 'opacity-35');
  }
  if (edge.kind === 'blocks') {
    return cn('stroke-warning', swarmLens && activity === 'idle' && 'opacity-35');
  }
  if (isSoftEdge(edge)) {
    return cn('stroke-muted opacity-45', swarmLens && activity === 'idle' && 'opacity-35');
  }
  if (edge.kind === 'context') {
    return cn('stroke-muted opacity-70', swarmLens && activity === 'idle' && 'opacity-25');
  }
  return cn('stroke-muted', swarmLens && activity === 'idle' && 'opacity-35');
}

function activeTrackClassFor(activity: EdgeActivityState): string | null {
  if (activity === 'running') {
    return 'stroke-success opacity-30';
  }
  if (activity === 'chat') {
    return 'stroke-accent opacity-30';
  }
  if (activity === 'queued') {
    return 'stroke-warning opacity-25';
  }
  return null;
}

function thoughtLabel(thought: CanvasThought | undefined, fallback: string): string {
  if (thought === undefined) {
    return fallback;
  }
  return thought.title !== '' ? thought.title : thought.id;
}

interface GraphEdgeItemProps {
  readonly edge: CanvasEdge;
  readonly route: Accessor<EdgeRoute | null>;
  readonly rollup: boolean;
  readonly activity: EdgeActivityState;
  readonly selected: boolean;
  readonly swarmLens: boolean;
  readonly interactive: boolean;
  readonly onSelect: (edgeId: string) => void;
}

function GraphEdgeItem(props: GraphEdgeItemProps): JSX.Element {
  const pathD = (): string => props.route()?.pathD ?? '';
  const soft = (): boolean => isSoftEdge(props.edge) || props.edge.kind === 'context';
  const isActive = (): boolean => props.activity !== 'idle';
  const swarmEmphasized = (): boolean =>
    props.swarmLens &&
    (props.activity === 'running' || props.activity === 'queued' || props.activity === 'failed');
  const strokeWidth = (): number => {
    if (swarmEmphasized()) {
      return 2.75;
    }
    if (props.rollup || isActive() || props.selected) {
      return 2.25;
    }
    return soft() ? 1.25 : 1.75;
  };
  const trackClass = (): string | null =>
    props.selected ? null : activeTrackClassFor(props.activity);
  const edgeClass = (): string =>
    edgeClassFor(props.edge, props.activity, props.selected, props.swarmLens);
  const dashArray = (): string | undefined =>
    trackClass() !== null ? undefined : edgeDashFor(props.edge);

  return (
    <Show when={props.route() !== null}>
      <g
        data-edge-id={props.edge.id}
        data-edge-state={props.activity}
        class={cn(props.interactive ? 'pointer-events-auto cursor-pointer' : 'pointer-events-none')}
        onPointerDown={(event: PointerEvent) => event.stopPropagation()}
        onClick={(event: MouseEvent) => {
          event.stopPropagation();
          props.onSelect(props.edge.id);
        }}
      >
        <Show when={trackClass()}>
          {(track) => <path d={pathD()} fill="none" stroke-width={strokeWidth()} class={track()} />}
        </Show>
        <path
          d={pathD()}
          fill="none"
          stroke-width={strokeWidth()}
          stroke-dasharray={dashArray()}
          marker-end={`url(#${EDGE_ARROW_MARKER_ID})`}
          class={edgeClass()}
        />
        <path
          d={pathD()}
          fill="none"
          stroke-width="14"
          stroke="transparent"
          class={cn(
            props.interactive ? 'pointer-events-stroke cursor-pointer' : 'pointer-events-none',
          )}
        />
      </g>
    </Show>
  );
}

/**
 * Isolated SVG edge layer and selected-edge pill.
 * Each edge routes via fine-grained per-node geometry and O(degree) port memos
 * so dragging a card updates only its incident connections.
 */
export function GraphEdgeLayer(props: GraphEdgeLayerProps): JSX.Element {
  const perms = useRemotePermissions();
  const [local] = splitProps(props, [
    'edges',
    'nodeGeo',
    'fallbackPos',
    'curved',
    'edgeActivity',
    'swarmLens',
    'selectedEdgeId',
    'selectedEdge',
    'thoughtsById',
    'interactive',
    'onSelectEdge',
    'onDeselectEdge',
    'onDeleteEdge',
  ]);

  const rectOf = (id: string): CardRect | undefined =>
    local.nodeGeo.getRect(id, local.fallbackPos(id));

  const facePortMemos = createFacePortMemos(() => local.edges, rectOf);

  const routeForEdge = (edge: CanvasEdge): EdgeRoute | null => {
    const fromRect = rectOf(edge.from_id);
    const toRect = rectOf(edge.to_id);
    if (fromRect === undefined || toRect === undefined) {
      return null;
    }
    const portMap = facePortMemos();
    const fromCoord = portMap.get(edge.from_id)?.().get(edge.id)?.startCoord;
    const toCoord = portMap.get(edge.to_id)?.().get(edge.id)?.endCoord;
    return routeCanvasEdge(fromRect, toRect, local.curved, {
      gap: EDGE_BORDER_GAP,
      offsets: { fromCoord, toCoord },
    });
  };

  const selectedRoute = createMemo((): EdgeRoute | null => {
    const edge = local.selectedEdge;
    if (edge === null) {
      return null;
    }
    return routeForEdge(edge);
  });

  const edgeLabel = (edge: CanvasEdge): string => {
    const map = local.thoughtsById;
    return `${thoughtLabel(map.get(edge.from_id), edge.from_id)} -> ${thoughtLabel(map.get(edge.to_id), edge.to_id)}`;
  };

  return (
    <>
      <svg
        width="1"
        height="1"
        aria-hidden="true"
        class={cn(
          'absolute left-0 top-0 z-0 overflow-visible',
          !local.interactive && 'pointer-events-none',
        )}
      >
        <defs>
          <marker
            id={EDGE_ARROW_MARKER_ID}
            viewBox="0 0 10 10"
            refX="9"
            refY="5"
            markerWidth="6"
            markerHeight="6"
            orient="auto"
            markerUnits="strokeWidth"
          >
            <path d="M 0 0 L 10 5 L 0 10 Z" fill="context-stroke" />
          </marker>
        </defs>
        <For each={local.edges}>
          {(edge) => {
            const route = createMemo(() => routeForEdge(edge));
            return (
              <GraphEdgeItem
                edge={edge}
                route={route}
                rollup={edge.kind === 'rollup'}
                activity={local.edgeActivity.get(edge.id) ?? 'idle'}
                selected={local.selectedEdgeId === edge.id}
                swarmLens={local.swarmLens === true}
                interactive={local.interactive}
                onSelect={local.onSelectEdge}
              />
            );
          }}
        </For>
      </svg>
      <Show when={local.selectedEdge}>
        {(edge) => {
          const current = edge();
          const midpoint = selectedRoute()?.midpoint ?? { x: 0, y: 0 };
          return (
            <GlassSurface
              class="absolute z-20 flex items-center gap-2 px-2.5 py-1.5 text-body"
              style={{ left: `${String(midpoint.x - 90)}px`, top: `${String(midpoint.y - 20)}px` }}
              data-edge-pill="true"
            >
              <span class="rounded-control bg-panel px-1.5 py-0.5 text-code text-muted">
                {current.kind}
                {current.auto_linked ? ' · auto' : ''}
              </span>
              <TruncateTooltip title={edgeLabel(current)} triggerClass="max-w-44 truncate text-fg">
                {edgeLabel(current)}
              </TruncateTooltip>
              <FastTip label="Remove edge">
                <Button
                  variant="danger"
                  size="sm"
                  disabled={!perms.can(Capability.CapEdit)}
                  title={perms.deniedTitle(Capability.CapEdit)}
                  onClick={() => local.onDeleteEdge(current.id)}
                  aria-label="Remove edge"
                  class="h-7 gap-1 px-2"
                >
                  <span class="i-mdi-link-off size-3.5" aria-hidden="true" />
                  Remove
                </Button>
              </FastTip>
              <FastTip label="Deselect edge">
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={local.onDeselectEdge}
                  aria-label="Deselect edge"
                  class="size-7"
                >
                  <span class="i-mdi-close size-3.5" aria-hidden="true" />
                </Button>
              </FastTip>
            </GlassSurface>
          );
        }}
      </Show>
    </>
  );
}
