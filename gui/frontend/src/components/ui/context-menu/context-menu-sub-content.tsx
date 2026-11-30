import { ContextMenu as ContextMenuPrimitive } from '@kobalte/core/context-menu';
import { type JSX, splitProps, type ValidComponent } from 'solid-js';
import { cn } from '../../../lib/utils';
import { MENU_CONTENT_CLASS } from '../menu-classes';

export interface ContextMenuSubContentProps {
  readonly as?: ValidComponent;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/** Themed floating panel for nested context submenus. */
export function ContextMenuSubContent(props: ContextMenuSubContentProps): JSX.Element {
  const [local] = splitProps(props, ['as', 'class', 'children']);
  return (
    <ContextMenuPrimitive.Portal>
      <ContextMenuPrimitive.SubContent as={local.as} class={cn(MENU_CONTENT_CLASS, local.class)}>
        {local.children}
      </ContextMenuPrimitive.SubContent>
    </ContextMenuPrimitive.Portal>
  );
}
