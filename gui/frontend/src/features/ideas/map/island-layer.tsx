import { For, Show, splitProps, type JSX } from 'solid-js';
import type { IdeaIsland } from './islands';
import type { IdeaZoomLevel, MapPoint } from './map-model';

export interface IslandLayerProps {
  readonly islands: readonly IdeaIsland[];
  readonly pan: MapPoint;
  readonly zoom: number;
  readonly level: IdeaZoomLevel;
}

function toScreen(point: MapPoint, pan: MapPoint, zoom: number): MapPoint {
  return { x: point.x * zoom + pan.x, y: point.y * zoom + pan.y };
}

/** Soft tag areas behind the map; zoomed-out levels add tag name and count. */
export function IslandLayer(props: IslandLayerProps): JSX.Element {
  const [local] = splitProps(props, ['islands', 'pan', 'zoom', 'level']);
  const screen = (point: MapPoint): MapPoint => toScreen(point, local.pan, local.zoom);
  const polygonPoints = (island: IdeaIsland): string =>
    island.hull
      .map((point) => {
        const mapped = screen(point);
        return `${String(mapped.x)},${String(mapped.y)}`;
      })
      .join(' ');

  return (
    <>
      <svg class="pointer-events-none absolute inset-0 h-full w-full" aria-hidden="true">
        <For each={local.islands}>
          {(island) => (
            <polygon
              data-island-hull={island.tag}
              points={polygonPoints(island)}
              class="fill-accent/6 stroke-accent/20"
              stroke-width="1"
            />
          )}
        </For>
      </svg>
      <Show when={local.level === 'themes'}>
        <div class="pointer-events-none absolute inset-0 z-20">
          <For each={local.islands}>
            {(island) => {
              const pos = (): MapPoint => screen(island.center);
              return (
                <div
                  data-island-tag={island.tag}
                  class="absolute flex items-center gap-1.5 rounded-pill border border-line-subtle bg-card px-2 py-0.5"
                  style={{
                    left: `${String(pos().x)}px`,
                    top: `${String(pos().y)}px`,
                    transform: 'translate(-50%, -50%)',
                  }}
                >
                  <span class="text-body-strong text-fg">{island.tag}</span>
                  <span class="text-meta text-muted">{String(island.count)}</span>
                </div>
              );
            }}
          </For>
        </div>
      </Show>
    </>
  );
}
