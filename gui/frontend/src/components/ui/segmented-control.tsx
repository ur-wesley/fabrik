import * as SegmentedControlPrimitive from '@kobalte/core/segmented-control';
import { type JSX, For, Show, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';
import { DISABLED_DATA_CLASS } from './field-classes';

export interface SegmentedControlOption {
  readonly value: string;
  /** Text or small inline content (e.g. a count) rendered inside the item. */
  readonly label: JSX.Element;
  readonly icon?: JSX.Element;
  readonly disabled?: boolean;
}

export type SegmentedControlSize = 'sm' | 'md';

export interface SegmentedControlProps {
  readonly options: readonly SegmentedControlOption[];
  readonly value: string;
  readonly onChange: (value: string) => void;
  readonly size?: SegmentedControlSize;
  readonly name?: string;
  readonly disabled?: boolean;
  /** Stretches the root and every item to fill the row. Use this instead of stretching via class. */
  readonly fullWidth?: boolean;
  readonly class?: string;
  readonly 'aria-label'?: string;
  readonly 'data-testid'?: string;
}

const CONTAINER_CLASS = 'relative inline-flex items-center gap-0.5 rounded-control bg-fg/6 p-0.5';

const ITEM_SIZE_CLASS: Record<SegmentedControlSize, string> = {
  sm: 'h-control-sm',
  md: 'h-control-md',
};

const ITEM_CLASS = `inline-flex cursor-pointer select-none items-center justify-center gap-1.5 whitespace-nowrap rounded-control px-2.5 text-meta text-muted transition-fast hover:text-fg focus-within:ring-2 focus-within:ring-accent/45 data-[checked]:text-fg data-[disabled]:pointer-events-none ${DISABLED_DATA_CLASS}`;

/**
 * Sliding thumb behind the checked item. Kobalte sizes it to the selected item and
 * translates it from the static position (the root's content box), so no insets are set.
 */
const THUMB_CLASS =
  'pointer-events-none absolute rounded-control bg-segment-active shadow-xs ring-1 ring-line transition-[transform,width,height] duration-base ease-standard in-data-[disabled]:opacity-50';

/**
 * Radio-group style mode toggle (view mode, filter). Keyboard arrows move the selection
 * through the native radio inputs that Kobalte renders visually hidden.
 */
export function SegmentedControl(props: SegmentedControlProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'options',
    'value',
    'onChange',
    'size',
    'fullWidth',
    'class',
    'disabled',
    'name',
    'aria-label',
    'data-testid',
  ]);
  const size = (): SegmentedControlSize => local.size ?? 'md';
  const fullWidth = (): boolean => local.fullWidth === true;
  const hasCheckedOption = (): boolean =>
    local.options.some((option) => option.value === local.value);

  return (
    <SegmentedControlPrimitive.Root
      value={local.value}
      onChange={(next: string) => {
        if (local.disabled || local.options.find((option) => option.value === next)?.disabled) {
          return;
        }
        local.onChange(next);
      }}
      disabled={local.disabled}
      name={local.name}
      aria-label={local['aria-label']}
      data-testid={local['data-testid']}
      class={cn(CONTAINER_CLASS, fullWidth() && 'flex w-full', local.class)}
      {...others}
    >
      {/* Only when an option is checked: an unsized thumb would still paint its ring as a dot. */}
      <Show when={hasCheckedOption()}>
        <SegmentedControlPrimitive.Indicator class={THUMB_CLASS} />
      </Show>
      <For each={local.options}>
        {(option) => (
          <SegmentedControlPrimitive.Item
            value={option.value}
            disabled={local.disabled || option.disabled}
            class={cn('relative', fullWidth() ? 'flex min-w-0 flex-1' : 'inline-flex')}
          >
            <SegmentedControlPrimitive.ItemInput class="sr-only" />
            <SegmentedControlPrimitive.ItemControl
              class={cn(ITEM_CLASS, ITEM_SIZE_CLASS[size()], fullWidth() && 'w-full')}
            >
              {option.icon}
              <SegmentedControlPrimitive.ItemLabel>
                {option.label}
              </SegmentedControlPrimitive.ItemLabel>
            </SegmentedControlPrimitive.ItemControl>
          </SegmentedControlPrimitive.Item>
        )}
      </For>
    </SegmentedControlPrimitive.Root>
  );
}
