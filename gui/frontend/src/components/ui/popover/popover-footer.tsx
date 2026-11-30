import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface PopoverFooterProps {
  readonly children?: JSX.Element;
  readonly class?: string;
}

/** Popover action row separated from the body by a hairline. */
export function PopoverFooter(props: PopoverFooterProps): JSX.Element {
  return (
    <div class={cn('border-t border-line pt-2 mt-2 flex justify-end gap-2', props.class)}>
      {props.children}
    </div>
  );
}
