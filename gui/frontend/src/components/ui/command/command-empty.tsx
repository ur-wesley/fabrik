import { Command as CommandPrimitive } from 'cmdk-solid';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface CommandEmptyProps {
  readonly class?: string;
  readonly children?: JSX.Element;
}

export function CommandEmpty(props: CommandEmptyProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children']);

  return (
    <CommandPrimitive.Empty
      class={cn('py-6 text-center text-sm text-muted', local.class)}
      {...others}
    >
      {local.children}
    </CommandPrimitive.Empty>
  );
}
