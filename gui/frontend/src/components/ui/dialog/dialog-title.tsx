import { Dialog as DialogPrimitive } from '@kobalte/core/dialog';
import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface DialogTitleProps {
  readonly class?: string;
  readonly children: JSX.Element;
}

export function DialogTitle(props: DialogTitleProps): JSX.Element {
  return (
    <DialogPrimitive.Title class={cn('m-0 text-heading text-fg', props.class)}>
      {props.children}
    </DialogPrimitive.Title>
  );
}
