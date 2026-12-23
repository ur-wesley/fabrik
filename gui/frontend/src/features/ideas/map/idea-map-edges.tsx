import { For, Show, splitProps, type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import type { IdeaLink } from '../../../types/ideas';
import type { MapNodeBox } from './culling';
import { linkGeometry, type LinkGeometry } from './link-geometry';
import { ideaPairKey, type MapPoint } from './map-model';

export interface LinkPreview {
  readonly from: MapPoint;
  readonly to: MapPoint;
}

export interface IdeaMapEdgesProps {
  readonly edges: readonly IdeaLink[];
  readonly boxes: ReadonlyMap<string, MapNodeBox>;
  readonly selectedId: string | null;
  readonly selectedLinkKey: string | null;
  readonly zoom: number;
  readonly preview: LinkPreview | null;
  readonly onSelectLink: (link: IdeaLink) => void;
}

function edgeStrokeClass(selected: boolean, strong: boolean): string {
  if (selected) {
    return 'stroke-accent';
  }
  if (strong) {
    return 'stroke-fg/45';
  }
  return 'stroke-fg/15';
}

function pathOf(geometry: LinkGeometry): string {
  return `M ${String(geometry.start.x)} ${String(geometry.start.y)} L ${String(geometry.end.x)} ${String(geometry.end.y)}`;
}

function markStyle(point: MapPoint, zoom: number): JSX.CSSProperties {
  const safeZoom = zoom > 0 ? zoom : 1;
  return {
    left: `${String(point.x)}px`,
    top: `${String(point.y)}px`,
    transform: `translate(-50%, -50%) scale(${String(1 / safeZoom)})`,
  };
}

/**
 * SVG edge layer plus screen-sized marks on the link midpoints. Pointer only: hundreds of
 * lines would be useless tab stops, so the details panel and the list offer the same actions.
 */
export function IdeaMapEdges(props: IdeaMapEdgesProps): JSX.Element {
  const [local] = splitProps(props, [
    'edges',
    'boxes',
    'selectedId',
    'selectedLinkKey',
    'zoom',
    'preview',
    'onSelectLink',
  ]);
  const geometryOf = (link: IdeaLink): LinkGeometry | null => {
    const a = local.boxes.get(link.a_id);
    const b = local.boxes.get(link.b_id);
    if (a === undefined || b === undefined) {
      return null;
    }
    return linkGeometry(a, b);
  };
  const isStrong = (link: IdeaLink): boolean =>
    local.selectedId === null || link.a_id === local.selectedId || link.b_id === local.selectedId;

  return (
    <>
      <svg
        class="pointer-events-none absolute left-0 top-0 overflow-visible"
        width="1"
        height="1"
        aria-hidden="true"
      >
        <For each={local.edges}>
          {(link) => (
            <Show when={geometryOf(link)}>
              {(geometry) => {
                const key = ideaPairKey(link.a_id, link.b_id);
                const selected = (): boolean => local.selectedLinkKey === key;
                const suggested = link.state === 'suggested';
                return (
                  <g data-link-key={key} data-link-state={link.state}>
                    <path
                      d={pathOf(geometry())}
                      fill="none"
                      stroke-dasharray={suggested ? '6 5' : undefined}
                      class={cn('pointer-events-none', edgeStrokeClass(selected(), isStrong(link)))}
                      stroke-width={selected() ? 2.2 : 1.5}
                    />
                    <path
                      d={pathOf(geometry())}
                      fill="none"
                      stroke="transparent"
                      stroke-width="18"
                      class="pointer-events-auto cursor-pointer"
                      onPointerDown={(event: PointerEvent) => event.stopPropagation()}
                      onClick={() => local.onSelectLink(link)}
                    />
                  </g>
                );
              }}
            </Show>
          )}
        </For>
        <Show when={local.preview}>
          {(preview) => (
            <line
              x1={preview().from.x}
              y1={preview().from.y}
              x2={preview().to.x}
              y2={preview().to.y}
              class="stroke-accent"
              stroke-width="2"
              stroke-dasharray="4 4"
            />
          )}
        </Show>
      </svg>
      <div class="pointer-events-none absolute left-0 top-0" aria-hidden="true">
        <For each={local.edges}>
          {(link) => (
            <Show when={geometryOf(link)}>
              {(geometry) => (
                <>
                  <Show when={link.state === 'suggested'}>
                    <span
                      data-suggested-key={ideaPairKey(link.a_id, link.b_id)}
                      class="absolute size-1.5 rounded-pill bg-accent"
                      style={markStyle(geometry().mid, local.zoom)}
                    />
                  </Show>
                  <Show when={link.relation === 'contradicts'}>
                    <span
                      data-contradicts-key={ideaPairKey(link.a_id, link.b_id)}
                      class="absolute flex size-4 items-center justify-center rounded-pill border border-line bg-card text-danger"
                      style={markStyle(geometry().mid, local.zoom)}
                    >
                      <span class="i-mdi-flash-outline size-3" />
                    </span>
                  </Show>
                </>
              )}
            </Show>
          )}
        </For>
      </div>
    </>
  );
}
