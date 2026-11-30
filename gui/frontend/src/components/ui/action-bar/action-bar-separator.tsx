import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface ActionBarSeparatorProps {
  readonly class?: string;
}

export function ActionBarSeparator(props: ActionBarSeparatorProps): JSX.Element {
  return (
    <span
      role="separator"
      aria-orientation="vertical"
      class={cn('mx-0.5 h-4 w-px shrink-0 bg-line', props.class)}
    />
  );
}
