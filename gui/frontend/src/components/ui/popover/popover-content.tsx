import { Popover as PopoverPrimitive } from '@kobalte/core/popover';
import { type ComponentProps, type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';
import { GlassSurface } from '../glass-surface';

export type PopoverContentSize = 'sm' | 'md' | 'lg';

const SIZE_CLASS: Record<PopoverContentSize, string> = {
  sm: 'w-72',
  md: 'w-80',
  lg: 'w-[420px] max-w-[92vw]',
};

export type PopoverContentProps = ComponentProps<typeof PopoverPrimitive.Content> & {
  /** Panel width: sm 288px, md 320px (default), lg 420px. */
  readonly size?: PopoverContentSize;
  readonly class?: string;
  readonly children?: JSX.Element;
};

/**
 * Themed floating panel for popovers (`GlassSurface`). Compose with
 * PopoverHeader / PopoverBody / PopoverFooter. Open/close motion uses Kobalte's
 * `data-expanded` / `data-closed` attributes and is disabled under reduced motion.
 */
export function PopoverContent(props: PopoverContentProps): JSX.Element {
  const [local, rest] = splitProps(props, ['size', 'class', 'children']);
  return (
    <PopoverPrimitive.Portal>
      <PopoverPrimitive.Content
        as={GlassSurface}
        {...rest}
        class={cn(
          'z-50 flex flex-col p-2.5 text-pop-fg outline-hidden max-h-[var(--kb-popper-content-available-height)]',
          'transition-[opacity,transform] duration-base ease-standard origin-(--kb-popover-content-transform-origin)',
          'data-[closed]:scale-95 data-[closed]:opacity-0 data-[expanded]:scale-100 data-[expanded]:opacity-100',
          'motion-reduce:transition-none',
          SIZE_CLASS[local.size ?? 'md'],
          local.class,
        )}
      >
        {local.children}
      </PopoverPrimitive.Content>
    </PopoverPrimitive.Portal>
  );
}
