import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface DialogFooterProps {
  readonly class?: string;
  readonly children: JSX.Element;
}

export function DialogFooter(props: DialogFooterProps): JSX.Element {
  return (
    <footer
      class={cn('flex items-center justify-end gap-2 border-t border-line px-4 py-3', props.class)}
    >
      {props.children}
    </footer>
  );
}
