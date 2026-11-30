import { Show, splitProps, type JSX } from 'solid-js';
import { Switch as SwitchPrimitive } from '@kobalte/core/switch';
import { cn } from '../../lib/utils';

export type SwitchSize = 'sm' | 'md';

const TRACK_SIZE: Record<SwitchSize, string> = {
  sm: 'h-4 w-7',
  md: 'h-5 w-9',
};

const THUMB_SIZE: Record<SwitchSize, string> = {
  sm: 'size-3',
  md: 'size-4',
};

const THUMB_ON: Record<SwitchSize, string> = {
  sm: 'translate-x-3',
  md: 'translate-x-4',
};

export interface SwitchProps {
  readonly checked?: boolean;
  readonly onChange?: (checked: boolean) => void;
  readonly disabled?: boolean;
  readonly label?: JSX.Element;
  readonly description?: JSX.Element;
  readonly 'aria-label'?: string;
  readonly size?: SwitchSize;
  readonly class?: string;
}

/**
 * On/off control built on Kobalte Switch. Use for single boolean settings;
 * keep Checkbox for multi-select lists.
 */
export function Switch(props: SwitchProps): JSX.Element {
  const [local] = splitProps(props, [
    'checked',
    'onChange',
    'disabled',
    'label',
    'description',
    'aria-label',
    'size',
    'class',
  ]);
  const size = (): SwitchSize => local.size ?? 'md';
  const hasText = (): boolean => local.label !== undefined || local.description !== undefined;

  return (
    <SwitchPrimitive
      checked={local.checked}
      onChange={(next) => local.onChange?.(next)}
      disabled={local.disabled}
      class={cn(
        'group inline-flex items-center gap-2 select-none',
        local.disabled === true ? 'cursor-not-allowed opacity-50' : 'cursor-pointer',
        local.class,
      )}
    >
      <SwitchPrimitive.Control
        class={cn(
          'relative inline-flex shrink-0 items-center rounded-pill border transition-fast motion-reduce:transition-none',
          'group-has-[:focus-visible]:ring-2 group-has-[:focus-visible]:ring-accent/45 group-has-[:focus-visible]:ring-offset-1',
          TRACK_SIZE[size()],
          local.checked === true ? 'border-accent bg-accent' : 'border-field-line bg-fg/12',
        )}
      >
        <SwitchPrimitive.Input
          aria-label={local.label === undefined ? local['aria-label'] : undefined}
          class="absolute inset-0 z-10 m-0 size-full cursor-pointer p-0 opacity-0 disabled:cursor-not-allowed"
        />
        <SwitchPrimitive.Thumb
          class={cn(
            'absolute top-0.5 left-0.5 rounded-pill bg-white shadow-sm transition-fast motion-reduce:transition-none',
            THUMB_SIZE[size()],
            local.checked === true && THUMB_ON[size()],
          )}
        />
      </SwitchPrimitive.Control>
      <Show when={hasText()}>
        <span class="flex min-w-0 flex-col">
          <Show when={local.label !== undefined}>
            <SwitchPrimitive.Label class="text-body text-fg">{local.label}</SwitchPrimitive.Label>
          </Show>
          <Show when={local.description !== undefined}>
            <SwitchPrimitive.Description class="text-meta text-muted">
              {local.description}
            </SwitchPrimitive.Description>
          </Show>
        </span>
      </Show>
    </SwitchPrimitive>
  );
}
