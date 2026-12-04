import { type JSX } from 'solid-js';

/** Gear outline: n teeth, root radius r, tooth height h, centred at cx,cy, with a round hole (evenodd). */
interface GearSpec {
  readonly cx: number;
  readonly cy: number;
  /** Root radius. */
  readonly r: number;
  /** Tooth height above the root. */
  readonly h: number;
  readonly n: number;
  /** Hole radius. */
  readonly hole: number;
}

function gearPath({ cx, cy, r, h, n, hole }: GearSpec): string {
  const pts: string[] = [];
  const step = (Math.PI * 2) / n;
  for (let i = 0; i < n; i++) {
    for (const [f, rad] of [
      [-0.3, r],
      [-0.16, r + h],
      [0.16, r + h],
      [0.3, r],
    ] as const) {
      const ang = (i + f) * step;
      pts.push(`${(cx + Math.cos(ang) * rad).toFixed(2)},${(cy + Math.sin(ang) * rad).toFixed(2)}`);
    }
  }
  const ring = `M${cx - hole},${cy}a${hole},${hole} 0 1 0 ${hole * 2},0a${hole},${hole} 0 1 0 ${-hole * 2},0Z`;
  return `M${pts.join('L')}Z${ring}`;
}

const GEAR_LG = gearPath({ cx: 9, cy: 14, r: 5.6, h: 2.2, n: 8, hole: 2.2 });
const GEAR_SM = gearPath({ cx: 18.2, cy: 6.2, r: 3.3, h: 1.8, n: 6, hole: 1.3 });

// focusable is an IE-era attribute missing from Solid's SVG typings; a spread skips excess-prop checks.
const SVG_ROOT = { viewBox: '0 0 24 24', 'aria-hidden': 'true', focusable: 'false' } as const;

/** Conveyor: three parts ride a moving belt. */
export function ConveyorMark(): JSX.Element {
  return (
    <svg {...SVG_ROOT}>
      <line class="agent-work-belt" x1="2" y1="18" x2="22" y2="18" />
      <line class="agent-work-rollers" x1="3" y1="21" x2="21" y2="21" />
      <rect class="agent-work-box agent-work-box-a" x="0" y="11" width="6" height="6" rx="1.4" />
      <rect class="agent-work-box agent-work-box-b" x="0" y="11" width="6" height="6" rx="1.4" />
      <rect class="agent-work-box agent-work-box-c" x="0" y="11" width="6" height="6" rx="1.4" />
    </svg>
  );
}

/** Gears: accent cog drives a smaller purple one; amber hub pin. */
export function GearsMark(): JSX.Element {
  return (
    <svg {...SVG_ROOT}>
      <path class="agent-work-gear-lg" fill-rule="evenodd" d={GEAR_LG} />
      <circle class="agent-work-pin" cx="9" cy="14" r="1.1" />
      <path class="agent-work-gear-sm" fill-rule="evenodd" d={GEAR_SM} />
    </svg>
  );
}

/** Press: ram stamps the part, which squashes, turns solid and throws sparks. */
export function PressMark(): JSX.Element {
  return (
    <svg {...SVG_ROOT}>
      <g class="agent-work-ram">
        <line class="agent-work-rod" x1="12" y1="-4" x2="12" y2="5" />
        <rect class="agent-work-head" x="5" y="5" width="14" height="4" rx="1" />
      </g>
      <rect class="agent-work-part" x="7.5" y="14" width="9" height="4.5" rx="1" />
      <rect class="agent-work-base" x="3" y="18.8" width="18" height="2.2" rx="1" />
      <path class="agent-work-spark" d="M4.5 13.5l-2-1.5M19.5 13.5l2-1.5M4 16h-2.5M20 16h2.5" />
    </svg>
  );
}
