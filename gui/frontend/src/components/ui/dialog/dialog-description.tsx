import { Dialog as DialogPrimitive } from '@kobalte/core/dialog';
import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface DialogDescriptionProps {
  readonly class?: string;
  readonly children: JSX.Element;
}

export function DialogDescription(props: DialogDescriptionProps): JSX.Element {
  return (
    <DialogPrimitive.Description class={cn('m-0 text-meta', props.class)}>
      {props.children}
    </DialogPrimitive.Description>
  );
}
