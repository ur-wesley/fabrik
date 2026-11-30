import { type JSX } from 'solid-js';
import { cn } from '../../lib/utils';

export type SpinnerSize = 'xs' | 'sm' | 'md';

export interface SpinnerProps {
  readonly size?: SpinnerSize;
  /** Accessible name; defaults to "Loading". */
  readonly label?: string;
  /** Passthrough; may override color (e.g. `text-accent`) or size. */
  readonly class?: string;
}

const sizeClass: Readonly<Record<SpinnerSize, string>> = {
  xs: 'size-3',
  sm: 'size-3.5',
  md: 'size-4',
};

/** The only place in the GUI that uses `animate-spin`. */
export function Spinner(props: SpinnerProps): JSX.Element {
  return (
    <span
      role="status"
      aria-label={props.label ?? 'Loading'}
      class={cn(
        'i-mdi-loading inline-block animate-spin motion-reduce:animate-none text-muted',
        sizeClass[props.size ?? 'sm'],
        props.class,
      )}
    />
  );
}
