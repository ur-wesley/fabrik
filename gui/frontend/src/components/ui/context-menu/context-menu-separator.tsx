import { ContextMenu as ContextMenuPrimitive } from '@kobalte/core/context-menu';
import { type JSX } from 'solid-js';
import { cn } from '../../../lib/utils';
import { MENU_SEPARATOR_CLASS } from '../menu-classes';

export interface ContextMenuSeparatorProps {
  readonly class?: string;
}

/** Hairline separator between menu item groups. */
export function ContextMenuSeparator(props: ContextMenuSeparatorProps): JSX.Element {
  return <ContextMenuPrimitive.Separator class={cn(MENU_SEPARATOR_CLASS, props.class)} />;
}
