import { DropdownMenu as DropdownMenuPrimitive } from '@kobalte/core/dropdown-menu';
import { Show, type JSX, splitProps, type ValidComponent } from 'solid-js';
import { cn } from '../../../lib/utils';
import { menuItemClass, menuItemIconClass } from '../menu-classes';

export interface DropdownMenuSubTriggerProps {
  readonly as?: ValidComponent;
  readonly iconClass?: string;
  readonly disabled?: boolean;
  readonly textValue?: string;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/** Themed dropdown submenu trigger row with trailing chevron indicator. */
export function DropdownMenuSubTrigger(props: DropdownMenuSubTriggerProps): JSX.Element {
  const [local] = splitProps(props, [
    'as',
    'iconClass',
    'disabled',
    'textValue',
    'class',
    'children',
  ]);
  return (
    <DropdownMenuPrimitive.SubTrigger
      as={local.as}
      disabled={local.disabled}
      textValue={local.textValue}
      class={menuItemClass('default', cn('data-[expanded]:bg-fg/10', local.class))}
    >
      <Show when={local.iconClass !== undefined && local.iconClass !== ''}>
        <span class={menuItemIconClass('default', local.iconClass ?? '')} aria-hidden="true" />
      </Show>
      <span class="min-w-0 flex-1 truncate">{local.children}</span>
      <span
        class="i-mdi-chevron-right size-3.5 shrink-0 text-muted transition-colors duration-75 group-data-[highlighted]:text-pop-fg group-data-[expanded]:text-pop-fg"
        aria-hidden="true"
      />
    </DropdownMenuPrimitive.SubTrigger>
  );
}
