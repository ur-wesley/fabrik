import { type JSX, Show, splitProps } from 'solid-js';
import { cn } from '../../lib/utils';
import { forwardDivButtonKeyDown, isDraggableProp } from './button';
import { DISABLED_ARIA_CLASS, DISABLED_CLASS, FOCUS_RING_CLASS } from './field-classes';

export interface RowButtonProps extends Omit<JSX.HTMLAttributes<HTMLElement>, 'ref'> {
  readonly type?: JSX.ButtonHTMLAttributes<HTMLButtonElement>['type'];
  readonly disabled?: boolean;
  readonly name?: string;
  readonly value?: string;
  readonly form?: string;
  readonly ref?: (el: HTMLElement) => void;
}

/**
 * Unstyled full-width button for clickable list rows and cards. This is the sanctioned
 * raw-`<button>` escape hatch outside the primitives: rows need a whole-row hit target that
 * Button and IconButton's fixed control sizes do not give. Pass classes to override defaults.
 * When `draggable` is active, renders an accessible `div[role="button"]` because
 * Chromium/WebView2 suppresses HTML5 `dragstart` on native `<button draggable="true">`.
 */
export function RowButton(props: RowButtonProps): JSX.Element {
  const [local, btnAttrs, others] = splitProps(
    props,
    ['class', 'children', 'draggable', 'onClick', 'onKeyDown'],
    ['type', 'disabled', 'name', 'value', 'form'],
  );
  const sharedClass = (): string =>
    cn(
      'flex w-full items-center text-left rounded-control transition-fast hover:bg-fg/6',
      FOCUS_RING_CLASS,
      DISABLED_CLASS,
      local.class,
    );

  return (
    <Show
      when={isDraggableProp(local.draggable)}
      fallback={
        <button
          type={btnAttrs.type ?? 'button'}
          disabled={btnAttrs.disabled}
          name={btnAttrs.name}
          value={btnAttrs.value}
          form={btnAttrs.form}
          class={sharedClass()}
          onClick={local.onClick}
          onKeyDown={local.onKeyDown}
          {...others}
        >
          {local.children}
        </button>
      }
    >
      <div
        role="button"
        tabIndex={btnAttrs.disabled === true ? -1 : (others.tabIndex ?? 0)}
        aria-disabled={btnAttrs.disabled === true ? 'true' : undefined}
        draggable={btnAttrs.disabled !== true}
        class={cn('select-none', sharedClass(), DISABLED_ARIA_CLASS)}
        onClick={(e) => {
          if (btnAttrs.disabled === true) {
            e.preventDefault();
            return;
          }
          if (typeof local.onClick === 'function') {
            local.onClick(e);
          }
        }}
        onKeyDown={(e) => forwardDivButtonKeyDown(e, btnAttrs.disabled, local.onKeyDown)}
        {...others}
      >
        {local.children}
      </div>
    </Show>
  );
}
