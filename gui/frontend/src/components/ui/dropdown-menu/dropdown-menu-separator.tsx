import { DropdownMenu as DropdownMenuPrimitive } from '@kobalte/core/dropdown-menu';
import { type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { MENU_SEPARATOR_CLASS } from '../menu-classes';

export interface DropdownMenuSeparatorProps {
  readonly class?: string;
}

/** Hairline separator between dropdown menu item groups. */
export function DropdownMenuSeparator(props: DropdownMenuSeparatorProps): JSX.Element {
  return <DropdownMenuPrimitive.Separator class={cn(MENU_SEPARATOR_CLASS, props.class)} />;
}
