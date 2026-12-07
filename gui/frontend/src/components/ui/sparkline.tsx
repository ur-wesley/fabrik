import { Show, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';

export interface SparklineProps {
  /** Values on a 0..100 scale, oldest first. Renders nothing with fewer than 2 finite values. */
  readonly points: readonly number[];
  readonly width?: number;
  readonly height?: number;
  readonly class?: string;
  readonly 'aria-label'?: string;
}

const DEFAULT_WIDTH = 48;
const DEFAULT_HEIGHT = 16;

function clampPercent(value: number): number {
  return Math.min(100, Math.max(0, value));
}

/** Tiny inline line chart. Stroke uses currentColor, so set the colour with a text class. */
export function Sparkline(props: SparklineProps): JSX.Element {
  const width = (): number => props.width ?? DEFAULT_WIDTH;
  const height = (): number => props.height ?? DEFAULT_HEIGHT;

  const polyline = (): string | null => {
    const values = props.points.filter((v) => Number.isFinite(v)).map(clampPercent);
    if (values.length < 2) {
      return null;
    }
    const step = width() / (values.length - 1);
    return values
      .map((v, i) => `${(i * step).toFixed(2)},${(height() - (v / 100) * height()).toFixed(2)}`)
      .join(' ');
  };

  return (
    <Show when={polyline()}>
      {(points) => (
        <svg
          role="img"
          aria-label={props['aria-label'] ?? 'Usage trend'}
          viewBox={`0 0 ${width()} ${height()}`}
          width={width()}
          height={height()}
          class={cn('shrink-0 overflow-visible', props.class)}
        >
          <polyline
            points={points()}
            fill="none"
            stroke="currentColor"
            stroke-width="1.25"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      )}
    </Show>
  );
}
