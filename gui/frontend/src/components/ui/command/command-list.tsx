import { Command as CommandPrimitive } from 'cmdk-solid';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface CommandListProps {
  readonly class?: string;
  readonly children?: JSX.Element;
}

export function CommandList(props: CommandListProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);

  return (
    <CommandPrimitive.List class={cn('max-h-80 overflow-y-auto p-1', local.class)} {...others}>
      {local.children}
    </CommandPrimitive.List>
  );
}
