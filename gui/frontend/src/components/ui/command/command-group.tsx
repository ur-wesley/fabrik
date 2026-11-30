import { Command as CommandPrimitive } from 'cmdk-solid';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface CommandGroupProps {
  readonly heading?: string;
  readonly class?: string;
  readonly children?: JSX.Element;
}

export function CommandGroup(props: CommandGroupProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children', 'heading']);

  return (
    <CommandPrimitive.Group
      heading={local.heading}
      class={cn(
        '[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-xs [&_[cmdk-group-heading]]:font-medium [&_[cmdk-group-heading]]:text-muted',
        local.class,
      )}
      {...others}
    >
      {local.children}
    </CommandPrimitive.Group>
  );
}
