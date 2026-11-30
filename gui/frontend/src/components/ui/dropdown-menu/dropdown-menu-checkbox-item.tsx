import { DropdownMenu as DropdownMenuPrimitive } from '@kobalte/core/dropdown-menu';
import { Show, type JSX, splitProps } from 'solid-js';
import { menuItemClass, menuItemIconClass } from '../menu-classes';

export interface DropdownMenuCheckboxItemProps {
  readonly checked: boolean;
  readonly onChange: (checked: boolean) => void;
  readonly iconClass?: string;
  readonly disabled?: boolean;
  readonly closeOnSelect?: boolean;
  readonly textValue?: string;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/** Themed toggle row. Exposes `role="menuitemcheckbox"` and `aria-checked` to assistive tech. */
export function DropdownMenuCheckboxItem(props: DropdownMenuCheckboxItemProps): JSX.Element {
  const [local] = splitProps(props, [
    'checked',
    'onChange',
    'iconClass',
    'disabled',
    'closeOnSelect',
    'textValue',
    'class',
    'children',
  ]);
  return (
    <DropdownMenuPrimitive.CheckboxItem
      checked={local.checked}
      onChange={local.onChange}
      disabled={local.disabled}
      closeOnSelect={local.closeOnSelect ?? false}
      textValue={local.textValue}
      class={menuItemClass('default', local.class)}
    >
      <Show when={local.iconClass !== undefined && local.iconClass !== ''}>
        <span class={menuItemIconClass('default', local.iconClass ?? '')} aria-hidden="true" />
      </Show>
      <span class="min-w-0 flex-1 truncate">{local.children}</span>
      <span class="ml-auto inline-flex size-3.5 shrink-0 items-center justify-center">
        <DropdownMenuPrimitive.ItemIndicator>
          <span class="i-mdi-check size-3.5 text-accent" aria-hidden="true" />
        </DropdownMenuPrimitive.ItemIndicator>
      </span>
    </DropdownMenuPrimitive.CheckboxItem>
  );
}
