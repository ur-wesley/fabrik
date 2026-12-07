import { cn } from '../../lib/utils';
import { DISABLED_DATA_CLASS } from './field-classes';

export type MenuItemVariant = 'default' | 'destructive';

/** `motion-pop` animates open/close from Kobalte's data-expanded / data-closed. */
export const MENU_CONTENT_CLASS =
  'z-50 min-w-48 overflow-hidden p-1.5 text-pop-fg outline-hidden motion-pop';

export const MENU_SEPARATOR_CLASS = 'mx-1.5 my-1.5 h-px border-0 bg-fg/10';

/** Floating popover surface layout shared by Select and Combobox listboxes (glass comes from GlassSurface). */
export const LISTBOX_CONTENT_CLASS = 'z-50 overflow-hidden text-pop-fg motion-pop';

/** Shared option row for Select and Combobox listboxes. */
export const LISTBOX_ITEM_CLASS =
  'flex cursor-pointer items-center justify-between gap-2 rounded-control px-2.5 py-1.5 text-body font-medium text-pop-fg outline-none transition-fast data-[highlighted]:bg-fg/8 data-[selected]:bg-accent/15 data-[selected]:font-semibold';

const ITEM_BASE_CLASS = `group flex min-h-control-md cursor-pointer items-center gap-2.5 rounded-control px-2.5 py-1 text-body font-medium outline-hidden select-none transition-fast ${DISABLED_DATA_CLASS}`;

export function menuItemClass(variant: MenuItemVariant | undefined, extraClass?: string): string {
  return cn(
    ITEM_BASE_CLASS,
    variant === 'destructive'
      ? 'text-danger data-[highlighted]:bg-danger/12'
      : 'text-pop-fg data-[highlighted]:bg-fg/10',
    extraClass,
  );
}

export function menuItemIconClass(variant: MenuItemVariant | undefined, iconClass: string): string {
  return cn(
    'size-3.5 shrink-0 transition-fast',
    variant === 'destructive'
      ? 'text-danger/80 group-data-[highlighted]:text-danger'
      : 'text-muted group-data-[highlighted]:text-pop-fg',
    iconClass,
  );
}
