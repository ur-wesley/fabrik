import { DropdownMenu as DropdownMenuPrimitive } from '@kobalte/core/dropdown-menu';
import { Show, type JSX, splitProps, type ValidComponent } from 'solid-js';
import { menuItemClass, menuItemIconClass, type MenuItemVariant } from '../menu-classes';
import { Kbd } from '../kbd';

export type DropdownMenuItemVariant = MenuItemVariant;

export interface DropdownMenuItemProps {
  readonly as?: ValidComponent;
  readonly variant?: DropdownMenuItemVariant;
  readonly iconClass?: string;
  readonly shortcut?: string;
  readonly disabled?: boolean;
  readonly closeOnSelect?: boolean;
  readonly textValue?: string;
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly onSelect?: () => void;
}

/** Themed dropdown menu item matching `ContextMenuItem`. */
export function DropdownMenuItem(props: DropdownMenuItemProps): JSX.Element {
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
    <DropdownMenuPrimitive.Item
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
    </DropdownMenuPrimitive.Item>
  );
}
