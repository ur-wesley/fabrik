import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface PopoverBodyProps {
  readonly children?: JSX.Element;
  readonly class?: string;
}

/** Scrollable popover content area; shrinks to the available viewport height. */
export function PopoverBody(props: PopoverBodyProps): JSX.Element {
  return (
    <div class={cn('min-h-0 flex-1 overflow-y-auto flex flex-col gap-2', props.class)}>
      {props.children}
    </div>
  );
}
