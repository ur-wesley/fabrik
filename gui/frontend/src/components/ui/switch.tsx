import { Show, splitProps, type JSX } from 'solid-js';
import { Switch as SwitchPrimitive } from '@kobalte/core/switch';
import { cn } from '../../lib/utils';

export type SwitchSize = 'sm' | 'md' | 'lg';

const TRACK_SIZE: Record<SwitchSize, string> = {
  sm: 'h-4 w-7',
  md: 'h-5 w-9',
  lg: 'h-6 w-11',
};

const THUMB_SIZE: Record<SwitchSize, string> = {
  sm: 'size-3',
  md: 'size-4',
  lg: 'size-5',
};

const THUMB_ON: Record<SwitchSize, string> = {
  sm: 'data-[checked]:translate-x-3',
  md: 'data-[checked]:translate-x-4',
  lg: 'data-[checked]:translate-x-5',
};

export interface SwitchProps {
  readonly checked?: boolean;
  readonly onChange?: (checked: boolean) => void;
  readonly disabled?: boolean;
  readonly required?: boolean;
  readonly invalid?: boolean;
  readonly name?: string;
  readonly label?: JSX.Element;
  readonly description?: JSX.Element;
  readonly 'aria-label'?: string;
  readonly 'aria-labelledby'?: string;
  readonly 'aria-describedby'?: string;
  readonly 'data-testid'?: string;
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
    'required',
    'invalid',
    'name',
    'label',
    'description',
    'aria-label',
    'aria-labelledby',
    'aria-describedby',
    'data-testid',
    'size',
    'class',
  ]);
  const size = (): SwitchSize => local.size ?? 'md';
  const hasText = (): boolean => local.label !== undefined || local.description !== undefined;

  return (
    <SwitchPrimitive
      checked={local.checked}
      name={local.name}
      required={local.required}
      validationState={local.invalid === true ? 'invalid' : 'valid'}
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
          'relative inline-flex shrink-0 items-center rounded-pill border border-field-line bg-fg/12 p-px transition-base motion-reduce:transition-none',
          'data-[checked]:border-accent data-[checked]:bg-accent',
          'group-has-[:focus-visible]:ring-2 group-has-[:focus-visible]:ring-accent/45 group-has-[:focus-visible]:ring-offset-1',
          // data-[checked]:border-accent wins on specificity, so a checked switch keeps the accent border.
          local.invalid === true && 'border-danger',
          TRACK_SIZE[size()],
        )}
      >
        <SwitchPrimitive.Input
          aria-label={local.label === undefined ? local['aria-label'] : undefined}
          aria-labelledby={local['aria-labelledby']}
          aria-describedby={local['aria-describedby']}
          data-testid={local['data-testid']}
          class="absolute inset-0 z-10 m-0 size-full cursor-pointer p-0 opacity-0 disabled:cursor-not-allowed"
        />
        <SwitchPrimitive.Thumb
          class={cn(
            'pointer-events-none shrink-0 translate-x-0 rounded-pill bg-pop shadow-sm transition-base motion-reduce:transition-none',
            THUMB_SIZE[size()],
            THUMB_ON[size()],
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
