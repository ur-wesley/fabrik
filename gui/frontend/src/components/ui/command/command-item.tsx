import { Command as CommandPrimitive } from 'cmdk-solid';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface CommandItemProps {
  readonly value: string;
  readonly keywords?: string[];
  readonly disabled?: boolean;
  readonly class?: string;
  readonly children?: JSX.Element;
  readonly onSelect?: () => void;
}

export function CommandItem(props: CommandItemProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'class',
    'children',
    'value',
    'keywords',
    'disabled',
    'onSelect',
  ]);

  return (
    <CommandPrimitive.Item
      value={local.value}
      keywords={local.keywords}
      disabled={local.disabled}
      onSelect={local.onSelect}
      class={cn(
        'flex cursor-pointer items-center gap-2 rounded-control px-2 py-1.5 text-sm text-pop-fg outline-none data-[selected=true]:bg-accent/15 data-[selected=true]:text-pop-fg',
        local.class,
      )}
      {...others}
    >
      {local.children}
    </CommandPrimitive.Item>
  );
}
