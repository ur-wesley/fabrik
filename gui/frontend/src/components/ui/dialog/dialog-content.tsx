import { Dialog as DialogPrimitive } from '@kobalte/core/dialog';
import type { JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { GlassSurface } from '../glass-surface';

export type DialogSize = 'sm' | 'md' | 'lg' | 'xl';

export interface DialogContentProps {
  readonly size?: DialogSize;
  /** Optional fixed height as a Tailwind class, e.g. `h-[min(44rem,88vh)]`. */
  readonly height?: string;
  readonly class?: string;
  readonly children: JSX.Element;
}

const sizeClasses: Record<DialogSize, string> = {
  sm: 'w-[min(34rem,94vw)]',
  md: 'w-[min(46rem,94vw)]',
  lg: 'w-[min(58rem,95vw)]',
  xl: 'w-[min(72rem,96vw)]',
};

/**
 * Modal dialog shell: scrim overlay plus the surface panel, rendered in a Portal.
 * Escape and outside-click dismissal come from Kobalte. Open/close fade and scale
 * use transition-base; under prefers-reduced-motion the transition is removed.
 */
export function DialogContent(props: DialogContentProps): JSX.Element {
  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay class="scrim-blur fixed inset-0 z-50 transition-base motion-reduce:transition-none data-[closed]:opacity-0 data-[expanded]:opacity-100 starting:opacity-0" />
      <DialogPrimitive.Content
        as={GlassSurface}
        variant="dialog"
        class={cn(
          'fixed left-1/2 top-1/2 z-50 flex max-h-[88vh] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden text-fg outline-hidden transition-base motion-reduce:transition-none data-[closed]:scale-95 data-[closed]:opacity-0 data-[expanded]:scale-100 data-[expanded]:opacity-100 starting:scale-95 starting:opacity-0',
          sizeClasses[props.size ?? 'md'],
          props.height,
          props.class,
        )}
      >
        {props.children}
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  );
}
