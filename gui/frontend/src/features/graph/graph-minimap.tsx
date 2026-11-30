import {
  For,
  Index,
  Show,
  createMemo,
  createSignal,
  createUniqueId,
  splitProps,
  type Accessor,
  type JSX,
} from 'solid-js';
import { FastTip } from '../../components/ui/action-tooltip';
import { Button } from '../../components/ui/button';
import { cn } from '../../lib/utils';
import {
  MINIMAP_BOX_H,
  MINIMAP_BOX_W,
  computeMinimapTransform,
  minimapClickToWorld,
  nodeCenterInMinimap,
  nodeRectInMinimap,
  worldToMinimap,
  type MinimapTransform,
} from './graph-minimap-layout';
import { Spinner } from '../../components/ui/spinner';
import { EmptyState } from '../../components/ui/empty-state';

export interface MinimapNode {
  readonly id: string;
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
  readonly kind: string;
  readonly selected?: boolean;
}

export interface MinimapEdge {
  readonly fromId: string;
  readonly toId: string;
}

export interface MinimapViewport {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

export interface GraphMinimapProps {
  readonly nodes: readonly MinimapNode[];
  readonly edges: readonly MinimapEdge[];
  readonly viewport: MinimapViewport;
  readonly class?: string;
  readonly minimized?: boolean;
  readonly onMinimizedChange?: (next: boolean) => void;
  readonly onNavigate?: (x: number, y: number) => void;
  readonly layouting?: boolean;
  readonly onAutoLayout?: () => void;
  readonly onCenterFit?: () => void;
}

function fillForKind(kind: string): string {
  const lower = kind.toLowerCase();
  if (lower === 'discuss' || lower === 'decision') {
    return 'fill-purple';
  }
  if (lower === 'task' || lower === 'build' || lower === 'todo-draft') {
    return 'fill-warning';
  }
  if (lower === 'spec' || lower === 'verify' || lower === 'feature') {
    return 'fill-success';
  }
  if (lower === 'context' || lower === 'constraint' || lower === 'note') {
    return 'fill-muted';
  }
  return 'fill-accent';
}

interface MinimapEdgeLineProps {
  readonly edge: MinimapEdge;
  readonly nodeById: Accessor<ReadonlyMap<string, MinimapNode>>;
  readonly transform: Accessor<MinimapTransform>;
}

function MinimapEdgeLine(props: MinimapEdgeLineProps): JSX.Element {
  const segment = () => {
    const from = props.nodeById().get(props.edge.fromId);
    const to = props.nodeById().get(props.edge.toId);
    if (from === undefined || to === undefined) {
      return null;
    }
    const t = props.transform();
    return {
      x1: nodeCenterInMinimap(from, t).cx,
      y1: nodeCenterInMinimap(from, t).cy,
      x2: nodeCenterInMinimap(to, t).cx,
      y2: nodeCenterInMinimap(to, t).cy,
    };
  };

  return (
    <Show when={segment()}>
      {(line) => (
        <line
          x1={line().x1}
          y1={line().y1}
          x2={line().x2}
          y2={line().y2}
          class="stroke-line"
          stroke-width={1}
        />
      )}
    </Show>
  );
}

interface MinimapNodeRectProps {
  readonly node: Accessor<MinimapNode>;
  readonly transform: Accessor<MinimapTransform>;
}

function stopNavigate(event: MouseEvent | PointerEvent | KeyboardEvent): void {
  event.stopPropagation();
}

function MinimapNodeRect(props: MinimapNodeRectProps): JSX.Element {
  const box = () =>
    nodeRectInMinimap(
      { x: props.node().x, y: props.node().y, w: props.node().w, h: props.node().h },
      props.transform(),
    );
  const selected = () => props.node().selected === true;

  return (
    <rect
      x={box().x}
      y={box().y}
      width={box().w}
      height={box().h}
      rx={1.5}
      class={cn(fillForKind(props.node().kind), selected() && 'stroke-accent')}
      stroke-width={selected() ? 1.25 : 0}
    />
  );
}

/**
 * Compact bottom-right SVG minimap. Nodes as scaled card rects with edges;
 * viewport as an accent box. Click recenters the main viewport.
 */
export function GraphMinimap(props: GraphMinimapProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'nodes',
    'edges',
    'viewport',
    'class',
    'minimized',
    'onMinimizedChange',
    'onNavigate',
    'layouting',
    'onAutoLayout',
    'onCenterFit',
  ]);

  const [internalCollapsed, setInternalCollapsed] = createSignal(false);
  const collapsed = (): boolean => local.minimized ?? internalCollapsed();
  const setCollapsed = (next: boolean): void => {
    if (local.minimized !== undefined) {
      local.onMinimizedChange?.(next);
      return;
    }
    setInternalCollapsed(next);
    local.onMinimizedChange?.(next);
  };
  const bodyId = `minimap-body-${createUniqueId()}`;
  let expandRef: HTMLButtonElement | undefined;
  let minimizeRef: HTMLButtonElement | undefined;

  const nodeById = createMemo((): ReadonlyMap<string, MinimapNode> => {
    const map = new Map<string, MinimapNode>();
    for (const node of local.nodes) {
      map.set(node.id, node);
    }
    return map;
  });

  const layoutNodes = createMemo(() =>
    local.nodes.map((node) => ({ x: node.x, y: node.y, w: node.w, h: node.h })),
  );

  const transform = createMemo(() => {
    const view = local.viewport;
    return computeMinimapTransform(
      layoutNodes(),
      {
        x: view.x,
        y: view.y,
        width: view.width,
        height: view.height,
      },
      { boxW: MINIMAP_BOX_W, boxH: MINIMAP_BOX_H },
    );
  });

  const viewFrame = () => {
    const t = transform();
    const top = worldToMinimap(local.viewport.x, local.viewport.y, t);
    return {
      x: top.bx,
      y: top.by,
      w: local.viewport.width * t.scale,
      h: local.viewport.height * t.scale,
    };
  };

  const handleClick = (event: MouseEvent): void => {
    const target = event.currentTarget;
    if (!(target instanceof SVGSVGElement)) {
      return;
    }
    const rect = target.getBoundingClientRect();
    const world = minimapClickToWorld({ x: event.clientX, y: event.clientY }, rect, transform(), {
      w: MINIMAP_BOX_W,
      h: MINIMAP_BOX_H,
    });
    local.onNavigate?.(Math.round(world.x), Math.round(world.y));
  };

  const showActions = (): boolean =>
    local.onAutoLayout !== undefined || local.onCenterFit !== undefined;

  const handleMinimize = (event: MouseEvent): void => {
    event.stopPropagation();
    setCollapsed(true);
    requestAnimationFrame(() => expandRef?.focus());
  };

  const handleExpand = (event: MouseEvent): void => {
    event.stopPropagation();
    setCollapsed(false);
    requestAnimationFrame(() => minimizeRef?.focus());
  };

  return (
    <div
      aria-label="Graph minimap"
      class={cn(
        'pointer-events-auto relative rounded-card border border-card-line bg-card p-1.5 text-card-fg',
        local.class,
      )}
      {...others}
    >
      <Show
        when={!collapsed()}
        fallback={
          <FastTip label="Expand minimap" placement="left">
            <Button
              variant="secondary"
              size="icon"
              ref={(el) => {
                expandRef = el;
              }}
              onClick={handleExpand}
              onPointerDown={stopNavigate}
              onMouseDown={stopNavigate}
              aria-label="Expand minimap"
              aria-expanded={false}
              aria-controls={bodyId}
              class="size-8 rounded-control"
            >
              <span class="i-mdi-map-outline size-4" aria-hidden="true" />
            </Button>
          </FastTip>
        }
      >
        <div
          class="flex items-center justify-between gap-1 pb-1"
          onClick={stopNavigate}
          onPointerDown={stopNavigate}
          onMouseDown={stopNavigate}
        >
          <span class="px-1 text-meta font-medium">Minimap</span>
          <FastTip label="Minimize minimap" placement="left">
            <Button
              variant="ghost"
              size="icon"
              ref={(el) => {
                minimizeRef = el;
              }}
              onClick={handleMinimize}
              onPointerDown={stopNavigate}
              onMouseDown={stopNavigate}
              aria-label="Minimize minimap"
              aria-expanded={true}
              aria-controls={bodyId}
              class="size-7 rounded-control"
            >
              <span class="i-mdi-chevron-down size-4" aria-hidden="true" />
            </Button>
          </FastTip>
        </div>
        <div id={bodyId}>
          <Show
            when={local.nodes.length > 0}
            fallback={<EmptyState variant="compact" title="No nodes" />}
          >
            <div class="relative">
              <svg
                width={MINIMAP_BOX_W}
                height={MINIMAP_BOX_H}
                viewBox={`0 0 ${MINIMAP_BOX_W} ${MINIMAP_BOX_H}`}
                role="img"
                aria-label="Minimap"
                class="block cursor-pointer overflow-hidden rounded-control bg-base active:opacity-80"
                onClick={handleClick}
              >
                <title>Click to center graph</title>
                <For each={local.edges}>
                  {(edge) => (
                    <MinimapEdgeLine edge={edge} nodeById={nodeById} transform={transform} />
                  )}
                </For>
                <Index each={local.nodes}>
                  {(node) => <MinimapNodeRect node={node} transform={transform} />}
                </Index>
                <rect
                  x={viewFrame().x}
                  y={viewFrame().y}
                  width={viewFrame().w}
                  height={viewFrame().h}
                  class="fill-none stroke-accent"
                  stroke-width={1.5}
                  rx={2}
                />
              </svg>
              <Show when={showActions()}>
                <div
                  class="absolute right-1 bottom-1 flex items-center gap-1"
                  role="group"
                  aria-label="Minimap quick actions"
                  onClick={stopNavigate}
                  onPointerDown={stopNavigate}
                  onMouseDown={stopNavigate}
                >
                  <Show when={local.onCenterFit !== undefined}>
                    <FastTip label="Center and fit graph">
                      <Button
                        variant="secondary"
                        size="icon"
                        onClick={(event) => {
                          event.stopPropagation();
                          local.onCenterFit?.();
                        }}
                        onPointerDown={stopNavigate}
                        onMouseDown={stopNavigate}
                        aria-label="Minimap center and fit"
                        class="size-7 rounded-control"
                      >
                        <span class="i-mdi-fit-to-screen-outline size-4" aria-hidden="true" />
                      </Button>
                    </FastTip>
                  </Show>
                  <Show when={local.onAutoLayout !== undefined}>
                    <FastTip
                      label={local.layouting === true ? 'Laying out graph…' : 'Auto layout graph'}
                      disabled={local.layouting === true}
                    >
                      <Button
                        variant="secondary"
                        size="icon"
                        onClick={(event) => {
                          event.stopPropagation();
                          local.onAutoLayout?.();
                        }}
                        onPointerDown={stopNavigate}
                        onMouseDown={stopNavigate}
                        disabled={local.layouting === true}
                        aria-label="Minimap auto layout"
                        aria-busy={local.layouting === true}
                        class="size-7 rounded-control"
                      >
                        <Show
                          when={local.layouting === true}
                          fallback={<span class="size-4 i-mdi-auto-fix" aria-hidden="true" />}
                        >
                          <Spinner size="md" />
                        </Show>
                      </Button>
                    </FastTip>
                  </Show>
                </div>
              </Show>
            </div>
          </Show>
        </div>
      </Show>
    </div>
  );
}
