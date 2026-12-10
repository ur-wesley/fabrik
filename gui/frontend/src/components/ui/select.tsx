import { Select as SelectPrimitive } from '@kobalte/core/select';
import { type JSX, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';
import { useActionBarContext } from './action-bar/action-bar-context';
import { FastTip } from './action-tooltip';
import { GlassSurface } from './glass-surface';
import { LISTBOX_CONTENT_CLASS, LISTBOX_ITEM_CLASS } from './menu-classes';
import {
  FIELD_DISABLED_CLASS,
  FIELD_FOCUS_CLASS,
  FIELD_HOVER_CLASS,
  FIELD_INVALID_CLASS,
  FIELD_SIZE_CLASSES,
  FIELD_SURFACE_CLASS,
  type FieldSize,
} from './field-classes';

export interface SelectFieldOption {
  readonly value: string;
  readonly label: string;
}

// Kobalte treats a `""` key as an empty selection and renders the placeholder
// instead of the selected option's label, so `value: ''` options get a sentinel.
const EMPTY_OPTION_KEY = '__fabrik_select_empty__';

const toOptionKey = (option: SelectFieldOption): string =>
  option.value === '' ? EMPTY_OPTION_KEY : option.value;

export type SelectFieldVariant = 'default' | 'pill';

export interface SelectFieldProps {
  readonly id?: string;
  readonly value: string;
  readonly onChange: (value: string) => void;
  readonly options: readonly SelectFieldOption[];
  readonly class?: string;
  readonly size?: FieldSize;
  readonly variant?: SelectFieldVariant;
  readonly invalid?: boolean;
  readonly placeholder?: string;
  readonly title?: string;
  readonly disabled?: boolean;
  readonly 'aria-label'?: string;
  readonly 'aria-labelledby'?: string;
  readonly 'data-testid'?: string;
}

export function SelectField(props: SelectFieldProps): JSX.Element {
  const actionBarCtx = useActionBarContext();
  const [local] = splitProps(props, [
    'id',
    'value',
    'onChange',
    'options',
    'class',
    'size',
    'variant',
    'invalid',
    'placeholder',
    'title',
    'disabled',
    'aria-label',
    'aria-labelledby',
    'data-testid',
  ]);
  const size = (): FieldSize => local.size ?? 'md';
  const isPill = (): boolean => local.variant === 'pill';
  const attached = (): boolean => actionBarCtx.inAttachedGroup();
  const callerFullWidth = (): boolean => (local.class ?? '').split(/\s+/).includes('w-full');
  const attachedSizeClass = (): string =>
    actionBarCtx.density() === 'sm' ? 'h-control-sm px-2 text-meta' : 'h-control-md px-2 text-meta';

  const triggerClass = (): string => {
    if (attached()) {
      return cn(
        'group flex cursor-pointer items-center justify-between gap-1.5 rounded-none border-0 bg-transparent text-fg transition-fast hover:bg-fg/8 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-accent',
        callerFullWidth() ? 'w-full' : 'w-auto',
        attachedSizeClass(),
        FIELD_DISABLED_CLASS,
        local.class,
      );
    }
    return cn(
      'group flex w-full cursor-pointer items-center justify-between gap-2',
      FIELD_SIZE_CLASSES[size()],
      isPill() && 'rounded-pill',
      FIELD_SURFACE_CLASS,
      FIELD_HOVER_CLASS,
      FIELD_FOCUS_CLASS,
      local.invalid === true && FIELD_INVALID_CLASS,
      FIELD_DISABLED_CLASS,
      local.class,
    );
  };

  return (
    <SelectPrimitive<SelectFieldOption>
      disabled={local.disabled}
      allowDuplicateSelectionEvents={false}
      options={[...local.options]}
      optionValue={toOptionKey}
      optionTextValue="label"
      placeholder={local.placeholder ?? 'Select…'}
      value={local.options.find((o) => o.value === local.value) ?? null}
      onChange={(next) => {
        if (next !== null && next !== undefined && next.value !== local.value) {
          local.onChange(next.value);
        }
      }}
      itemComponent={(itemProps) => (
        <SelectPrimitive.Item item={itemProps.item} class={LISTBOX_ITEM_CLASS}>
          <SelectPrimitive.ItemLabel class="min-w-0 flex-1 truncate">
            {itemProps.item.rawValue.label}
          </SelectPrimitive.ItemLabel>
          <SelectPrimitive.ItemIndicator class="inline-flex shrink-0 items-center">
            <span class="i-mdi-check size-3.5 text-accent" aria-hidden="true" />
          </SelectPrimitive.ItemIndicator>
        </SelectPrimitive.Item>
      )}
    >
      <FastTip
        label={local.title ?? ''}
        disabled={local.disabled}
        triggerClass={attached() && !callerFullWidth() ? 'inline-flex shrink-0' : 'w-full'}
      >
        <SelectPrimitive.Trigger
          id={local.id}
          aria-label={local['aria-label']}
          aria-labelledby={local['aria-labelledby']}
          aria-invalid={local.invalid === true ? true : undefined}
          data-testid={local['data-testid']}
          class={triggerClass()}
        >
          <SelectPrimitive.Value<SelectFieldOption> class="min-w-0 truncate text-left">
            {(state) => state.selectedOption()?.label ?? local.placeholder ?? 'Select…'}
          </SelectPrimitive.Value>
          <SelectPrimitive.Icon
            class="i-mdi-chevron-down size-4 shrink-0 text-muted transition-base group-data-[expanded]:rotate-180 group-data-[expanded]:text-accent"
            aria-hidden="true"
          />
        </SelectPrimitive.Trigger>
      </FastTip>
      <SelectPrimitive.Portal>
        <SelectPrimitive.Content as={GlassSurface} class={LISTBOX_CONTENT_CLASS}>
          <SelectPrimitive.Listbox class="max-h-60 overflow-y-auto p-1" />
        </SelectPrimitive.Content>
      </SelectPrimitive.Portal>
    </SelectPrimitive>
  );
}
