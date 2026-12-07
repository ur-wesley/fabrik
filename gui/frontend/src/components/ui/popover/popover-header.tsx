import { Popover as PopoverPrimitive } from '@kobalte/core/popover';
import { type JSX, Show } from 'solid-js';
import { cn } from '../../../lib/utils';
import { FOCUS_RING_CLASS } from '../field-classes';

export interface PopoverHeaderProps {
  readonly title: JSX.Element;
  readonly description?: JSX.Element;
  /** Trailing actions rendered before the close button. */
  readonly actions?: JSX.Element;
  /** Render a close button that dismisses the popover. */
  readonly showClose?: boolean;
  readonly class?: string;
}

/** Popover title row with optional description, trailing actions and close button. */
export function PopoverHeader(props: PopoverHeaderProps): JSX.Element {
  return (
    <div class={cn('flex items-start gap-2 border-b border-line pb-2 mb-2', props.class)}>
      <div class="min-w-0 flex-1">
        <PopoverPrimitive.Title as="p" class="m-0 text-title text-fg">
          {props.title}
        </PopoverPrimitive.Title>
        <Show when={props.description !== undefined}>
          <PopoverPrimitive.Description as="p" class="m-0 mt-0.5 text-meta text-muted">
            {props.description}
          </PopoverPrimitive.Description>
        </Show>
      </div>
      <Show when={props.actions !== undefined}>
        <div class="flex shrink-0 items-center gap-1">{props.actions}</div>
      </Show>
      <Show when={props.showClose === true}>
        <PopoverPrimitive.CloseButton
          aria-label="Close"
          class={cn(
            'inline-flex size-control-md shrink-0 cursor-pointer items-center justify-center rounded-control text-muted transition-fast hover:bg-fg/10 hover:text-fg',
            FOCUS_RING_CLASS,
          )}
        >
          <span class="i-mdi-close size-4" aria-hidden="true" />
        </PopoverPrimitive.CloseButton>
      </Show>
    </div>
  );
}
