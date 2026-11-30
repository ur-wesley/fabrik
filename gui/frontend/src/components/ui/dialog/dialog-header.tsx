import { Dialog as DialogPrimitive } from '@kobalte/core/dialog';
import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { Button } from '../button';

export interface DialogHeaderProps {
  /** Leading icon element, rendered before the title block. */
  readonly icon?: JSX.Element;
  /** Extra actions rendered before the close button. */
  readonly actions?: JSX.Element;
  /** Usually DialogTitle and an optional DialogDescription. */
  readonly children?: JSX.Element;
  readonly closeLabel?: string;
  readonly class?: string;
}

export function DialogHeader(props: DialogHeaderProps): JSX.Element {
  return (
    <header
      class={cn(
        'flex items-center justify-between gap-3 border-b border-line px-4 py-3',
        props.class,
      )}
    >
      <div class="flex min-w-0 items-center gap-2">
        {props.icon}
        <div class="min-w-0">{props.children}</div>
      </div>
      <div class="flex shrink-0 items-center gap-1.5">
        {props.actions}
        <DialogPrimitive.CloseButton
          as={Button}
          variant="ghost"
          size="icon"
          aria-label={props.closeLabel ?? 'Close'}
        >
          <span class="i-mdi-close size-4" aria-hidden="true" />
        </DialogPrimitive.CloseButton>
      </div>
    </header>
  );
}
