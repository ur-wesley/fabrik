import { DropdownMenu as DropdownMenuPrimitive } from '@kobalte/core/dropdown-menu';
import { type JSX, splitProps, type ValidComponent } from 'solid-js';
import { cn } from '../../../lib/utils';
import { MENU_CONTENT_CLASS } from '../menu-classes';

export interface DropdownMenuSubContentProps {
  readonly as?: ValidComponent;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/** Themed floating panel for nested dropdown submenus. */
export function DropdownMenuSubContent(props: DropdownMenuSubContentProps): JSX.Element {
  const [local] = splitProps(props, ['as', 'class', 'children']);
  return (
    <DropdownMenuPrimitive.Portal>
      <DropdownMenuPrimitive.SubContent as={local.as} class={cn(MENU_CONTENT_CLASS, local.class)}>
        {local.children}
      </DropdownMenuPrimitive.SubContent>
    </DropdownMenuPrimitive.Portal>
  );
}
