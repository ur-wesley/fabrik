import { ContextMenu as ContextMenuPrimitive } from '@kobalte/core/context-menu';
import { type JSX, splitProps, type ValidComponent } from 'solid-js';
import { cn } from '../../../lib/utils';
import { GlassSurface } from '../glass-surface';
import { MENU_CONTENT_CLASS } from '../menu-classes';

export interface ContextMenuContentProps {
  /** Polymorphic tag or component for the floating panel (defaults to `div`). */
  readonly as?: ValidComponent;
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly 'aria-label'?: string;
  readonly 'aria-labelledby'?: string;
  readonly 'data-testid'?: string;
}

/**
 * Themed floating panel for the shared context menu. Uses `GlassSurface`
 * (`text-pop-fg`) for Cupertino translucent glass chrome.
 */
export function ContextMenuContent(props: ContextMenuContentProps): JSX.Element {
  const [local, others] = splitProps(props, ['as', 'class', 'children']);
  return (
    <ContextMenuPrimitive.Portal>
      <ContextMenuPrimitive.Content
        as={GlassSurface}
        tag={local.as}
        {...others}
        class={cn(MENU_CONTENT_CLASS, local.class)}
        onPointerDown={(event: PointerEvent) => event.stopPropagation()}
        onPointerUp={(event: PointerEvent) => event.stopPropagation()}
        onClick={(event: MouseEvent) => event.stopPropagation()}
        onDblClick={(event: MouseEvent) => event.stopPropagation()}
      >
        {local.children}
      </ContextMenuPrimitive.Content>
    </ContextMenuPrimitive.Portal>
  );
}
