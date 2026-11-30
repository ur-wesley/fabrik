import { type JSX } from 'solid-js';
import { toneDotClass, type Tone } from '../../lib/status-tone';
import { cn } from '../../lib/utils';

export interface StatusDotProps {
  readonly tone: Tone;
  /** Accessible name. Omit for decorative dots (hidden from assistive tech). */
  readonly label?: string;
  readonly pulse?: boolean;
  readonly class?: string;
  readonly 'data-testid'?: string;
}

export function StatusDot(props: StatusDotProps): JSX.Element {
  return (
    <span
      data-testid={props['data-testid']}
      class={cn(
        'size-2 shrink-0 rounded-pill',
        toneDotClass(props.tone),
        props.pulse === true && 'animate-pulse motion-reduce:animate-none',
        props.class,
      )}
      role={props.label !== undefined ? 'img' : undefined}
      aria-label={props.label}
      aria-hidden={props.label === undefined ? true : undefined}
    />
  );
}
