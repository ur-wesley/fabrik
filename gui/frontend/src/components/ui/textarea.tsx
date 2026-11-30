import { type JSX, Show, createEffect, createSignal, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';
import { ContextMenuContent, ContextMenuRoot, ContextMenuTrigger } from './context-menu';
import { EditableTextMenuItems } from './editable-text-context-menu';
import {
  FIELD_DISABLED_CLASS,
  FIELD_FOCUS_CLASS,
  FIELD_HOVER_CLASS,
  FIELD_INVALID_CLASS,
  FIELD_SURFACE_CLASS,
} from './field-classes';

export interface TextareaProps extends Omit<
  JSX.TextareaHTMLAttributes<HTMLTextAreaElement>,
  'onContextMenu'
> {
  readonly class?: string;
  readonly invalid?: boolean;
  /**
   * `'field'` (default) renders the standard bordered field surface.
   * `'bare'` renders an unframed, transparent textarea that inherits its
   * container's surface (e.g. the chat composer); no border, focus ring or
   * fixed min-height.
   */
  readonly variant?: 'field' | 'bare';
  /**
   * Shared Cut/Copy/Paste/Select All menu. Enabled by default; pass `'none'`
   * to opt out (e.g. a field with its own target-specific menu).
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

export function Textarea(props: TextareaProps): JSX.Element {
  const [local, others] = splitProps(props, [
    'class',
    'invalid',
    'variant',
    'contextMenu',
    'disabled',
    'ref',
  ]);
  const [menuRev, setMenuRev] = createSignal(0);
  const [field, setField] = createSignal<HTMLTextAreaElement | null>(null);
  // Kobalte consumes `disabled` as trigger state and never forwards it, so
  // the native field gets it via a synced effect below. The *trigger* state
  // additionally disables the menu for opt-outs; an explicit consumer
  // `disabled={false}` can never re-enable the trigger for those cases.
  // Merged with any consumer `ref` below: `{...others}` must never replace
  // the internal field handle, which the menu items read live on every open.
  const assignField = (el: HTMLTextAreaElement): void => {
    setField(el);
    const consumer = local.ref;
    if (typeof consumer === 'function') {
      consumer(el);
    }
  };
  const triggerDisabled = (): boolean => local.contextMenu === 'none' || local.disabled === true;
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
      <ContextMenuTrigger<'textarea'>
        as="textarea"
        ref={assignField}
        disabled={triggerDisabled()}
        aria-invalid={local.invalid === true ? true : undefined}
        class={cn(
          local.variant === 'bare'
            ? 'flex w-full resize-none border-0 bg-transparent p-0 text-sm text-field-fg placeholder:text-field-ph outline-hidden focus-visible:outline-none'
            : cn(
                'flex min-h-[76px] w-full resize-y rounded-control px-2.5 py-1.5 text-sm',
                FIELD_SURFACE_CLASS,
                FIELD_HOVER_CLASS,
                FIELD_FOCUS_CLASS,
                local.invalid === true && FIELD_INVALID_CLASS,
              ),
          FIELD_DISABLED_CLASS,
          local.class,
        )}
        {...others}
      />
      <Show when={local.contextMenu !== 'none'}>
        <ContextMenuContent>
          <EditableTextMenuItems target={field} rev={menuRev()} />
        </ContextMenuContent>
      </Show>
    </ContextMenuRoot>
  );
}
