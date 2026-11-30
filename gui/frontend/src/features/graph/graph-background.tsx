import { Show, splitProps, type JSX } from 'solid-js';
import { z } from 'zod';
import { STORAGE_GRAPH_COLLAPSED_KEY, STORAGE_GRAPH_PREFS_KEY } from '../../core/constants';
import {
  loadZodPersistedOrLegacy,
  saveZodPersisted,
  type PersistenceConfig,
} from '../../lib/decision-machine';
import { cn } from '../../lib/utils';
import type { LayoutDirection } from './elk-layout';

export type GraphBackgroundPattern = 'dots' | 'grid' | 'cross' | 'none';

export type GraphGridSpacing = 16 | 24 | 36;

export type GraphGridIntensity = 'subtle' | 'medium' | 'strong';

export type GraphEdgeStyle = 'curved' | 'straight';

export interface GraphPrefs {
  readonly background: GraphBackgroundPattern;
  readonly spacing: GraphGridSpacing;
  readonly intensity: GraphGridIntensity;
  readonly edgeStyle: GraphEdgeStyle;
  readonly layoutDirection: LayoutDirection;
  readonly snapToGrid: boolean;
  readonly showMinimap: boolean;
  readonly minimapMinimized: boolean;
  readonly showAutoLinks: boolean;
}

export const DEFAULT_GRAPH_PREFS: GraphPrefs = {
  background: 'dots',
  spacing: 24,
  intensity: 'medium',
  edgeStyle: 'curved',
  layoutDirection: 'RIGHT',
  snapToGrid: true,
  showMinimap: true,
  minimapMinimized: false,
  showAutoLinks: true,
} as const;

const GraphPrefsSchema: z.ZodType<GraphPrefs> = z.object({
  background: z.enum(['dots', 'grid', 'cross', 'none']),
  spacing: z.union([z.literal(16), z.literal(24), z.literal(36)]),
  intensity: z.enum(['subtle', 'medium', 'strong']),
  edgeStyle: z.enum(['curved', 'straight']),
  layoutDirection: z.enum(['RIGHT', 'DOWN']),
  snapToGrid: z.boolean(),
  showMinimap: z.boolean(),
  minimapMinimized: z.boolean().default(false),
  showAutoLinks: z.boolean(),
});

const GRAPH_PREFS_CONFIG: PersistenceConfig<'ready', GraphPrefs> = {
  storageKey: STORAGE_GRAPH_PREFS_KEY,
  version: 1,
  statusSchema: z.literal('ready'),
  contextSchema: GraphPrefsSchema,
};

function graphCollapsedConfig(board: string): PersistenceConfig<'ready', readonly string[]> {
  return {
    storageKey: `${STORAGE_GRAPH_COLLAPSED_KEY}:${board}`,
    version: 1,
    statusSchema: z.literal('ready'),
    contextSchema: z.array(z.string()),
  };
}

export function loadGraphPrefs(): GraphPrefs {
  return loadZodPersistedOrLegacy({
    config: GRAPH_PREFS_CONFIG,
    fallback: () => ({ ...DEFAULT_GRAPH_PREFS }),
    parseLegacy: (raw) => normalizeGraphPrefs(raw),
  });
}

export function saveGraphPrefs(next: GraphPrefs): void {
  saveZodPersisted(GRAPH_PREFS_CONFIG, next);
}

export function loadGraphCollapsedIds(board: string): readonly string[] {
  if (board === '') {
    return [];
  }
  return loadZodPersistedOrLegacy<readonly string[]>({
    config: graphCollapsedConfig(board),
    fallback: () => [],
    parseLegacy: (raw) =>
      Array.isArray(raw) ? raw.filter((v): v is string => typeof v === 'string') : null,
  });
}

export function saveGraphCollapsedIds(board: string, ids: readonly string[]): void {
  if (board === '') {
    return;
  }
  saveZodPersisted(graphCollapsedConfig(board), [...ids]);
}

function asPattern(raw: unknown): GraphBackgroundPattern {
  if (raw === 'dots' || raw === 'grid' || raw === 'cross' || raw === 'none') {
    return raw;
  }
  return DEFAULT_GRAPH_PREFS.background;
}

function asSpacing(raw: unknown): GraphGridSpacing {
  if (raw === 16 || raw === 24 || raw === 36) {
    return raw;
  }
  return DEFAULT_GRAPH_PREFS.spacing;
}

function asIntensity(raw: unknown): GraphGridIntensity {
  if (raw === 'subtle' || raw === 'medium' || raw === 'strong') {
    return raw;
  }
  return DEFAULT_GRAPH_PREFS.intensity;
}

function asEdgeStyle(raw: unknown): GraphEdgeStyle {
  if (raw === 'curved' || raw === 'straight') {
    return raw;
  }
  return DEFAULT_GRAPH_PREFS.edgeStyle;
}

function asLayoutDirection(raw: unknown): LayoutDirection {
  if (raw === 'RIGHT' || raw === 'DOWN') {
    return raw;
  }
  return DEFAULT_GRAPH_PREFS.layoutDirection;
}

function asBoolean(raw: unknown, fallback: boolean): boolean {
  return typeof raw === 'boolean' ? raw : fallback;
}

export function normalizeGraphPrefs(raw: unknown): GraphPrefs {
  if (typeof raw !== 'object' || raw === null || Array.isArray(raw)) {
    return { ...DEFAULT_GRAPH_PREFS };
  }
  const record = new Map(Object.entries(raw));
  return {
    background: asPattern(record.get('background')),
    spacing: asSpacing(record.get('spacing')),
    intensity: asIntensity(record.get('intensity')),
    edgeStyle: asEdgeStyle(record.get('edgeStyle')),
    layoutDirection: asLayoutDirection(record.get('layoutDirection')),
    snapToGrid: asBoolean(record.get('snapToGrid'), DEFAULT_GRAPH_PREFS.snapToGrid),
    showMinimap: asBoolean(record.get('showMinimap'), DEFAULT_GRAPH_PREFS.showMinimap),
    minimapMinimized: asBoolean(
      record.get('minimapMinimized'),
      DEFAULT_GRAPH_PREFS.minimapMinimized,
    ),
    showAutoLinks: asBoolean(record.get('showAutoLinks'), DEFAULT_GRAPH_PREFS.showAutoLinks),
  };
}

export interface GraphBackgroundProps {
  readonly pattern: GraphBackgroundPattern;
  readonly spacing: number;
  readonly intensity: GraphGridIntensity;
  readonly pan: { readonly x: number; readonly y: number };
  readonly zoom: number;
  readonly class?: string;
}

function dotOpacityFor(intensity: GraphGridIntensity): number {
  if (intensity === 'subtle') {
    return 0.25;
  }
  if (intensity === 'strong') {
    return 0.7;
  }
  return 0.45;
}

function gridOpacityFor(intensity: GraphGridIntensity): number {
  if (intensity === 'subtle') {
    return 0.45;
  }
  if (intensity === 'strong') {
    return 0.95;
  }
  return 0.7;
}

/**
 * Edge-to-edge SVG canvas background synced to pan/zoom.
 * `none` renders nothing; otherwise a tiled pattern fills the viewport.
 */
export function GraphBackground(props: GraphBackgroundProps): JSX.Element | null {
  const [local] = splitProps(props, ['pattern', 'spacing', 'intensity', 'pan', 'zoom', 'class']);

  const gap = (): number => Math.max(8, local.spacing * local.zoom);

  const offset = (): { readonly x: number; readonly y: number } => {
    const size = gap();
    return {
      x: ((local.pan.x % size) + size) % size,
      y: ((local.pan.y % size) + size) % size,
    };
  };

  const dotOpacity = (): number => dotOpacityFor(local.intensity);
  const gridOpacity = (): number => gridOpacityFor(local.intensity);
  const dotRadius = (): number => Math.max(0.8, 1.25 * Math.min(local.zoom, 1.4));

  return (
    <Show when={local.pattern !== 'none'}>
      <svg
        class={cn('pointer-events-none absolute inset-0 h-full w-full', local.class)}
        aria-hidden="true"
      >
        <defs>
          <pattern
            id="graph-bg-pattern"
            patternUnits="userSpaceOnUse"
            width={gap()}
            height={gap()}
            x={offset().x}
            y={offset().y}
          >
            <Show when={local.pattern === 'dots'}>
              <circle
                cx={gap() / 2}
                cy={gap() / 2}
                r={dotRadius()}
                class="fill-muted"
                fill-opacity={dotOpacity()}
              />
            </Show>
            <Show when={local.pattern === 'grid'}>
              <path
                d={`M ${gap()} 0 L 0 0 0 ${gap()}`}
                fill="none"
                class="stroke-line"
                stroke-opacity={gridOpacity()}
                stroke-width="1"
              />
            </Show>
            <Show when={local.pattern === 'cross'}>
              {(() => {
                const center = gap() / 2;
                const arm = Math.max(2.5, Math.min(5, gap() * 0.18));
                const left = center - arm;
                const right = center + arm;
                const top = center - arm;
                const bottom = center + arm;
                return (
                  <path
                    d={`M ${left} ${center} H ${right} M ${center} ${top} V ${bottom}`}
                    fill="none"
                    class="stroke-muted"
                    stroke-opacity={dotOpacity()}
                    stroke-width="1"
                  />
                );
              })()}
            </Show>
          </pattern>
        </defs>
        <rect width="100%" height="100%" fill="url(#graph-bg-pattern)" />
      </svg>
    </Show>
  );
}
