import { ContextMenu as ContextMenuPrimitive } from '@kobalte/core/context-menu';
import { Show, type JSX, splitProps, type ValidComponent } from 'solid-js';
import { menuItemClass, menuItemIconClass, type MenuItemVariant } from '../menu-classes';
import { Kbd } from '../kbd';

export type ContextMenuItemVariant = MenuItemVariant;

export interface ContextMenuItemProps {
  /** Polymorphic tag or component for the item (defaults to `div`). */
  readonly as?: ValidComponent;
  readonly variant?: ContextMenuItemVariant;
  /** Optional `@iconify/tailwind4` class (e.g. `i-mdi-content-copy`). */
  readonly iconClass?: string;
  /** Optional shortcut hint, a raw combo such as `Mod+C` (formatted per platform). */
  readonly shortcut?: string;
  readonly disabled?: boolean;
  readonly closeOnSelect?: boolean;
  readonly textValue?: string;
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly onSelect?: () => void;
}

/**
 * Themed menu item with the shared highlighted/disabled states. `default`
 * items follow the SelectField item look; `destructive` items render in the
 * danger token with a danger wash on highlight.
 */
export function ContextMenuItem(props: ContextMenuItemProps): JSX.Element {
  const [local] = splitProps(props, [
    'as',
    'variant',
    'iconClass',
    'shortcut',
    'disabled',
    'closeOnSelect',
    'textValue',
    'class',
    'children',
    'onSelect',
  ]);
  return (
    <ContextMenuPrimitive.Item
      as={local.as}
      disabled={local.disabled}
      closeOnSelect={local.closeOnSelect ?? true}
      textValue={local.textValue}
      onSelect={local.onSelect}
      class={menuItemClass(local.variant, local.class)}
    >
      <Show when={local.iconClass !== undefined && local.iconClass !== ''}>
        <span class={menuItemIconClass(local.variant, local.iconClass ?? '')} aria-hidden="true" />
      </Show>
      <span class="min-w-0 flex-1 truncate">{local.children}</span>
      <Show when={local.shortcut !== undefined && local.shortcut !== ''}>
        <Kbd variant="inline" combo={local.shortcut} class="ml-auto pl-3 text-muted/80" />
      </Show>
    </ContextMenuPrimitive.Item>
  );
}
