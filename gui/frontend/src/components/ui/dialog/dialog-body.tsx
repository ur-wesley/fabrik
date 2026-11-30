import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface DialogBodyProps {
  readonly class?: string;
  readonly children: JSX.Element;
}

export function DialogBody(props: DialogBodyProps): JSX.Element {
  return (
    <div class={cn('min-h-0 flex-1 overflow-y-auto px-4 py-3', props.class)}>{props.children}</div>
  );
}
