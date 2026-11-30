import { Command as CommandPrimitive } from 'cmdk-solid';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface CommandProps {
  /** Accessible label for the listbox (required: pickers have no visible heading). */
  readonly label: string;
  readonly value?: string;
  readonly onValueChange?: (value: string) => void;
  readonly shouldFilter?: boolean;
  readonly filter?: (value: string, search: string, keywords?: string[]) => number;
  readonly loop?: boolean;
  readonly class?: string;
  readonly children?: JSX.Element;
}

/**
 * Inline (non-dialog) command root for searchable pickers inside a
 * `PopoverContent`. Compose with CommandInput / CommandList / CommandGroup /
 * CommandItem / CommandEmpty. cmdk owns keyboard navigation and
 * `aria-activedescendant`, so pickers must not hand-roll arrow-key handling.
 */
export function Command(props: CommandProps): JSX.Element {
  const [local, others] = splitProps(props, ['class', 'children', 'loop']);
  return (
    <CommandPrimitive
      loop={local.loop ?? true}
      class={cn('flex min-h-0 flex-col overflow-hidden text-pop-fg', local.class)}
      {...others}
    >
      {local.children}
    </CommandPrimitive>
  );
}
