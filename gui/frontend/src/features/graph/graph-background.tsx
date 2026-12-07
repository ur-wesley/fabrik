import { Show, splitProps, type JSX } from 'solid-js';
import { STORAGE_GRAPH_COLLAPSED_KEY, STORAGE_GRAPH_PREFS_KEY } from '../../core/constants';
import { readJSON, writeJSON } from '../../core/storage';
import { isPlainRecord, isUnknownArray, recordNumber, recordString } from '../../lib/record-utils';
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

const GRAPH_PREFS_ENVELOPE_VERSION = 1;

/**
 * The `{ version, status, context, savedAt }` envelope the decision machine persists, read as
 * plain JS: `loadGraphPrefs` runs on every mount of the graph screen, where a Zod `safeParse`
 * is measurable hot-path cost.
 */
function readEnvelope(storageKey: string): {
  readonly found: boolean;
  readonly context: unknown;
  readonly raw: unknown;
} {
  const raw = readJSON(storageKey, null);
  if (!isPlainRecord(raw) || !('version' in raw) || !('context' in raw)) {
    return { found: false, context: null, raw };
  }
  const usable =
    recordNumber(raw, 'version', 0) === GRAPH_PREFS_ENVELOPE_VERSION &&
    recordString(raw, 'status') === 'ready';
  return { found: true, context: usable ? raw['context'] : null, raw };
}

function writeEnvelope(storageKey: string, context: unknown): void {
  writeJSON(storageKey, {
    version: GRAPH_PREFS_ENVELOPE_VERSION,
    status: 'ready',
    context,
    savedAt: Date.now(),
  });
}

export function loadGraphPrefs(): GraphPrefs {
  const stored = readEnvelope(STORAGE_GRAPH_PREFS_KEY);
  if (!stored.found) {
    return normalizeGraphPrefs(stored.raw);
  }
  return isPlainRecord(stored.context)
    ? normalizeGraphPrefs(stored.context)
    : { ...DEFAULT_GRAPH_PREFS };
}

export function saveGraphPrefs(next: GraphPrefs): void {
  writeEnvelope(STORAGE_GRAPH_PREFS_KEY, next);
}

export function loadGraphCollapsedIds(board: string): readonly string[] {
  if (board === '') {
    return [];
  }
  const stored = readEnvelope(`${STORAGE_GRAPH_COLLAPSED_KEY}:${board}`);
  const candidate = stored.found ? stored.context : stored.raw;
  if (!isUnknownArray(candidate)) {
    return [];
  }
  return candidate.filter((value): value is string => typeof value === 'string');
}

export function saveGraphCollapsedIds(board: string, ids: readonly string[]): void {
  if (board === '') {
    return;
  }
  writeEnvelope(`${STORAGE_GRAPH_COLLAPSED_KEY}:${board}`, [...ids]);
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
