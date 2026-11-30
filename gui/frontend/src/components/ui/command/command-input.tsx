import { Command as CommandPrimitive } from 'cmdk-solid';
import { type JSX, Show, splitProps } from 'solid-js';
import { cn } from '../../../lib/utils';

export interface CommandInputProps {
  readonly value?: string;
  readonly onValueChange?: (value: string) => void;
  readonly placeholder?: string;
  readonly 'aria-label'?: string;
  readonly rightSlot?: JSX.Element;
  readonly ref?: (el: HTMLInputElement) => void;
  readonly class?: string;
}

export function CommandInput(props: CommandInputProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'class',
    'placeholder',
    'aria-label',
    'value',
    'onValueChange',
    'rightSlot',
    'ref',
  ]);

  return (
    <div class="flex items-center border-b border-pop-line">
      <div class="relative min-w-0 flex-1">
        <span
          class="i-mdi-magnify pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-field-ph"
          aria-hidden="true"
        />
        <CommandPrimitive.Input
          ref={local.ref}
          value={local.value}
          onValueChange={local.onValueChange}
          placeholder={local.placeholder}
          aria-label={local['aria-label']}
          class={cn(
            'h-11 w-full bg-transparent pl-10 pr-3 text-sm text-pop-fg outline-none placeholder:text-field-ph',
            local.class,
          )}
          {...others}
        />
      </div>
      <Show when={local.rightSlot}>
        <div class="flex shrink-0 items-center pr-2">{local.rightSlot}</div>
      </Show>
    </div>
  );
}
