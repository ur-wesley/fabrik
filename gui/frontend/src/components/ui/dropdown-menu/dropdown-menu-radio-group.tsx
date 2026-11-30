import { DropdownMenu as DropdownMenuPrimitive } from '@kobalte/core/dropdown-menu';
import { type JSX, splitProps } from 'solid-js';

export interface DropdownMenuRadioGroupProps {
  readonly value: string;
  readonly onChange: (value: string) => void;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/** Groups `DropdownMenuRadioItem`s so exactly one is checked at a time. */
export function DropdownMenuRadioGroup(props: DropdownMenuRadioGroupProps): JSX.Element {
  const [local] = splitProps(props, ['value', 'onChange', 'class', 'children']);
  return (
    <DropdownMenuPrimitive.RadioGroup
      value={local.value}
      onChange={local.onChange}
      class={local.class}
    >
      {local.children}
    </DropdownMenuPrimitive.RadioGroup>
  );
}
