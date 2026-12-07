import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';

export type ProgressTone = 'accent' | 'success' | 'warning' | 'danger' | 'neutral';
export type ProgressSize = 'xs' | 'sm' | 'md';

export interface ProgressProps {
  readonly value?: number;
  readonly max?: number;
  readonly indeterminate?: boolean;
  readonly tone?: ProgressTone;
  readonly size?: ProgressSize;
  readonly class?: string;
  readonly barClass?: string;
  readonly 'aria-label'?: string;
  readonly 'aria-valuetext'?: string;
}

const TRACK_HEIGHT: Record<ProgressSize, string> = {
  xs: 'h-1',
  md: 'h-2',
  sm: 'h-1.5',
};

const TONE_BAR: Record<ProgressTone, string> = {
  accent: 'bg-accent',
  danger: 'bg-danger',
  neutral: 'bg-muted',
  success: 'bg-success',
  warning: 'bg-warning',
};

/** Determinate or indeterminate progress bar using theme tokens. */
export function Progress(props: ProgressProps): JSX.Element {
  const [local] = splitProps(props, [
    'value',
    'max',
    'indeterminate',
    'tone',
    'size',
    'class',
    'barClass',
    'aria-label',
    'aria-valuetext',
  ]);
  const max = (): number => local.max ?? 100;
  const clamped = (): number => {
    const raw = local.value ?? 0;
    if (Number.isNaN(raw)) {
      return 0;
    }
    return Math.min(Math.max(raw, 0), max());
  };
  const percent = (): number => (max() <= 0 ? 0 : (clamped() / max()) * 100);
  const indeterminate = (): boolean => local.indeterminate === true;
  return (
    <div
      role="progressbar"
      aria-label={local['aria-label']}
      aria-valuemin={0}
      aria-valuemax={max()}
      aria-valuenow={indeterminate() ? undefined : clamped()}
      aria-valuetext={local['aria-valuetext']}
      class={cn(
        'w-full overflow-hidden rounded-pill bg-panel ring-1 ring-line-subtle',
        TRACK_HEIGHT[local.size ?? 'sm'],
        local.class,
      )}
    >
      <div
        class={cn(
          'h-full rounded-pill transition-[width] duration-base ease-standard motion-reduce:transition-none',
          TONE_BAR[local.tone ?? 'accent'],
          indeterminate() && 'animate-pulse motion-reduce:animate-none',
          local.barClass,
        )}
        style={{ width: indeterminate() ? '40%' : `${percent()}%` }}
      />
    </div>
  );
}
