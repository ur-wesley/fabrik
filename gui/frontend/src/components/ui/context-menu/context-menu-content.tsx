import { ContextMenu as ContextMenuPrimitive } from '@kobalte/core/context-menu';
import { type JSX, splitProps, type ValidComponent } from 'solid-js';
import { cn } from '../../../lib/utils';
import { MENU_CONTENT_CLASS } from '../menu-classes';

export interface ContextMenuContentProps {
  /** Polymorphic tag or component for the floating panel (defaults to `div`). */
  readonly as?: ValidComponent;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/**
 * Themed floating panel for the shared context menu. Uses `surface-floating`
 * (`text-pop-fg`) for Cupertino translucent glass chrome.
 */
export function ContextMenuContent(props: ContextMenuContentProps): JSX.Element {
  const [local] = splitProps(props, ['as', 'class', 'children']);
  return (
    <ContextMenuPrimitive.Portal>
      <ContextMenuPrimitive.Content as={local.as} class={cn(MENU_CONTENT_CLASS, local.class)}>
        {local.children}
      </ContextMenuPrimitive.Content>
    </ContextMenuPrimitive.Portal>
  );
}
