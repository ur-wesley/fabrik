import { Show, createEffect, createSignal, createUniqueId, splitProps, type JSX } from 'solid-js';
import { cn } from '../../lib/utils';

export type CheckboxSize = 'sm' | 'md' | 'lg';
// guard-allow no-raw-radius: CheckboxShape value, not a class token
export type CheckboxShape = 'rounded' | 'circle';

const SIZE_CONTAINER: Record<CheckboxSize, string> = {
  sm: 'size-3.5',
  md: 'size-4',
  lg: 'size-5',
};

const SIZE_ICON: Record<CheckboxSize, string> = {
  sm: 'size-3',
  md: 'size-3.5',
  lg: 'size-4',
};

const SHAPE_CLASSES: Record<CheckboxShape, Record<CheckboxSize, string>> = {
  rounded: {
    sm: 'rounded-control',
    md: 'rounded-control',
    lg: 'rounded-control',
  },
  circle: {
    sm: 'rounded-pill',
    md: 'rounded-pill',
    lg: 'rounded-pill',
  },
};

export interface CheckboxProps {
  readonly checked?: boolean;
  readonly defaultChecked?: boolean;
  readonly indeterminate?: boolean;
  readonly disabled?: boolean;
  readonly invalid?: boolean;
  readonly required?: boolean;
  readonly onChange?: (checked: boolean, event: Event) => void;
  readonly onClick?: (event: MouseEvent) => void;
  readonly id?: string;
  readonly name?: string;
  readonly value?: string;
  readonly title?: string;
  readonly 'aria-label'?: string;
  readonly 'aria-labelledby'?: string;
  readonly 'aria-describedby'?: string;
  readonly 'data-testid'?: string;
  readonly size?: CheckboxSize;
  readonly shape?: CheckboxShape;
  readonly class?: string;
  readonly boxClass?: string;
  readonly label?: JSX.Element;
  readonly description?: JSX.Element;
  readonly children?: JSX.Element;
  /** Callback ref to the native input. Same contract as Button/IconButton. */
  readonly ref?: (el: HTMLInputElement) => void;
}

/**
 * Cupertino-styled accessible Checkbox primitive (ported from CalPlan).
 */
export function Checkbox(props: CheckboxProps): JSX.Element {
  const [local] = splitProps(props, [
    'checked',
    'defaultChecked',
    'indeterminate',
    'disabled',
    'invalid',
    'required',
    'onChange',
    'onClick',
    'id',
    'name',
    'value',
    'title',
    'aria-label',
    'aria-labelledby',
    'aria-describedby',
    'data-testid',
    'size',
    'shape',
    'class',
    'boxClass',
    'label',
    'description',
    'children',
    'ref',
  ]);
  const generatedId = createUniqueId();
  const [internalChecked, setInternalChecked] = createSignal(Boolean(local.defaultChecked));
  const [inputEl, setInputEl] = createSignal<HTMLInputElement | null>(null);

  const inputId = (): string => local.id ?? `fabrik-checkbox-${generatedId}`;
  const isChecked = (): boolean =>
    local.checked === undefined ? internalChecked() : local.checked;
  const isIndeterminate = (): boolean => Boolean(local.indeterminate);
  const isActive = (): boolean => isChecked() || isIndeterminate();
  const size = (): CheckboxSize => local.size ?? 'md';
  // guard-allow no-raw-radius: CheckboxShape value, not a class token
  const shape = (): CheckboxShape => local.shape ?? 'rounded';

  // `indeterminate` has no HTML attribute; it can only be set as a DOM property.
  // aria-checked is not used on native checkboxes (ARIA-in-HTML forbids it), so
  // the browser exposes the mixed state from the property alone.
  createEffect(() => {
    const el = inputEl();
    const mixed = isIndeterminate();
    if (el !== null) {
      el.indeterminate = mixed;
    }
  });

  const handleChange = (event: Event): void => {
    if (local.disabled === true) {
      return;
    }
    const target = event.currentTarget;
    const nextVal = target instanceof HTMLInputElement ? target.checked : !isChecked();
    if (local.checked === undefined) {
      setInternalChecked(nextVal);
    }
    local.onChange?.(nextVal, event);
  };

  return (
    <label
      for={inputId()}
      title={local.title}
      onClick={(e) => {
        if (e.target === e.currentTarget) {
          local.onClick?.(e);
        }
      }}
      class={cn(
        'group inline-flex items-center gap-2 select-none',
        local.disabled === true ? 'cursor-not-allowed opacity-50' : 'cursor-pointer',
        local.class,
      )}
    >
      <span
        class={cn(
          'relative inline-flex shrink-0 items-center justify-center border transition-fast active:scale-95',
          'group-has-[:focus-visible]:ring-2 group-has-[:focus-visible]:ring-accent/45 group-has-[:focus-visible]:ring-offset-1',
          SIZE_CONTAINER[size()],
          SHAPE_CLASSES[shape()][size()],
          isActive()
            ? 'border-btn-primary bg-btn-primary text-btn-primary-fg'
            : 'border-field-line bg-field hover:border-fg/25',
          local.invalid === true && !isActive() && 'border-danger',
          local.boxClass,
        )}
      >
        <input
          ref={(el) => {
            setInputEl(el);
            local.ref?.(el);
          }}
          type="checkbox"
          id={inputId()}
          name={local.name}
          value={local.value}
          checked={isChecked()}
          disabled={local.disabled}
          required={local.required}
          aria-label={local['aria-label'] ?? local.title}
          aria-labelledby={local['aria-labelledby']}
          aria-describedby={local['aria-describedby']}
          aria-invalid={local.invalid}
          data-testid={local['data-testid']}
          class="absolute inset-0 z-10 m-0 size-full cursor-pointer p-0 opacity-0 disabled:cursor-not-allowed"
          onChange={handleChange}
          onClick={(e) => local.onClick?.(e)}
        />
        {/* Always mounted so the mark scales/fades on toggle instead of popping in. */}
        <span
          class={cn(
            'pointer-events-none font-semibold transition-base',
            isIndeterminate() ? 'i-mdi-minus' : 'i-mdi-check',
            isActive() ? 'scale-100 opacity-100' : 'scale-50 opacity-0',
            SIZE_ICON[size()],
          )}
          aria-hidden="true"
        />
      </span>
      <Show
        when={
          local.label !== undefined ||
          local.children !== undefined ||
          local.description !== undefined
        }
      >
        <span class="pointer-events-none flex min-w-0 flex-col">
          <Show when={local.label !== undefined || local.children !== undefined}>
            <span class="text-body text-fg">{local.label ?? local.children}</span>
          </Show>
          <Show when={local.description !== undefined}>
            <span class="text-meta text-muted">{local.description}</span>
          </Show>
        </span>
      </Show>
    </label>
  );
}
