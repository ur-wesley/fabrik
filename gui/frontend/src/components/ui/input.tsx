import { type JSX, Show, createEffect, createSignal, splitProps } from 'solid-js';
import { isSelectionTextInputType } from '../../lib/editable-text-edit';
import { cn } from '../../lib/utils';
import { ContextMenuContent, ContextMenuRoot, ContextMenuTrigger } from './context-menu';
import { EditableTextMenuItems } from './editable-text-context-menu';
import {
  FIELD_DISABLED_CLASS,
  FIELD_FOCUS_CLASS,
  FIELD_HOVER_CLASS,
  FIELD_INVALID_CLASS,
  FIELD_SIZE_CLASSES,
  FIELD_SURFACE_CLASS,
  type FieldSize,
} from './field-classes';

/**
 * Input types this primitive styles and supports. `checkbox` and `radio` are
 * deliberately absent: use the `Checkbox` primitive (`ui/checkbox`) instead.
 */
export type InputType =
  | 'text'
  | 'search'
  | 'email'
  | 'url'
  | 'tel'
  | 'password'
  | 'number'
  | 'range'
  | 'date'
  | 'time'
  | 'datetime-local'
  | 'month'
  | 'week'
  | 'color'
  | 'file'
  | 'hidden';

export interface InputProps extends Omit<
  JSX.InputHTMLAttributes<HTMLInputElement>,
  'onContextMenu' | 'type'
> {
  readonly type?: InputType;
  readonly class?: string;
  readonly size?: FieldSize;
  readonly invalid?: boolean;
  /**
   * Shared Cut/Copy/Paste/Select All menu. Enabled by default for text-like
   * inputs; pass `'none'` to opt out (e.g. a field with its own
   * target-specific menu). Unsupported input types never get a menu.
   *
   * `onContextMenu` is omitted from the props on purpose: the Kobalte
   * trigger invokes a consumer handler *before* its own open logic and
   * bails out when the event is already `defaultPrevented`, so a consumer
   * handler that calls `preventDefault()` would silently stop the menu from
   * opening. For a custom menu, pass `contextMenu="none"` and wrap the
   * field in your own menu root instead.
   */
  readonly contextMenu?: 'editable' | 'none';
}

export function Input(props: InputProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'class',
    'size',
    'invalid',
    'contextMenu',
    'type',
    'disabled',
    'ref',
  ]);
  const [menuRev, setMenuRev] = createSignal(0);
  const [field, setField] = createSignal<HTMLInputElement | null>(null);
  // Kobalte consumes `disabled` as trigger state and never forwards it, so
  // the native field gets it via a synced effect below. The *trigger* state
  // additionally disables the menu for opt-outs and unsupported input types;
  // an explicit consumer `disabled={false}` can never re-enable the trigger
  // for those cases — it only affects the native field.
  // Merged with any consumer `ref` below: `{...others}` must never replace
  // the internal field handle, which the menu items read live on every open.
  const assignField = (el: HTMLInputElement): void => {
    setField(el);
    const consumer = local.ref;
    if (typeof consumer === 'function') {
      consumer(el);
    }
  };
  const triggerDisabled = (): boolean =>
    local.contextMenu === 'none' ||
    local.disabled === true ||
    !isSelectionTextInputType(local.type);
  const isRange = (): boolean => local.type === 'range';
  const size = (): FieldSize => local.size ?? 'md';
  createEffect(() => {
    const el = field();
    if (el !== null) {
      el.disabled = local.disabled ?? false;
    }
  });

  return (
    <ContextMenuRoot
      onOpenChange={(open) => {
        if (open) {
          setMenuRev((rev) => rev + 1);
        }
      }}
    >
      <ContextMenuTrigger<'input'>
        as="input"
        ref={assignField}
        type={local.type}
        disabled={triggerDisabled()}
        aria-invalid={local.invalid === true ? true : undefined}
        class={cn(
          isRange()
            ? cn(FIELD_FOCUS_CLASS, FIELD_DISABLED_CLASS, 'cursor-pointer accent-accent')
            : cn(
                'flex w-full',
                FIELD_SIZE_CLASSES[size()],
                FIELD_SURFACE_CLASS,
                FIELD_HOVER_CLASS,
                FIELD_FOCUS_CLASS,
                local.invalid === true && FIELD_INVALID_CLASS,
                FIELD_DISABLED_CLASS,
              ),
          local.class,
        )}
        {...others}
      />
      <Show when={local.contextMenu !== 'none' && isSelectionTextInputType(local.type)}>
        <ContextMenuContent>
          <EditableTextMenuItems target={field} rev={menuRev()} />
        </ContextMenuContent>
      </Show>
    </ContextMenuRoot>
  );
}
