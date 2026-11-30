import { cn } from '../../lib/utils';

export type MenuItemVariant = 'default' | 'destructive';

export const MENU_CONTENT_CLASS =
  'surface-floating rounded-floating z-50 min-w-48 overflow-hidden p-1.5 text-pop-fg outline-hidden';

export const MENU_SEPARATOR_CLASS = 'mx-1.5 my-1.5 h-px border-0 bg-fg/10';

/** Floating popover surface shared by Select and Combobox listboxes. surface-floating draws the border. */
export const LISTBOX_CONTENT_CLASS =
  'surface-floating rounded-floating z-50 overflow-hidden text-pop-fg';

/** Shared option row for Select and Combobox listboxes. */
export const LISTBOX_ITEM_CLASS =
  'flex cursor-pointer items-center justify-between gap-2 rounded-control px-2.5 py-1.5 text-xs font-medium text-pop-fg outline-none transition-colors duration-75 data-[highlighted]:bg-fg/8 data-[selected]:bg-accent/15 data-[selected]:font-semibold';

const ITEM_BASE_CLASS =
  'group flex min-h-control-md cursor-pointer items-center gap-2.5 rounded-control px-2.5 py-1 text-sm font-medium outline-hidden select-none transition-fast data-[disabled]:cursor-not-allowed data-[disabled]:opacity-45';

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
