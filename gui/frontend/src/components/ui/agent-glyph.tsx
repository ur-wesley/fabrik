import { For, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';

export type AgentGlyphName =
  | 'general'
  | 'canvas'
  | 'discuss'
  | 'architect'
  | 'dispatch'
  | 'build'
  | 'explore'
  | 'researcher'
  | 'planner'
  | 'briefer'
  | 'builder'
  | 'tester'
  | 'reviewer'
  | 'style-smells'
  | 'security';

export const AGENT_GLYPH_NAMES: readonly AgentGlyphName[] = [
  'general',
  'canvas',
  'discuss',
  'architect',
  'dispatch',
  'build',
  'explore',
  'researcher',
  'planner',
  'briefer',
  'builder',
  'tester',
  'reviewer',
  'style-smells',
  'security',
];

type Tone = 'accent' | 'purple' | 'success' | 'neutral';

/** f=fill, h=fill soft, a=fill amber, l=stroke, hl=stroke soft, al=stroke amber. */
type PartClass = 'f' | 'h' | 'a' | 'l' | 'hl' | 'al';

type Part =
  | {
      readonly el: 'path';
      readonly c: PartClass;
      readonly d: string;
      readonly w?: number;
      readonly evenodd?: boolean;
    }
  | {
      readonly el: 'rect';
      readonly c: PartClass;
      readonly x: number;
      readonly y: number;
      readonly width: number;
      readonly height: number;
      readonly rx: number;
    }
  | {
      readonly el: 'circle';
      readonly c: PartClass;
      readonly cx: number;
      readonly cy: number;
      readonly r: number;
    }
  | { readonly el: 'g'; readonly transform: string; readonly children: readonly Part[] };

const P = (c: PartClass, d: string, w?: number): Part => ({ el: 'path', c, d, w });
const E = (c: PartClass, d: string): Part => ({ el: 'path', c, d, evenodd: true });
/** Rect as `[x, y, width, height, rx]`. */
const R = (
  c: PartClass,
  [x, y, width, height, rx]: readonly [number, number, number, number, number],
): Part => ({
  el: 'rect',
  c,
  x,
  y,
  width,
  height,
  rx,
});
const C = (c: PartClass, cx: number, cy: number, r: number): Part => ({
  el: 'circle',
  c,
  cx,
  cy,
  r,
});
const G = (transform: string, children: readonly Part[]): Part => ({
  el: 'g',
  transform,
  children,
});

const DEFAULT_STROKE_WIDTH = 2.2;

const PART_CLASS: Record<PartClass, string> = {
  f: 'agent-glyph-f',
  h: 'agent-glyph-h',
  a: 'agent-glyph-a',
  l: 'agent-glyph-l',
  hl: 'agent-glyph-hl',
  al: 'agent-glyph-al',
};

// Shared outlines drawn twice (soft fill + stroke).
const REVIEWER_EYE = 'M1.5 12C4 7 7.8 4.5 12 4.5S20 7 22.5 12C20 17 16.2 19.5 12 19.5S4 17 1.5 12Z';
const SECURITY_SHIELD = 'M12 1.5l9 3.5v6c0 5.5-3.7 9.5-9 11.5c-5.3-2-9-6-9-11.5V5Z';
// The Build primary agent reuses the Builder hammer glyph parts and tone.
const BUILDER_PARTS: readonly Part[] = [
  G('rotate(45 12 12)', [R('f', [10.1, 8, 3.8, 15, 1.6]), R('f', [4.5, 2, 15, 7.5, 2])]),
  P('a', 'M18.5 14.5l1.3 2.7l2.7 1.3l-2.7 1.3l-1.3 2.7l-1.3-2.7l-2.7-1.3l2.7-1.3Z'),
];

const GLYPHS: Record<AgentGlyphName, { readonly tone: Tone; readonly parts: readonly Part[] }> = {
  general: {
    tone: 'accent',
    parts: [
      E(
        'f',
        'M12 1.5l9.1 5.25v10.5L12 22.5l-9.1-5.25V6.75ZM5.4 12a6.6 6.6 0 1 0 13.2 0a6.6 6.6 0 1 0-13.2 0Z',
      ),
      P('a', 'M12 6.4l1.7 3.9l3.9 1.7l-3.9 1.7L12 17.6l-1.7-3.9L6.4 12l3.9-1.7Z'),
    ],
  },
  canvas: {
    tone: 'accent',
    parts: [
      P('hl', 'M6.25 6.75h11.5L12 17.25Z'),
      R('f', [2, 2.5, 8.5, 8.5, 2]),
      R('f', [13.5, 2.5, 8.5, 8.5, 2]),
      R('a', [7.75, 13, 8.5, 8.5, 2]),
    ],
  },
  discuss: {
    tone: 'purple',
    parts: [
      P(
        'h',
        'M12 8h7a3 3 0 0 1 3 3v5a3 3 0 0 1-3 3v3.5L14.5 19H12a3 3 0 0 1-3-3v-5a3 3 0 0 1 3-3Z',
      ),
      P('f', 'M5 2h9a3 3 0 0 1 3 3v6a3 3 0 0 1-3 3H9.5L5 18v-4a3 3 0 0 1-3-3V5a3 3 0 0 1 3-3Z'),
      C('a', 5.6, 8, 1.4),
      C('a', 9.5, 8, 1.4),
      C('a', 13.4, 8, 1.4),
    ],
  },
  architect: {
    tone: 'neutral',
    parts: [
      P('hl', 'M7.4 15.8q4.6 3.2 9.2 0', 2),
      P('l', 'M10.7 8L5 21.5M13.3 8L19 21.5M12 1.5v1.5', 2.6),
      C('a', 12, 6.4, 3.7),
    ],
  },
  dispatch: {
    tone: 'success',
    parts: [
      R('f', [2, 3, 11.5, 11.5, 2.5]),
      P('al', 'M16 8.75h5.5M18.5 5.25l3.5 3.5l-3.5 3.5', 2.6),
      R('h', [2, 16.5, 20, 5.5, 2.75]),
      C('f', 5, 19.25, 1.5),
      C('f', 12, 19.25, 1.5),
      C('f', 19, 19.25, 1.5),
    ],
  },
  build: {
    tone: 'success',
    parts: BUILDER_PARTS,
  },
  explore: {
    tone: 'accent',
    parts: [
      C('h', 12, 12, 10),
      P('f', 'M12 12V2a10 10 0 0 1 8.66 5Z'),
      C('l', 12, 12, 10),
      C('f', 12, 12, 2.2),
      C('a', 7.8, 15.6, 2.8),
    ],
  },
  researcher: {
    tone: 'accent',
    parts: [
      P('f', 'M2 6.5c3.5-1.8 7-1.4 9.25.6v14.4c-2.5-1.9-5.7-2.2-9.25-.8Z'),
      P('h', 'M22 10.5c-3.5-1-7-.8-9.25.8v10.2c2.5-1.9 5.7-2.2 9.25-.8Z'),
      P('a', 'M18 .5l1.35 3.15L22.5 5l-3.15 1.35L18 9.5l-1.35-3.15L13.5 5l3.15-1.35Z'),
    ],
  },
  planner: {
    tone: 'accent',
    parts: [
      R('f', [2, 2.5, 12, 5, 1.75]),
      R('a', [6.5, 9.5, 12, 5, 1.75]),
      R('f', [11, 16.5, 11, 5, 1.75]),
    ],
  },
  briefer: {
    tone: 'neutral',
    parts: [
      P('h', 'M6 2h8l6 6v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2Z'),
      P('f', 'M14 2l6 6h-6Z'),
      P('l', 'M8 11.25h8M8 14.75h8'),
      R('a', [7, 17, 6.5, 3, 1]),
    ],
  },
  builder: {
    tone: 'success',
    parts: BUILDER_PARTS,
  },
  tester: {
    tone: 'success',
    parts: [
      P('h', 'M9 3v6l-5.5 9.5a2.3 2.3 0 0 0 2 3.5h13a2.3 2.3 0 0 0 2-3.5L15 9V3Z'),
      P('a', 'M7 15h10l2.6 4.5a1 1 0 0 1-.9 1.5H5.3a1 1 0 0 1-.9-1.5Z'),
      P('l', 'M7.5 2.5h9M9 3v6l-5.5 9.5a2.3 2.3 0 0 0 2 3.5h13a2.3 2.3 0 0 0 2-3.5L15 9V3', 2),
    ],
  },
  reviewer: {
    tone: 'purple',
    parts: [
      P('h', REVIEWER_EYE),
      P('l', REVIEWER_EYE, 2),
      C('f', 12, 12, 4.8),
      C('a', 13.7, 10.3, 2.3),
    ],
  },
  'style-smells': {
    tone: 'purple',
    parts: [
      P('l', 'M21 3l-7.5 7.5', 2.8),
      P('f', 'M9.5 8.5l6 6l-2 2l-6-6Z'),
      P(
        'h',
        'M7.5 10.5l6 6c-2 4-5 5.5-9 5.5l1.5-3l-3 1L2 18.5L3.5 16L2 15.5c.8-2.6 2.5-4.2 5.5-5Z',
      ),
      P('a', 'M6 1l1.2 2.8L10 5L7.2 6.2L6 9L4.8 6.2L2 5l2.8-1.2Z'),
    ],
  },
  security: {
    tone: 'purple',
    parts: [
      P('h', SECURITY_SHIELD),
      P('l', SECURITY_SHIELD, 2),
      P('a', 'M12 6.8l4.5 2.6v5.2L12 17.2l-4.5-2.6V9.4Z'),
    ],
  },
};

const TONE_CLASS: Record<Tone, string> = {
  accent: 'text-accent',
  purple: 'text-purple',
  success: 'text-success',
  neutral: 'text-muted',
};

/** Free-form handle aliases that do not match a glyph name directly. */
const GLYPH_ALIASES: ReadonlyMap<string, AgentGlyphName> = new Map([
  ['canvas-discuss', 'discuss'],
  ['canvas-architect', 'architect'],
  ['canvas-dispatch', 'dispatch'],
  ['plan', 'architect'],
  ['orchestrator', 'dispatch'],
  ['lead', 'general'],
]);

/** Canvas subagent handles mapped to their colored glyph. */
export const CANVAS_SUBAGENT_GLYPHS: Readonly<Record<string, AgentGlyphName>> = {
  'canvas-planner': 'planner',
  'canvas-context': 'explore',
  'canvas-writer': 'canvas',
  'canvas-tasks': 'dispatch',
  'canvas-queue': 'dispatch',
};

function normalizeAgentHandle(raw: string | null | undefined): string | null {
  if (raw == null) return null;
  let key = raw.trim().toLowerCase();
  if (key.startsWith('@')) key = key.slice(1);
  if (key.startsWith('subagent.')) key = key.slice('subagent.'.length);
  if (key.startsWith('fabrik-')) key = key.slice('fabrik-'.length);
  return key;
}

/** Resolve a free-form agent handle (e.g. `@Fabrik-Tester`, `subagent.explore`) to a glyph name. */
export function agentGlyphName(raw: string | null | undefined): AgentGlyphName | null {
  const key = normalizeAgentHandle(raw);
  if (key === null) return null;
  const alias = GLYPH_ALIASES.get(key);
  if (alias) return alias;
  return AGENT_GLYPH_NAMES.find((name) => name === key) ?? null;
}

/** Resolve an agent or Canvas subagent handle to a glyph name, including `canvas-*` subagent aliases. */
export function agentGlyphForHandle(raw: string | null | undefined): AgentGlyphName | null {
  const key = normalizeAgentHandle(raw);
  if (key === null) return null;
  if (Object.prototype.hasOwnProperty.call(CANVAS_SUBAGENT_GLYPHS, key)) {
    return CANVAS_SUBAGENT_GLYPHS[key] ?? null;
  }
  return agentGlyphName(key);
}

export interface AgentGlyphProps {
  readonly name: AgentGlyphName;
  /** Size and color passthrough. Default size is `size-4`; default color is the glyph tone. A `size-*` or `text-*` class here overrides. */
  readonly class?: string;
}

function renderPart(part: Part): JSX.Element {
  if (part.el === 'path') {
    return (
      <path
        class={PART_CLASS[part.c]}
        d={part.d}
        fill-rule={part.evenodd ? 'evenodd' : undefined}
        stroke-width={isStroke(part.c) ? (part.w ?? DEFAULT_STROKE_WIDTH) : undefined}
      />
    );
  }
  if (part.el === 'rect') {
    return (
      <rect
        class={PART_CLASS[part.c]}
        x={part.x}
        y={part.y}
        width={part.width}
        height={part.height}
        rx={part.rx}
        stroke-width={isStroke(part.c) ? DEFAULT_STROKE_WIDTH : undefined}
      />
    );
  }
  if (part.el === 'circle') {
    return (
      <circle
        class={PART_CLASS[part.c]}
        cx={part.cx}
        cy={part.cy}
        r={part.r}
        stroke-width={isStroke(part.c) ? DEFAULT_STROKE_WIDTH : undefined}
      />
    );
  }
  return (
    <g transform={part.transform}>
      <For each={part.children}>{(child) => renderPart(child)}</For>
    </g>
  );
}

function isStroke(c: PartClass): boolean {
  return c === 'l' || c === 'hl' || c === 'al';
}

export function AgentGlyph(props: AgentGlyphProps): JSX.Element {
  const def = () => GLYPHS[props.name];
  return (
    <svg
      viewBox="0 0 24 24"
      aria-hidden="true"
      data-agent-glyph={props.name}
      class={cn('agent-glyph size-4 shrink-0', TONE_CLASS[def().tone], props.class)}
    >
      <For each={def().parts}>{(part) => renderPart(part)}</For>
    </svg>
  );
}
