import { Combobox as ComboboxPrimitive } from '@kobalte/core/combobox';
import { type JSX, Show, createSignal, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';
import { FastTip, TruncateTooltip } from './action-tooltip';
import { GlassSurface } from './glass-surface';
import { IconButton } from './icon-button';
import {
  FIELD_DISABLED_CLASS,
  FIELD_FOCUS_WITHIN_CLASS,
  FIELD_HOVER_CLASS,
  FIELD_INVALID_WITHIN_CLASS,
  FIELD_SIZE_CLASSES,
  FIELD_SURFACE_CLASS,
  type FieldSize,
} from './field-classes';
import { LISTBOX_CONTENT_CLASS, LISTBOX_ITEM_CLASS } from './menu-classes';

export interface ComboboxFieldOption {
  readonly value: string;
  readonly label: string;
}

export type ComboboxFieldVariant = 'default' | 'ghost';

export interface ComboboxFieldProps {
  readonly id?: string;
  readonly value: string;
  readonly onChange: (value: string) => void;
  readonly options: readonly ComboboxFieldOption[];
  readonly class?: string;
  readonly size?: FieldSize;
  readonly variant?: ComboboxFieldVariant;
  readonly invalid?: boolean;
  readonly disabled?: boolean;
  readonly placeholder?: string;
  readonly title?: string;
  readonly 'aria-label'?: string;
  readonly 'aria-labelledby'?: string;
  readonly 'data-testid'?: string;
}

const controlGhostClass =
  'flex h-control-md w-full min-w-0 items-center gap-0.5 rounded-control border border-transparent bg-transparent px-1 text-xs text-field-fg outline-hidden transition-fast hover:bg-fg/6 focus-within:outline-none disabled:cursor-not-allowed disabled:opacity-50';

const inputDefaultClass =
  'min-w-0 flex-1 bg-transparent py-0.5 text-inherit text-field-fg outline-hidden placeholder:text-field-ph disabled:cursor-not-allowed';

const inputGhostClass =
  'min-w-0 flex-1 bg-transparent py-0 text-inherit text-field-fg outline-hidden placeholder:text-field-ph focus-visible:outline-none disabled:cursor-not-allowed';

function filterOption(option: ComboboxFieldOption, inputValue: string): boolean {
  const q = inputValue.trim().toLowerCase();
  if (q === '') {
    return true;
  }
  return option.label.toLowerCase().includes(q) || option.value.toLowerCase().includes(q);
}

export function ComboboxField(props: ComboboxFieldProps): JSX.Element {
  const [local] = splitProps(props, [
    'id',
    'value',
    'onChange',
    'options',
    'class',
    'size',
    'variant',
    'invalid',
    'disabled',
    'placeholder',
    'title',
    'aria-label',
    'aria-labelledby',
    'data-testid',
  ]);

  const variant = (): ComboboxFieldVariant => local.variant ?? 'default';
  const size = (): FieldSize => local.size ?? 'md';

  const controlClass = (): string =>
    variant() === 'ghost'
      ? controlGhostClass
      : cn(
          'flex w-full items-center gap-1',
          FIELD_SIZE_CLASSES[size()],
          FIELD_SURFACE_CLASS,
          FIELD_HOVER_CLASS,
          FIELD_FOCUS_WITHIN_CLASS,
          local.invalid === true && FIELD_INVALID_WITHIN_CLASS,
          FIELD_DISABLED_CLASS,
        );

  const inputClass = (): string => (variant() === 'ghost' ? inputGhostClass : inputDefaultClass);

  const selected = (): ComboboxFieldOption | null =>
    local.options.find((o) => o.value === local.value) ?? null;

  const [query, setQuery] = createSignal('');
  const hasMatches = (): boolean => local.options.some((o) => filterOption(o, query()));

  return (
    <ComboboxPrimitive<ComboboxFieldOption>
      disabled={local.disabled}
      allowDuplicateSelectionEvents={false}
      sameWidth
      closeOnSelection
      options={[...local.options]}
      optionValue="value"
      optionLabel="label"
      optionTextValue="label"
      defaultFilter={filterOption}
      onInputChange={setQuery}
      value={selected()}
      placeholder={local.placeholder ?? 'Select…'}
      onChange={(next) => {
        if (next !== null && next !== undefined && next.value !== local.value) {
          local.onChange(next.value);
        }
      }}
      itemComponent={(itemProps) => (
        <ComboboxPrimitive.Item item={itemProps.item} class={LISTBOX_ITEM_CLASS}>
          <TruncateTooltip
            title={itemProps.item.rawValue.value}
            triggerClass="min-w-0 flex-1 truncate"
          >
            <ComboboxPrimitive.ItemLabel class="min-w-0 flex-1 truncate">
              {itemProps.item.rawValue.label}
            </ComboboxPrimitive.ItemLabel>
          </TruncateTooltip>
          <ComboboxPrimitive.ItemIndicator class="inline-flex shrink-0 items-center">
            <span class="i-mdi-check size-3.5 text-accent" aria-hidden="true" />
          </ComboboxPrimitive.ItemIndicator>
        </ComboboxPrimitive.Item>
      )}
    >
      <ComboboxPrimitive.Control id={local.id} class={cn(controlClass(), local.class)}>
        <ComboboxPrimitive.Input
          aria-label={local['aria-label']}
          aria-labelledby={local['aria-labelledby']}
          aria-invalid={local.invalid === true ? true : undefined}
          class={inputClass()}
        />
        <Show when={variant() === 'default' && local.value !== '' && local.disabled !== true}>
          <IconButton
            label="Clear selection"
            class="size-4 shrink-0 rounded-pill"
            onClick={(e) => {
              e.stopPropagation();
              local.onChange('');
            }}
          >
            <span class="i-mdi-close size-3" aria-hidden="true" />
          </IconButton>
        </Show>
        <FastTip
          label={local.title ?? local['aria-label'] ?? 'Open options'}
          disabled={local.disabled}
        >
          <ComboboxPrimitive.Trigger
            aria-label={local['aria-label'] ?? local.title ?? 'Open options'}
            data-testid={local['data-testid']}
            class={cn(
              'group flex shrink-0 cursor-pointer items-center justify-center rounded-control p-0.5 text-muted outline-hidden transition-fast hover:text-fg',
              variant() === 'default' && 'focus-visible:ring-2 focus-visible:ring-accent',
              variant() === 'ghost' && 'focus-visible:outline-none',
            )}
          >
            <ComboboxPrimitive.Icon
              class="i-mdi-chevron-down size-4 shrink-0 transition-base group-data-[expanded]:rotate-180 group-data-[expanded]:text-accent"
              aria-hidden="true"
            />
          </ComboboxPrimitive.Trigger>
        </FastTip>
      </ComboboxPrimitive.Control>
      <ComboboxPrimitive.Portal>
        <ComboboxPrimitive.Content as={GlassSurface} class={LISTBOX_CONTENT_CLASS}>
          <ComboboxPrimitive.Listbox class="max-h-60 overflow-y-auto p-1" />
          <Show when={!hasMatches()}>
            <div class="px-2.5 py-1.5 text-xs text-muted">No matches</div>
          </Show>
        </ComboboxPrimitive.Content>
      </ComboboxPrimitive.Portal>
    </ComboboxPrimitive>
  );
}
